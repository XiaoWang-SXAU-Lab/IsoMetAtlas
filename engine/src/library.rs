//! Spectral-library candidate search over canonical library tables.
//!
//! Inputs:
//! - `library-spectra.tsv` (canonical MS2 spectra; see docs/spectral-library-schema.md);
//! - optional `library-compounds.tsv` (canonical MS1 compound metadata);
//! - an OpenMS consensus TSV plus Rust assignment CSVs and local mzML files.
//!
//! Outputs are candidate evidence tables, not identities: precursor mass
//! matching and MS2 cosine similarity with explicit match fractions, decoy
//! control scores and provenance, a feature-level target-decoy competition
//! q-value estimate, and optional RT-model consistency annotation. No library
//! admission or identity claim is made by this module.

use std::collections::{HashMap, HashSet};
use std::fs::{self, File};
use std::io::Write;
use std::path::{Path, PathBuf};

use anyhow::{Context, Result, bail};
use chrono::{SecondsFormat, Utc};
use csv::WriterBuilder;
use mzdata::MZReader;
use mzdata::prelude::*;
use serde::Serialize;

use crate::ENGINE_VERSION;
use crate::isotope::{ConsensusFeature, ConsensusTable, SampleGroup};

const PROTON_MASS: f64 = 1.007276466621;
const DECOY_SHIFT_DA: f64 = 2.501_234;

const CANDIDATE_HEADERS: &[&str] = &[
    "feature_index", "query_mz", "query_rt_seconds", "query_sample", "query_polarity",
    "observed_scans", "observed_peaks", "library_spectrum_id", "library_source",
    "library_compound_id", "compound_name", "formula", "inchikey", "library_adduct",
    "library_precursor_mz", "library_precursor_source", "precursor_error_ppm",
    "library_spectrum_type", "collision_energy", "instrument", "cosine",
    "matched_fraction", "matched_peaks", "decoy_cosine", "score_margin", "status",
    "flags", "c12_intensity", "c13_intensity", "qc_intensity", "max_intensity",
    "library_license", "tdc_outcome", "fdr_qvalue", "rt_reference_seconds",
    "rt_error_seconds", "rt_tolerance_seconds", "rt_status",
];

const COMPOUND_HEADERS: &[&str] = &[
    "feature_index", "query_mz", "query_rt_seconds", "query_sample", "compound_id",
    "compound_name", "formula", "exact_mass", "mass_type", "inchikey", "kegg_id",
    "pubchem_id", "cas", "adduct", "theoretical_mz", "mz_error_ppm", "status",
    "flags", "source", "license", "rt_reference_seconds", "rt_error_seconds",
    "rt_tolerance_seconds", "rt_status",
];

const FDR_CALIBRATION_HEADERS: &[&str] = &[
    "score_threshold", "targets", "decoys", "total_features", "estimated_fdr",
    "qvalue_running_min",
];

#[derive(Debug, Clone)]
pub struct LibraryMatchOptions {
    pub polarity: String,
    pub precursor_tol_ppm: f64,
    pub fragment_tol_ppm: f64,
    pub min_cosine: f64,
    pub min_matched_fraction: f64,
    pub top_candidates: usize,
    pub top_compounds: usize,
    pub max_scans_per_feature: usize,
    pub top_peaks: usize,
    pub assignment_mz_tol_ppm: f64,
    pub assignment_rt_tol_seconds: f64,
    pub include_predicted: bool,
    pub include_no_ms2: bool,
    pub rt_model: Option<PathBuf>,
}

impl Default for LibraryMatchOptions {
    fn default() -> Self {
        Self {
            polarity: "neg".to_string(),
            precursor_tol_ppm: 10.0,
            fragment_tol_ppm: 20.0,
            min_cosine: 0.5,
            min_matched_fraction: 0.1,
            top_candidates: 5,
            top_compounds: 3,
            max_scans_per_feature: 2,
            top_peaks: 100,
            assignment_mz_tol_ppm: 10.0,
            assignment_rt_tol_seconds: 5.0,
            include_predicted: false,
            include_no_ms2: false,
            rt_model: None,
        }
    }
}

#[derive(Debug, Clone, Serialize)]
struct CandidateRow {
    feature_index: usize,
    query_mz: f64,
    query_rt_seconds: f64,
    query_sample: String,
    query_polarity: String,
    observed_scans: usize,
    observed_peaks: usize,
    library_spectrum_id: String,
    library_source: String,
    library_compound_id: String,
    compound_name: String,
    formula: String,
    inchikey: String,
    library_adduct: String,
    library_precursor_mz: f64,
    library_precursor_source: String,
    precursor_error_ppm: f64,
    library_spectrum_type: String,
    collision_energy: String,
    instrument: String,
    cosine: f64,
    matched_fraction: f64,
    matched_peaks: usize,
    decoy_cosine: f64,
    score_margin: f64,
    status: String,
    flags: String,
    c12_intensity: f64,
    c13_intensity: f64,
    qc_intensity: f64,
    max_intensity: f64,
    library_license: String,
    tdc_outcome: String,
    fdr_qvalue: Option<f64>,
    rt_reference_seconds: Option<f64>,
    rt_error_seconds: Option<f64>,
    rt_tolerance_seconds: Option<f64>,
    rt_status: String,
}

#[derive(Debug, Clone, Serialize)]
struct CompoundCandidateRow {
    feature_index: usize,
    query_mz: f64,
    query_rt_seconds: f64,
    query_sample: String,
    compound_id: String,
    compound_name: String,
    formula: String,
    exact_mass: f64,
    mass_type: String,
    inchikey: String,
    kegg_id: String,
    pubchem_id: String,
    cas: String,
    adduct: String,
    theoretical_mz: f64,
    mz_error_ppm: f64,
    status: String,
    flags: String,
    source: String,
    license: String,
    rt_reference_seconds: Option<f64>,
    rt_error_seconds: Option<f64>,
    rt_tolerance_seconds: Option<f64>,
    rt_status: String,
}

#[derive(Debug, Default, Serialize)]
struct FdrSummary {
    target_features: usize,
    decoy_features: usize,
    qvalue_le_0_01: usize,
    qvalue_le_0_05: usize,
    qvalue_le_0_10: usize,
    qvalue_le_0_20: usize,
}

#[derive(Debug, Default, Serialize)]
struct RtSummary {
    evaluated_rows: usize,
    consistent: usize,
    outlier: usize,
}

#[derive(Debug, Default, Serialize)]
struct MatchCounts {
    ms2_supported: usize,
    ms2_weak: usize,
    ms2_rejected: usize,
    no_ms2: usize,
    compound_candidates: usize,
}

#[derive(Debug, Serialize)]
pub struct LibraryMatchSummary {
    schema_version: &'static str,
    engine_version: &'static str,
    generated_at: String,
    consensus: String,
    spectra_library: String,
    compounds_library: Option<String>,
    assignments_dir: Option<String>,
    work_root: Option<String>,
    out_dir: String,
    options: HashMap<String, f64>,
    features_total: usize,
    features_with_ms2: usize,
    features_without_ms2: usize,
    features_with_candidates: usize,
    features_with_compound_candidates: usize,
    library_spectra_total: usize,
    library_spectra_used: usize,
    skipped_predicted_or_in_silico: usize,
    skipped_polarity: usize,
    skipped_missing_precursor: usize,
    skipped_no_peaks: usize,
    tested_pairs: usize,
    candidate_rows: usize,
    counts: MatchCounts,
    fdr: FdrSummary,
    rt_model: Option<String>,
    rt_model_entries: usize,
    rt: RtSummary,
    compound_ions_indexed: usize,
    notes: Vec<String>,
    limits: Vec<String>,
}

#[derive(Debug, Clone)]
struct LibrarySpectrum {
    spectrum_id: String,
    source: String,
    compound_id: String,
    compound_name: String,
    formula: String,
    inchikey: String,
    adduct: String,
    polarity: String,
    precursor_mz: f64,
    precursor_source: String,
    spectrum_type: String,
    collision_energy: String,
    instrument: String,
    peaks: Vec<(f64, f64)>,
    license: String,
    flags: String,
}

#[derive(Debug, Clone)]
struct CompoundIon {
    row: CompoundCandidateRow,
    theoretical_mz: f64,
    polarity: String,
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
        Ok(Self {
            features: map.into_values().collect(),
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
        let mz_tol = mz * mz_tol_ppm * 1e-6;
        let mut matches: Vec<(f64, usize)> = Vec::new();
        for feature in &self.features {
            if (feature.mz - mz).abs() > mz_tol {
                continue;
            }
            let dt = (feature.rt_seconds - rt).abs();
            if dt > rt_tol_seconds {
                continue;
            }
            for (scan, _) in &feature.scans {
                matches.push((dt, *scan));
            }
        }
        matches.sort_by(|a, b| a.0.total_cmp(&b.0).then_with(|| a.1.cmp(&b.1)));
        let mut seen = HashSet::new();
        let mut out = Vec::new();
        for (_, scan) in matches {
            if seen.insert(scan) {
                out.push(scan);
                if out.len() >= max_scans {
                    break;
                }
            }
        }
        out
    }
}

type SpectrumCache = HashMap<usize, HashMap<usize, Vec<(f64, f64)>>>;

#[derive(Debug, Clone)]
struct RtModelEntry {
    seconds: f64,
    tolerance_seconds: f64,
}

#[derive(Debug, Clone, Default)]
struct RtModel {
    entries: HashMap<String, RtModelEntry>,
}

#[derive(Debug, Clone, Default)]
struct RtEval {
    reference: Option<f64>,
    error: Option<f64>,
    tolerance: Option<f64>,
    status: String,
}

fn rt_key(key_type: &str, key: &str, adduct: &str, polarity: &str) -> String {
    format!("{key_type}\x1f{polarity}\x1f{adduct}\x1f{key}")
}

fn read_rt_model(path: &Path) -> Result<RtModel> {
    let mut reader = csv::ReaderBuilder::new()
        .delimiter(b'\t')
        .flexible(true)
        .from_path(path)
        .with_context(|| format!("opening RT model {}", path.display()))?;
    let headers = reader.headers()?.clone();
    let col = |name: &str| headers.iter().position(|h| h == name);
    let required = |name: &str| -> Result<usize> {
        col(name).ok_or_else(|| anyhow::anyhow!("RT model {} is missing column {name}", path.display()))
    };
    let key_type_col = required("key_type")?;
    let key_col = required("key")?;
    let adduct_col = col("adduct");
    let polarity_col = required("polarity")?;
    let rt_col = required("rt_model_seconds")?;
    let tol_col = required("rt_tolerance_seconds")?;
    let get = |record: &csv::StringRecord, index: usize| record.get(index).unwrap_or("").trim().to_string();
    let mut model = RtModel::default();
    for (line, record) in reader.records().enumerate() {
        let record = record.with_context(|| format!("parsing RT model row {} in {}", line + 2, path.display()))?;
        let key_type = get(&record, key_type_col);
        let key = get(&record, key_col);
        let polarity = get(&record, polarity_col);
        let adduct = adduct_col.map(|i| get(&record, i)).unwrap_or_default();
        if key_type.is_empty() && key.is_empty() && polarity.is_empty() && get(&record, rt_col).is_empty() {
            continue;
        }
        if key_type != "library_spectrum_id" && key_type != "compound_id" {
            bail!("RT model row {} has unknown key_type {key_type:?} (expected library_spectrum_id or compound_id)", line + 2);
        }
        if key.is_empty() {
            bail!("RT model row {} has an empty key", line + 2);
        }
        if polarity != "neg" && polarity != "pos" {
            bail!("RT model row {} has invalid polarity {polarity:?}", line + 2);
        }
        let seconds = parse_f64(&get(&record, rt_col))
            .filter(|v| v.is_finite() && *v >= 0.0)
            .ok_or_else(|| anyhow::anyhow!("RT model row {} has invalid rt_model_seconds", line + 2))?;
        let tolerance_seconds = parse_f64(&get(&record, tol_col))
            .filter(|v| v.is_finite() && *v > 0.0)
            .ok_or_else(|| anyhow::anyhow!("RT model row {} has invalid rt_tolerance_seconds", line + 2))?;
        model.entries.insert(
            rt_key(&key_type, &key, &adduct, &polarity),
            RtModelEntry { seconds, tolerance_seconds },
        );
    }
    Ok(model)
}

fn lookup_rt_spectrum<'a>(model: &'a RtModel, spec: &LibrarySpectrum) -> Option<&'a RtModelEntry> {
    model
        .entries
        .get(&rt_key("library_spectrum_id", &spec.spectrum_id, &spec.adduct, &spec.polarity))
        .or_else(|| {
            model
                .entries
                .get(&rt_key("compound_id", &spec.compound_id, &spec.adduct, &spec.polarity))
        })
}

fn evaluate_rt(entry: Option<&RtModelEntry>, query_rt: f64) -> RtEval {
    match entry {
        Some(entry) => {
            let error = query_rt - entry.seconds;
            let status = if error.abs() <= entry.tolerance_seconds {
                "rt_consistent"
            } else {
                "rt_outlier"
            };
            RtEval {
                reference: Some(entry.seconds),
                error: Some(error),
                tolerance: Some(entry.tolerance_seconds),
                status: status.to_string(),
            }
        }
        None => RtEval {
            status: "no_rt_model".to_string(),
            ..RtEval::default()
        },
    }
}

#[derive(Debug, Clone, Copy, PartialEq, Eq)]
enum TdcOutcome {
    Target,
    Decoy,
}

#[derive(Debug, Clone)]
struct TdcEntry {
    feature_index: usize,
    outcome: TdcOutcome,
    score: f64,
}

#[derive(Debug, Clone, Serialize)]
struct TdcCalibrationRow {
    score_threshold: f64,
    targets: usize,
    decoys: usize,
    total_features: usize,
    estimated_fdr: f64,
    qvalue_running_min: f64,
}

struct TdcResult {
    q_by_feature: HashMap<usize, f64>,
    calibration_rows: Vec<TdcCalibrationRow>,
    summary: FdrSummary,
}

// Feature-level target-decoy competition with a conservative tie rule (a tie
// goes to decoy). At each descending score threshold the empirical FDR
// estimate is (decoys + 1) / max(targets, 1), capped at 1; target q-values are
// the running minimum over thresholds at or below the feature's score.
fn compute_tdc(entries: &[TdcEntry]) -> TdcResult {
    let mut sorted: Vec<&TdcEntry> = entries.iter().filter(|e| e.score.is_finite()).collect();
    sorted.sort_by(|a, b| {
        b.score
            .total_cmp(&a.score)
            .then_with(|| a.feature_index.cmp(&b.feature_index))
    });
    let mut groups: Vec<(f64, Vec<usize>, usize, usize, f64)> = Vec::new();
    let mut targets = 0usize;
    let mut decoys = 0usize;
    let mut index = 0usize;
    while index < sorted.len() {
        let threshold = sorted[index].score;
        let mut group_targets = Vec::new();
        let mut group_decoy_count = 0usize;
        while index < sorted.len() && sorted[index].score == threshold {
            match sorted[index].outcome {
                TdcOutcome::Target => group_targets.push(sorted[index].feature_index),
                TdcOutcome::Decoy => group_decoy_count += 1,
            }
            index += 1;
        }
        targets += group_targets.len();
        decoys += group_decoy_count;
        let estimated_fdr = ((decoys as f64 + 1.0) / (targets.max(1) as f64)).min(1.0);
        groups.push((threshold, group_targets, targets, decoys, estimated_fdr));
    }
    // q(s) = min_{threshold <= s} FDR(threshold): suffix minimum from the
    // lowest threshold up to each score group.
    let mut group_q = vec![1.0f64; groups.len()];
    let mut running_min = 1.0f64;
    for (i, (_, _, _, _, estimated_fdr)) in groups.iter().enumerate().rev() {
        running_min = running_min.min(*estimated_fdr);
        group_q[i] = running_min;
    }
    let mut q_by_feature = HashMap::new();
    let mut calibration_rows = Vec::with_capacity(groups.len());
    for (i, (threshold, group_targets, targets, decoys, estimated_fdr)) in groups.iter().enumerate() {
        for feature_index in group_targets {
            q_by_feature.insert(*feature_index, group_q[i]);
        }
        calibration_rows.push(TdcCalibrationRow {
            score_threshold: *threshold,
            targets: *targets,
            decoys: *decoys,
            total_features: *targets + *decoys,
            estimated_fdr: *estimated_fdr,
            qvalue_running_min: group_q[i],
        });
    }
    let qvalues: Vec<f64> = q_by_feature.values().copied().collect();
    let summary = FdrSummary {
        target_features: entries.iter().filter(|e| e.outcome == TdcOutcome::Target).count(),
        decoy_features: entries.iter().filter(|e| e.outcome == TdcOutcome::Decoy).count(),
        qvalue_le_0_01: qvalues.iter().filter(|q| **q <= 0.01).count(),
        qvalue_le_0_05: qvalues.iter().filter(|q| **q <= 0.05).count(),
        qvalue_le_0_10: qvalues.iter().filter(|q| **q <= 0.10).count(),
        qvalue_le_0_20: qvalues.iter().filter(|q| **q <= 0.20).count(),
    };
    TdcResult { q_by_feature, calibration_rows, summary }
}

pub fn run(
    consensus: &Path,
    spectra_library: &Path,
    compounds_library: Option<&Path>,
    assignments_dir: Option<&Path>,
    work_root: Option<&Path>,
    out_dir: &Path,
    opts: &LibraryMatchOptions,
) -> Result<LibraryMatchSummary> {
    validate_options(opts)?;
    if out_dir.exists() && fs::read_dir(out_dir)?.next().is_some() {
        bail!(
            "output directory exists and is not empty: {}",
            out_dir.display()
        );
    }
    let requested_polarity = normalize_polarity(&opts.polarity)?;
    let table = ConsensusTable::read(consensus)?;
    let rt_model = match &opts.rt_model {
        Some(path) => Some(read_rt_model(path)?),
        None => None,
    };
    let rt_model_entries = rt_model.as_ref().map(|model| model.entries.len()).unwrap_or(0);

    let (library, library_total, skipped_predicted, skipped_polarity, skipped_missing_pre, skipped_no_peaks) =
        read_library_spectra(spectra_library, &requested_polarity, opts.include_predicted)?;

    // Index by precursor m/z per polarity for binary-search candidate retrieval.
    let mut index_neg: Vec<(f64, usize)> = Vec::new();
    let mut index_pos: Vec<(f64, usize)> = Vec::new();
    for (i, spec) in library.iter().enumerate() {
        match spec.polarity.as_str() {
            "neg" => index_neg.push((spec.precursor_mz, i)),
            "pos" => index_pos.push((spec.precursor_mz, i)),
            _ => {}
        }
    }
    index_neg.sort_by(|a, b| a.0.total_cmp(&b.0).then_with(|| a.1.cmp(&b.1)));
    index_pos.sort_by(|a, b| a.0.total_cmp(&b.0).then_with(|| a.1.cmp(&b.1)));

    // Load assignments and decide the best observed sample/scan for each feature.
    let assignments = load_all_assignments(&table, assignments_dir)?;
    let mut feature_queries: Vec<Option<FeatureQuery>> = Vec::with_capacity(table.features.len());
    let mut needed: HashMap<usize, HashSet<usize>> = HashMap::new();
    for feature in &table.features {
        let query = choose_query(feature, &table, &assignments, opts);
        if let Some(q) = &query {
            if !q.scans.is_empty() {
                needed
                    .entry(q.sample_index)
                    .or_default()
                    .extend(q.scans.iter().copied());
            }
        }
        feature_queries.push(query);
    }
    let (spectra_cache, _loaded_files, _spectra_count, _files_missing, _read_failures) =
        load_spectra(&table, work_root, &needed, opts.top_peaks);

    // Optional MS1 compound-ion index.
    let compound_ions = if let Some(path) = compounds_library {
        read_compound_ions(path, &requested_polarity)?
    } else {
        Vec::new()
    };
    let (mut neg_compounds, mut pos_compounds) = (Vec::new(), Vec::new());
    for ion in &compound_ions {
        match ion.polarity.as_str() {
            "neg" => neg_compounds.push(ion.clone()),
            "pos" => pos_compounds.push(ion.clone()),
            _ => {}
        }
    }
    neg_compounds.sort_by(|a, b| a.theoretical_mz.total_cmp(&b.theoretical_mz));
    pos_compounds.sort_by(|a, b| a.theoretical_mz.total_cmp(&b.theoretical_mz));

    if let Some(parent) = out_dir.parent() {
        if !parent.as_os_str().is_empty() {
            fs::create_dir_all(parent)?;
        }
    }
    fs::create_dir_all(out_dir)?;

    let mut compound_writer = WriterBuilder::new()
        .has_headers(false)
        .from_path(out_dir.join("library-compounds-candidates.csv"))?;
    compound_writer.write_record(COMPOUND_HEADERS)?;

    let mut counts = MatchCounts::default();
    let mut features_with_ms2 = 0usize;
    let mut features_with_candidates = 0usize;
    let mut features_with_compound_candidates = 0usize;
    let mut tested_pairs = 0usize;
    let mut all_rows: Vec<CandidateRow> = Vec::new();
    let mut tdc_entries: Vec<TdcEntry> = Vec::new();
    let mut rt_evaluated = 0usize;
    let mut rt_consistent = 0usize;
    let mut rt_outlier = 0usize;

    for (feature_index, feature) in table.features.iter().enumerate() {
        let query_opt = feature_queries[feature_index].clone();
        let (query_sample, query_sample_index, query_mz, query_rt, scans) = match &query_opt {
            Some(q) => (
                q.sample_name.clone(),
                Some(q.sample_index),
                q.mz,
                q.rt_seconds,
                q.scans.clone(),
            ),
            None => (
                String::new(),
                None,
                feature.mz,
                feature.rt_seconds,
                Vec::new(),
            ),
        };
        if !scans.is_empty() {
            features_with_ms2 += 1;
        }

        let query_spectra: Vec<&Vec<(f64, f64)>> = query_sample_index
            .and_then(|idx| spectra_cache.get(&idx))
            .map(|cache| {
                scans
                    .iter()
                    .filter_map(|scan| cache.get(scan))
                    .collect()
            })
            .unwrap_or_default();

        let mut rows: Vec<CandidateRow> = Vec::new();
        if !query_spectra.is_empty() || opts.include_no_ms2 {
            let mut feature_best_target = f64::NEG_INFINITY;
            let mut feature_best_decoy = f64::NEG_INFINITY;
            let candidate_indices: Vec<usize> = match requested_polarity.as_str() {
                "neg" => precursor_range(&index_neg, query_mz, opts.precursor_tol_ppm),
                "pos" => precursor_range(&index_pos, query_mz, opts.precursor_tol_ppm),
                _ => {
                    let mut out = precursor_range(&index_neg, query_mz, opts.precursor_tol_ppm);
                    out.extend(precursor_range(&index_pos, query_mz, opts.precursor_tol_ppm));
                    out
                }
            };
            for lib_index in candidate_indices {
                let spec = &library[lib_index];
                tested_pairs += 1;
                let precursor_error_ppm = (spec.precursor_mz - query_mz).abs() / query_mz * 1e6;
                let mut best: Option<(f64, f64, usize, f64)> = None; // cosine, fraction, matched, decoy
                let mut observed_peaks = 0usize;
                let mut best_cosine = 0.0f64;
                let mut best_fraction = 0.0f64;
                let mut best_matched = 0usize;
                let mut decoy_cosine = 0.0f64;
                let decoy_peaks: Vec<(f64, f64)> = spec
                    .peaks
                    .iter()
                    .map(|(mz, intensity)| (mz + DECOY_SHIFT_DA, *intensity))
                    .collect();
                for obs in &query_spectra {
                    observed_peaks = observed_peaks.max(obs.len());
                    let (cos, frac, matched) = match_cosine(obs, &spec.peaks, opts.fragment_tol_ppm);
                    let (dcos, _, _) = match_cosine(obs, &decoy_peaks, opts.fragment_tol_ppm);
                    if cos > feature_best_target {
                        feature_best_target = cos;
                    }
                    if dcos > feature_best_decoy {
                        feature_best_decoy = dcos;
                    }
                    if best.is_none() || cos > best_cosine {
                        best = Some((cos, frac, matched, dcos));
                        best_cosine = cos;
                        best_fraction = frac;
                        best_matched = matched;
                    }
                    if dcos > decoy_cosine {
                        decoy_cosine = dcos;
                    }
                }
                let status = if query_spectra.is_empty() {
                    "no_ms2".to_string()
                } else if best_cosine >= opts.min_cosine
                    && best_fraction >= opts.min_matched_fraction
                {
                    "ms2_supported".to_string()
                } else if best_cosine >= opts.min_cosine * 0.6 {
                    "ms2_weak".to_string()
                } else {
                    "ms2_rejected".to_string()
                };
                let (c12, c13, qc, max_i) = group_intensities(feature, &table);
                let rt_eval = evaluate_rt(
                    rt_model
                        .as_ref()
                        .and_then(|model| lookup_rt_spectrum(model, spec)),
                    query_rt,
                );
                rows.push(CandidateRow {
                    feature_index,
                    query_mz,
                    query_rt_seconds: query_rt,
                    query_sample: query_sample.clone(),
                    query_polarity: normalize_feature_polarity(&requested_polarity),
                    observed_scans: query_spectra.len(),
                    observed_peaks,
                    library_spectrum_id: spec.spectrum_id.clone(),
                    library_source: spec.source.clone(),
                    library_compound_id: spec.compound_id.clone(),
                    compound_name: spec.compound_name.clone(),
                    formula: spec.formula.clone(),
                    inchikey: spec.inchikey.clone(),
                    library_adduct: spec.adduct.clone(),
                    library_precursor_mz: spec.precursor_mz,
                    library_precursor_source: spec.precursor_source.clone(),
                    precursor_error_ppm,
                    library_spectrum_type: spec.spectrum_type.clone(),
                    collision_energy: spec.collision_energy.clone(),
                    instrument: spec.instrument.clone(),
                    cosine: best_cosine,
                    matched_fraction: best_fraction,
                    matched_peaks: best_matched,
                    decoy_cosine,
                    score_margin: best_cosine - decoy_cosine,
                    status: status.clone(),
                    flags: spec.flags.clone(),
                    c12_intensity: c12,
                    c13_intensity: c13,
                    qc_intensity: qc,
                    max_intensity: max_i,
                    library_license: spec.license.clone(),
                    tdc_outcome: String::new(),
                    fdr_qvalue: None,
                    rt_reference_seconds: rt_eval.reference,
                    rt_error_seconds: rt_eval.error,
                    rt_tolerance_seconds: rt_eval.tolerance,
                    rt_status: rt_eval.status,
                });
            }
            rows.sort_by(|a, b| {
                b.cosine
                    .total_cmp(&a.cosine)
                    .then_with(|| b.matched_fraction.total_cmp(&a.matched_fraction))
                    .then_with(|| {
                        a.precursor_error_ppm
                            .total_cmp(&b.precursor_error_ppm)
                    })
                    .then_with(|| a.library_spectrum_id.cmp(&b.library_spectrum_id))
            });
            if !opts.include_no_ms2 {
                rows.retain(|r| r.status != "no_ms2");
            }
            rows.truncate(opts.top_candidates);
            if !rows.is_empty() {
                features_with_candidates += 1;
            }
            let (outcome, tdc_score, tdc_kind) = if query_spectra.is_empty() {
                ("no_ms2".to_string(), None, None)
            } else if feature_best_target.is_finite() && feature_best_decoy.is_finite() {
                if feature_best_target > feature_best_decoy {
                    (
                        "target".to_string(),
                        Some(feature_best_target),
                        Some(TdcOutcome::Target),
                    )
                } else {
                    (
                        "decoy".to_string(),
                        Some(feature_best_decoy),
                        Some(TdcOutcome::Decoy),
                    )
                }
            } else {
                ("no_candidates".to_string(), None, None)
            };
            if !rows.is_empty() {
                if let (Some(score), Some(kind)) = (tdc_score, tdc_kind) {
                    tdc_entries.push(TdcEntry { feature_index, outcome: kind, score });
                }
            }
            for mut row in rows {
                match row.status.as_str() {
                    "ms2_supported" => counts.ms2_supported += 1,
                    "ms2_weak" => counts.ms2_weak += 1,
                    "ms2_rejected" => counts.ms2_rejected += 1,
                    "no_ms2" => counts.no_ms2 += 1,
                    _ => {}
                }
                row.tdc_outcome = outcome.clone();
                if row.rt_status == "rt_consistent" {
                    rt_evaluated += 1;
                    rt_consistent += 1;
                } else if row.rt_status == "rt_outlier" {
                    rt_evaluated += 1;
                    rt_outlier += 1;
                }
                all_rows.push(row);
            }
        }

        // MS1 exact-mass compound candidates (library-compounds.tsv).
        if !compound_ions.is_empty() {
            let mut comp_rows: Vec<CompoundCandidateRow> = Vec::new();
            let ions = if requested_polarity == "pos" {
                &pos_compounds
            } else if requested_polarity == "neg" {
                &neg_compounds
            } else {
                &compound_ions
            };
            let tol_da = query_mz * opts.precursor_tol_ppm * 1e-6;
            let lo = query_mz - tol_da;
            let hi = query_mz + tol_da;
            let start = ions.partition_point(|ion| ion.theoretical_mz < lo);
            let end = ions.partition_point(|ion| ion.theoretical_mz <= hi);
            for ion in &ions[start..end] {
                let mut row = ion.row.clone();
                row.feature_index = feature_index;
                row.query_mz = query_mz;
                row.query_rt_seconds = query_rt;
                row.query_sample = query_sample.clone();
                row.mz_error_ppm = (ion.theoretical_mz - query_mz).abs() / query_mz * 1e6;
                let rt_eval = evaluate_rt(
                    rt_model.as_ref().and_then(|model| {
                        model.entries.get(&rt_key(
                            "compound_id",
                            &ion.row.compound_id,
                            &ion.row.adduct,
                            &ion.polarity,
                        ))
                    }),
                    query_rt,
                );
                row.rt_reference_seconds = rt_eval.reference;
                row.rt_error_seconds = rt_eval.error;
                row.rt_tolerance_seconds = rt_eval.tolerance;
                row.rt_status = rt_eval.status;
                comp_rows.push(row);
            }
            comp_rows.sort_by(|a, b| {
                a.mz_error_ppm
                    .total_cmp(&b.mz_error_ppm)
                    .then_with(|| a.compound_id.cmp(&b.compound_id))
                    .then_with(|| a.adduct.cmp(&b.adduct))
            });
            comp_rows.truncate(opts.top_compounds);
            if !comp_rows.is_empty() {
                features_with_compound_candidates += 1;
            }
            for row in &comp_rows {
                if row.rt_status == "rt_consistent" {
                    rt_evaluated += 1;
                    rt_consistent += 1;
                } else if row.rt_status == "rt_outlier" {
                    rt_evaluated += 1;
                    rt_outlier += 1;
                }
                compound_writer.serialize(row)?;
                counts.compound_candidates += 1;
            }
        }
    }
    compound_writer.flush()?;

    let tdc = compute_tdc(&tdc_entries);
    for row in &mut all_rows {
        if row.tdc_outcome == "target" {
            row.fdr_qvalue = tdc.q_by_feature.get(&row.feature_index).copied();
        }
    }
    let mut candidate_writer = WriterBuilder::new()
        .has_headers(false)
        .from_path(out_dir.join("library-candidates.csv"))?;
    candidate_writer.write_record(CANDIDATE_HEADERS)?;
    for row in &all_rows {
        candidate_writer.serialize(row)?;
    }
    candidate_writer.flush()?;
    let mut fdr_writer = WriterBuilder::new()
        .has_headers(false)
        .from_path(out_dir.join("library-fdr-calibration.csv"))?;
    fdr_writer.write_record(FDR_CALIBRATION_HEADERS)?;
    for row in &tdc.calibration_rows {
        fdr_writer.serialize(row)?;
    }
    fdr_writer.flush()?;

    let now = Utc::now().to_rfc3339_opts(SecondsFormat::Secs, true);
    let mut options = HashMap::new();
    options.insert("precursor_tol_ppm".to_string(), opts.precursor_tol_ppm);
    options.insert("fragment_tol_ppm".to_string(), opts.fragment_tol_ppm);
    options.insert("min_cosine".to_string(), opts.min_cosine);
    options.insert(
        "min_matched_fraction".to_string(),
        opts.min_matched_fraction,
    );
    options.insert("top_candidates".to_string(), opts.top_candidates as f64);
    options.insert("top_compounds".to_string(), opts.top_compounds as f64);
    options.insert(
        "max_scans_per_feature".to_string(),
        opts.max_scans_per_feature as f64,
    );
    options.insert("top_peaks".to_string(), opts.top_peaks as f64);

    let summary = LibraryMatchSummary {
        schema_version: "1.2",
        engine_version: ENGINE_VERSION,
        generated_at: now,
        consensus: consensus.display().to_string(),
        spectra_library: spectra_library.display().to_string(),
        compounds_library: compounds_library.map(|p| p.display().to_string()),
        assignments_dir: assignments_dir.map(|p| p.display().to_string()),
        work_root: work_root.map(|p| p.display().to_string()),
        out_dir: out_dir.display().to_string(),
        options,
        features_total: table.features.len(),
        features_with_ms2,
        features_without_ms2: table.features.len().saturating_sub(features_with_ms2),
        features_with_candidates,
        features_with_compound_candidates,
        library_spectra_total: library_total,
        library_spectra_used: library.len(),
        skipped_predicted_or_in_silico: skipped_predicted,
        skipped_polarity,
        skipped_missing_precursor: skipped_missing_pre,
        skipped_no_peaks,
        tested_pairs,
        candidate_rows: counts.ms2_supported + counts.ms2_weak + counts.ms2_rejected + counts.no_ms2,
        counts,
        fdr: tdc.summary,
        rt_model: opts.rt_model.as_ref().map(|path| path.display().to_string()),
        rt_model_entries,
        rt: RtSummary {
            evaluated_rows: rt_evaluated,
            consistent: rt_consistent,
            outlier: rt_outlier,
        },
        compound_ions_indexed: compound_ions.len(),
        notes: vec![
            "Candidates are evidence-only: precursor mass matching plus MS2 cosine similarity; not identity confirmation or library admission.".to_string(),
            "Library spectra without a usable precursor/adduct are skipped unless an explicit precursor can be derived from exact_mass + recognized adduct.".to_string(),
            "FDR columns come from feature-level target-decoy competition against shifted-fragment decoys (+2.501234 Da): decoy wins ties; q-values are empirical TDC estimates, not independently validated FDR.".to_string(),
            "Predicted/in-silico spectra are excluded by default; use --include-predicted to opt in.".to_string(),
        ],
        limits: vec![
            if opts.rt_model.is_some() {
                "RT status compares each observed feature RT against the supplied RT model; it does not predict RT, calibrate LC drift itself, or prove identity.".to_string()
            } else {
                "No RT model supplied: rt_status is no_rt_model for every candidate; only observed feature RT is reported.".to_string()
            },
            "No spectral-library licence redistribution rights are implied by processing a library file.".to_string(),
        ],
    };
    let summary_path = out_dir.join("library-match-summary.json");
    let mut file = File::create(&summary_path)?;
    serde_json::to_writer_pretty(&mut file, &summary)?;
    file.flush()?;

    println!(
        "features={} with_ms2={} candidate_rows={} supported={} weak={} rejected={} compound_candidates={}",
        summary.features_total,
        summary.features_with_ms2,
        summary.candidate_rows,
        summary.counts.ms2_supported,
        summary.counts.ms2_weak,
        summary.counts.ms2_rejected,
        summary.counts.compound_candidates
    );
    Ok(summary)
}

#[derive(Debug, Clone)]
struct FeatureQuery {
    sample_index: usize,
    sample_name: String,
    mz: f64,
    rt_seconds: f64,
    scans: Vec<usize>,
}

fn validate_options(opts: &LibraryMatchOptions) -> Result<()> {
    for (name, value) in [
        ("precursor_tol_ppm", opts.precursor_tol_ppm),
        ("fragment_tol_ppm", opts.fragment_tol_ppm),
        ("assignment_mz_tol_ppm", opts.assignment_mz_tol_ppm),
    ] {
        if !value.is_finite() || value <= 0.0 {
            bail!("{name} must be a finite value > 0");
        }
    }
    if !opts.assignment_rt_tol_seconds.is_finite() || opts.assignment_rt_tol_seconds < 0.0 {
        bail!("assignment_rt_tol_seconds must be finite and >= 0");
    }
    for (name, value) in [
        ("min_cosine", opts.min_cosine),
        ("min_matched_fraction", opts.min_matched_fraction),
    ] {
        if !value.is_finite() || !(0.0..=1.0).contains(&value) {
            bail!("{name} must be between 0 and 1");
        }
    }
    if opts.top_candidates == 0 || opts.top_compounds == 0 {
        bail!("top candidate limits must be >= 1");
    }
    if opts.max_scans_per_feature == 0 || opts.top_peaks < 3 {
        bail!("max_scans_per_feature must be >= 1 and top_peaks >= 3");
    }
    Ok(())
}

fn normalize_polarity(value: &str) -> Result<String> {
    match value.trim().to_ascii_lowercase().as_str() {
        "neg" | "negative" => Ok("neg".to_string()),
        "pos" | "positive" => Ok("pos".to_string()),
        "both" | "any" => Ok("both".to_string()),
        other => bail!("polarity must be neg, pos or both (got {other:?})"),
    }
}

fn normalize_feature_polarity(value: &str) -> String {
    match value {
        "pos" => "positive".to_string(),
        "neg" => "negative".to_string(),
        _ => value.to_string(),
    }
}

fn normalize_library_polarity(value: &str) -> Option<String> {
    match value.trim().to_ascii_lowercase().as_str() {
        "pos" | "positive" => Some("pos".to_string()),
        "neg" | "negative" => Some("neg".to_string()),
        _ => None,
    }
}

fn read_library_spectra(
    path: &Path,
    requested_polarity: &str,
    include_predicted: bool,
) -> Result<(Vec<LibrarySpectrum>, usize, usize, usize, usize, usize)> {
    let mut reader = csv::ReaderBuilder::new()
        .delimiter(b'\t')
        .flexible(true)
        .from_path(path)
        .with_context(|| format!("opening spectral library {}", path.display()))?;
    let headers = reader.headers()?.clone();
    let col = |name: &str| -> Option<usize> { headers.iter().position(|h| h == name) };
    let get = |record: &csv::StringRecord, name: &str| -> String {
        col(name)
            .and_then(|i| record.get(i))
            .unwrap_or("")
            .trim()
            .to_string()
    };
    let mut used = Vec::new();
    let mut total = 0usize;
    let (mut skipped_predicted, mut skipped_polarity, mut skipped_missing, mut skipped_no_peaks) =
        (0usize, 0usize, 0usize, 0usize);
    for record in reader.records() {
        let record = record.with_context(|| format!("parsing library row in {}", path.display()))?;
        total += 1;
        let spectrum_id = get(&record, "spectrum_id");
        if spectrum_id.is_empty() {
            continue;
        }
        let polarity_raw = get(&record, "polarity");
        let Some(polarity) = normalize_library_polarity(&polarity_raw) else {
            skipped_polarity += 1;
            continue;
        };
        if requested_polarity != "both" && polarity != requested_polarity {
            skipped_polarity += 1;
            continue;
        }
        let spectrum_type = get(&record, "spectrum_type").to_ascii_lowercase();
        if matches!(spectrum_type.as_str(), "predicted" | "in_silico") && !include_predicted {
            skipped_predicted += 1;
            continue;
        }
        let peaks = parse_peaks(&get(&record, "peaks"));
        if peaks.len() < 3 {
            skipped_no_peaks += 1;
            continue;
        }
        let exact_mass = parse_f64(&get(&record, "exact_mass"));
        let precursor_raw = parse_f64(&get(&record, "precursor_mz"));
        let precursor_type = get(&record, "precursor_mz_type");
        let adduct = get(&record, "adduct");
        let (precursor_mz, precursor_source) = if let Some(mz) =
            precursor_raw.filter(|v| v.is_finite() && *v > 0.0)
        {
            (
                mz,
                if precursor_type.is_empty() {
                    "library".to_string()
                } else {
                    precursor_type
                },
            )
        } else if let (Some(mass), true) = (exact_mass, !adduct.is_empty()) {
            let Some(mz) = adduct_mz(mass, &adduct) else {
                skipped_missing += 1;
                continue;
            };
            (mz, "calculated_from_adduct".to_string())
        } else {
            skipped_missing += 1;
            continue;
        };
        let mut flags = get(&record, "flags");
        if !matches!(spectrum_type.as_str(), "experimental" | "") {
            if flags.is_empty() {
                flags = format!("spectrum_type={spectrum_type}");
            } else {
                flags.push_str(&format!(";spectrum_type={spectrum_type}"));
            }
        }
        used.push(LibrarySpectrum {
            spectrum_id,
            source: get(&record, "source"),
            compound_id: get(&record, "compound_id"),
            compound_name: get(&record, "compound_name"),
            formula: get(&record, "formula"),
            inchikey: get(&record, "inchikey"),
            adduct,
            polarity,
            precursor_mz,
            precursor_source,
            spectrum_type,
            collision_energy: get(&record, "collision_energy"),
            instrument: get(&record, "instrument"),
            peaks,
            license: get(&record, "license"),
            flags,
        });
    }
    Ok((
        used,
        total,
        skipped_predicted,
        skipped_polarity,
        skipped_missing,
        skipped_no_peaks,
    ))
}

fn parse_peaks(text: &str) -> Vec<(f64, f64)> {
    let mut peaks: Vec<(f64, f64)> = Vec::new();
    for token in text.split_whitespace() {
        let Some((mz, intensity)) = token.split_once(':') else {
            continue;
        };
        let (Some(mz), Some(intensity)) = (parse_f64(mz), parse_f64(intensity)) else {
            continue;
        };
        if mz.is_finite() && mz > 0.0 && intensity.is_finite() && intensity > 0.0 {
            peaks.push((mz, intensity));
        }
    }
    peaks.sort_by(|a, b| a.0.total_cmp(&b.0));
    peaks
}

fn parse_f64(value: &str) -> Option<f64> {
    let text = value.trim();
    if text.is_empty() {
        return None;
    }
    text.parse::<f64>().ok().filter(|v| v.is_finite())
}

/// Adduct mass shift over the neutral monoisotopic mass; returns m/z for the
/// recognized 1:1 adducts only. Unknown adducts are never guessed.
fn adduct_mass_shift(adduct: &str) -> Option<(f64, f64)> {
    let key = adduct
        .trim()
        .to_uppercase()
        .replace(' ', "")
        .replace("−", "-");
    let value = match key.as_str() {
        "[M+H]+" => (PROTON_MASS, 1.0),
        "[M+NA]+" => (22.989_218, 1.0),
        "[M+K]+" => (38.963_158, 1.0),
        "[M+NH4]+" => (18.033_823, 1.0),
        "[M+H-H2O]+" => (PROTON_MASS - 18.010_564_684, 1.0),
        "[M+2H]2+" => (2.0 * PROTON_MASS, 2.0),
        "[M+HCOO]-" | "[M+FA-H]-" => (44.998_201, 1.0),
        "[M-H]-" => (-PROTON_MASS, 1.0),
        "[M+CL]-" => (34.969_402, 1.0),
        "[M+CH3COO]-" | "[M+ACETATE]-" => (59.013_851, 1.0),
        "[M+NA-2H]-" => (20.974_666, 1.0),
        "[M-H2O-H]-" => (-18.010_564_684 - PROTON_MASS, 1.0),
        _ => return None,
    };
    Some(value)
}

fn adduct_mz(exact_mass: f64, adduct: &str) -> Option<f64> {
    let (shift, charge_divisor) = adduct_mass_shift(adduct)?;
    Some((exact_mass + shift) / charge_divisor)
}

fn read_compound_ions(path: &Path, requested_polarity: &str) -> Result<Vec<CompoundIon>> {
    let mut reader = csv::ReaderBuilder::new()
        .delimiter(b'\t')
        .flexible(true)
        .from_path(path)
        .with_context(|| format!("opening compound library {}", path.display()))?;
    let headers = reader.headers()?.clone();
    let col = |name: &str| -> Option<usize> { headers.iter().position(|h| h == name) };
    let get = |record: &csv::StringRecord, name: &str| -> String {
        col(name)
            .and_then(|i| record.get(i))
            .unwrap_or("")
            .trim()
            .to_string()
    };
    let adducts: Vec<&str> = match requested_polarity {
        "pos" => vec!["[M+H]+", "[M+Na]+", "[M+NH4]+", "[M+K]+"],
        "neg" => vec!["[M-H]-", "[M+FA-H]-", "[M+Cl]-"],
        _ => vec![
            "[M+H]+", "[M+Na]+", "[M+NH4]+", "[M+K]+", "[M-H]-", "[M+FA-H]-", "[M+Cl]-",
        ],
    };
    let mut ions = Vec::new();
    for record in reader.records() {
        let record = record?;
        let Some(exact_mass) = parse_f64(&get(&record, "exact_mass")) else {
            continue;
        };
        if exact_mass <= 0.0 {
            continue;
        }
        let mass_type = get(&record, "mass_type").to_ascii_lowercase();
        if mass_type == "average" {
            continue;
        }
        let base_row = CompoundCandidateRow {
            feature_index: 0,
            query_mz: 0.0,
            query_rt_seconds: 0.0,
            query_sample: String::new(),
            compound_id: get(&record, "compound_id"),
            compound_name: get(&record, "compound_name"),
            formula: get(&record, "formula"),
            exact_mass,
            mass_type: if mass_type.is_empty() {
                "unknown".to_string()
            } else {
                mass_type.clone()
            },
            inchikey: get(&record, "inchikey"),
            kegg_id: get(&record, "kegg_id"),
            pubchem_id: get(&record, "pubchem_id"),
            cas: get(&record, "cas"),
            adduct: String::new(),
            theoretical_mz: 0.0,
            mz_error_ppm: 0.0,
            status: "ms1_exact_mass".to_string(),
            flags: {
                let mut flags = get(&record, "flags");
                if mass_type != "monoisotopic" {
                    if !flags.is_empty() {
                        flags.push(';');
                    }
                    flags.push_str("mass_type_not_monoisotopic");
                }
                if base_row_inchikey_missing(&record, col("inchikey")) {
                    if !flags.is_empty() {
                        flags.push(';');
                    }
                    flags.push_str("missing_inchikey");
                }
                flags
            },
            source: get(&record, "source"),
            license: get(&record, "license"),
            rt_reference_seconds: None,
            rt_error_seconds: None,
            rt_tolerance_seconds: None,
            rt_status: "no_rt_model".to_string(),
        };
        for adduct in &adducts {
            let Some(mz) = adduct_mz(exact_mass, adduct) else {
                continue;
            };
            if mz <= 0.0 || !mz.is_finite() {
                continue;
            }
            let mut row = base_row.clone();
            row.adduct = (*adduct).to_string();
            row.theoretical_mz = mz;
            let polarity = if adduct.ends_with('+') { "pos" } else { "neg" };
            ions.push(CompoundIon {
                row,
                theoretical_mz: mz,
                polarity: polarity.to_string(),
            });
        }
    }
    Ok(ions)
}

fn base_row_inchikey_missing(record: &csv::StringRecord, index: Option<usize>) -> bool {
    index
        .and_then(|i| record.get(i))
        .map(|v| v.trim().is_empty())
        .unwrap_or(true)
}

fn precursor_range(index: &[(f64, usize)], query_mz: f64, tol_ppm: f64) -> Vec<usize> {
    let tol = query_mz * tol_ppm * 1e-6;
    let lo = query_mz - tol;
    let hi = query_mz + tol;
    let start = index.partition_point(|(mz, _)| *mz < lo);
    let end = index.partition_point(|(mz, _)| *mz <= hi);
    index[start..end].iter().map(|(_, i)| *i).collect()
}

fn load_all_assignments(
    table: &ConsensusTable,
    assignments_dir: Option<&Path>,
) -> Result<HashMap<usize, Option<SampleAssignments>>> {
    let mut out = HashMap::new();
    let Some(dir) = assignments_dir else {
        return Ok(out);
    };
    for (index, sample) in table.samples.iter().enumerate() {
        let parsed = assignment_path(dir, sample)
            .filter(|path| path.exists())
            .map(|path| SampleAssignments::read(&path))
            .transpose()?;
        out.insert(index, parsed);
    }
    Ok(out)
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

fn choose_query(
    feature: &ConsensusFeature,
    table: &ConsensusTable,
    assignments: &HashMap<usize, Option<SampleAssignments>>,
    opts: &LibraryMatchOptions,
) -> Option<FeatureQuery> {
    let mut candidates: Vec<(u8, f64, usize)> = Vec::new();
    for (index, sample) in table.samples.iter().enumerate() {
        let intensity = feature.intensities.get(index).copied().unwrap_or(0.0);
        let mz = feature.sample_mz.get(index).copied().unwrap_or(0.0);
        if intensity <= 0.0 || mz <= 0.0 {
            continue;
        }
        let priority = match sample.group {
            SampleGroup::C12 => 0,
            SampleGroup::Qc => 1,
            SampleGroup::Other => 2,
            SampleGroup::C13 => 3,
            SampleGroup::Is => 4,
            SampleGroup::Blank => 5,
        };
        candidates.push((priority, intensity, index));
    }
    candidates.sort_by(|a, b| {
        a.0.cmp(&b.0)
            .then_with(|| b.1.total_cmp(&a.1))
            .then_with(|| a.2.cmp(&b.2))
    });
    for (_, _, index) in candidates {
        let mz = feature.sample_mz.get(index).copied().unwrap_or(feature.mz);
        let rt = feature
            .sample_rt_seconds
            .get(index)
            .copied()
            .filter(|v| *v >= 0.0)
            .unwrap_or(feature.rt_seconds);
        let scans = assignments
            .get(&index)
            .and_then(|a| a.as_ref())
            .map(|a| {
                a.scans_for(
                    mz,
                    rt,
                    opts.assignment_mz_tol_ppm,
                    opts.assignment_rt_tol_seconds,
                    opts.max_scans_per_feature,
                )
            })
            .unwrap_or_default();
        return Some(FeatureQuery {
            sample_index: index,
            sample_name: normalized_stem(&table.samples[index].filename)
                .unwrap_or_else(|| table.samples[index].filename.clone()),
            mz,
            rt_seconds: rt,
            scans,
        });
    }
    None
}

fn load_spectra(
    table: &ConsensusTable,
    work_root: Option<&Path>,
    needed: &HashMap<usize, HashSet<usize>>,
    top_peaks: usize,
) -> (SpectrumCache, usize, usize, usize, usize) {
    let mut out: SpectrumCache = HashMap::new();
    let (mut loaded, mut spectra_count, mut files_missing, mut read_failures) =
        (0usize, 0usize, 0usize, 0usize);
    let Some(root) = work_root else {
        return (out, loaded, spectra_count, files_missing, read_failures);
    };
    for (sample_index, scans) in needed {
        if scans.is_empty() {
            continue;
        }
        let Some(path) = mzml_path(root, &table.samples[*sample_index]) else {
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
    (out, loaded, spectra_count, files_missing, read_failures)
}

fn mzml_path(work_root: &Path, sample: &crate::isotope::SampleMeta) -> Option<PathBuf> {
    let normalized = normalize_slashes(&sample.filename);
    let native = PathBuf::from(&normalized);
    if native.is_absolute() && native.exists() {
        return Some(native);
    }
    let relative = normalized
        .strip_prefix("/work/")
        .or_else(|| normalized.strip_prefix("work/"))
        .unwrap_or(&normalized);
    let candidate = work_root.join(relative);
    if candidate.exists() {
        return Some(candidate);
    }
    let nested = work_root.join("mzml").join(relative);
    if nested.exists() {
        return Some(nested);
    }
    None
}

fn match_cosine(
    query: &[(f64, f64)],
    library: &[(f64, f64)],
    peak_tol_ppm: f64,
) -> (f64, f64, usize) {
    if query.len() < 3 || library.len() < 3 {
        return (0.0, 0.0, 0);
    }
    let query_norm = query.iter().map(|(_, i)| i).sum::<f64>().sqrt();
    let lib_norm = library.iter().map(|(_, i)| i).sum::<f64>().sqrt();
    if query_norm == 0.0 || lib_norm == 0.0 {
        return (0.0, 0.0, 0);
    }
    let lib_mz: Vec<f64> = library.iter().map(|(mz, _)| *mz).collect();
    let mut used = vec![false; library.len()];
    let mut dot = 0.0;
    let mut matched = 0usize;
    for (mz, intensity) in query {
        let tol = mz * peak_tol_ppm * 1e-6;
        let lo = mz - tol;
        let hi = mz + tol;
        let start = lib_mz.partition_point(|x| *x < lo);
        let end = lib_mz.partition_point(|x| *x <= hi);
        let mut best_index = None;
        let mut best_intensity = 0.0f64;
        for index in start..end {
            if used[index] {
                continue;
            }
            if library[index].1 > best_intensity {
                best_intensity = library[index].1;
                best_index = Some(index);
            }
        }
        if let Some(index) = best_index {
            used[index] = true;
            dot += intensity.sqrt() * library[index].1.sqrt();
            matched += 1;
        }
    }
    let cosine = dot / (query_norm * lib_norm);
    let fraction = matched as f64 / query.len().min(library.len()) as f64;
    (cosine, fraction, matched)
}

fn group_intensities(feature: &ConsensusFeature, table: &ConsensusTable) -> (f64, f64, f64, f64) {
    let mut c12 = 0.0f64;
    let mut c13 = 0.0f64;
    let mut qc = 0.0f64;
    let mut max_i = 0.0f64;
    for (index, sample) in table.samples.iter().enumerate() {
        let intensity = feature.intensities.get(index).copied().unwrap_or(0.0);
        if intensity > max_i {
            max_i = intensity;
        }
        match sample.group {
            SampleGroup::C12 => c12 += intensity,
            SampleGroup::C13 => c13 += intensity,
            SampleGroup::Qc => qc += intensity,
            _ => {}
        }
    }
    (c12, c13, qc, max_i)
}

#[cfg(test)]
mod tests {
    use super::*;

    fn temp_dir(name: &str) -> PathBuf {
        let dir = std::env::temp_dir().join("imat-engine-library-tests").join(format!("{}-{}", name, std::process::id()));
        let _ = fs::remove_dir_all(&dir);
        fs::create_dir_all(&dir).unwrap();
        dir
    }

    fn write_file(path: &Path, content: &str) {
        if let Some(parent) = path.parent() {
            fs::create_dir_all(parent).unwrap();
        }
        fs::write(path, content).unwrap();
    }

    fn spectrum_row(id: &str, name: &str, polarity: &str, precursor: &str, exact_mass: &str, adduct: &str, spectrum_type: &str, peaks: &str) -> String {
        let fields = [
            "1.0", id, "mona", "2026", id, "cmp-1", name, "", exact_mass, "", "", "", adduct,
            polarity, "1", precursor, "observed", "", "", "", "", "2", spectrum_type,
            "relative_100", "3", peaks, "", "CC-BY", "", "", "", "",
        ];
        fields.join("\t")
    }

    fn library_header() -> String {
        [
            "schema_version", "spectrum_id", "source", "source_version", "source_record_id",
            "compound_id", "compound_name", "formula", "exact_mass", "inchikey", "smiles",
            "inchi", "adduct", "polarity", "charge", "precursor_mz", "precursor_mz_type",
            "collision_energy", "collision_energy_unit", "instrument", "instrument_type",
            "ms_level", "spectrum_type", "intensity_scale", "num_peaks", "peaks", "splash",
            "license", "source_url", "quality", "flags", "metadata_json",
        ].join("\t")
    }

    #[test]
    fn adduct_mass_shifts_are_recognized_or_missing() {
        assert!((adduct_mz(100.0, "[M+H]+").unwrap() - 101.007_276_466_621).abs() < 1e-9);
        assert!((adduct_mz(100.0, "[M-H]-").unwrap() - 98.992_723_533_379).abs() < 1e-9);
        assert!((adduct_mz(100.0, "[M+FA-H]-").unwrap() - 144.998_201).abs() < 1e-6);
        assert!((adduct_mz(100.0, "[M+2H]2+").unwrap() - 51.007_276_466_621).abs() < 1e-9);
        assert!(adduct_mz(100.0, "[M+Unknown]-").is_none());
    }

    #[test]
    fn cosine_matches_fragments_and_decoy_does_not() {
        let peaks = "100.0:100 150.0:50 200.0:25";
        let query = parse_peaks(peaks);
        let lib = parse_peaks(peaks);
        let (cos, frac, matched) = match_cosine(&query, &lib, 20.0);
        assert!((cos - 1.0).abs() < 1e-9);
        assert_eq!(frac, 1.0);
        assert_eq!(matched, 3);
        let shifted = parse_peaks("107.0:100 157.0:50 207.0:25");
        let (dcos, _, dmatched) = match_cosine(&query, &shifted, 20.0);
        assert!(dcos < 0.01);
        assert_eq!(dmatched, 0);
        let query2 = parse_peaks("100.0:100 150.0:50 250.0:10");
        let (cos2, frac2, matched2) = match_cosine(&query2, &lib, 20.0);
        let expected = 150.0f64 / ((160.0f64).sqrt() * (175.0f64).sqrt());
        assert!((cos2 - expected).abs() < 1e-9);
        assert!((frac2 - 2.0 / 3.0).abs() < 1e-9);
        assert_eq!(matched2, 2);
    }

    #[test]
    fn library_reader_filters_invalid_and_unusable_spectra() {
        let root = temp_dir("reader");
        let path = root.join("library-spectra.tsv");
        let peaks = "100.0:100 150.0:50 200.0:25";
        let lines = [
            library_header(),
            spectrum_row("s1", "kept", "negative", "300.0", "", "", "experimental", peaks),
            spectrum_row("s2", "pred", "negative", "301.0", "", "", "predicted", peaks),
            spectrum_row("s3", "pos", "positive", "302.0", "", "", "experimental", peaks),
            spectrum_row("s4", "missing", "negative", "", "", "", "experimental", peaks),
            spectrum_row("s5", "no-peaks", "negative", "303.0", "", "", "experimental", "100.0:1"),
            spectrum_row("s6", "calc", "negative", "", "100.0", "[M-H]-", "experimental", peaks),
        ];
        write_file(&path, &format!("{}\n", lines.join("\n")));
        let (used, total, skipped_pred, skipped_pol, skipped_missing, skipped_no_peaks) =
            read_library_spectra(&path, "neg", false).unwrap();
        assert_eq!(total, 6);
        assert_eq!(used.len(), 2);
        assert_eq!(skipped_pred, 1);
        assert_eq!(skipped_pol, 1);
        assert_eq!(skipped_missing, 1);
        assert_eq!(skipped_no_peaks, 1);
        assert_eq!(used[0].spectrum_id, "s1");
        assert_eq!(used[0].precursor_mz, 300.0);
        let calc = used.iter().find(|s| s.spectrum_id == "s6").unwrap();
        assert_eq!(calc.precursor_source, "calculated_from_adduct");
        assert!((calc.precursor_mz - 98.992_723_533_379).abs() < 1e-9);
    }

    fn write_simple_consensus(path: &Path) {
        let header = "#CONSENSUS\trt_cf\tmz_cf\tcharge_cf\tintensity_0\tmz_0\trt_0\tcharge_0\tintensity_1\tmz_1\trt_1\tcharge_1\n";
        let maps = "MAP\t0\t/work/mzml/neg/QC_01.mzML\t\t10\nMAP\t1\t/work/mzml/neg/soybean-C12-leaf-1.mzML\t\t10\n";
        let row = "CONSENSUS\t100.0\t300.0\t1\t500\t300.0\t100.0\t1\t1000\t300.0\t100.0\t1\n";
        write_file(path, &format!("{header}{maps}{row}"));
    }

    #[test]
    fn run_writes_candidates_without_ms2_when_explicitly_enabled() {
        let root = temp_dir("run");
        let consensus = root.join("consensus.tsv");
        write_simple_consensus(&consensus);
        let library = root.join("library-spectra.tsv");
        let peaks = "100.0:100 150.0:50 200.0:25";
        write_file(
            &library,
            &format!(
                "{}\n{}\n",
                library_header(),
                spectrum_row("s1", "daidzin-like", "negative", "300.0", "", "", "experimental", peaks)
            ),
        );
        let compounds = root.join("library-compounds.tsv");
        let compound_header = "compound_id\tcompound_name\tformula\texact_mass\tmass_type\tinchikey\tkegg_id\tpubchem_id\tcas\tsource\tlicense\tflags\n";
        write_file(
            &compounds,
            &format!(
                "{compound_header}cmp-1\tDaidzin\tC21H20O9\t301.007276466621\tmonoisotopic\t\t\t\t\tmona\tCC-BY\t\n"
            ),
        );
        let out_dir = root.join("out");
        let opts = LibraryMatchOptions {
            polarity: "neg".to_string(),
            include_no_ms2: true,
            top_candidates: 2,
            ..LibraryMatchOptions::default()
        };
        let summary = run(&consensus, &library, Some(&compounds), None, None, &out_dir, &opts).unwrap();
        assert_eq!(summary.features_total, 1);
        assert_eq!(summary.features_with_ms2, 0);
        assert_eq!(summary.candidate_rows, 1);
        assert_eq!(summary.counts.no_ms2, 1);
        assert_eq!(summary.counts.compound_candidates, 1);
        let candidates = fs::read_to_string(out_dir.join("library-candidates.csv")).unwrap();
        assert!(candidates.contains("library_spectrum_id"));
        assert!(candidates.contains("s1"));
        assert!(candidates.contains("no_ms2"));
        let compound_text = fs::read_to_string(out_dir.join("library-compounds-candidates.csv")).unwrap();
        assert!(compound_text.contains("Daidzin"));
        assert!(compound_text.contains("[M-H]-"));
        let summary_json = fs::read_to_string(out_dir.join("library-match-summary.json")).unwrap();
        assert!(summary_json.contains("\"candidate_rows\": 1"));
        assert!(summary_json.contains("not identity confirmation"));
    }

    #[test]
    fn compound_ion_index_matches_expected_mz() {
        let root = temp_dir("compounds");
        let compounds = root.join("compounds.tsv");
        write_file(
            &compounds,
            "compound_id\tcompound_name\tformula\texact_mass\tmass_type\tinchikey\tkegg_id\tpubchem_id\tcas\tsource\tlicense\tflags\ncmp-1\tDaidzin\tC21H20O9\t416.1107\tmonoisotopic\t\t\t\t\tmona\tCC-BY\t\n",
        );
        let ions = read_compound_ions(&compounds, "neg").unwrap();
        let mh = ions.iter().find(|i| i.row.adduct == "[M-H]-").unwrap();
        assert!((mh.theoretical_mz - 415.103_423_533_379).abs() < 1e-6);
        let all = read_compound_ions(&compounds, "both").unwrap();
        assert!(all.iter().any(|i| i.row.adduct == "[M+H]+"));
    }

    #[test]
    fn tdc_qvalues_use_suffix_minimum_and_smoothing() {
        let mut entries = Vec::new();
        for i in 0..12 {
            entries.push(TdcEntry {
                feature_index: i,
                outcome: TdcOutcome::Target,
                score: 0.9 - i as f64 * 0.05,
            });
        }
        entries.push(TdcEntry { feature_index: 99, outcome: TdcOutcome::Decoy, score: 0.30 });
        let result = compute_tdc(&entries);
        assert_eq!(result.summary.target_features, 12);
        assert_eq!(result.summary.decoy_features, 1);
        assert_eq!(result.calibration_rows.len(), 13);
        assert!((result.calibration_rows[0].estimated_fdr - 1.0).abs() < 1e-12);
        // Lowest accepted threshold including the decoy has FDR (1+1)/12.
        let last = result.calibration_rows.last().unwrap();
        assert!((last.estimated_fdr - 2.0 / 12.0).abs() < 1e-12);
        // Every target may be reported at the best lower threshold.
        for i in 0..12 {
            let q = result.q_by_feature.get(&i).copied().unwrap();
            assert!((q - 1.0 / 12.0).abs() < 1e-12, "feature {i} q={q}");
        }
        assert!(result.q_by_feature.get(&99).is_none());
        assert_eq!(result.summary.qvalue_le_0_10, 12);
        // q-values are non-increasing as scores decrease when FDR improves.
        for pair in result.calibration_rows.windows(2) {
            assert!(pair[0].qvalue_running_min <= pair[1].qvalue_running_min + 1e-12);
        }
    }

    #[test]
    fn tdc_ties_are_conservative_and_empty_is_safe() {
        let empty = compute_tdc(&[]);
        assert_eq!(empty.summary.target_features, 0);
        assert!(empty.calibration_rows.is_empty());
        // A tie is a decoy win by policy: simulate that outcome directly.
        let entries = [TdcEntry { feature_index: 1, outcome: TdcOutcome::Decoy, score: 0.0 }];
        let result = compute_tdc(&entries);
        assert_eq!(result.summary.target_features, 0);
        assert_eq!(result.summary.decoy_features, 1);
        assert!(result.q_by_feature.is_empty());
    }

    #[test]
    fn rt_model_reader_and_consistency_evaluation() {
        let root = temp_dir("rt-model");
        let path = root.join("rt-model.tsv");
        let content = [
            "key_type\tkey\tadduct\tpolarity\trt_model_seconds\trt_tolerance_seconds\trt_model_n\trt_model_mad_seconds",
            "library_spectrum_id\tspec:1\t[M-H]-\tneg\t100.0\t10.0\t3\t2.5",
            "compound_id\tcmp:1\t[M-H]-\tneg\t200.0\t15.0\t4\t0.0",
        ].join("\n");
        write_file(&path, &content);
        let model = read_rt_model(&path).unwrap();
        assert_eq!(model.entries.len(), 2);
        let spec_entry = model
            .entries
            .get(&rt_key("library_spectrum_id", "spec:1", "[M-H]-", "neg"))
            .unwrap();
        assert_eq!(spec_entry.seconds, 100.0);
        let ok = evaluate_rt(Some(spec_entry), 105.0);
        assert_eq!(ok.status, "rt_consistent");
        assert_eq!(ok.error, Some(5.0));
        assert_eq!(ok.reference, Some(100.0));
        assert_eq!(ok.tolerance, Some(10.0));
        let outlier = evaluate_rt(Some(spec_entry), 89.0);
        assert_eq!(outlier.status, "rt_outlier");
        assert_eq!(outlier.error, Some(-11.0));
        let missing = evaluate_rt(None, 100.0);
        assert_eq!(missing.status, "no_rt_model");
        assert!(missing.reference.is_none());

        let bad = root.join("bad-rt-model.tsv");
        write_file(
            &bad,
            "key_type\tkey\tadduct\tpolarity\trt_model_seconds\trt_tolerance_seconds\nwrong\tx\t\tneg\t1\t2\n",
        );
        assert!(read_rt_model(&bad).is_err());
    }

    #[test]
    fn run_emits_fdr_calibration_and_rt_status_without_model() {
        let root = temp_dir("fdr-output");
        let consensus = root.join("consensus.tsv");
        write_simple_consensus(&consensus);
        let library = root.join("library-spectra.tsv");
        let peaks = "100.0:100 150.0:50 200.0:25";
        write_file(
            &library,
            &format!(
                "{}\n{}\n",
                library_header(),
                spectrum_row("s1", "daidzin-like", "negative", "300.0", "", "", "experimental", peaks)
            ),
        );
        let out_dir = root.join("out");
        let opts = LibraryMatchOptions {
            polarity: "neg".to_string(),
            include_no_ms2: true,
            ..LibraryMatchOptions::default()
        };
        let summary = run(&consensus, &library, None, None, None, &out_dir, &opts).unwrap();
        assert_eq!(summary.fdr.target_features, 0);
        assert_eq!(summary.rt_model_entries, 0);
        let calibration = fs::read_to_string(out_dir.join("library-fdr-calibration.csv")).unwrap();
        assert!(calibration.starts_with("score_threshold,targets,decoys,total_features,estimated_fdr,qvalue_running_min\n"));
        let candidates = fs::read_to_string(out_dir.join("library-candidates.csv")).unwrap();
        assert!(candidates.contains("tdc_outcome"));
        assert!(candidates.contains("no_rt_model"));
        let summary_json = fs::read_to_string(out_dir.join("library-match-summary.json")).unwrap();
        assert!(summary_json.contains("\"fdr\""));
        assert!(summary_json.contains("\"rt\""));
        assert!(summary_json.contains("conservative tie") || summary_json.contains("decoy wins ties"));
    }
}
