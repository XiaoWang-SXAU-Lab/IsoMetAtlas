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
    pub ms2_status: String,
    pub ms2_best_shift_charge: Option<i32>,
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
    pub weak: usize,
    pub rejected: usize,
    pub no_ms2: usize,
    pub lights_with_supported: usize,
    pub lights_with_multiple_supported: usize,
    pub samples_loaded: usize,
    pub spectra_loaded: usize,
    pub ms2_files_missing: usize,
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

    let assignments = load_assignments(&table, assignments_dir)?;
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

    let (spectra, samples_loaded, spectra_loaded, files_missing) =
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
            ms2_status: result.status,
            ms2_best_shift_charge: result.best_shift_charge,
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

    // A light feature with more than one MS2-supported heavy candidate is still
    // ambiguous even when both mirror scores are high.
    let mut supported_by_light: HashMap<usize, usize> = HashMap::new();
    for row in &rows {
        if row.ms2_status == "supported" {
            *supported_by_light
                .entry(row.light_feature_index)
                .or_insert(0) += 1;
        }
    }
    for row in &mut rows {
        if row.ms2_status == "supported"
            && supported_by_light
                .get(&row.light_feature_index)
                .copied()
                .unwrap_or(0)
                > 1
        {
            row.ms2_status = "supported_ambiguous".to_string();
        }
    }
    let supported = rows
        .iter()
        .filter(|row| row.ms2_status == "supported")
        .count();
    let supported_ambiguous = rows
        .iter()
        .filter(|row| row.ms2_status == "supported_ambiguous")
        .count();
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
    let lights_with_supported = supported_by_light
        .values()
        .filter(|&&count| count == 1)
        .count();
    let lights_with_multiple_supported = supported_by_light
        .values()
        .filter(|&&count| count > 1)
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
    for row in &rows {
        match row.ms2_status.as_str() {
            "supported" => supported_writer.serialize(row)?,
            "supported_ambiguous" => ambiguous_writer.serialize(row)?,
            _ => {}
        }
    }
    supported_writer.flush()?;
    ambiguous_writer.flush()?;

    let summary = MirrorSummary {
        pairs: rows.len(),
        pairs_with_ms2,
        supported,
        supported_ambiguous,
        weak,
        rejected,
        no_ms2,
        lights_with_supported,
        lights_with_multiple_supported,
        samples_loaded,
        spectra_loaded,
        ms2_files_missing: files_missing,
    };
    let file = std::fs::File::create(out_dir.join("ms2-mirror-summary.json"))?;
    serde_json::to_writer_pretty(file, &summary)?;
    Ok(summary)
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
) -> Result<HashMap<usize, Option<SampleAssignments>>> {
    let mut out = HashMap::new();
    for (index, sample) in table.samples.iter().enumerate() {
        let path = assignment_path(assignments_dir, sample);
        let parsed = match path {
            Some(path) if path.exists() => Some(SampleAssignments::read(&path)?),
            _ => None,
        };
        out.insert(index, parsed);
    }
    Ok(out)
}

fn assignment_path(assignments_dir: &Path, sample: &crate::isotope::SampleMeta) -> Option<PathBuf> {
    let filename = Path::new(&sample.filename);
    let stem = filename.file_stem()?.to_string_lossy();
    let polarity = if sample.filename.contains("/neg/") {
        "neg"
    } else if sample.filename.contains("/pos/") {
        "pos"
    } else {
        return None;
    };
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
            sample_name: Path::new(&table.samples[sample_index].filename)
                .file_stem()
                .map(|s| s.to_string_lossy().to_string())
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
) -> (SpectrumCache, usize, usize, usize) {
    let mut out: SpectrumCache = HashMap::new();
    let mut loaded = 0usize;
    let mut spectra_count = 0usize;
    let mut missing = 0usize;
    for (sample_index, scans) in needed {
        if scans.is_empty() {
            continue;
        }
        let Some(path) = mzml_path(work_root, &table.samples[*sample_index]) else {
            missing += 1;
            continue;
        };
        let reader = match MZReader::open_path(&path) {
            Ok(reader) => reader,
            Err(_) => {
                missing += 1;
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
    (out, loaded, spectra_count, missing)
}

fn mzml_path(work_root: &Path, sample: &crate::isotope::SampleMeta) -> Option<PathBuf> {
    let filename = Path::new(&sample.filename);
    if filename.is_absolute() && filename.exists() {
        return Some(filename.to_path_buf());
    }
    let stripped = sample
        .filename
        .strip_prefix("/work/")
        .unwrap_or(&sample.filename);
    let candidate = work_root.join(stripped);
    candidate.exists().then_some(candidate)
}

#[derive(Debug, Default)]
struct PairMirrorResult {
    status: String,
    best_shift_charge: Option<i32>,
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
    let mut best = 0.0f64;
    for light_side in &item.light {
        let Some(light_scans) = spectra.get(&light_side.sample_index) else {
            continue;
        };
        for heavy_side in &item.heavy {
            let Some(heavy_scans) = spectra.get(&heavy_side.sample_index) else {
                continue;
            };
            result.sample_pairs += 1;
            let mut pair_best = 0.0f64;
            for &light_scan in &light_side.scans {
                let Some(light_peaks) = light_scans.get(&light_scan) else {
                    continue;
                };
                for &heavy_scan in &heavy_side.scans {
                    let Some(heavy_peaks) = heavy_scans.get(&heavy_scan) else {
                        continue;
                    };
                    let unshifted = cosine(light_peaks, heavy_peaks, 0.0, opts.peak_tol_ppm);
                    let mut shifted_best = (0.0f64, 0.0f64, 1i32);
                    for charge in 1..=3 {
                        let shift = item.input.n_13c as f64 * CARBON13_MASS_SHIFT / charge as f64;
                        let (cosine, matched) =
                            cosine(light_peaks, heavy_peaks, shift, opts.peak_tol_ppm);
                        if cosine > shifted_best.0 {
                            shifted_best = (cosine, matched, charge);
                        }
                    }
                    if shifted_best.0 >= opts.min_cosine
                        && shifted_best.1 >= opts.min_matched_fraction
                    {
                        pair_best = pair_best.max(shifted_best.0);
                    }
                    if shifted_best.0 > best {
                        best = shifted_best.0;
                        result.best_cosine = Some(shifted_best.0);
                        result.best_unshifted_cosine = Some(unshifted.0);
                        result.best_shift_charge = Some(shifted_best.2);
                        result.best_matched_fraction = Some(shifted_best.1);
                        result.best_delta = Some(shifted_best.0 - unshifted.0);
                        result.light_sample = Some(light_side.sample_name.clone());
                        result.heavy_sample = Some(heavy_side.sample_name.clone());
                        result.light_scan = Some(light_scan);
                        result.heavy_scan = Some(heavy_scan);
                        result.light_peaks = light_peaks.len();
                        result.heavy_peaks = heavy_peaks.len();
                    }
                }
            }
            if pair_best >= opts.min_cosine {
                result.support_sample_pairs += 1;
            }
        }
    }
    result.status = if result.best_cosine.is_none() {
        "no_ms2".to_string()
    } else if result.best_cosine.is_some_and(|cos| cos >= opts.min_cosine)
        && result
            .best_matched_fraction
            .is_some_and(|frac| frac >= opts.min_matched_fraction)
    {
        "supported".to_string()
    } else if result
        .best_cosine
        .is_some_and(|cos| cos >= opts.min_cosine * 0.6)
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
