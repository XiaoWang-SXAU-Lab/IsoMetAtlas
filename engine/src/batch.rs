//! Batch association over a dataset manifest.
//!
//! Each sample is independent: one mzML, one OpenMS featureXML, one
//! assignment table. Samples run in a bounded rayon pool. A failure is
//! recorded per sample and does not stop the rest of the batch.

use std::collections::{BTreeMap, HashMap};
use std::io::ErrorKind;
use std::path::{Component, Path, PathBuf};
use std::time::Instant;

use anyhow::{Context, Result, bail};
use chrono::{SecondsFormat, Utc};
use rayon::prelude::*;
use serde::{Deserialize, Serialize};

use crate::associate::{AssociateOptions, AssociateSummary, associate, validate_tolerances};
use crate::export::{ensure_parent, write_rows_csv, write_rows_parquet, write_summary_json};
use crate::features::read_featurexml;
use crate::mzml::read_ms2;

#[derive(Debug, Clone, Deserialize)]
pub struct DatasetManifest {
    #[serde(default)]
    pub dataset_id: String,
    pub samples: Vec<SampleRecord>,
}

#[derive(Debug, Clone, Deserialize)]
pub struct SampleRecord {
    pub sample_id: String,
    pub polarity: String,
    pub role: String,
    pub group: String,
    pub normalized_id: String,
    pub mzml_path: String,
    #[serde(default)]
    pub mzml_rel: String,
}

#[derive(Debug, Clone)]
pub struct BatchOptions {
    pub features_root: PathBuf,
    pub features_template: String,
    pub out_dir: PathBuf,
    pub mz_tol_ppm: f64,
    pub rt_tol_seconds: f64,
    pub only_best: bool,
    pub ignore_charge: bool,
    pub workers: usize,
    pub write_parquet: bool,
    pub polarity: String,
    pub max_samples: Option<usize>,
    pub sample_ids: Vec<String>,
}

#[derive(Debug, Clone, Default, Serialize)]
pub struct Aggregate {
    pub feature_count: usize,
    pub ms1_count: usize,
    pub ms2_count: usize,
    pub ms2_with_selected_ion: usize,
    pub ms2_with_any_precursor: usize,
    pub ms2_assigned: usize,
    pub unique: usize,
    pub shared_best_owner: usize,
    pub ambiguous: usize,
    pub no_feature: usize,
    pub no_precursor: usize,
    pub assignment_rate: f64,
    pub no_feature_rate: f64,
}

impl Aggregate {
    fn add(&mut self, s: &AssociateSummary) {
        self.feature_count += s.feature_count;
        self.ms1_count += s.ms1_count;
        self.ms2_count += s.ms2_count;
        self.ms2_with_selected_ion += s.ms2_with_selected_ion;
        self.ms2_with_any_precursor += s.ms2_with_any_precursor;
        self.ms2_assigned += s.ms2_assigned;
        self.unique += s.unique;
        self.shared_best_owner += s.shared_best_owner;
        self.ambiguous += s.ambiguous;
        self.no_feature += s.no_feature;
        self.no_precursor += s.no_precursor;
    }

    fn finish(&mut self) {
        self.assignment_rate = rate(self.ms2_assigned, self.ms2_count);
        self.no_feature_rate = rate(self.no_feature, self.ms2_count);
    }
}

#[derive(Debug, Clone, Serialize)]
pub struct Breakdown {
    pub key: String,
    pub samples: usize,
    pub succeeded: usize,
    pub failed: usize,
    pub feature_count: usize,
    pub ms2_count: usize,
    pub ms2_with_selected_ion: usize,
    pub ms2_assigned: usize,
    pub unique: usize,
    pub shared_best_owner: usize,
    pub ambiguous: usize,
    pub no_feature: usize,
    pub no_precursor: usize,
    pub assignment_rate: f64,
    pub no_feature_rate: f64,
}

impl Breakdown {
    fn new(key: String) -> Self {
        Self {
            key,
            samples: 0,
            succeeded: 0,
            failed: 0,
            feature_count: 0,
            ms2_count: 0,
            ms2_with_selected_ion: 0,
            ms2_assigned: 0,
            unique: 0,
            shared_best_owner: 0,
            ambiguous: 0,
            no_feature: 0,
            no_precursor: 0,
            assignment_rate: 0.0,
            no_feature_rate: 0.0,
        }
    }

    fn add(&mut self, r: &SampleResult) {
        self.samples += 1;
        if r.status == "succeeded" {
            self.succeeded += 1;
            self.feature_count += r.feature_count;
            self.ms2_count += r.ms2_count;
            self.ms2_with_selected_ion += r.ms2_with_selected_ion;
            self.ms2_assigned += r.ms2_assigned;
            self.unique += r.unique;
            self.shared_best_owner += r.shared_best_owner;
            self.ambiguous += r.ambiguous;
            self.no_feature += r.no_feature;
            self.no_precursor += r.no_precursor;
        } else {
            self.failed += 1;
        }
    }

    fn finish(&mut self) {
        self.assignment_rate = rate(self.ms2_assigned, self.ms2_count);
        self.no_feature_rate = rate(self.no_feature, self.ms2_count);
    }
}

#[derive(Debug, Clone, Serialize)]
pub struct SampleResult {
    pub sample_id: String,
    pub polarity: String,
    pub role: String,
    pub group: String,
    pub normalized_id: String,
    pub status: String,
    pub error: Option<String>,
    pub features_path: String,
    pub mzml_path: String,
    pub assignment_csv: Option<String>,
    pub assignment_parquet: Option<String>,
    pub summary_json: Option<String>,
    pub feature_count: usize,
    pub ms1_count: usize,
    pub ms2_count: usize,
    pub ms2_with_selected_ion: usize,
    pub ms2_with_any_precursor: usize,
    pub ms2_assigned: usize,
    pub unique: usize,
    pub shared_best_owner: usize,
    pub ambiguous: usize,
    pub no_feature: usize,
    pub no_precursor: usize,
    pub assignment_rate: f64,
    pub no_feature_rate: f64,
    pub elapsed_seconds: f64,
}

impl SampleResult {
    fn failed(
        sample: &SampleRecord,
        features_path: PathBuf,
        error: String,
        elapsed_seconds: f64,
    ) -> Self {
        Self {
            sample_id: sample.sample_id.clone(),
            polarity: sample.polarity.clone(),
            role: sample.role.clone(),
            group: sample.group.clone(),
            normalized_id: sample.normalized_id.clone(),
            status: "failed".to_string(),
            error: Some(error),
            features_path: features_path.display().to_string(),
            mzml_path: sample.mzml_path.clone(),
            assignment_csv: None,
            assignment_parquet: None,
            summary_json: None,
            feature_count: 0,
            ms1_count: 0,
            ms2_count: 0,
            ms2_with_selected_ion: 0,
            ms2_with_any_precursor: 0,
            ms2_assigned: 0,
            unique: 0,
            shared_best_owner: 0,
            ambiguous: 0,
            no_feature: 0,
            no_precursor: 0,
            assignment_rate: 0.0,
            no_feature_rate: 0.0,
            elapsed_seconds: round3(elapsed_seconds),
        }
    }
}

#[derive(Debug, Clone, Serialize)]
pub struct BatchSummary {
    pub status: String,
    pub dataset_id: String,
    pub started_at: String,
    pub finished_at: Option<String>,
    pub elapsed_seconds: Option<f64>,
    pub features_root: String,
    pub features_template: String,
    pub out_dir: String,
    pub workers: usize,
    pub mz_tol_ppm: f64,
    pub rt_tol_seconds: f64,
    pub only_best: bool,
    pub ignore_charge: bool,
    pub write_parquet: bool,
    pub engine_version: String,
    pub total: usize,
    pub succeeded: usize,
    pub failed: usize,
    pub totals: Aggregate,
    pub by_polarity: Vec<Breakdown>,
    pub by_role: Vec<Breakdown>,
    pub by_group: Vec<Breakdown>,
    pub samples: Vec<SampleResult>,
    pub notes: Vec<String>,
}

fn rate(num: usize, den: usize) -> f64 {
    if den == 0 {
        0.0
    } else {
        round6(num as f64 / den as f64)
    }
}

fn round3(x: f64) -> f64 {
    (x * 1000.0).round() / 1000.0
}

fn round6(x: f64) -> f64 {
    (x * 1_000_000.0).round() / 1_000_000.0
}

pub fn expand_features_template(template: &str, sample: &SampleRecord) -> String {
    let mut out = template.to_string();
    let sample_id = sanitize_component(&sample.sample_id);
    let role = sanitize_component(&sample.role);
    let group = sanitize_component(&sample.group);
    let replacements = [
        ("{polarity}", sample.polarity.as_str()),
        ("{normalized_id}", sample.normalized_id.as_str()),
        ("{sample_id}", sample_id.as_str()),
        ("{role}", role.as_str()),
        ("{group}", group.as_str()),
    ];
    for (key, value) in replacements {
        out = out.replace(key, value);
    }
    out
}

fn sanitize_component(value: &str) -> String {
    value
        .chars()
        .map(|c| match c {
            ':' | '/' | '\\' | '*' | '?' | '"' | '<' | '>' | '|' => '_',
            c => c,
        })
        .collect()
}

/// Validate a manifest value that is used directly as one path component.
fn validate_path_component(
    field: &str,
    sample: &SampleRecord,
    value: &str,
    allow_empty: bool,
) -> Result<()> {
    if value.is_empty() {
        if allow_empty {
            return Ok(());
        }
        bail!("sample {}: {} must not be empty", sample.sample_id, field);
    }
    if value == "." || value == ".." {
        bail!(
            "sample {}: {} must not be '.' or '..' (got {:?})",
            sample.sample_id,
            field,
            value
        );
    }
    if value.contains('/') || value.contains('\\') || value.contains(':') || value.contains('\0') {
        bail!(
            "sample {}: {} must be a single safe path component without separators, ':' or NUL (got {:?})",
            sample.sample_id,
            field,
            value
        );
    }
    Ok(())
}

/// Validate a manifest value that is sanitized before it enters a path.
fn validate_sanitized_component(
    field: &str,
    sample: &SampleRecord,
    value: &str,
    allow_empty: bool,
) -> Result<()> {
    let sanitized = sanitize_component(value);
    validate_path_component(field, sample, &sanitized, allow_empty)
}

/// Validate that a features template (or expanded path) stays relative and
/// cannot escape `features_root` on either Unix or Windows.
fn validate_relative_path(description: &str, value: &str) -> Result<()> {
    if value.is_empty() {
        bail!("{description} must not be empty");
    }
    if value.contains('\0') {
        bail!("{description} must not contain NUL");
    }
    if value.contains('\\') {
        bail!("{description} must use '/' separators; '\\' is not allowed");
    }
    let bytes = value.as_bytes();
    if bytes.first() == Some(&b'/') {
        bail!("{description} must be relative to features_root");
    }
    if bytes.len() >= 2 && bytes[0].is_ascii_alphabetic() && bytes[1] == b':' {
        bail!("{description} must not be a drive-absolute path");
    }
    for component in Path::new(value).components() {
        match component {
            Component::Normal(_) | Component::CurDir => {}
            Component::ParentDir => {
                bail!("{description} must not contain '..': {value}");
            }
            Component::RootDir | Component::Prefix(_) => {
                bail!("{description} must be relative to features_root: {value}");
            }
        }
    }
    Ok(())
}

fn validate_sample_paths(sample: &SampleRecord) -> Result<()> {
    validate_path_component("polarity", sample, &sample.polarity, false)?;
    validate_path_component("normalized_id", sample, &sample.normalized_id, false)?;
    validate_sanitized_component("sample_id", sample, &sample.sample_id, false)?;
    validate_sanitized_component("role", sample, &sample.role, true)?;
    validate_sanitized_component("group", sample, &sample.group, true)?;
    Ok(())
}

fn ensure_within(root: &Path, path: &Path, description: &str) -> Result<()> {
    if path.starts_with(root) {
        return Ok(());
    }
    bail!(
        "{description} escapes {}: {}",
        root.display(),
        path.display()
    )
}

/// Validate every selected sample before any output directory is created or
/// worker starts. This rejects path traversal, symlink escapes that can be
/// checked now, and two samples that would write the same output files.
fn preflight_samples(
    selected: &[SampleRecord],
    features_template: &str,
    features_root: &Path,
) -> Result<()> {
    validate_relative_path("features_template", features_template)?;
    let mut outputs: HashMap<(String, String), String> = HashMap::new();
    for sample in selected {
        validate_sample_paths(sample)?;
        let rel = expand_features_template(features_template, sample);
        validate_relative_path(
            &format!("features path for sample {}", sample.sample_id),
            &rel,
        )?;
        let feature_path = features_root.join(&rel);
        ensure_within(features_root, &feature_path, "feature path")?;
        match std::fs::canonicalize(&feature_path) {
            Ok(resolved) => ensure_within(features_root, &resolved, "resolved feature path")?,
            Err(error) if error.kind() == ErrorKind::NotFound => {}
            Err(error) => {
                return Err(error).with_context(|| {
                    format!(
                        "resolving featureXML for sample {}: {}",
                        sample.sample_id,
                        feature_path.display()
                    )
                });
            }
        }
        // Compare case-insensitively: the engine also runs on Windows, where
        // QC_01 and qc_01 would overwrite the same output file.
        let key = (
            sample.polarity.to_lowercase(),
            sample.normalized_id.to_lowercase(),
        );
        if let Some(previous) = outputs.insert(key, sample.sample_id.clone()) {
            bail!(
                "samples {} and {} map to the same output paths (polarity={}, normalized_id={})",
                previous,
                sample.sample_id,
                sample.polarity,
                sample.normalized_id
            );
        }
    }
    Ok(())
}

fn write_json_atomic(path: &Path, value: &impl Serialize) -> Result<()> {
    ensure_parent(path)?;
    let tmp = path.with_extension(format!(
        "{}.tmp",
        path.extension().and_then(|s| s.to_str()).unwrap_or("json")
    ));
    let file = std::fs::File::create(&tmp)?;
    serde_json::to_writer_pretty(file, value)?;
    std::fs::rename(&tmp, path)?;
    Ok(())
}

fn now_iso() -> String {
    Utc::now().to_rfc3339_opts(SecondsFormat::Secs, true)
}

pub fn run_batch(
    manifest_path: &Path,
    manifest: &DatasetManifest,
    opts: &BatchOptions,
) -> Result<BatchSummary> {
    if !opts.features_root.exists() {
        bail!(
            "features root does not exist: {}",
            opts.features_root.display()
        );
    }
    if opts.workers == 0 {
        bail!("workers must be >= 1");
    }
    validate_tolerances(opts.mz_tol_ppm, opts.rt_tol_seconds)?;

    let mut selected: Vec<SampleRecord> = manifest
        .samples
        .iter()
        .filter(|s| opts.polarity == "both" || s.polarity == opts.polarity)
        .filter(|s| {
            opts.sample_ids.is_empty()
                || opts
                    .sample_ids
                    .iter()
                    .any(|id| id == &s.sample_id || id == &s.normalized_id)
        })
        .cloned()
        .collect();
    selected.sort_by(|a, b| a.sample_id.cmp(&b.sample_id));
    if let Some(max) = opts.max_samples {
        selected.truncate(max);
    }
    if selected.is_empty() {
        bail!("no samples selected from manifest");
    }

    let features_root = std::fs::canonicalize(&opts.features_root)
        .with_context(|| format!("resolving features root {}", opts.features_root.display()))?;
    preflight_samples(&selected, &opts.features_template, &features_root)?;

    if opts.out_dir.exists() && std::fs::read_dir(&opts.out_dir)?.next().is_some() {
        bail!(
            "output directory exists and is not empty: {}",
            opts.out_dir.display()
        );
    }
    std::fs::create_dir_all(&opts.out_dir)?;
    let out_dir = std::fs::canonicalize(&opts.out_dir)
        .with_context(|| format!("resolving output directory {}", opts.out_dir.display()))?;
    let assignments_root = out_dir.join("assignments");
    let summaries_root = out_dir.join("summaries");
    std::fs::create_dir_all(&assignments_root)?;
    std::fs::create_dir_all(&summaries_root)?;

    let started_at = now_iso();
    let timer = Instant::now();
    let mut summary = BatchSummary {
        status: "running".to_string(),
        dataset_id: manifest.dataset_id.clone(),
        started_at: started_at.clone(),
        finished_at: None,
        elapsed_seconds: None,
        features_root: opts.features_root.display().to_string(),
        features_template: opts.features_template.clone(),
        out_dir: opts.out_dir.display().to_string(),
        workers: opts.workers,
        mz_tol_ppm: opts.mz_tol_ppm,
        rt_tol_seconds: opts.rt_tol_seconds,
        only_best: opts.only_best,
        ignore_charge: opts.ignore_charge,
        write_parquet: opts.write_parquet,
        engine_version: crate::ENGINE_VERSION.to_string(),
        total: selected.len(),
        succeeded: 0,
        failed: 0,
        totals: Aggregate::default(),
        by_polarity: Vec::new(),
        by_role: Vec::new(),
        by_group: Vec::new(),
        samples: Vec::new(),
        notes: Vec::new(),
    };
    let status_path = out_dir.join("batch-status.json");
    write_json_atomic(&status_path, &summary)?;
    std::fs::write(out_dir.join("STATUS"), "running\n")?;

    let pool = rayon::ThreadPoolBuilder::new()
        .num_threads(opts.workers)
        .build()
        .context("building worker pool")?;
    let results: Vec<SampleResult> = pool.install(|| {
        selected
            .par_iter()
            .map(|sample| {
                process_sample(
                    sample,
                    opts,
                    &features_root,
                    &assignments_root,
                    &summaries_root,
                )
            })
            .collect()
    });
    let mut results = results;
    results.sort_by(|a, b| a.sample_id.cmp(&b.sample_id));

    for r in &results {
        if r.status == "succeeded" {
            summary.succeeded += 1;
            summary.totals.add(&AssociateSummary {
                sample_id: r.sample_id.clone(),
                feature_count: r.feature_count,
                ms1_count: r.ms1_count,
                ms2_count: r.ms2_count,
                ms2_with_selected_ion: r.ms2_with_selected_ion,
                ms2_with_any_precursor: r.ms2_with_any_precursor,
                ms2_assigned: r.ms2_assigned,
                unique: r.unique,
                shared_best_owner: r.shared_best_owner,
                ambiguous: r.ambiguous,
                no_feature: r.no_feature,
                no_precursor: r.no_precursor,
                mz_tol_ppm: opts.mz_tol_ppm,
                rt_tol_seconds: opts.rt_tol_seconds,
                engine_version: crate::ENGINE_VERSION.to_string(),
                notes: Vec::new(),
            });
        } else {
            summary.failed += 1;
        }
    }
    summary.totals.finish();
    summary.by_polarity = breakdown(&results, |r| r.polarity.clone());
    summary.by_role = breakdown(&results, |r| r.role.clone());
    summary.by_group = breakdown(&results, |r| r.group.clone());
    summary.samples = results;
    summary.status = if summary.failed == 0 {
        "succeeded".to_string()
    } else {
        "succeeded_with_failures".to_string()
    };
    summary.finished_at = Some(now_iso());
    summary.elapsed_seconds = Some(round3(timer.elapsed().as_secs_f64()));
    summary.notes = vec![
        "Per-sample, scan-level MS1-MS2 association; no MGF involved.".to_string(),
        "Each sample was processed independently from its own mzML and featureXML.".to_string(),
        "Failed samples are retained in the summary with their error; successful samples are not affected.".to_string(),
        "ambiguous means multiple candidate features have equal best scores; review before using as evidence.".to_string(),
        "No cross-sample feature alignment and no identity/FDR claim is made here.".to_string(),
    ];

    write_json_atomic(&status_path, &summary)?;
    write_json_atomic(&out_dir.join("batch-summary.json"), &summary)?;
    write_summary_csv(&out_dir.join("batch-summary-samples.csv"), &summary.samples)?;
    std::fs::write(out_dir.join("STATUS"), format!("{}\n", summary.status))?;
    let _ = manifest_path;
    Ok(summary)
}

fn process_sample(
    sample: &SampleRecord,
    opts: &BatchOptions,
    features_root: &Path,
    assignments_root: &Path,
    summaries_root: &Path,
) -> SampleResult {
    let timer = Instant::now();
    let rel = expand_features_template(&opts.features_template, sample);
    let unresolved_features_path = features_root.join(&rel);
    let mzml_path = PathBuf::from(&sample.mzml_path);

    let result = (|| -> Result<(AssociateSummary, PathBuf, Option<PathBuf>, PathBuf)> {
        // Re-check containment on the resolved file to close the symlink gap
        // between preflight and reading.
        let features_path =
            std::fs::canonicalize(&unresolved_features_path).with_context(|| {
                format!(
                    "resolving featureXML {}",
                    unresolved_features_path.display()
                )
            })?;
        ensure_within(features_root, &features_path, "resolved feature path")?;
        let features = read_featurexml(&features_path)
            .with_context(|| format!("reading featureXML {}", features_path.display()))?;
        let mzml = read_ms2(&mzml_path)
            .with_context(|| format!("reading mzML {}", mzml_path.display()))?;
        let associate_opts = AssociateOptions {
            sample_id: sample.sample_id.clone(),
            mz_tol_ppm: opts.mz_tol_ppm,
            rt_tol_seconds: opts.rt_tol_seconds,
            only_best: opts.only_best,
            ignore_charge: opts.ignore_charge,
        };
        let (rows, summary) = associate(
            &features,
            &mzml.ms2,
            mzml.ms1_count,
            mzml.ms2_with_selected_ion,
            mzml.ms2_with_any_precursor,
            &associate_opts,
        )
        .with_context(|| format!("associating sample {}", sample.sample_id))?;

        let csv_path = assignments_root
            .join(&sample.polarity)
            .join(format!("{}.assignments.csv", sample.normalized_id));
        write_rows_csv(&csv_path, &rows)?;
        let parquet_path = if opts.write_parquet {
            let path = assignments_root
                .join(&sample.polarity)
                .join(format!("{}.assignments.parquet", sample.normalized_id));
            write_rows_parquet(&path, &rows)?;
            Some(path)
        } else {
            None
        };
        let summary_path = summaries_root
            .join(&sample.polarity)
            .join(format!("{}.summary.json", sample.normalized_id));
        write_summary_json(&summary_path, &summary)?;
        Ok((summary, csv_path, parquet_path, summary_path))
    })();

    match result {
        Ok((summary, csv_path, parquet_path, summary_path)) => SampleResult {
            sample_id: sample.sample_id.clone(),
            polarity: sample.polarity.clone(),
            role: sample.role.clone(),
            group: sample.group.clone(),
            normalized_id: sample.normalized_id.clone(),
            status: "succeeded".to_string(),
            error: None,
            features_path: unresolved_features_path.display().to_string(),
            mzml_path: sample.mzml_path.clone(),
            assignment_csv: Some(csv_path.display().to_string()),
            assignment_parquet: parquet_path.map(|p| p.display().to_string()),
            summary_json: Some(summary_path.display().to_string()),
            feature_count: summary.feature_count,
            ms1_count: summary.ms1_count,
            ms2_count: summary.ms2_count,
            ms2_with_selected_ion: summary.ms2_with_selected_ion,
            ms2_with_any_precursor: summary.ms2_with_any_precursor,
            ms2_assigned: summary.ms2_assigned,
            unique: summary.unique,
            shared_best_owner: summary.shared_best_owner,
            ambiguous: summary.ambiguous,
            no_feature: summary.no_feature,
            no_precursor: summary.no_precursor,
            assignment_rate: rate(summary.ms2_assigned, summary.ms2_count),
            no_feature_rate: rate(summary.no_feature, summary.ms2_count),
            elapsed_seconds: round3(timer.elapsed().as_secs_f64()),
        },
        Err(error) => SampleResult::failed(
            sample,
            unresolved_features_path,
            format!("{error:#}"),
            timer.elapsed().as_secs_f64(),
        ),
    }
}

fn breakdown(results: &[SampleResult], key_fn: impl Fn(&SampleResult) -> String) -> Vec<Breakdown> {
    let mut map: BTreeMap<String, Breakdown> = BTreeMap::new();
    for r in results {
        let key = key_fn(r);
        map.entry(key.clone())
            .or_insert_with(|| Breakdown::new(key))
            .add(r);
    }
    let mut values: Vec<Breakdown> = map.into_values().collect();
    for value in &mut values {
        value.finish();
    }
    values
}

fn write_summary_csv(path: &Path, samples: &[SampleResult]) -> Result<()> {
    ensure_parent(path)?;
    let mut writer = csv::Writer::from_path(path)?;
    writer.write_record([
        "sample_id",
        "polarity",
        "role",
        "group",
        "status",
        "feature_count",
        "ms1_count",
        "ms2_count",
        "ms2_with_selected_ion",
        "ms2_with_any_precursor",
        "ms2_assigned",
        "unique",
        "shared_best_owner",
        "ambiguous",
        "no_feature",
        "no_precursor",
        "assignment_rate",
        "no_feature_rate",
        "elapsed_seconds",
        "error",
    ])?;
    for s in samples {
        writer.write_record([
            s.sample_id.clone(),
            s.polarity.clone(),
            s.role.clone(),
            s.group.clone(),
            s.status.clone(),
            s.feature_count.to_string(),
            s.ms1_count.to_string(),
            s.ms2_count.to_string(),
            s.ms2_with_selected_ion.to_string(),
            s.ms2_with_any_precursor.to_string(),
            s.ms2_assigned.to_string(),
            s.unique.to_string(),
            s.shared_best_owner.to_string(),
            s.ambiguous.to_string(),
            s.no_feature.to_string(),
            s.no_precursor.to_string(),
            format!("{:.6}", s.assignment_rate),
            format!("{:.6}", s.no_feature_rate),
            format!("{:.3}", s.elapsed_seconds),
            s.error.clone().unwrap_or_default(),
        ])?;
    }
    writer.flush()?;
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;

    fn sample() -> SampleRecord {
        SampleRecord {
            sample_id: "neg:QC_01".to_string(),
            polarity: "neg".to_string(),
            role: "qc".to_string(),
            group: "QC".to_string(),
            normalized_id: "QC_01".to_string(),
            mzml_path: "QC_01.mzML".to_string(),
            mzml_rel: "neg/QC_01.mzML".to_string(),
        }
    }

    #[test]
    fn expands_default_template() {
        let path =
            expand_features_template("{polarity}/features/{normalized_id}.featureXML", &sample());
        assert_eq!(path, "neg/features/QC_01.featureXML");
    }

    #[test]
    fn sanitizes_sample_id() {
        let path = expand_features_template("{sample_id}.featureXML", &sample());
        assert_eq!(path, "neg_QC_01.featureXML");
    }

    fn test_dir(name: &str) -> PathBuf {
        let dir = Path::new(env!("CARGO_MANIFEST_DIR"))
            .join("target/test-tmp")
            .join(format!("{name}-{}", std::process::id()));
        std::fs::create_dir_all(&dir).unwrap();
        dir
    }

    #[test]
    fn rejects_unsafe_manifest_path_fields() {
        for (field, value) in [
            ("polarity", "../neg"),
            ("polarity", "..\\neg"),
            ("polarity", "/neg"),
            ("polarity", "C:neg"),
            ("normalized_id", "../QC_01"),
            ("normalized_id", ".."),
            ("normalized_id", "a/b"),
            ("normalized_id", "a\\b"),
        ] {
            let mut s = sample();
            match field {
                "polarity" => s.polarity = value.to_string(),
                "normalized_id" => s.normalized_id = value.to_string(),
                _ => unreachable!(),
            }
            assert!(
                validate_sample_paths(&s).is_err(),
                "{field}={value:?} should be rejected"
            );
        }
        let mut s = sample();
        s.sample_id = "..".to_string();
        assert!(validate_sample_paths(&s).is_err());
        assert!(validate_sample_paths(&sample()).is_ok());
    }

    #[test]
    fn rejects_unsafe_templates_and_accepts_default() {
        assert!(
            validate_relative_path(
                "features_template",
                "{polarity}/features/{normalized_id}.featureXML"
            )
            .is_ok()
        );
        for template in [
            "",
            "/abs/path.featureXML",
            "C:/abs/path.featureXML",
            "..\\escape.featureXML",
            "../escape.featureXML",
            "a/../../escape.featureXML",
            "\\\\server\\share\\x.featureXML",
        ] {
            assert!(
                validate_relative_path("features_template", template).is_err(),
                "{template:?} should be rejected"
            );
        }
    }

    #[test]
    fn preflight_rejects_duplicate_output_paths() {
        let root = test_dir("preflight-duplicates");
        let mut a = sample();
        a.sample_id = "neg:A".to_string();
        let mut b = sample();
        b.sample_id = "neg:B".to_string();
        b.normalized_id = "qc_01".to_string();
        let err = preflight_samples(
            &[a, b],
            "{polarity}/features/{normalized_id}.featureXML",
            &root,
        )
        .unwrap_err();
        assert!(err.to_string().contains("same output paths"), "{err:#}");
    }

    #[cfg(unix)]
    #[test]
    fn preflight_rejects_symlink_escape() {
        let root = test_dir("preflight-symlink-root");
        let outside = test_dir("preflight-symlink-outside");
        let outside_file = outside.join("escape.featureXML");
        std::fs::write(
            &outside_file,
            "<featureMap><featureList><feature id='x'><position dim='0'>1</position><position dim='1'>2</position></feature></featureList></featureMap>",
        )
        .unwrap();
        let link = root.join("escape.featureXML");
        let _ = std::fs::remove_file(&link);
        std::os::unix::fs::symlink(&outside_file, &link).unwrap();
        let mut s = sample();
        s.normalized_id = "escape".to_string();
        let err = preflight_samples(&[s], "{normalized_id}.featureXML", &root).unwrap_err();
        assert!(
            format!("{err:#}").contains("escapes"),
            "expected containment error, got {err:#}"
        );
        let _ = std::fs::remove_file(&link);
    }

    #[test]
    fn aggregate_rates() {
        let mut agg = Aggregate::default();
        agg.add(&AssociateSummary {
            sample_id: "s".to_string(),
            feature_count: 10,
            ms1_count: 1,
            ms2_count: 4,
            ms2_with_selected_ion: 4,
            ms2_with_any_precursor: 4,
            ms2_assigned: 3,
            unique: 1,
            shared_best_owner: 2,
            ambiguous: 0,
            no_feature: 1,
            no_precursor: 0,
            mz_tol_ppm: 10.0,
            rt_tol_seconds: 30.0,
            engine_version: "x".to_string(),
            notes: vec![],
        });
        agg.finish();
        assert_eq!(agg.ms2_assigned, 3);
        assert_eq!(agg.no_feature, 1);
        assert!((agg.assignment_rate - 0.75).abs() < 1e-9);
        assert!((agg.no_feature_rate - 0.25).abs() < 1e-9);
    }
}
