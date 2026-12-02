use anyhow::{Result, bail};
use serde::{Deserialize, Serialize};

use crate::features::Feature;
use crate::mzml::Ms2Record;

/// Validate association tolerances shared by the CLI, batch runner and tests.
///
/// The m/z tolerance must be a finite value greater than zero. The RT tolerance
/// may be zero, which means exact RT match; negative or non-finite values are
/// rejected.
pub fn validate_tolerances(mz_tol_ppm: f64, rt_tol_seconds: f64) -> Result<()> {
    if !mz_tol_ppm.is_finite() || mz_tol_ppm <= 0.0 {
        bail!("mz_tol_ppm must be a finite value > 0 (got {mz_tol_ppm})");
    }
    if !rt_tol_seconds.is_finite() || rt_tol_seconds < 0.0 {
        bail!("rt_tol_seconds must be a finite value >= 0 (got {rt_tol_seconds})");
    }
    Ok(())
}

#[derive(Debug, Clone)]
pub struct AssociateOptions {
    pub sample_id: String,
    pub mz_tol_ppm: f64,
    pub rt_tol_seconds: f64,
    pub only_best: bool,
    pub ignore_charge: bool,
}

impl Default for AssociateOptions {
    fn default() -> Self {
        Self {
            sample_id: "sample".to_string(),
            mz_tol_ppm: 10.0,
            rt_tol_seconds: 30.0,
            only_best: false,
            ignore_charge: false,
        }
    }
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct AssignmentRow {
    pub sample_id: String,
    pub ms2_id: String,
    pub ms2_scan_index: usize,
    pub ms2_rt_seconds: f64,
    pub precursor_mz: Option<f64>,
    pub precursor_charge: Option<i32>,
    pub precursor_source: String,
    pub isolation_lower: Option<f64>,
    pub isolation_upper: Option<f64>,
    pub isolation_target: Option<f64>,
    pub feature_id: Option<String>,
    pub feature_mz: Option<f64>,
    pub feature_rt_seconds: Option<f64>,
    pub feature_intensity: Option<f64>,
    pub feature_charge: Option<i32>,
    pub mz_error_ppm: Option<f64>,
    pub rt_error_seconds: Option<f64>,
    pub assignment_score: Option<f64>,
    pub candidate_rank: usize,
    pub candidate_count: usize,
    pub best_owner: bool,
    pub assignment_quality: String,
    pub charge_match: Option<bool>,
    pub mz_tol_ppm: f64,
    pub rt_tol_seconds: f64,
    pub engine_version: String,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct AssociateSummary {
    pub sample_id: String,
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
    pub mz_tol_ppm: f64,
    pub rt_tol_seconds: f64,
    pub engine_version: String,
    pub notes: Vec<String>,
}

#[derive(Debug, Clone)]
struct Candidate {
    feature_index: usize,
    mz_error_ppm: f64,
    rt_error_seconds: f64,
    score: f64,
    charge_match: Option<bool>,
}

pub fn associate(
    features: &[Feature],
    ms2: &[Ms2Record],
    ms1_count: usize,
    ms2_with_selected_ion: usize,
    ms2_with_any_precursor: usize,
    opts: &AssociateOptions,
) -> Result<(Vec<AssignmentRow>, AssociateSummary)> {
    validate_tolerances(opts.mz_tol_ppm, opts.rt_tol_seconds)?;

    let mut sorted: Vec<usize> = (0..features.len()).collect();
    sorted.sort_by(|&a, &b| features[a].mz.total_cmp(&features[b].mz));

    let version = env!("CARGO_PKG_VERSION").to_string();
    let mut rows = Vec::new();
    let mut unique = 0usize;
    let mut shared_best_owner = 0usize;
    let mut ambiguous = 0usize;
    let mut no_feature = 0usize;
    let mut no_precursor = 0usize;
    let mut ms2_assigned = 0usize;

    for record in ms2 {
        let ms2_id = format!("{}|scan={}", opts.sample_id, record.scan_index);
        let Some(precursor_mz) = record.precursor_mz else {
            no_precursor += 1;
            rows.push(base_row(
                &opts.sample_id,
                &ms2_id,
                record,
                None,
                0,
                0,
                false,
                "no_precursor",
                None,
                opts,
                &version,
            ));
            continue;
        };

        let tol = precursor_mz * opts.mz_tol_ppm * 1e-6;
        let lo = sorted.partition_point(|&i| features[i].mz < precursor_mz - tol);
        let hi = sorted.partition_point(|&i| features[i].mz <= precursor_mz + tol);
        let mut candidates: Vec<Candidate> = Vec::new();

        for &i in &sorted[lo..hi] {
            let f = &features[i];
            let mz_error_ppm = (f.mz - precursor_mz).abs() * 1e6 / precursor_mz;
            if mz_error_ppm > opts.mz_tol_ppm {
                continue;
            }
            let rt_error_seconds = (f.rt_seconds - record.rt_seconds).abs();
            if rt_error_seconds > opts.rt_tol_seconds {
                continue;
            }
            let charge_match = match (record.precursor_charge, f.charge) {
                (Some(pc), fc) if fc != 0 => Some(pc == fc),
                _ => None,
            };
            if !opts.ignore_charge && charge_match == Some(false) {
                continue;
            }
            let mz_term = (mz_error_ppm / opts.mz_tol_ppm).powi(2);
            // rt_tol_seconds == 0 means exact RT match. The RT filter above
            // already excludes any non-zero RT error, so the RT penalty is 0
            // instead of 0/0 = NaN.
            let rt_term = if opts.rt_tol_seconds > 0.0 {
                (rt_error_seconds / opts.rt_tol_seconds).powi(2)
            } else {
                0.0
            };
            let score = mz_term + rt_term;
            candidates.push(Candidate {
                feature_index: i,
                mz_error_ppm,
                rt_error_seconds,
                score,
                charge_match,
            });
        }

        if candidates.is_empty() {
            no_feature += 1;
            rows.push(base_row(
                &opts.sample_id,
                &ms2_id,
                record,
                Some(precursor_mz),
                0,
                0,
                false,
                "no_feature",
                None,
                opts,
                &version,
            ));
            continue;
        }

        candidates.sort_by(|a, b| a.score.total_cmp(&b.score));
        let candidate_count = candidates.len();
        let best_score = candidates[0].score;
        let tie_count = candidates
            .iter()
            .filter(|c| (c.score - best_score).abs() <= 1e-9)
            .count();

        // ms2_assigned means "exactly one best_owner", so ambiguous scans are
        // counted separately and never inflate the assigned total.
        if candidate_count == 1 {
            unique += 1;
            ms2_assigned += 1;
        } else if tie_count > 1 {
            ambiguous += 1;
        } else {
            shared_best_owner += 1;
            ms2_assigned += 1;
        }

        for (rank0, candidate) in candidates.iter().enumerate() {
            if opts.only_best && rank0 > 0 {
                break;
            }
            let rank = rank0 + 1;
            let (best_owner, quality) = if tie_count > 1 {
                if rank <= tie_count {
                    (false, "ambiguous")
                } else {
                    (false, "shared_non_owner")
                }
            } else if rank == 1 {
                (
                    true,
                    if candidate_count == 1 {
                        "unique"
                    } else {
                        "shared_best_owner"
                    },
                )
            } else {
                (false, "shared_non_owner")
            };
            let f = &features[candidate.feature_index];
            rows.push(AssignmentRow {
                sample_id: opts.sample_id.clone(),
                ms2_id: ms2_id.clone(),
                ms2_scan_index: record.scan_index,
                ms2_rt_seconds: record.rt_seconds,
                precursor_mz: Some(precursor_mz),
                precursor_charge: record.precursor_charge,
                precursor_source: record.precursor_source.clone(),
                isolation_lower: record.isolation_lower,
                isolation_upper: record.isolation_upper,
                isolation_target: record.isolation_target,
                feature_id: Some(f.id.clone()),
                feature_mz: Some(f.mz),
                feature_rt_seconds: Some(f.rt_seconds),
                feature_intensity: Some(f.intensity),
                feature_charge: Some(f.charge),
                mz_error_ppm: Some(candidate.mz_error_ppm),
                rt_error_seconds: Some(candidate.rt_error_seconds),
                assignment_score: Some(candidate.score),
                candidate_rank: rank,
                candidate_count,
                best_owner,
                assignment_quality: quality.to_string(),
                charge_match: candidate.charge_match,
                mz_tol_ppm: opts.mz_tol_ppm,
                rt_tol_seconds: opts.rt_tol_seconds,
                engine_version: version.clone(),
            });
        }
    }

    let summary = AssociateSummary {
        sample_id: opts.sample_id.clone(),
        feature_count: features.len(),
        ms1_count,
        ms2_count: ms2.len(),
        ms2_with_selected_ion,
        ms2_with_any_precursor,
        ms2_assigned,
        unique,
        shared_best_owner,
        ambiguous,
        no_feature,
        no_precursor,
        mz_tol_ppm: opts.mz_tol_ppm,
        rt_tol_seconds: opts.rt_tol_seconds,
        engine_version: version,
        notes: vec![
            "Per-sample, scan-level MS1-MS2 association; no MGF involved.".to_string(),
            "A feature may own multiple MS2 scans from its elution profile; an MS2 scan has at most one best-owner feature.".to_string(),
            "ambiguous means multiple candidate features have equal best scores; review before using as evidence.".to_string(),
            "Charge mismatch is skipped when both precursor and feature charges are known, unless --ignore-charge is set.".to_string(),
        ],
    };
    Ok((rows, summary))
}

#[allow(clippy::too_many_arguments)]
fn base_row(
    sample_id: &str,
    ms2_id: &str,
    record: &Ms2Record,
    precursor_mz: Option<f64>,
    candidate_count: usize,
    candidate_rank: usize,
    best_owner: bool,
    quality: &str,
    score: Option<f64>,
    opts: &AssociateOptions,
    version: &str,
) -> AssignmentRow {
    AssignmentRow {
        sample_id: sample_id.to_string(),
        ms2_id: ms2_id.to_string(),
        ms2_scan_index: record.scan_index,
        ms2_rt_seconds: record.rt_seconds,
        precursor_mz,
        precursor_charge: record.precursor_charge,
        precursor_source: record.precursor_source.clone(),
        isolation_lower: record.isolation_lower,
        isolation_upper: record.isolation_upper,
        isolation_target: record.isolation_target,
        feature_id: None,
        feature_mz: None,
        feature_rt_seconds: None,
        feature_intensity: None,
        feature_charge: None,
        mz_error_ppm: None,
        rt_error_seconds: None,
        assignment_score: score,
        candidate_rank,
        candidate_count,
        best_owner,
        assignment_quality: quality.to_string(),
        charge_match: None,
        mz_tol_ppm: opts.mz_tol_ppm,
        rt_tol_seconds: opts.rt_tol_seconds,
        engine_version: version.to_string(),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn feature(id: &str, mz: f64, rt: f64, charge: i32) -> Feature {
        Feature {
            id: id.to_string(),
            mz,
            rt_seconds: rt,
            intensity: 1.0,
            charge,
        }
    }

    fn ms2(scan: usize, mz: f64, rt: f64, charge: Option<i32>) -> Ms2Record {
        Ms2Record {
            scan_index: scan,
            spectrum_id: format!("scan={scan}"),
            rt_seconds: rt,
            precursor_mz: Some(mz),
            precursor_charge: charge,
            precursor_source: "selected_ion".to_string(),
            isolation_lower: Some(mz - 1.0),
            isolation_upper: Some(mz + 1.0),
            isolation_target: Some(mz),
        }
    }

    #[test]
    fn unique_assignment() {
        let features = vec![feature("F1", 300.0, 100.0, 1)];
        let records = vec![ms2(1, 300.001, 101.0, Some(1))];
        let opts = AssociateOptions::default();
        let (rows, s) = associate(&features, &records, 10, 1, 1, &opts).unwrap();
        assert_eq!(s.unique, 1);
        assert_eq!(rows.len(), 1);
        assert_eq!(rows[0].assignment_quality, "unique");
        assert!(rows[0].best_owner);
    }

    #[test]
    fn shared_and_no_feature() {
        let features = vec![
            feature("F1", 300.0, 100.0, 0),
            feature("F2", 300.001, 101.0, 0),
        ];
        let records = vec![ms2(1, 300.0002, 100.2, None), ms2(2, 500.0, 100.0, None)];
        let opts = AssociateOptions::default();
        let (rows, s) = associate(&features, &records, 10, 2, 2, &opts).unwrap();
        assert_eq!(s.shared_best_owner, 1);
        assert_eq!(s.no_feature, 1);
        assert_eq!(rows.len(), 3); // two candidates + one no_feature
        assert!(
            rows.iter()
                .any(|r| r.assignment_quality == "shared_best_owner")
        );
        assert!(
            rows.iter()
                .any(|r| r.assignment_quality == "shared_non_owner")
        );
    }

    #[test]
    fn ambiguous_tie() {
        let features = vec![
            feature("F1", 300.0, 100.0, 0),
            feature("F2", 300.0, 100.0, 0),
        ];
        let records = vec![ms2(1, 300.0, 100.0, None)];
        let opts = AssociateOptions::default();
        let (rows, s) = associate(&features, &records, 10, 1, 1, &opts).unwrap();
        assert_eq!(s.ambiguous, 1);
        assert_eq!(s.ms2_assigned, 0);
        assert_eq!(rows.len(), 2);
        assert!(rows.iter().all(|r| r.assignment_quality == "ambiguous"));
        assert!(rows.iter().all(|r| !r.best_owner));
    }

    #[test]
    fn zero_rt_tolerance_tie_is_finite_and_ambiguous() {
        let features = vec![
            feature("F1", 300.0, 100.0, 0),
            feature("F2", 300.0, 100.0, 0),
        ];
        let records = vec![ms2(1, 300.0, 100.0, None)];
        let opts = AssociateOptions {
            rt_tol_seconds: 0.0,
            ..AssociateOptions::default()
        };
        let (rows, s) = associate(&features, &records, 10, 1, 1, &opts).unwrap();
        assert_eq!(s.ambiguous, 1);
        assert_eq!(s.ms2_assigned, 0);
        assert_eq!(s.unique, 0);
        assert_eq!(s.shared_best_owner, 0);
        assert_eq!(rows.len(), 2);
        assert!(rows.iter().all(|r| !r.best_owner));
        assert!(
            rows.iter()
                .all(|r| r.assignment_score.is_some_and(f64::is_finite))
        );
    }

    #[test]
    fn zero_rt_tolerance_requires_exact_rt() {
        let features = vec![feature("F1", 300.0, 100.0001, 0)];
        let records = vec![ms2(1, 300.0, 100.0, None)];
        let opts = AssociateOptions {
            rt_tol_seconds: 0.0,
            ..AssociateOptions::default()
        };
        let (_, s) = associate(&features, &records, 10, 1, 1, &opts).unwrap();
        assert_eq!(s.no_feature, 1);
        assert_eq!(s.ms2_assigned, 0);
    }

    #[test]
    fn only_best_does_not_change_scan_counts() {
        let features = vec![
            feature("F1", 300.0, 100.0, 0),
            feature("F2", 300.0, 100.0, 0),
        ];
        let records = vec![ms2(1, 300.0, 100.0, None)];
        let opts = AssociateOptions {
            only_best: true,
            ..AssociateOptions::default()
        };
        let (rows, s) = associate(&features, &records, 10, 1, 1, &opts).unwrap();
        assert_eq!(s.ambiguous, 1);
        assert_eq!(s.ms2_assigned, 0);
        assert_eq!(rows.len(), 1);
        assert!(!rows[0].best_owner);
        assert_eq!(rows[0].candidate_count, 2);
    }

    #[test]
    fn invalid_tolerances_are_rejected() {
        for (mz, rt) in [
            (0.0, 30.0),
            (-1.0, 30.0),
            (f64::NAN, 30.0),
            (f64::INFINITY, 30.0),
            (10.0, -1.0),
            (10.0, f64::NAN),
            (10.0, f64::INFINITY),
        ] {
            assert!(
                validate_tolerances(mz, rt).is_err(),
                "expected rejection for mz={mz}, rt={rt}"
            );
        }
        assert!(validate_tolerances(10.0, 0.0).is_ok());
    }

    #[test]
    fn summary_counts_partition_ms2_scans() {
        let features = vec![
            feature("F1", 300.0, 100.0, 0),
            feature("F2", 300.0, 100.0, 0),
        ];
        let records = vec![
            ms2(1, 300.0, 100.0, None), // ambiguous
            ms2(2, 500.0, 100.0, None), // no_feature
        ];
        let opts = AssociateOptions::default();
        let (_, s) = associate(&features, &records, 10, 2, 1, &opts).unwrap();
        assert_eq!(
            s.ms2_count,
            s.ms2_assigned + s.ambiguous + s.no_feature + s.no_precursor
        );
        assert_eq!(s.ms2_assigned, s.unique + s.shared_best_owner);
    }
}
