//! MS2 mirror validation for light/heavy isotope candidate pairs.
//!
//! Inputs:
//! - a pair CSV produced by `imat-engine isotope`;
//! - the consensus TSV (for per-sample feature m/z/RT);
//! - the Rust assignment directory (for scan-level feature ownership);
//! - the local mzML tree (for fragment peaks).
//!
//! For a true light/heavy pair, fragment ions from the heavy sample should be
//! shifted by `n * 1.00335483507 / z_fragment`; a natural isotope peak should
//! not show that shift.

use std::collections::{HashMap, HashSet};
use std::path::{Path, PathBuf};

use anyhow::{Context, Result, bail};
use csv::Writer;
use mzdata::MZReader;
use mzdata::prelude::*;
use serde::{Deserialize, Serialize};

use crate::isotope::{CARBON13_MASS_SHIFT, ConsensusFeature, ConsensusTable, SampleGroup};

#[derive(Debug, Clone, Deserialize)]
struct PairInput {
    light_feature_index: usize,
    heavy_feature_index: usize,
    n_13c: usize,
    #[serde(default)]
    light_mz: f64,
    #[serde(default)]
    heavy_mz: f64,
    #[serde(default)]
    light_rt_seconds: f64,
    #[serde(default)]
    heavy_rt_seconds: f64,
    #[serde(default)]
    evidence_class: String,
    #[serde(default)]
    status: String,
    #[serde(default)]
    flags: String,
    #[serde(default)]
    charge_used: Option<i32>,
    #[serde(default)]
    light_is_chain_start: bool,
    #[serde(default)]
    light_relationship_evidence: String,
    #[serde(default)]
    light_cooccurrence_samples: usize,
}

#[derive(Debug, Clone)]
struct AssignmentFeature {
    mz: f64,
    rt_seconds: f64,
    scans: Vec<(usize, f64)>,
}

#[derive(Debug, Clone, Default)]
struct SampleAssignments {
    features: Vec<AssignmentFeature>,
    mz_sorted: Vec<f64>,
}

impl SampleAssignments {
    fn read(path: &Path) -> Result<Self> {
        let mut reader = csv::ReaderBuilder::new()
            .flexible(true)
            .from_path(path)
            .with_context(|| format!("opening assignments {}", path.display()))?;
        let headers = reader.headers()?.clone();
        let column = |name: &str| -> Result<usize> {
            headers
                .iter()
                .position(|h| h == name)
                .with_context(|| format!("missing column {name} in {}", path.display()))
        };
        let scan_col = column("ms2_scan_index")?;
        let best_col = column("best_owner")?;
        let feature_col = column("feature_id")?;
        let mz_col = column("feature_mz")?;
        let rt_col = column("feature_rt_seconds")?;
        let ms2_rt_col = column("ms2_rt_seconds")?;

        let mut map: HashMap<String, AssignmentFeature> = HashMap::new();
        for record in reader.records() {
            let record = record?;
            let best = record
                .get(best_col)
                .map(|v| matches!(v.trim().to_ascii_lowercase().as_str(), "1" | "true" | "yes"))
                .unwrap_or(false);
            if !best {
                continue;
            }
            let Some(feature_id) = record.get(feature_col).map(str::trim) else {
                continue;
            };
            if feature_id.is_empty() {
                continue;
            }
            let Some(mz) = record.get(mz_col).and_then(parse_f64) else {
                continue;
            };
            let Some(rt) = record.get(rt_col).and_then(parse_f64) else {
                continue;
            };
            let Some(scan) = record
                .get(scan_col)
                .and_then(|v| v.trim().parse::<usize>().ok())
            else {
                continue;
            };
            let ms2_rt = record.get(ms2_rt_col).and_then(parse_f64).unwrap_or(rt);
            let entry = map
                .entry(feature_id.to_string())
                .or_insert_with(|| AssignmentFeature {
                    mz,
                    rt_seconds: rt,
                    scans: Vec::new(),
                });
            if !entry.scans.iter().any(|(existing, _)| *existing == scan) {
                entry.scans.push((scan, ms2_rt));
            }
        }
        let mut features: Vec<AssignmentFeature> = map.into_values().collect();
        features.sort_by(|a, b| a.mz.total_cmp(&b.mz));
        let mz_sorted = features.iter().map(|f| f.mz).collect();
        Ok(Self {
            features,
            mz_sorted,
        })
    }

    fn scans_for(
        &self,
        mz: f64,
        rt: f64,
        mz_tol_ppm: f64,
        rt_tol_seconds: f64,
        max_scans: usize,
    ) -> Vec<usize> {
        if mz <= 0.0 || self.features.is_empty() {
            return Vec::new();
        }
        let lo = mz * (1.0 - mz_tol_ppm * 1e-6);
        let hi = mz * (1.0 + mz_tol_ppm * 1e-6);
        let start = self.mz_sorted.partition_point(|&x| x < lo);
        let end = self.mz_sorted.partition_point(|&x| x <= hi);
        let mut best: Option<&AssignmentFeature> = None;
        let mut best_score = f64::INFINITY;
        for feature in &self.features[start..end] {
            let rt_error = (feature.rt_seconds - rt).abs();
            if rt_error > rt_tol_seconds {
                continue;
            }
            let mz_error = (feature.mz - mz).abs() / mz * 1e6;
            let score =
                (mz_error / mz_tol_ppm).powi(2) + (rt_error / rt_tol_seconds.max(1e-9)).powi(2);
            if score < best_score {
                best = Some(feature);
                best_score = score;
            }
        }
        let Some(feature) = best else {
            return Vec::new();
        };
        let mut scans = feature.scans.clone();
        scans.sort_by(|a, b| (a.1 - rt).abs().total_cmp(&(b.1 - rt).abs()));
        scans.truncate(max_scans);
        scans.into_iter().map(|(scan, _)| scan).collect()
    }
}

fn parse_f64(value: &str) -> Option<f64> {
    let value = value.trim();
    if value.is_empty() {
        None
    } else {
        value.parse::<f64>().ok()
    }
}

#[derive(Debug, Clone)]
pub struct MirrorOptions {
    pub mz_tol_ppm: f64,
    pub rt_tol_seconds: f64,
    pub peak_tol_ppm: f64,
    pub min_cosine: f64,
    pub min_matched_fraction: f64,
    pub max_scans_per_feature: usize,
    pub max_light_samples: usize,
    pub max_heavy_samples: usize,
    pub top_peaks: usize,
    /// Search a per-fragment label-count hypothesis in addition to the
    /// precursor shift. Each light fragment may shift by any 1..=n_13c labels;
    /// unshifted fragments do not count as labeling evidence.
    pub fragment_shifts: bool,
    /// Minimum matched fragments carrying at least one label before a
    /// fragment-shift comparison can support a pair.
    pub min_labeled_fragments: usize,
}

impl Default for MirrorOptions {
    fn default() -> Self {
        Self {
            mz_tol_ppm: 10.0,
            rt_tol_seconds: 3.0,
            peak_tol_ppm: 20.0,
            min_cosine: 0.5,
            min_matched_fraction: 0.1,
            max_scans_per_feature: 2,
            max_light_samples: 3,
            max_heavy_samples: 3,
            top_peaks: 100,
            fragment_shifts: false,
            min_labeled_fragments: 3,
        }
    }
}

#[derive(Debug, Clone, Serialize)]
pub struct MirrorRow {
    pub light_feature_index: usize,
    pub heavy_feature_index: usize,
    pub n_13c: usize,
    pub light_mz: f64,
    pub heavy_mz: f64,
    pub light_rt_seconds: f64,
    pub heavy_rt_seconds: f64,
    pub pair_evidence_class: String,
    pub pair_status: String,
    pub pair_flags: String,
    pub pair_charge_used: Option<i32>,
    pub light_is_chain_start: bool,
    pub light_relationship_evidence: String,
    pub light_cooccurrence_samples: usize,
    pub ms2_status: String,
    pub ms2_best_shift_charge: Option<i32>,
    /// `precursor` (single n_13c shift) or `fragment` (per-fragment label count).
    pub ms2_best_shift_mode: Option<String>,
    /// Matched fragments carrying at least one label; only set in fragment mode.
    pub ms2_best_labeled_fragments: Option<usize>,
    /// Compact histogram of matched label counts, e.g. `3:2;7:1`.
    pub ms2_best_label_shifts: Option<String>,
    pub ms2_best_cosine: Option<f64>,
    pub ms2_best_unshifted_cosine: Option<f64>,
    pub ms2_best_matched_fraction: Option<f64>,
    pub ms2_best_delta: Option<f64>,
    pub ms2_support_sample_pairs: usize,
    pub ms2_sample_pairs: usize,
    pub ms2_light_sample: Option<String>,
    pub ms2_heavy_sample: Option<String>,
    pub ms2_light_scan: Option<usize>,
    pub ms2_heavy_scan: Option<usize>,
    pub ms2_light_peaks: usize,
    pub ms2_heavy_peaks: usize,
}

#[derive(Debug, Clone, Serialize)]
pub struct MirrorSummary {
    pub pairs: usize,
    pub pairs_with_ms2: usize,
    pub supported: usize,
    pub supported_ambiguous: usize,
    pub supported_hypothesis_ambiguous: usize,
    pub weak: usize,
    pub rejected: usize,
    pub no_ms2: usize,
    pub lights_with_supported: usize,
    pub lights_with_multiple_supported: usize,
    pub lights_with_multiple_heavy: usize,
    pub lights_with_same_heavy_hypotheses: usize,
    pub clean_pairs: usize,
    pub clean_pairs_with_ms2: usize,
    pub clean_supported: usize,
    pub clean_supported_ambiguous: usize,
    pub clean_supported_hypothesis_ambiguous: usize,
    pub clean_weak: usize,
    pub clean_rejected: usize,
    pub clean_no_ms2: usize,
    pub samples_loaded: usize,
    pub samples_without_assignments: usize,
    pub spectra_loaded: usize,
    pub scans_requested: usize,
    pub scans_found: usize,
    pub ms2_files_missing: usize,
    pub spectra_read_failures: usize,
    pub fragment_shift_mode: bool,
    pub min_labeled_fragments: usize,
    pub fragment_shift_supported: usize,
}

#[derive(Debug, Clone)]
struct ResolvedSide {
    sample_index: usize,
    sample_name: String,
    scans: Vec<usize>,
}

#[derive(Debug, Clone)]
struct PairWork {
    input: PairInput,
    light: Vec<ResolvedSide>,
    heavy: Vec<ResolvedSide>,
}

pub fn run(
    pairs_path: &Path,
    consensus_path: &Path,
    assignments_dir: &Path,
    work_root: &Path,
    out_dir: &Path,
    opts: &MirrorOptions,
) -> Result<MirrorSummary> {
    if out_dir.exists() && std::fs::read_dir(out_dir)?.next().is_some() {
        bail!(
            "output directory exists and is not empty: {}",
            out_dir.display()
        );
    }
    std::fs::create_dir_all(out_dir)?;

    let table = ConsensusTable::read(consensus_path)?;
    let pairs = read_pairs(pairs_path)?;
    if pairs.is_empty() {
        bail!("no pair rows in {}", pairs_path.display());
    }

    let (assignments, samples_without_assignments) = load_assignments(&table, assignments_dir)?;
    let mut needed: HashMap<usize, HashSet<usize>> = HashMap::new();
    let mut work = Vec::with_capacity(pairs.len());
    for input in pairs {
        let light_feature = table
            .features
            .get(input.light_feature_index)
            .with_context(|| {
                format!(
                    "light feature index {} out of range",
                    input.light_feature_index
                )
            })?;
        let heavy_feature = table
            .features
            .get(input.heavy_feature_index)
            .with_context(|| {
                format!(
                    "heavy feature index {} out of range",
                    input.heavy_feature_index
                )
            })?;
        let light = resolve_side(
            &table,
            light_feature,
            SampleGroup::C12,
            opts.max_light_samples,
            opts.max_scans_per_feature,
            &assignments,
            opts,
            &mut needed,
        );
        let heavy = resolve_side(
            &table,
            heavy_feature,
            SampleGroup::C13,
            opts.max_heavy_samples,
            opts.max_scans_per_feature,
            &assignments,
            opts,
            &mut needed,
        );
        work.push(PairWork {
            input,
            light,
            heavy,
        });
    }

    let (spectra, samples_loaded, spectra_loaded, files_missing, read_failures, scans_requested) =
        load_spectra(&table, work_root, &needed, opts.top_peaks);

    let mut rows = Vec::with_capacity(work.len());
    for item in work {
        let result = compare_pair(&item, &spectra, opts);
        rows.push(MirrorRow {
            light_feature_index: item.input.light_feature_index,
            heavy_feature_index: item.input.heavy_feature_index,
            n_13c: item.input.n_13c,
            light_mz: item.input.light_mz,
            heavy_mz: item.input.heavy_mz,
            light_rt_seconds: item.input.light_rt_seconds,
            heavy_rt_seconds: item.input.heavy_rt_seconds,
            pair_evidence_class: item.input.evidence_class.clone(),
            pair_status: item.input.status.clone(),
            pair_flags: item.input.flags.clone(),
            pair_charge_used: item.input.charge_used,
            light_is_chain_start: item.input.light_is_chain_start,
            light_relationship_evidence: item.input.light_relationship_evidence.clone(),
            light_cooccurrence_samples: item.input.light_cooccurrence_samples,
            ms2_status: result.status,
            ms2_best_shift_charge: result.best_shift_charge,
            ms2_best_shift_mode: result.best_shift_mode,
            ms2_best_labeled_fragments: result.best_labeled_fragments,
            ms2_best_label_shifts: result.best_label_shifts,
            ms2_best_cosine: result.best_cosine,
            ms2_best_unshifted_cosine: result.best_unshifted_cosine,
            ms2_best_matched_fraction: result.best_matched_fraction,
            ms2_best_delta: result.best_delta,
            ms2_support_sample_pairs: result.support_sample_pairs,
            ms2_sample_pairs: result.sample_pairs,
            ms2_light_sample: result.light_sample,
            ms2_heavy_sample: result.heavy_sample,
            ms2_light_scan: result.light_scan,
            ms2_heavy_scan: result.heavy_scan,
            ms2_light_peaks: result.light_peaks,
            ms2_heavy_peaks: result.heavy_peaks,
        });
    }

    let classification = classify_supported(&mut rows);
    let supported = classification.supported;
    let supported_ambiguous = classification.supported_ambiguous;
    let supported_hypothesis_ambiguous = classification.supported_hypothesis_ambiguous;
    let lights_with_supported = classification.lights_with_supported;
    let lights_with_multiple_heavy = classification.lights_with_multiple_heavy;
    let lights_with_same_heavy_hypotheses = classification.lights_with_same_heavy_hypotheses;
    let lights_with_multiple_supported = classification.lights_with_multiple_heavy;
    let weak = rows.iter().filter(|row| row.ms2_status == "weak").count();
    let rejected = rows
        .iter()
        .filter(|row| row.ms2_status == "rejected")
        .count();
    let no_ms2 = rows.iter().filter(|row| row.ms2_status == "no_ms2").count();
    let pairs_with_ms2 = rows
        .iter()
        .filter(|row| row.ms2_best_cosine.is_some())
        .count();

    let clean_pairs = rows
        .iter()
        .filter(|row| row.pair_evidence_class == "clean")
        .count();
    let clean_pairs_with_ms2 = rows
        .iter()
        .filter(|row| row.pair_evidence_class == "clean" && row.ms2_best_cosine.is_some())
        .count();
    let clean_supported = rows
        .iter()
        .filter(|row| row.pair_evidence_class == "clean" && row.ms2_status == "supported")
        .count();
    let clean_supported_ambiguous = rows
        .iter()
        .filter(|row| {
            row.pair_evidence_class == "clean" && row.ms2_status == "supported_ambiguous"
        })
        .count();
    let clean_supported_hypothesis_ambiguous = rows
        .iter()
        .filter(|row| {
            row.pair_evidence_class == "clean"
                && row.ms2_status == "supported_hypothesis_ambiguous"
        })
        .count();
    let clean_weak = rows
        .iter()
        .filter(|row| row.pair_evidence_class == "clean" && row.ms2_status == "weak")
        .count();
    let clean_rejected = rows
        .iter()
        .filter(|row| row.pair_evidence_class == "clean" && row.ms2_status == "rejected")
        .count();
    let clean_no_ms2 = rows
        .iter()
        .filter(|row| row.pair_evidence_class == "clean" && row.ms2_status == "no_ms2")
        .count();
    let fragment_shift_supported = rows
        .iter()
        .filter(|row| {
            row.ms2_best_shift_mode.as_deref() == Some("fragment")
                && row.ms2_status.starts_with("supported")
        })
        .count();

    let mut writer = Writer::from_path(out_dir.join("light-heavy-pairs-with-ms2.csv"))?;
    for row in &rows {
        writer.serialize(row)?;
    }
    writer.flush()?;

    let mut supported_writer =
        Writer::from_path(out_dir.join("light-heavy-pairs-ms2-supported.csv"))?;
    let mut ambiguous_writer =
        Writer::from_path(out_dir.join("light-heavy-pairs-ms2-ambiguous.csv"))?;
    let mut hypothesis_writer =
        Writer::from_path(out_dir.join("light-heavy-pairs-ms2-hypothesis-ambiguous.csv"))?;
    for row in &rows {
        match row.ms2_status.as_str() {
            "supported" => supported_writer.serialize(row)?,
            "supported_ambiguous" => ambiguous_writer.serialize(row)?,
            "supported_hypothesis_ambiguous" => hypothesis_writer.serialize(row)?,
            _ => {}
        }
    }
    supported_writer.flush()?;
    ambiguous_writer.flush()?;
    hypothesis_writer.flush()?;

    let summary = MirrorSummary {
        pairs: rows.len(),
        pairs_with_ms2,
        supported,
        supported_ambiguous,
        supported_hypothesis_ambiguous,
        weak,
        rejected,
        no_ms2,
        lights_with_supported,
        lights_with_multiple_supported,
        lights_with_multiple_heavy,
        lights_with_same_heavy_hypotheses,
        clean_pairs,
        clean_pairs_with_ms2,
        clean_supported,
        clean_supported_ambiguous,
        clean_supported_hypothesis_ambiguous,
        clean_weak,
        clean_rejected,
        clean_no_ms2,
        samples_loaded,
        samples_without_assignments,
        spectra_loaded,
        scans_requested,
        scans_found: spectra_loaded,
        ms2_files_missing: files_missing,
        spectra_read_failures: read_failures,
        fragment_shift_mode: opts.fragment_shifts,
        min_labeled_fragments: opts.min_labeled_fragments,
        fragment_shift_supported,
    };
    let file = std::fs::File::create(out_dir.join("ms2-mirror-summary.json"))?;
    serde_json::to_writer_pretty(file, &summary)?;
    Ok(summary)
}

#[derive(Debug, Default)]
struct SupportedClassification {
    supported: usize,
    supported_ambiguous: usize,
    supported_hypothesis_ambiguous: usize,
    lights_with_supported: usize,
    lights_with_multiple_heavy: usize,
    lights_with_same_heavy_hypotheses: usize,
}

fn classify_supported(rows: &mut [MirrorRow]) -> SupportedClassification {
    let mut heavy_by_light: HashMap<usize, HashSet<usize>> = HashMap::new();
    let mut hypotheses: HashMap<(usize, usize), usize> = HashMap::new();
    for row in rows.iter().filter(|row| row.ms2_status == "supported") {
        heavy_by_light
            .entry(row.light_feature_index)
            .or_default()
            .insert(row.heavy_feature_index);
        *hypotheses
            .entry((row.light_feature_index, row.heavy_feature_index))
            .or_insert(0) += 1;
    }
    for row in rows.iter_mut() {
        if row.ms2_status != "supported" {
            continue;
        }
        let heavy_count = heavy_by_light
            .get(&row.light_feature_index)
            .map(|set| set.len())
            .unwrap_or(0);
        if heavy_count > 1 {
            row.ms2_status = "supported_ambiguous".to_string();
        } else if hypotheses
            .get(&(row.light_feature_index, row.heavy_feature_index))
            .copied()
            .unwrap_or(0)
            > 1
        {
            row.ms2_status = "supported_hypothesis_ambiguous".to_string();
        }
    }
    SupportedClassification {
        supported: rows
            .iter()
            .filter(|row| row.ms2_status == "supported")
            .count(),
        supported_ambiguous: rows
            .iter()
            .filter(|row| row.ms2_status == "supported_ambiguous")
            .count(),
        supported_hypothesis_ambiguous: rows
            .iter()
            .filter(|row| row.ms2_status == "supported_hypothesis_ambiguous")
            .count(),
        lights_with_supported: rows
            .iter()
            .filter(|row| row.ms2_status == "supported")
            .map(|row| row.light_feature_index)
            .collect::<HashSet<_>>()
            .len(),
        lights_with_multiple_heavy: heavy_by_light.values().filter(|set| set.len() > 1).count(),
        lights_with_same_heavy_hypotheses: hypotheses
            .iter()
            .filter(|((_light, _heavy), count)| **count > 1)
            .map(|((light, _heavy), _count)| *light)
            .collect::<HashSet<_>>()
            .len(),
    }
}

fn read_pairs(path: &Path) -> Result<Vec<PairInput>> {
    let mut reader = csv::ReaderBuilder::new()
        .flexible(true)
        .from_path(path)
        .with_context(|| format!("opening pair table {}", path.display()))?;
    let mut out = Vec::new();
    for row in reader.deserialize::<PairInput>() {
        out.push(row.with_context(|| format!("parsing pair row in {}", path.display()))?);
    }
    Ok(out)
}

fn load_assignments(
    table: &ConsensusTable,
    assignments_dir: &Path,
) -> Result<(HashMap<usize, Option<SampleAssignments>>, usize)> {
    let mut out = HashMap::new();
    let mut missing = 0usize;
    for (index, sample) in table.samples.iter().enumerate() {
        let path = assignment_path(assignments_dir, sample);
        let parsed = match path {
            Some(path) if path.exists() => Some(SampleAssignments::read(&path)?),
            _ => {
                missing += 1;
                None
            }
        };
        out.insert(index, parsed);
    }
    Ok((out, missing))
}

fn normalize_slashes(value: &str) -> String {
    value.replace('\\', "/")
}

fn polarity_component(filename: &str) -> Option<&'static str> {
    for component in normalize_slashes(filename).split('/') {
        if component.eq_ignore_ascii_case("neg") {
            return Some("neg");
        }
        if component.eq_ignore_ascii_case("pos") {
            return Some("pos");
        }
    }
    None
}

fn normalized_stem(filename: &str) -> Option<String> {
    Path::new(&normalize_slashes(filename))
        .file_stem()
        .map(|stem| stem.to_string_lossy().to_string())
}

fn assignment_path(assignments_dir: &Path, sample: &crate::isotope::SampleMeta) -> Option<PathBuf> {
    let stem = normalized_stem(&sample.filename)?;
    let polarity = polarity_component(&sample.filename)?;
    Some(
        assignments_dir
            .join(polarity)
            .join(format!("{stem}.assignments.csv")),
    )
}

#[allow(clippy::too_many_arguments)]
fn resolve_side(
    table: &ConsensusTable,
    feature: &ConsensusFeature,
    group: SampleGroup,
    max_samples: usize,
    max_scans: usize,
    assignments: &HashMap<usize, Option<SampleAssignments>>,
    opts: &MirrorOptions,
    needed: &mut HashMap<usize, HashSet<usize>>,
) -> Vec<ResolvedSide> {
    let mut candidates: Vec<(usize, f64)> = table
        .samples
        .iter()
        .enumerate()
        .filter(|(index, sample)| {
            sample.group == group
                && feature.intensities.get(*index).copied().unwrap_or(0.0) > 0.0
                && feature.sample_mz.get(*index).copied().unwrap_or(0.0) > 0.0
        })
        .map(|(index, _)| {
            (
                index,
                feature.intensities.get(index).copied().unwrap_or(0.0),
            )
        })
        .collect();
    candidates.sort_by(|a, b| b.1.total_cmp(&a.1));
    let mut out = Vec::new();
    for (sample_index, _) in candidates.into_iter().take(max_samples) {
        let Some(Some(assignments)) = assignments.get(&sample_index) else {
            continue;
        };
        let mz = feature.sample_mz.get(sample_index).copied().unwrap_or(0.0);
        let rt = feature
            .sample_rt_seconds
            .get(sample_index)
            .copied()
            .unwrap_or(0.0);
        let scans = assignments.scans_for(mz, rt, opts.mz_tol_ppm, opts.rt_tol_seconds, max_scans);
        if scans.is_empty() {
            continue;
        }
        needed
            .entry(sample_index)
            .or_default()
            .extend(scans.iter().copied());
        out.push(ResolvedSide {
            sample_index,
            sample_name: normalized_stem(&table.samples[sample_index].filename)
                .unwrap_or_else(|| table.samples[sample_index].filename.clone()),
            scans,
        });
    }
    out
}

type SpectrumCache = HashMap<usize, HashMap<usize, Vec<(f64, f64)>>>;

fn load_spectra(
    table: &ConsensusTable,
    work_root: &Path,
    needed: &HashMap<usize, HashSet<usize>>,
    top_peaks: usize,
) -> (SpectrumCache, usize, usize, usize, usize, usize) {
    let mut out: SpectrumCache = HashMap::new();
    let mut loaded = 0usize;
    let mut spectra_count = 0usize;
    let mut files_missing = 0usize;
    let mut read_failures = 0usize;
    let scans_requested = needed.values().map(HashSet::len).sum();
    for (sample_index, scans) in needed {
        if scans.is_empty() {
            continue;
        }
        let Some(path) = mzml_path(work_root, &table.samples[*sample_index]) else {
            files_missing += 1;
            continue;
        };
        let reader = match MZReader::open_path(&path) {
            Ok(reader) => reader,
            Err(_) => {
                read_failures += 1;
                continue;
            }
        };
        let mut by_scan = HashMap::new();
        for spectrum in reader {
            if spectrum.ms_level() != 2 || !scans.contains(&spectrum.index()) {
                continue;
            }
            let mut peaks: Vec<(f64, f64)> = spectrum
                .peaks()
                .iter()
                .filter(|peak| peak.mz > 0.0 && peak.intensity > 0.0)
                .map(|peak| (peak.mz, peak.intensity as f64))
                .collect();
            if peaks.len() < 3 {
                continue;
            }
            peaks.sort_by(|a, b| b.1.total_cmp(&a.1));
            peaks.truncate(top_peaks);
            peaks.sort_by(|a, b| a.0.total_cmp(&b.0));
            spectra_count += 1;
            by_scan.insert(spectrum.index(), peaks);
        }
        loaded += 1;
        out.insert(*sample_index, by_scan);
    }
    (
        out,
        loaded,
        spectra_count,
        files_missing,
        read_failures,
        scans_requested,
    )
}

fn mzml_path(work_root: &Path, sample: &crate::isotope::SampleMeta) -> Option<PathBuf> {
    let normalized = normalize_slashes(&sample.filename);
    let native = PathBuf::from(&normalized);
    if native.is_absolute() && native.exists() {
        return Some(native);
    }
    // OpenMS consensus files written in a container use /work/... paths.
    // Strip both slash forms before joining, rather than letting the host
    // Path type interpret the other platform's separators.
    let relative = normalized
        .strip_prefix("/work/")
        .or_else(|| normalized.strip_prefix("work/"))
        .unwrap_or(&normalized);
    let candidate = work_root.join(relative);
    if candidate.exists() {
        return Some(candidate);
    }
    // Also accept the common `neg/<sample>.mzML` / `pos/<sample>.mzML`
    // shorthand when the mzML tree is under <work_root>/mzml.
    let nested = work_root.join("mzml").join(relative);
    if nested.exists() {
        return Some(nested);
    }
    None
}

#[derive(Debug, Clone, Default)]
struct BestMatch {
    cosine: f64,
    unshifted_cosine: f64,
    matched_fraction: f64,
    shift_charge: i32,
    shift_mode: String,
    labeled_fragments: usize,
    label_shifts: Vec<(usize, usize)>,
    delta: f64,
    light_sample: String,
    heavy_sample: String,
    light_scan: usize,
    heavy_scan: usize,
    light_peaks: usize,
    heavy_peaks: usize,
}

#[derive(Debug, Clone, Default)]
struct FragmentShiftCosine {
    cosine: f64,
    matched_fraction: f64,
    labeled_fragments: usize,
    /// Matched label counts (k > 0), sorted by k.
    label_shifts: Vec<(usize, usize)>,
}

#[derive(Debug, Default)]
struct PairMirrorResult {
    status: String,
    best_shift_charge: Option<i32>,
    best_shift_mode: Option<String>,
    best_labeled_fragments: Option<usize>,
    best_label_shifts: Option<String>,
    best_cosine: Option<f64>,
    best_unshifted_cosine: Option<f64>,
    best_matched_fraction: Option<f64>,
    best_delta: Option<f64>,
    support_sample_pairs: usize,
    sample_pairs: usize,
    light_sample: Option<String>,
    heavy_sample: Option<String>,
    light_scan: Option<usize>,
    heavy_scan: Option<usize>,
    light_peaks: usize,
    heavy_peaks: usize,
}

fn record_match(
    candidate: BestMatch,
    passes: bool,
    best_overall: &mut Option<BestMatch>,
    best_passing: &mut Option<BestMatch>,
) {
    // Keep the best comparison even when every cosine is exactly zero: a
    // completed comparison is not "no MS2".
    if best_overall
        .as_ref()
        .is_none_or(|best| candidate.cosine > best.cosine)
    {
        *best_overall = Some(candidate.clone());
    }
    if passes
        && best_passing
            .as_ref()
            .is_none_or(|best| candidate.cosine > best.cosine)
    {
        *best_passing = Some(candidate);
    }
}

/// Compare a light spectrum with a heavy spectrum allowing every light fragment
/// its own 13C count in `1..=max_label_shift`. Unshifted fragments do not count
/// as labeling evidence, so an identical unlabeled spectrum scores zero. The
/// greedy match prefers the most intense unused heavy peak inside the current
/// tolerance window; a heavy peak can be used only once.
fn fragment_shift_cosine(
    light: &[(f64, f64)],
    heavy: &[(f64, f64)],
    max_label_shift: usize,
    charge: i32,
    peak_tol_ppm: f64,
) -> FragmentShiftCosine {
    if light.len() < 3 || heavy.len() < 3 || charge <= 0 {
        return FragmentShiftCosine::default();
    }
    let light_norm = light.iter().map(|(_, i)| i).sum::<f64>().sqrt();
    let heavy_norm = heavy.iter().map(|(_, i)| i).sum::<f64>().sqrt();
    if light_norm == 0.0 || heavy_norm == 0.0 {
        return FragmentShiftCosine::default();
    }
    let heavy_mz: Vec<f64> = heavy.iter().map(|(mz, _)| *mz).collect();
    let mut used = vec![false; heavy.len()];
    // Strong light fragments claim their heavy partners first so weak noise
    // peaks cannot consume a real match. Ties fall back to m/z for determinism.
    let mut order: Vec<usize> = (0..light.len()).collect();
    order.sort_by(|&a, &b| {
        light[b]
            .1
            .total_cmp(&light[a].1)
            .then_with(|| light[a].0.total_cmp(&light[b].0))
    });
    let mut dot = 0.0;
    let mut matched = 0usize;
    let mut labeled_fragments = 0usize;
    let mut label_counts: HashMap<usize, usize> = HashMap::new();
    for index in order {
        let (mz, intensity) = light[index];
        // (label count, heavy index, absolute ppm error, intensity)
        let mut best: Option<(usize, usize, f64, f64)> = None;
        for labels in 1..=max_label_shift {
            let shift = labels as f64 * CARBON13_MASS_SHIFT / charge as f64;
            let target = mz + shift;
            let tol = target * peak_tol_ppm * 1e-6;
            let start = heavy_mz.partition_point(|&x| x < target - tol);
            let end = heavy_mz.partition_point(|&x| x <= target + tol);
            for heavy_index in start..end {
                if used[heavy_index] {
                    continue;
                }
                let candidate_intensity = heavy[heavy_index].1;
                let abs_ppm = (heavy[heavy_index].0 - target).abs() / target * 1e6;
                let better = match best {
                    None => true,
                    Some((_, _, best_ppm, best_intensity)) => {
                        candidate_intensity > best_intensity
                            || (candidate_intensity == best_intensity && abs_ppm < best_ppm)
                    }
                };
                if better {
                    best = Some((labels, heavy_index, abs_ppm, candidate_intensity));
                }
            }
        }
        if let Some((labels, heavy_index, _, heavy_intensity)) = best {
            used[heavy_index] = true;
            dot += intensity.sqrt() * heavy_intensity.sqrt();
            matched += 1;
            labeled_fragments += 1;
            *label_counts.entry(labels).or_default() += 1;
        }
    }
    let mut label_shifts: Vec<(usize, usize)> = label_counts.into_iter().collect();
    label_shifts.sort_by_key(|(labels, _)| *labels);
    FragmentShiftCosine {
        cosine: dot / (light_norm * heavy_norm),
        matched_fraction: matched as f64 / light.len().min(heavy.len()) as f64,
        labeled_fragments,
        label_shifts,
    }
}

fn format_label_shifts(shifts: &[(usize, usize)]) -> String {
    shifts
        .iter()
        .map(|(labels, count)| format!("{labels}:{count}"))
        .collect::<Vec<_>>()
        .join(";")
}

fn compare_pair(
    item: &PairWork,
    spectra: &SpectrumCache,
    opts: &MirrorOptions,
) -> PairMirrorResult {
    let mut result = PairMirrorResult {
        status: "no_ms2".to_string(),
        ..PairMirrorResult::default()
    };
    if item.light.is_empty() || item.heavy.is_empty() {
        return result;
    }

    let mut compared = false;
    let mut best_overall: Option<BestMatch> = None;
    let mut best_passing: Option<BestMatch> = None;
    let mut sample_pairs = 0usize;
    let mut support_sample_pairs = 0usize;

    for light_side in &item.light {
        let Some(light_scans) = spectra.get(&light_side.sample_index) else {
            continue;
        };
        for heavy_side in &item.heavy {
            let Some(heavy_scans) = spectra.get(&heavy_side.sample_index) else {
                continue;
            };
            let mut this_sample_compared = false;
            let mut this_sample_passing = false;
            for &light_scan in &light_side.scans {
                let Some(light_peaks) = light_scans.get(&light_scan) else {
                    continue;
                };
                for &heavy_scan in &heavy_side.scans {
                    let Some(heavy_peaks) = heavy_scans.get(&heavy_scan) else {
                        continue;
                    };
                    this_sample_compared = true;
                    compared = true;

                    let unshifted = cosine(light_peaks, heavy_peaks, 0.0, opts.peak_tol_ppm);
                    let make_match =
                        |cosine: f64,
                         matched: f64,
                         charge: i32,
                         mode: &str,
                         labeled_fragments: usize,
                         label_shifts: &[(usize, usize)]| BestMatch {
                            cosine,
                            unshifted_cosine: unshifted.0,
                            matched_fraction: matched,
                            shift_charge: charge,
                            shift_mode: mode.to_string(),
                            labeled_fragments,
                            label_shifts: label_shifts.to_vec(),
                            delta: cosine - unshifted.0,
                            light_sample: light_side.sample_name.clone(),
                            heavy_sample: heavy_side.sample_name.clone(),
                            light_scan,
                            heavy_scan,
                            light_peaks: light_peaks.len(),
                            heavy_peaks: heavy_peaks.len(),
                        };
                    // Evaluate each charge independently. A high-cosine charge
                    // that fails matched fraction must not hide another charge
                    // that passes both thresholds.
                    for charge in 1..=3 {
                        let shift = item.input.n_13c as f64 * CARBON13_MASS_SHIFT / charge as f64;
                        let (cosine, matched) =
                            cosine(light_peaks, heavy_peaks, shift, opts.peak_tol_ppm);
                        let precursor_pass =
                            cosine >= opts.min_cosine && matched >= opts.min_matched_fraction;
                        record_match(
                            make_match(cosine, matched, charge, "precursor", 0, &[]),
                            precursor_pass,
                            &mut best_overall,
                            &mut best_passing,
                        );
                        this_sample_passing |= precursor_pass;

                        if opts.fragment_shifts {
                            let fragment = fragment_shift_cosine(
                                light_peaks,
                                heavy_peaks,
                                item.input.n_13c,
                                charge,
                                opts.peak_tol_ppm,
                            );
                            let fragment_pass = fragment.cosine >= opts.min_cosine
                                && fragment.matched_fraction >= opts.min_matched_fraction
                                && fragment.labeled_fragments >= opts.min_labeled_fragments;
                            record_match(
                                make_match(
                                    fragment.cosine,
                                    fragment.matched_fraction,
                                    charge,
                                    "fragment",
                                    fragment.labeled_fragments,
                                    &fragment.label_shifts,
                                ),
                                fragment_pass,
                                &mut best_overall,
                                &mut best_passing,
                            );
                            this_sample_passing |= fragment_pass;
                        }
                    }
                }
            }
            if this_sample_compared {
                sample_pairs += 1;
            }
            if this_sample_passing {
                support_sample_pairs += 1;
            }
        }
    }

    result.sample_pairs = sample_pairs;
    result.support_sample_pairs = support_sample_pairs;
    let chosen = best_passing.as_ref().or(best_overall.as_ref());
    if let Some(best) = chosen {
        result.best_shift_charge = Some(best.shift_charge);
        result.best_shift_mode = Some(best.shift_mode.clone());
        if best.shift_mode == "fragment" {
            result.best_labeled_fragments = Some(best.labeled_fragments);
            result.best_label_shifts = Some(format_label_shifts(&best.label_shifts));
        }
        result.best_cosine = Some(best.cosine);
        result.best_unshifted_cosine = Some(best.unshifted_cosine);
        result.best_matched_fraction = Some(best.matched_fraction);
        result.best_delta = Some(best.delta);
        result.light_sample = Some(best.light_sample.clone());
        result.heavy_sample = Some(best.heavy_sample.clone());
        result.light_scan = Some(best.light_scan);
        result.heavy_scan = Some(best.heavy_scan);
        result.light_peaks = best.light_peaks;
        result.heavy_peaks = best.heavy_peaks;
    }
    result.status = if !compared {
        "no_ms2".to_string()
    } else if best_passing.is_some() {
        "supported".to_string()
    } else if best_overall
        .as_ref()
        .is_some_and(|best| best.cosine >= opts.min_cosine * 0.6)
    {
        "weak".to_string()
    } else {
        "rejected".to_string()
    };
    result
}

fn cosine(light: &[(f64, f64)], heavy: &[(f64, f64)], shift: f64, peak_tol_ppm: f64) -> (f64, f64) {
    if light.len() < 3 || heavy.len() < 3 {
        return (0.0, 0.0);
    }
    let light_norm = light.iter().map(|(_, i)| i).sum::<f64>().sqrt();
    let heavy_norm = heavy.iter().map(|(_, i)| i).sum::<f64>().sqrt();
    if light_norm == 0.0 || heavy_norm == 0.0 {
        return (0.0, 0.0);
    }
    let heavy_mz: Vec<f64> = heavy.iter().map(|(mz, _)| *mz).collect();
    let mut used = vec![false; heavy.len()];
    let mut dot = 0.0;
    let mut matched = 0usize;
    for (mz, intensity) in light {
        let target = mz + shift;
        let tol = target * peak_tol_ppm * 1e-6;
        let lo = target - tol;
        let hi = target + tol;
        let start = heavy_mz.partition_point(|&x| x < lo);
        let end = heavy_mz.partition_point(|&x| x <= hi);
        let mut best_index = None;
        let mut best_intensity = 0.0f64;
        for index in start..end {
            if used[index] {
                continue;
            }
            if heavy[index].1 > best_intensity {
                best_intensity = heavy[index].1;
                best_index = Some(index);
            }
        }
        if let Some(index) = best_index {
            used[index] = true;
            dot += intensity.sqrt() * heavy[index].1.sqrt();
            matched += 1;
        }
    }
    let cosine = dot / (light_norm * heavy_norm);
    let fraction = matched as f64 / light.len().min(heavy.len()) as f64;
    (cosine, fraction)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn cosine_matches_shifted_fragments() {
        let light = vec![(100.0, 100.0), (150.0, 50.0), (200.0, 20.0)];
        let heavy: Vec<(f64, f64)> = light
            .iter()
            .map(|(mz, intensity)| (mz + 2.0 * CARBON13_MASS_SHIFT, *intensity))
            .collect();
        let (cos, frac) = cosine(&light, &heavy, 2.0 * CARBON13_MASS_SHIFT, 20.0);
        assert!(cos > 0.99, "cos={cos}");
        assert_eq!(frac, 1.0);
        let (unshifted, _) = cosine(&light, &heavy, 0.0, 20.0);
        assert!(unshifted < 0.1, "unshifted={unshifted}");
    }

    #[test]
    fn fragment_shift_cosine_matches_partial_labeling() {
        let delta = CARBON13_MASS_SHIFT;
        let light = vec![(100.0, 100.0), (200.0, 50.0), (300.0, 20.0), (400.0, 10.0)];
        let heavy = vec![
            (100.0 + delta, 100.0),
            (200.0 + 3.0 * delta, 50.0),
            (300.0 + 7.0 * delta, 20.0),
            (400.0 + 7.0 * delta, 10.0),
        ];
        let result = fragment_shift_cosine(&light, &heavy, 10, 1, 20.0);
        assert!(result.cosine > 0.99, "cos={}", result.cosine);
        assert_eq!(result.matched_fraction, 1.0);
        assert_eq!(result.labeled_fragments, 4);
        assert_eq!(result.label_shifts, vec![(1, 1), (3, 1), (7, 2)]);
        let (precursor, _) = cosine(&light, &heavy, 10.0 * delta, 20.0);
        assert!(precursor < 0.5, "precursor={precursor}");
    }

    #[test]
    fn fragment_shift_does_not_reuse_heavy_peaks() {
        let delta = CARBON13_MASS_SHIFT;
        let light = vec![(100.0, 100.0), (100.0 + 6.0 * delta, 50.0), (500.0, 10.0)];
        let heavy = vec![
            (100.0 + 6.0 * delta, 100.0),
            (700.0, 1.0),
            (800.0, 1.0),
        ];
        let result = fragment_shift_cosine(&light, &heavy, 10, 1, 20.0);
        assert_eq!(result.labeled_fragments, 1);
        assert!((result.matched_fraction - 1.0 / 3.0).abs() < 1e-9);
    }

    #[test]
    fn fragment_shift_without_labels_is_not_support() {
        let light = vec![(100.0, 100.0), (200.0, 50.0), (300.0, 20.0)];
        let heavy = light.clone();
        let item = PairWork {
            input: pair_input(),
            light: vec![side(0, vec![10])],
            heavy: vec![side(1, vec![20])],
        };
        let mut spectra: SpectrumCache = HashMap::new();
        spectra.insert(0, HashMap::from([(10, light)]));
        spectra.insert(1, HashMap::from([(20, heavy)]));
        let mut opts = MirrorOptions::default();
        opts.fragment_shifts = true;
        opts.min_labeled_fragments = 1;
        let result = compare_pair(&item, &spectra, &opts);
        assert_eq!(result.status, "rejected");
        assert_eq!(result.best_cosine, Some(0.0));
        assert_eq!(result.best_labeled_fragments, None);
    }

    #[test]
    fn fragment_shift_mode_supports_partial_labeled_pair() {
        let delta = CARBON13_MASS_SHIFT;
        let light = vec![(100.0, 100.0), (200.0, 50.0), (300.0, 20.0), (400.0, 10.0)];
        let heavy = vec![
            (100.0 + delta, 100.0),
            (200.0 + 2.0 * delta, 50.0),
            (300.0 + 3.0 * delta, 20.0),
            (400.0 + 5.0 * delta, 10.0),
        ];
        let item = PairWork {
            input: pair_input(),
            light: vec![side(0, vec![10])],
            heavy: vec![side(1, vec![20])],
        };
        let mut spectra: SpectrumCache = HashMap::new();
        spectra.insert(0, HashMap::from([(10, light)]));
        spectra.insert(1, HashMap::from([(20, heavy)]));
        let mut legacy = MirrorOptions::default();
        legacy.min_cosine = 0.5;
        let legacy_result = compare_pair(&item, &spectra, &legacy);
        assert_ne!(legacy_result.status, "supported");
        let mut opts = MirrorOptions::default();
        opts.fragment_shifts = true;
        opts.min_labeled_fragments = 3;
        let result = compare_pair(&item, &spectra, &opts);
        assert_eq!(result.status, "supported");
        assert_eq!(result.best_shift_mode.as_deref(), Some("fragment"));
        assert_eq!(result.best_labeled_fragments, Some(4));
        assert_eq!(
            result.best_label_shifts.as_deref(),
            Some("1:1;2:1;3:1;5:1")
        );
    }

    #[test]
    fn reads_pair_evidence_metadata() {
        let path = std::env::temp_dir().join(format!(
            "imat-engine-pairs-{}.csv",
            std::process::id()
        ));
        std::fs::write(
            &path,
            "light_feature_index,heavy_feature_index,n_13c,light_mz,heavy_mz,light_rt_seconds,heavy_rt_seconds,evidence_class,status,flags\n1,2,5,300.0,305.0,100.0,101.0,clean,best,incomplete_labeling\n",
        )
        .unwrap();
        let pairs = read_pairs(&path).unwrap();
        assert_eq!(pairs.len(), 1);
        assert_eq!(pairs[0].evidence_class, "clean");
        assert_eq!(pairs[0].status, "best");
        assert_eq!(pairs[0].flags, "incomplete_labeling");
        let _ = std::fs::remove_file(path);
    }

    fn pair_input() -> PairInput {
        PairInput {
            light_feature_index: 0,
            heavy_feature_index: 1,
            n_13c: 5,
            light_mz: 100.0,
            heavy_mz: 105.016,
            light_rt_seconds: 10.0,
            heavy_rt_seconds: 10.0,
            evidence_class: "clean".to_string(),
            status: "best".to_string(),
            flags: String::new(),
            charge_used: Some(1),
            light_is_chain_start: true,
            light_relationship_evidence: "chain_start".to_string(),
            light_cooccurrence_samples: 0,
        }
    }

    fn side(sample_index: usize, scans: Vec<usize>) -> ResolvedSide {
        ResolvedSide {
            sample_index,
            sample_name: format!("sample{sample_index}"),
            scans,
        }
    }

    #[test]
    fn zero_shifted_cosine_is_rejected_not_no_ms2() {
        let item = PairWork {
            input: pair_input(),
            light: vec![side(0, vec![10])],
            heavy: vec![side(1, vec![20])],
        };
        let mut spectra: SpectrumCache = HashMap::new();
        spectra.insert(
            0,
            HashMap::from([(10, vec![(100.0, 1.0), (150.0, 1.0), (200.0, 1.0)])]),
        );
        spectra.insert(
            1,
            HashMap::from([(20, vec![(1000.0, 1.0), (1100.0, 1.0), (1200.0, 1.0)])]),
        );
        let mut opts = MirrorOptions::default();
        opts.min_cosine = 0.5;
        opts.min_matched_fraction = 0.1;
        let result = compare_pair(&item, &spectra, &opts);
        assert_eq!(result.status, "rejected");
        assert_eq!(result.best_cosine, Some(0.0));
        assert_eq!(result.light_scan, Some(10));
        assert_eq!(result.heavy_scan, Some(20));
        assert_eq!(result.sample_pairs, 1);
    }

    #[test]
    fn charge_passing_hypothesis_must_not_be_hidden() {
        let delta = CARBON13_MASS_SHIFT;
        let mut light = Vec::new();
        for i in 0..100 {
            light.push((100.0 + i as f64 * 10.0, if i < 10 { 100.0 } else { 1.0 }));
        }
        let mut heavy = Vec::new();
        for i in 0..=8 {
            heavy.push((100.0 + i as f64 * 10.0 + delta, 100.0));
        }
        for i in 0..=9 {
            heavy.push((100.0 + i as f64 * 10.0 + delta / 2.0, 70.0));
        }
        for i in 0..=80 {
            heavy.push((10000.0 + i as f64 * 10.0, 1.0));
        }
        heavy.sort_by(|a, b| a.0.total_cmp(&b.0));

        let mut input = pair_input();
        input.n_13c = 1;
        input.charge_used = Some(1);
        let item = PairWork {
            input,
            light: vec![side(0, vec![10])],
            heavy: vec![side(1, vec![20])],
        };
        let mut spectra: SpectrumCache = HashMap::new();
        spectra.insert(0, HashMap::from([(10, light)]));
        spectra.insert(1, HashMap::from([(20, heavy)]));
        let result = compare_pair(&item, &spectra, &MirrorOptions::default());
        assert_eq!(result.status, "supported");
        assert_eq!(result.best_shift_charge, Some(2));
        assert!(result.best_cosine.is_some_and(|cos| cos >= 0.5));
        assert!(result.best_matched_fraction.is_some_and(|frac| frac >= 0.1));
        assert_eq!(result.support_sample_pairs, 1);
    }

    #[test]
    fn missing_side_is_no_ms2() {
        let item = PairWork {
            input: pair_input(),
            light: vec![side(0, vec![10])],
            heavy: Vec::new(),
        };
        let spectra: SpectrumCache = HashMap::new();
        let result = compare_pair(&item, &spectra, &MirrorOptions::default());
        assert_eq!(result.status, "no_ms2");
        assert!(result.best_cosine.is_none());
    }

    #[test]
    fn passing_comparison_beats_higher_cosine_below_fraction() {
        let item = PairWork {
            input: pair_input(),
            light: vec![side(0, vec![10, 11])],
            heavy: vec![side(1, vec![20, 21])],
        };
        let mut spectra: SpectrumCache = HashMap::new();
        spectra.insert(
            0,
            HashMap::from([
                (10, vec![(100.0, 100.0), (150.0, 1.0), (200.0, 1.0)]),
                (11, vec![(100.0, 1.0), (150.0, 1.0), (200.0, 1.0)]),
            ]),
        );
        spectra.insert(
            1,
            HashMap::from([
                (
                    20,
                    vec![
                        (100.0 + 5.0 * CARBON13_MASS_SHIFT, 100.0),
                        (1001.0, 1.0),
                        (1101.0, 1.0),
                    ],
                ),
                (
                    21,
                    vec![
                        (100.0 + 5.0 * CARBON13_MASS_SHIFT, 1.0),
                        (150.0 + 5.0 * CARBON13_MASS_SHIFT, 1.0),
                        (1002.0, 1.0),
                    ],
                ),
            ]),
        );
        let mut opts = MirrorOptions::default();
        opts.min_cosine = 0.3;
        opts.min_matched_fraction = 0.5;
        let result = compare_pair(&item, &spectra, &opts);
        assert_eq!(result.status, "supported");
        assert!(result.best_cosine.is_some_and(|cos| cos < 0.9));
        assert_eq!(result.sample_pairs, 1);
        assert_eq!(result.support_sample_pairs, 1);
    }

    #[test]
    fn path_components_are_cross_platform() {
        let sample = crate::isotope::SampleMeta {
            index: 0,
            id: "0".to_string(),
            filename: r"D:\dataset\mzml\neg\QC_01.mzML".to_string(),
            group: crate::isotope::SampleGroup::C12,
        };
        assert_eq!(polarity_component(&sample.filename), Some("neg"));
        assert_eq!(normalized_stem(&sample.filename).as_deref(), Some("QC_01"));
        let assignments = Path::new("assignments");
        assert_eq!(
            assignment_path(assignments, &sample),
            Some(PathBuf::from("assignments/neg/QC_01.assignments.csv"))
        );
    }

    fn mirror_row(light: usize, heavy: usize, n: usize, status: &str) -> MirrorRow {
        MirrorRow {
            light_feature_index: light,
            heavy_feature_index: heavy,
            n_13c: n,
            light_mz: 300.0,
            heavy_mz: 300.0 + n as f64 * CARBON13_MASS_SHIFT,
            light_rt_seconds: 100.0,
            heavy_rt_seconds: 100.0,
            pair_evidence_class: "clean".to_string(),
            pair_status: "best".to_string(),
            pair_flags: String::new(),
            pair_charge_used: Some(1),
            light_is_chain_start: true,
            light_relationship_evidence: "chain_start".to_string(),
            light_cooccurrence_samples: 0,
            ms2_status: status.to_string(),
            ms2_best_shift_charge: Some(1),
            ms2_best_shift_mode: Some("precursor".to_string()),
            ms2_best_labeled_fragments: None,
            ms2_best_label_shifts: None,
            ms2_best_cosine: Some(0.8),
            ms2_best_unshifted_cosine: Some(0.0),
            ms2_best_matched_fraction: Some(0.5),
            ms2_best_delta: Some(0.8),
            ms2_support_sample_pairs: 1,
            ms2_sample_pairs: 1,
            ms2_light_sample: Some("light".to_string()),
            ms2_heavy_sample: Some("heavy".to_string()),
            ms2_light_scan: Some(1),
            ms2_heavy_scan: Some(2),
            ms2_light_peaks: 3,
            ms2_heavy_peaks: 3,
        }
    }

    #[test]
    fn same_heavy_multiple_hypotheses_are_not_multiple_heavies() {
        let mut rows = vec![
            mirror_row(10, 20, 6, "supported"),
            mirror_row(10, 20, 12, "supported"),
        ];
        let result = classify_supported(&mut rows);
        assert_eq!(result.supported, 0);
        assert_eq!(result.supported_hypothesis_ambiguous, 2);
        assert_eq!(result.supported_ambiguous, 0);
        assert_eq!(result.lights_with_multiple_heavy, 0);
        assert_eq!(result.lights_with_same_heavy_hypotheses, 1);
        assert!(rows.iter().all(|row| row.ms2_status == "supported_hypothesis_ambiguous"));
    }

    #[test]
    fn different_heavies_are_supported_ambiguous() {
        let mut rows = vec![
            mirror_row(10, 20, 6, "supported"),
            mirror_row(10, 30, 6, "supported"),
        ];
        let result = classify_supported(&mut rows);
        assert_eq!(result.supported, 0);
        assert_eq!(result.supported_ambiguous, 2);
        assert_eq!(result.lights_with_multiple_heavy, 1);
        assert!(rows.iter().all(|row| row.ms2_status == "supported_ambiguous"));
    }

    #[test]
    fn mzml_path_accepts_work_prefix_and_relative_forms() {
        let root = std::env::temp_dir().join(format!("imat-mzml-path-{}", std::process::id()));
        let polarity_dir = root.join("mzml").join("neg");
        std::fs::create_dir_all(&polarity_dir).unwrap();
        let file = polarity_dir.join("QC_01.mzML");
        std::fs::write(&file, b"").unwrap();
        let sample = |filename: &str| crate::isotope::SampleMeta {
            index: 0,
            id: "0".to_string(),
            filename: filename.to_string(),
            group: crate::isotope::SampleGroup::C12,
        };
        for filename in [
            "/work/mzml/neg/QC_01.mzML",
            "mzml/neg/QC_01.mzML",
            "neg/QC_01.mzML",
        ] {
            assert!(
                mzml_path(&root, &sample(filename)).is_some(),
                "failed to resolve {filename}"
            );
        }
        #[cfg(windows)]
        {
            let absolute = file.to_string_lossy().replace('/', "\\");
            assert!(
                mzml_path(&root, &sample(&absolute)).is_some(),
                "failed to resolve Windows absolute {absolute}"
            );
        }
        let _ = std::fs::remove_dir_all(&root);
    }

    #[test]
    fn assignment_scan_sorting() {
        // Synthetic parsing is covered by the integration run; this checks the
        // pure scan-selection rule.
        let assignments = SampleAssignments {
            features: vec![AssignmentFeature {
                mz: 300.0,
                rt_seconds: 100.0,
                scans: vec![(1, 99.0), (2, 101.0), (3, 120.0)],
            }],
            mz_sorted: vec![300.0],
        };
        let scans = assignments.scans_for(300.0, 100.4, 10.0, 3.0, 2);
        assert_eq!(scans, vec![2, 1]);
    }
}
