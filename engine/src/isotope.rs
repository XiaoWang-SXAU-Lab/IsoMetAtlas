//! Isotope recognition and light/heavy candidate pairing.
//!
//! This module consumes an OpenMS `TextExporter` consensus table. It does not
//! modify the source feature table; it emits annotations and candidate pairs
//! with enough evidence for a later MS2 mirror check.

use std::collections::{HashMap, HashSet};
use std::fs::File;
use std::io::{BufRead, BufReader};
use std::path::Path;

use anyhow::{Context, Result, bail};
use serde::Serialize;

/// Exact mass difference between 12C and 13C (Da).
pub const CARBON13_MASS_SHIFT: f64 = 1.00335483507;

#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash, Serialize)]
#[serde(rename_all = "lowercase")]
pub enum SampleGroup {
    C12,
    C13,
    Qc,
    Is,
    Blank,
    Other,
}

impl SampleGroup {
    pub fn from_filename(filename: &str) -> Self {
        let name = filename.to_ascii_lowercase();
        if name.contains("c12") {
            Self::C12
        } else if name.contains("c13") {
            Self::C13
        } else if name.contains("qc") {
            Self::Qc
        } else if name.contains("isneg") || name.contains("ispos") || name.contains("/is") {
            Self::Is
        } else if name.contains("bk") || name.contains("blank") {
            Self::Blank
        } else {
            Self::Other
        }
    }

    pub fn label(self) -> &'static str {
        match self {
            Self::C12 => "C12",
            Self::C13 => "C13",
            Self::Qc => "QC",
            Self::Is => "IS",
            Self::Blank => "BLANK",
            Self::Other => "OTHER",
        }
    }
}

#[derive(Debug, Clone)]
pub struct SampleMeta {
    pub index: usize,
    pub id: String,
    pub filename: String,
    pub group: SampleGroup,
}

#[derive(Debug, Clone)]
pub struct ConsensusFeature {
    pub index: usize,
    pub mz: f64,
    pub rt_seconds: f64,
    pub charge: i32,
    pub intensities: Vec<f64>,
    pub sample_mz: Vec<f64>,
    pub sample_rt_seconds: Vec<f64>,
    pub sample_charge: Vec<i32>,
}

#[derive(Debug, Clone, Default)]
pub struct ConsensusTable {
    pub samples: Vec<SampleMeta>,
    pub features: Vec<ConsensusFeature>,
}

impl ConsensusTable {
    pub fn read(path: &Path) -> Result<Self> {
        let file = File::open(path)
            .with_context(|| format!("opening consensus table {}", path.display()))?;
        let reader = BufReader::new(file);

        let mut header: Option<HashMap<String, usize>> = None;
        let mut samples: Vec<SampleMeta> = Vec::new();
        for line in reader.lines() {
            let line = line?;
            let line = line.trim_end_matches(['\r', '\n']);
            if let Some(rest) = line.strip_prefix("#CONSENSUS\t") {
                let fields: Vec<&str> = rest.split('\t').collect();
                let mut map = HashMap::with_capacity(fields.len());
                for (i, name) in fields.iter().enumerate() {
                    // Both the header and each data row are split after their
                    // leading token ("#CONSENSUS" / "CONSENSUS"), so the
                    // remaining field indexes line up directly.
                    map.insert(name.to_string(), i);
                }
                header = Some(map);
            } else if let Some(rest) = line.strip_prefix("MAP\t") {
                let fields: Vec<&str> = rest.split('\t').collect();
                if fields.len() >= 2 {
                    let Ok(index) = fields[0].parse::<usize>() else {
                        continue;
                    };
                    let filename = fields[1].to_string();
                    samples.push(SampleMeta {
                        index,
                        id: fields[0].to_string(),
                        group: SampleGroup::from_filename(&filename),
                        filename,
                    });
                }
            }
        }
        let header = header.context("consensus table has no #CONSENSUS header")?;
        if samples.is_empty() {
            bail!("consensus table has no MAP sample rows");
        }
        samples.sort_by_key(|s| s.index);

        let file = File::open(path)?;
        let reader = BufReader::new(file);
        let mut features = Vec::new();
        for line in reader.lines() {
            let line = line?;
            let line = line.trim_end_matches(['\r', '\n']);
            let Some(rest) = line.strip_prefix("CONSENSUS\t") else {
                continue;
            };
            let fields: Vec<&str> = rest.split('\t').collect();
            let field = |name: &str| -> Option<&str> {
                header.get(name).and_then(|&i| fields.get(i).copied())
            };
            let Some(mz) = field("mz_cf").and_then(parse_f64) else {
                continue;
            };
            let Some(rt) = field("rt_cf").and_then(parse_f64) else {
                continue;
            };
            if !mz.is_finite() || !rt.is_finite() || mz <= 0.0 || rt < 0.0 {
                continue;
            }
            let charge = field("charge_cf")
                .and_then(parse_f64)
                .map(|v| v.round() as i32)
                .unwrap_or(0);
            let mut intensities = Vec::with_capacity(samples.len());
            let mut sample_mz = Vec::with_capacity(samples.len());
            let mut sample_rt_seconds = Vec::with_capacity(samples.len());
            let mut sample_charge = Vec::with_capacity(samples.len());
            for sample in &samples {
                let intensity_key = format!("intensity_{}", sample.id);
                intensities.push(
                    field(&intensity_key)
                        .and_then(parse_f64)
                        .filter(|v| v.is_finite() && *v > 0.0)
                        .unwrap_or(0.0),
                );
                let mz_key = format!("mz_{}", sample.id);
                sample_mz.push(
                    field(&mz_key)
                        .and_then(parse_f64)
                        .filter(|v| v.is_finite() && *v > 0.0)
                        .unwrap_or(0.0),
                );
                let rt_key = format!("rt_{}", sample.id);
                sample_rt_seconds.push(
                    field(&rt_key)
                        .and_then(parse_f64)
                        .filter(|v| v.is_finite() && *v >= 0.0)
                        .unwrap_or(0.0),
                );
                let charge_key = format!("charge_{}", sample.id);
                sample_charge.push(
                    field(&charge_key)
                        .and_then(parse_f64)
                        .map(|v| v.round() as i32)
                        .unwrap_or(0),
                );
            }
            features.push(ConsensusFeature {
                index: features.len(),
                mz,
                rt_seconds: rt,
                charge,
                intensities,
                sample_mz,
                sample_rt_seconds,
                sample_charge,
            });
        }
        if features.is_empty() {
            bail!("consensus table contains no CONSENSUS data rows");
        }
        Ok(Self { samples, features })
    }

    pub(crate) fn group_positions(&self, group: SampleGroup) -> Vec<usize> {
        self.samples
            .iter()
            .enumerate()
            .filter(|(_, s)| s.group == group)
            .map(|(i, _)| i)
            .collect()
    }

    pub fn group_counts(&self) -> HashMap<String, usize> {
        let mut out = HashMap::new();
        for sample in &self.samples {
            *out.entry(sample.group.label().to_string()).or_insert(0) += 1;
        }
        out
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

/// RT contributes zero when the tolerance is exact-match; the caller has
/// already rejected any non-zero RT error in that case.
fn rt_score(rt_error_seconds: f64, tolerance_seconds: f64) -> f64 {
    if tolerance_seconds == 0.0 {
        0.0
    } else {
        (rt_error_seconds / tolerance_seconds).powi(2)
    }
}

/// Return the magnitude of a signed charge, or None for unknown/out-of-range.
fn charge_magnitude(charge: i32) -> Option<i32> {
    if charge == 0 {
        return None;
    }
    let magnitude = charge.unsigned_abs();
    (magnitude <= i32::MAX as u32).then_some(magnitude as i32)
}

/// Known charges keep their magnitude; unknown charge searches 1..=3.
fn charge_candidates(charge: i32) -> Vec<i32> {
    match charge_magnitude(charge) {
        Some(magnitude) => vec![magnitude],
        None if charge == 0 => vec![1, 2, 3],
        None => Vec::new(),
    }
}

fn charge_compatible(expected: i32, actual: i32) -> bool {
    actual == 0 || charge_magnitude(actual).is_some_and(|magnitude| magnitude == expected)
}

fn presence_fraction(feature: &ConsensusFeature, positions: &[usize]) -> f64 {
    if positions.is_empty() {
        return 0.0;
    }
    let present = positions
        .iter()
        .filter(|&&i| feature.intensities.get(i).copied().unwrap_or(0.0) > 0.0)
        .count();
    present as f64 / positions.len() as f64
}

fn group_median(feature: &ConsensusFeature, positions: &[usize]) -> Option<f64> {
    let mut values: Vec<f64> = positions
        .iter()
        .filter_map(|&i| {
            let v = feature.intensities.get(i).copied().unwrap_or(0.0);
            (v > 0.0).then_some(v)
        })
        .collect();
    if values.is_empty() {
        return None;
    }
    values.sort_by(f64::total_cmp);
    let mid = values.len() / 2;
    if values.len().is_multiple_of(2) {
        Some((values[mid - 1] + values[mid]) / 2.0)
    } else {
        Some(values[mid])
    }
}

fn median_ratio(a: &ConsensusFeature, b: &ConsensusFeature) -> Option<f64> {
    let mut ratios = Vec::new();
    for (x, y) in a.intensities.iter().zip(&b.intensities) {
        if *x > 0.0 && *y > 0.0 {
            ratios.push(y / x);
        }
    }
    if ratios.is_empty() {
        return None;
    }
    ratios.sort_by(f64::total_cmp);
    let mid = ratios.len() / 2;
    if ratios.len().is_multiple_of(2) {
        Some((ratios[mid - 1] + ratios[mid]) / 2.0)
    } else {
        Some(ratios[mid])
    }
}

#[derive(Debug, Clone)]
pub struct IsotopeOptions {
    pub mz_tol_ppm: f64,
    pub rt_tol_seconds: f64,
    pub max_shift: usize,
}

impl Default for IsotopeOptions {
    fn default() -> Self {
        Self {
            mz_tol_ppm: 10.0,
            rt_tol_seconds: 3.0,
            max_shift: 3,
        }
    }
}

#[derive(Debug, Clone, Serialize)]
pub struct IsotopeAnnotation {
    pub feature_index: usize,
    pub mz: f64,
    pub rt_seconds: f64,
    pub charge: i32,
    pub chain_id: usize,
    pub chain_start_index: usize,
    pub isotope_index: usize,
    pub parent_index: Option<usize>,
    pub shift_n: usize,
    pub charge_used: i32,
    pub mass_error_ppm: Option<f64>,
    pub rt_error_seconds: Option<f64>,
    pub intensity_ratio: Option<f64>,
    pub score: Option<f64>,
    pub cooccurrence_samples: usize,
    /// chain_start, coobserved, cross_group_only, no_cooccurrence, or no_signal
    pub relationship_evidence: String,
    pub is_chain_start: bool,
}

#[derive(Debug, Clone, Serialize)]
pub struct IsotopeSummary {
    pub features: usize,
    pub chains: usize,
    pub chain_starts: usize,
    pub isotope_features: usize,
    pub max_chain_length: usize,
}

#[derive(Debug, Clone)]
struct ParentMatch {
    parent: usize,
    shift_n: usize,
    charge_used: i32,
    mass_error_ppm: f64,
    rt_error_seconds: f64,
    intensity_ratio: Option<f64>,
    score: f64,
}

fn cooccurrence_count(table: &ConsensusTable, parent: usize, child: usize) -> usize {
    let Some(parent_feature) = table.features.get(parent) else {
        return 0;
    };
    let Some(child_feature) = table.features.get(child) else {
        return 0;
    };
    parent_feature
        .intensities
        .iter()
        .zip(&child_feature.intensities)
        .filter(|(a, b)| **a > 0.0 && **b > 0.0)
        .count()
}

fn signal_groups(table: &ConsensusTable, feature_index: usize) -> HashSet<SampleGroup> {
    let Some(feature) = table.features.get(feature_index) else {
        return HashSet::new();
    };
    feature
        .intensities
        .iter()
        .enumerate()
        .filter(|(_, intensity)| **intensity > 0.0)
        .filter_map(|(index, _)| table.samples.get(index).map(|sample| sample.group))
        .collect()
}

fn relationship_evidence(
    table: &ConsensusTable,
    parent: usize,
    child: usize,
    cooccurrence: usize,
) -> &'static str {
    if cooccurrence > 0 {
        return "coobserved";
    }
    let parent_groups = signal_groups(table, parent);
    let child_groups = signal_groups(table, child);
    if parent_groups.is_empty() || child_groups.is_empty() {
        "no_signal"
    } else if parent_groups.is_disjoint(&child_groups) {
        "cross_group_only"
    } else {
        "no_cooccurrence"
    }
}

pub fn annotate_isotopes(
    table: &ConsensusTable,
    opts: &IsotopeOptions,
) -> (Vec<IsotopeAnnotation>, IsotopeSummary) {
    let features = &table.features;
    let mut order: Vec<usize> = (0..features.len()).collect();
    order.sort_by(|&a, &b| features[a].mz.total_cmp(&features[b].mz));
    let mzs: Vec<f64> = order.iter().map(|&i| features[i].mz).collect();

    let mut annotations: Vec<IsotopeAnnotation> = features
        .iter()
        .map(|f| IsotopeAnnotation {
            feature_index: f.index,
            mz: f.mz,
            rt_seconds: f.rt_seconds,
            charge: f.charge,
            chain_id: f.index,
            chain_start_index: f.index,
            isotope_index: 0,
            parent_index: None,
            shift_n: 0,
            charge_used: f.charge,
            mass_error_ppm: None,
            rt_error_seconds: None,
            intensity_ratio: None,
            score: None,
            cooccurrence_samples: 0,
            relationship_evidence: "chain_start".to_string(),
            is_chain_start: true,
        })
        .collect();

    for &index in &order {
        let feature = &features[index];
        let mut best: Option<ParentMatch> = None;
        for z in charge_candidates(feature.charge) {
            for n in 1..=opts.max_shift {
                let shift = n as f64 * CARBON13_MASS_SHIFT / z as f64;
                let target = feature.mz - shift;
                if target <= 0.0 {
                    continue;
                }
                let lo = target * (1.0 - opts.mz_tol_ppm * 1e-6);
                let hi = target * (1.0 + opts.mz_tol_ppm * 1e-6);
                let start = mzs.partition_point(|&x| x < lo);
                let end = mzs.partition_point(|&x| x <= hi);
                for &parent_index in &order[start..end] {
                    if parent_index == index {
                        continue;
                    }
                    let parent = &features[parent_index];
                    if parent.mz >= feature.mz {
                        continue;
                    }
                    if !charge_compatible(z, parent.charge) {
                        continue;
                    }
                    if !parent.intensities.iter().any(|v| *v > 0.0) {
                        continue;
                    }
                    let actual_shift = feature.mz - parent.mz;
                    let mass_error_ppm = (actual_shift - shift).abs() / feature.mz * 1e6;
                    if mass_error_ppm > opts.mz_tol_ppm {
                        continue;
                    }
                    let rt_error_seconds = (feature.rt_seconds - parent.rt_seconds).abs();
                    if rt_error_seconds > opts.rt_tol_seconds {
                        continue;
                    }
                    let ratio = median_ratio(parent, feature);
                    let score = (mass_error_ppm / opts.mz_tol_ppm).powi(2) + rt_score(rt_error_seconds, opts.rt_tol_seconds);
                    let candidate = ParentMatch {
                        parent: parent_index,
                        shift_n: n,
                        charge_used: z,
                        mass_error_ppm,
                        rt_error_seconds,
                        intensity_ratio: ratio,
                        score,
                    };
                    if best
                        .as_ref()
                        .is_none_or(|current| candidate.score < current.score)
                    {
                        best = Some(candidate);
                    }
                }
            }
        }
        if let Some(parent) = best {
            let parent_ann = &annotations[parent.parent];
            let cooccurrence = cooccurrence_count(table, parent.parent, index);
            let evidence = relationship_evidence(table, parent.parent, index, cooccurrence);
            annotations[index] = IsotopeAnnotation {
                feature_index: index,
                mz: feature.mz,
                rt_seconds: feature.rt_seconds,
                charge: feature.charge,
                chain_id: parent_ann.chain_id,
                chain_start_index: parent_ann.chain_start_index,
                isotope_index: parent_ann.isotope_index + 1,
                parent_index: Some(parent.parent),
                shift_n: parent.shift_n,
                charge_used: parent.charge_used,
                mass_error_ppm: Some(parent.mass_error_ppm),
                rt_error_seconds: Some(parent.rt_error_seconds),
                intensity_ratio: parent.intensity_ratio,
                score: Some(parent.score),
                cooccurrence_samples: cooccurrence,
                relationship_evidence: evidence.to_string(),
                is_chain_start: false,
            };
        }
    }

    let chains: HashSet<usize> = annotations.iter().map(|a| a.chain_start_index).collect();
    let isotope_features = annotations.iter().filter(|a| !a.is_chain_start).count();
    let max_chain_length = annotations
        .iter()
        .map(|a| a.isotope_index + 1)
        .max()
        .unwrap_or(0);
    let summary = IsotopeSummary {
        features: features.len(),
        chains: chains.len(),
        chain_starts: annotations.iter().filter(|a| a.is_chain_start).count(),
        isotope_features,
        max_chain_length,
    };
    (annotations, summary)
}

#[derive(Debug, Clone)]
pub struct PairOptions {
    pub mz_tol_ppm: f64,
    pub rt_tol_seconds: f64,
    pub max_label_shift: usize,
    pub min_group_fraction: f64,
    pub min_enrichment: f64,
    pub max_other_group_fraction: f64,
    pub max_candidates_per_light: usize,
}

impl Default for PairOptions {
    fn default() -> Self {
        Self {
            mz_tol_ppm: 10.0,
            rt_tol_seconds: 3.0,
            max_label_shift: 20,
            min_group_fraction: 0.2,
            min_enrichment: 1.5,
            max_other_group_fraction: 0.5,
            max_candidates_per_light: 10,
        }
    }
}

#[derive(Debug, Clone, Serialize)]
pub struct PairCandidate {
    pub light_feature_index: usize,
    pub heavy_feature_index: usize,
    pub light_mz: f64,
    pub heavy_mz: f64,
    pub light_rt_seconds: f64,
    pub heavy_rt_seconds: f64,
    pub charge_used: i32,
    pub n_13c: usize,
    pub mass_error_ppm: f64,
    pub rt_error_seconds: f64,
    pub light_c12_fraction: f64,
    pub light_c13_fraction: f64,
    pub heavy_c12_fraction: f64,
    pub heavy_c13_fraction: f64,
    pub light_c12_median: Option<f64>,
    pub light_c13_median: Option<f64>,
    pub heavy_c12_median: Option<f64>,
    pub heavy_c13_median: Option<f64>,
    pub light_enrichment: f64,
    pub heavy_enrichment: f64,
    pub heavy_over_light_c12_median: Option<f64>,
    pub light_is_chain_start: bool,
    pub light_relationship_evidence: String,
    pub light_cooccurrence_samples: usize,
    pub score: f64,
    pub rank: usize,
    pub status: String,
    pub evidence_class: String,
    pub flags: String,
}

#[derive(Debug, Clone, Serialize)]
pub struct PairSummary {
    pub features: usize,
    pub light_candidates: usize,
    pub heavy_candidates: usize,
    pub pair_candidates: usize,
    pub unresolved_light_candidates: usize,
    pub lights_with_candidates: usize,
    pub lights_without_candidates: usize,
    pub ambiguous_lights: usize,
    pub clean_pairs: usize,
    pub natural_isotope_like_pairs: usize,
    pub incomplete_labeling_pairs: usize,
}

fn is_supported_natural_child(annotation: &IsotopeAnnotation) -> bool {
    !annotation.is_chain_start && annotation.relationship_evidence == "coobserved"
}

pub fn pair_light_heavy(
    table: &ConsensusTable,
    annotations: &[IsotopeAnnotation],
    opts: &PairOptions,
) -> (Vec<PairCandidate>, PairSummary) {
    let features = &table.features;
    let c12_positions = table.group_positions(SampleGroup::C12);
    let c13_positions = table.group_positions(SampleGroup::C13);
    let light_frac: Vec<f64> = features
        .iter()
        .map(|f| presence_fraction(f, &c12_positions))
        .collect();
    let c13_frac: Vec<f64> = features
        .iter()
        .map(|f| presence_fraction(f, &c13_positions))
        .collect();
    let c12_frac: Vec<f64> = light_frac.clone();
    let c12_med: Vec<Option<f64>> = features
        .iter()
        .map(|f| group_median(f, &c12_positions))
        .collect();
    let c13_med: Vec<Option<f64>> = features
        .iter()
        .map(|f| group_median(f, &c13_positions))
        .collect();

    let mut order: Vec<usize> = (0..features.len()).collect();
    order.sort_by(|&a, &b| features[a].mz.total_cmp(&features[b].mz));
    let mzs: Vec<f64> = order.iter().map(|&i| features[i].mz).collect();

    let light_candidates = (0..features.len())
        .filter(|&i| {
            light_frac[i] >= opts.min_group_fraction
                && c12_med[i].is_some()
                && !is_supported_natural_child(&annotations[i])
        })
        .count();
    let unresolved_light_candidates = (0..features.len())
        .filter(|&i| {
            light_frac[i] >= opts.min_group_fraction
                && c12_med[i].is_some()
                && !annotations[i].is_chain_start
                && annotations[i].relationship_evidence != "coobserved"
        })
        .count();
    let heavy_candidates = (0..features.len())
        .filter(|&i| c13_frac[i] >= opts.min_group_fraction && c13_med[i].is_some())
        .count();

    let mut out = Vec::new();
    let mut lights_with_candidates = 0usize;
    let mut lights_without_candidates = 0usize;
    let mut ambiguous_lights = 0usize;
    let mut clean_pairs = 0usize;
    let mut natural_isotope_like_pairs = 0usize;
    let mut incomplete_labeling_pairs = 0usize;

    for &light_index in &order {
        let light = &features[light_index];
        if light_frac[light_index] < opts.min_group_fraction || c12_med[light_index].is_none() {
            continue;
        }
        // Coobserved natural-isotope children are not independent lights. A
        // geometric child with unresolved relationship evidence is retained as
        // a candidate light and carried into the pair with an explicit flag.
        let light_ann = &annotations[light_index];
        if is_supported_natural_child(light_ann) {
            continue;
        }
        let light_relationship_unresolved =
            !light_ann.is_chain_start && light_ann.relationship_evidence != "coobserved";
        let mut candidates: HashMap<(usize, usize, i32), PairCandidate> = HashMap::new();
        for z in charge_candidates(light.charge) {
            for n in 1..=opts.max_label_shift {
                let shift = n as f64 * CARBON13_MASS_SHIFT / z as f64;
                let target = light.mz + shift;
                let lo = target * (1.0 - opts.mz_tol_ppm * 1e-6);
                let hi = target * (1.0 + opts.mz_tol_ppm * 1e-6);
                let start = mzs.partition_point(|&x| x < lo);
                let end = mzs.partition_point(|&x| x <= hi);
                for &heavy_index in &order[start..end] {
                    if heavy_index == light_index {
                        continue;
                    }
                    let heavy = &features[heavy_index];
                    if heavy.mz <= light.mz {
                        continue;
                    }
                    if c13_frac[heavy_index] < opts.min_group_fraction
                        || c13_med[heavy_index].is_none()
                    {
                        continue;
                    }
                    if !charge_compatible(z, heavy.charge) {
                        continue;
                    }
                    let actual_shift = heavy.mz - light.mz;
                    let mass_error_ppm = (actual_shift - shift).abs() / light.mz * 1e6;
                    if mass_error_ppm > opts.mz_tol_ppm {
                        continue;
                    }
                    let rt_error_seconds = (light.rt_seconds - heavy.rt_seconds).abs();
                    if rt_error_seconds > opts.rt_tol_seconds {
                        continue;
                    }
                    let heavy_ann = &annotations[heavy_index];
                    let same_chain = heavy_ann.chain_start_index == light_ann.chain_start_index
                        && heavy_ann.isotope_index > light_ann.isotope_index;
                    let natural_relationship =
                        heavy_ann.parent_index == Some(light_index) || same_chain;
                    // A chain relation is not automatically a natural-isotope
                    // relation. It must have same-sample co-occurrence; otherwise
                    // keep it as an unresolved candidate and do not delete it
                    // from the monoisotopic table.
                    let natural_isotope_like = (natural_relationship
                        && heavy_ann.relationship_evidence == "coobserved")
                        || (n <= 2 && c12_frac[heavy_index] >= 0.5);
                    let relationship_unresolved =
                        natural_relationship && heavy_ann.relationship_evidence != "coobserved";
                    let incomplete_labeling = c13_frac[light_index] > opts.max_other_group_fraction
                        || c12_frac[heavy_index] > opts.max_other_group_fraction;
                    let Some(light_c12_median) = c12_med[light_index] else {
                        continue;
                    };
                    let Some(heavy_c13_median) = c13_med[heavy_index] else {
                        continue;
                    };
                    let light_c13_median = c13_med[light_index];
                    let heavy_c12_median = c12_med[heavy_index];
                    let light_enrichment =
                        light_c12_median / light_c13_median.unwrap_or(0.0).max(1e-12);
                    let heavy_enrichment =
                        heavy_c13_median / heavy_c12_median.unwrap_or(0.0).max(1e-12);
                    let low_group_enrichment = light_enrichment < opts.min_enrichment
                        || heavy_enrichment < opts.min_enrichment;
                    let mut score = (mass_error_ppm / opts.mz_tol_ppm).powi(2) + rt_score(rt_error_seconds, opts.rt_tol_seconds);
                    if natural_isotope_like {
                        score += 0.5;
                    }
                    if incomplete_labeling {
                        score += 0.25;
                    }
                    if low_group_enrichment {
                        score += 0.25;
                    }
                    if relationship_unresolved || light_relationship_unresolved {
                        score += 0.25;
                    }
                    let clean = !natural_isotope_like
                        && !relationship_unresolved
                        && !light_relationship_unresolved
                        && !incomplete_labeling
                        && !low_group_enrichment
                        && light_frac[light_index] >= 0.5
                        && c13_frac[heavy_index] >= 0.5;
                    let mut flags = Vec::new();
                    if natural_isotope_like {
                        flags.push("natural_isotope_like");
                    }
                    if incomplete_labeling {
                        flags.push("incomplete_labeling");
                    }
                    if low_group_enrichment {
                        flags.push("low_group_enrichment");
                    }
                    if relationship_unresolved {
                        flags.push("relationship_unresolved");
                    }
                    if light_relationship_unresolved {
                        flags.push("light_relationship_unresolved");
                    }
                    let candidate = PairCandidate {
                        light_feature_index: light_index,
                        heavy_feature_index: heavy_index,
                        light_mz: light.mz,
                        heavy_mz: heavy.mz,
                        light_rt_seconds: light.rt_seconds,
                        heavy_rt_seconds: heavy.rt_seconds,
                        charge_used: z,
                        n_13c: n,
                        mass_error_ppm,
                        rt_error_seconds,
                        light_c12_fraction: light_frac[light_index],
                        light_c13_fraction: c13_frac[light_index],
                        heavy_c12_fraction: c12_frac[heavy_index],
                        heavy_c13_fraction: c13_frac[heavy_index],
                        light_c12_median: Some(light_c12_median),
                        light_c13_median,
                        heavy_c12_median,
                        heavy_c13_median: Some(heavy_c13_median),
                        light_enrichment,
                        heavy_enrichment,
                        heavy_over_light_c12_median: median_ratio(light, heavy),
                        light_is_chain_start: light_ann.is_chain_start,
                        light_relationship_evidence: light_ann.relationship_evidence.clone(),
                        light_cooccurrence_samples: light_ann.cooccurrence_samples,
                        score,
                        rank: 0,
                        status: "candidate".to_string(),
                        evidence_class: if clean { "clean" } else { "candidate" }.to_string(),
                        flags: flags.join(";"),
                    };
                    candidates
                        .entry((heavy_index, n, z))
                        .and_modify(|existing| {
                            if candidate.score < existing.score {
                                *existing = candidate.clone();
                            }
                        })
                        .or_insert(candidate);
                }
            }
        }

        if candidates.is_empty() {
            lights_without_candidates += 1;
            continue;
        }
        lights_with_candidates += 1;
        let mut ranked: Vec<PairCandidate> = candidates.into_values().collect();
        // Determine ambiguity on the complete candidate set before applying the
        // output cap, and use stable secondary keys so HashMap iteration order
        // cannot decide which tied candidate is shown first.
        ranked.sort_by(|a, b| {
            a.score
                .total_cmp(&b.score)
                .then_with(|| a.heavy_feature_index.cmp(&b.heavy_feature_index))
                .then_with(|| a.n_13c.cmp(&b.n_13c))
                .then_with(|| a.charge_used.cmp(&b.charge_used))
        });
        let tie = ranked.len() > 1 && (ranked[1].score - ranked[0].score).abs() <= 1e-9;
        ranked.truncate(opts.max_candidates_per_light);
        for (i, mut candidate) in ranked.into_iter().enumerate() {
            candidate.rank = i + 1;
            if i == 0 {
                candidate.status = if tie { "ambiguous" } else { "best" }.to_string();
                if tie {
                    ambiguous_lights += 1;
                }
            }
            if candidate.evidence_class == "clean" {
                clean_pairs += 1;
            }
            if candidate.flags.contains("natural_isotope_like") {
                natural_isotope_like_pairs += 1;
            }
            if candidate.flags.contains("incomplete_labeling") {
                incomplete_labeling_pairs += 1;
            }
            out.push(candidate);
        }
    }

    out.sort_by(|a, b| {
        a.light_feature_index
            .cmp(&b.light_feature_index)
            .then(a.rank.cmp(&b.rank))
    });
    let summary = PairSummary {
        features: features.len(),
        light_candidates,
        heavy_candidates,
        pair_candidates: out.len(),
        unresolved_light_candidates,
        lights_with_candidates,
        lights_without_candidates,
        ambiguous_lights,
        clean_pairs,
        natural_isotope_like_pairs,
        incomplete_labeling_pairs,
    };
    (out, summary)
}

#[derive(Debug, Clone, Serialize)]
pub struct MonoisotopicSummary {
    pub features_total: usize,
    pub monoisotopic_features: usize,
    pub unresolved_children_retained: usize,
    pub isotope_children_removed: usize,
    pub chains: usize,
    pub max_chain_length: usize,
}

#[derive(Debug, Clone, Serialize)]
pub struct IsotopeRunSummary {
    pub consensus: String,
    pub samples: usize,
    pub sample_groups: HashMap<String, usize>,
    pub isotope: IsotopeSummary,
    pub monoisotopic: MonoisotopicSummary,
    pub pairing: PairSummary,
    pub options: HashMap<String, f64>,
}

fn sample_label(sample: &SampleMeta) -> String {
    Path::new(&sample.filename)
        .file_stem()
        .map(|s| s.to_string_lossy().to_string())
        .unwrap_or_else(|| sample.id.clone())
}

fn write_monoisotopic(
    table: &ConsensusTable,
    annotations: &[IsotopeAnnotation],
    out_dir: &Path,
) -> Result<MonoisotopicSummary> {
    let mut chain_lengths: HashMap<usize, usize> = HashMap::new();
    for annotation in annotations {
        let length = annotation.isotope_index + 1;
        chain_lengths
            .entry(annotation.chain_start_index)
            .and_modify(|current| *current = (*current).max(length))
            .or_insert(length);
    }

    let mut metadata = csv::Writer::from_path(out_dir.join("monoisotopic-samples.csv"))?;
    metadata.write_record(["index", "filename", "group"])?;
    for sample in &table.samples {
        metadata.write_record([
            sample.index.to_string(),
            sample.filename.clone(),
            sample.group.label().to_string(),
        ])?;
    }
    metadata.flush()?;

    let mut writer = csv::Writer::from_path(out_dir.join("monoisotopic-features.csv"))?;
    let mut header = vec![
        "feature_index".to_string(),
        "mz".to_string(),
        "rt_seconds".to_string(),
        "charge".to_string(),
        "monoisotopic_status".to_string(),
        "relationship_evidence".to_string(),
        "chain_id".to_string(),
        "chain_length".to_string(),
        "isotope_children".to_string(),
        "c12_fraction".to_string(),
        "c13_fraction".to_string(),
    ];
    header.extend(table.samples.iter().map(sample_label));
    writer.write_record(&header)?;

    let c12_positions = table.group_positions(SampleGroup::C12);
    let c13_positions = table.group_positions(SampleGroup::C13);
    let mut monoisotopic_features = 0usize;
    let mut unresolved_children_retained = 0usize;
    for annotation in annotations
        .iter()
        .filter(|a| a.is_chain_start || a.relationship_evidence != "coobserved")
    {
        let Some(feature) = table.features.get(annotation.feature_index) else {
            continue;
        };
        let chain_length = chain_lengths
            .get(&annotation.chain_start_index)
            .copied()
            .unwrap_or(1);
        let mut record: Vec<String> = vec![
            feature.index.to_string(),
            format!("{}", feature.mz),
            format!("{}", feature.rt_seconds),
            feature.charge.to_string(),
            if annotation.is_chain_start {
                "chain_start".to_string()
            } else {
                "unresolved_isotope_child".to_string()
            },
            annotation.relationship_evidence.clone(),
            annotation.chain_id.to_string(),
            chain_length.to_string(),
            (chain_length.saturating_sub(1)).to_string(),
            format!("{:.6}", presence_fraction(feature, &c12_positions)),
            format!("{:.6}", presence_fraction(feature, &c13_positions)),
        ];
        record.extend(feature.intensities.iter().map(|value| {
            if *value > 0.0 {
                format!("{value}")
            } else {
                String::new()
            }
        }));
        writer.write_record(record)?;
        monoisotopic_features += 1;
        if !annotation.is_chain_start {
            unresolved_children_retained += 1;
        }
    }
    writer.flush()?;

    let chains = annotations
        .iter()
        .map(|a| a.chain_start_index)
        .collect::<HashSet<_>>()
        .len();
    let max_chain_length = annotations
        .iter()
        .map(|a| a.isotope_index + 1)
        .max()
        .unwrap_or(0);
    Ok(MonoisotopicSummary {
        features_total: table.features.len(),
        monoisotopic_features,
        unresolved_children_retained,
        isotope_children_removed: table.features.len().saturating_sub(monoisotopic_features),
        chains,
        max_chain_length,
    })
}

pub fn validate_options(isotope: &IsotopeOptions, pair: &PairOptions) -> Result<()> {
    if !isotope.mz_tol_ppm.is_finite() || isotope.mz_tol_ppm <= 0.0 {
        bail!("mz_tol_ppm must be finite and > 0");
    }
    if !isotope.rt_tol_seconds.is_finite() || isotope.rt_tol_seconds < 0.0 {
        bail!("rt_tol_seconds must be finite and >= 0");
    }
    if isotope.max_shift == 0 {
        bail!("max_shift must be >= 1");
    }
    if !pair.mz_tol_ppm.is_finite() || pair.mz_tol_ppm <= 0.0 {
        bail!("mz_tol_ppm must be finite and > 0");
    }
    if !pair.rt_tol_seconds.is_finite() || pair.rt_tol_seconds < 0.0 {
        bail!("rt_tol_seconds must be finite and >= 0");
    }
    if pair.max_label_shift == 0 {
        bail!("max_label_shift must be >= 1");
    }
    if !(0.0..=1.0).contains(&pair.min_group_fraction) {
        bail!("min_group_fraction must be between 0 and 1");
    }
    if !pair.min_enrichment.is_finite() || pair.min_enrichment <= 0.0 {
        bail!("min_enrichment must be finite and > 0");
    }
    if !(0.0..=1.0).contains(&pair.max_other_group_fraction) {
        bail!("max_other_group_fraction must be between 0 and 1");
    }
    if pair.max_candidates_per_light == 0 {
        bail!("max_candidates_per_light must be >= 1");
    }
    Ok(())
}

pub fn run(
    consensus: &Path,
    out_dir: &Path,
    isotope_opts: &IsotopeOptions,
    pair_opts: &PairOptions,
) -> Result<IsotopeRunSummary> {
    validate_options(isotope_opts, pair_opts)?;
    if out_dir.exists() && std::fs::read_dir(out_dir)?.next().is_some() {
        bail!(
            "output directory exists and is not empty: {}",
            out_dir.display()
        );
    }
    std::fs::create_dir_all(out_dir)?;
    let table = ConsensusTable::read(consensus)?;
    let (annotations, isotope_summary) = annotate_isotopes(&table, isotope_opts);
    let (pairs, pair_summary) = pair_light_heavy(&table, &annotations, pair_opts);

    let mut isotope_writer = csv::Writer::from_path(out_dir.join("isotopes.csv"))?;
    for annotation in &annotations {
        isotope_writer.serialize(annotation)?;
    }
    isotope_writer.flush()?;

    let mut pair_writer = csv::Writer::from_path(out_dir.join("light-heavy-pairs.csv"))?;
    for pair in &pairs {
        pair_writer.serialize(pair)?;
    }
    pair_writer.flush()?;

    let mut clean_writer = csv::Writer::from_path(out_dir.join("light-heavy-pairs-clean.csv"))?;
    for pair in pairs.iter().filter(|pair| pair.evidence_class == "clean") {
        clean_writer.serialize(pair)?;
    }
    clean_writer.flush()?;

    let monoisotopic = write_monoisotopic(&table, &annotations, out_dir)?;

    let mut options = HashMap::new();
    options.insert("mz_tol_ppm".to_string(), isotope_opts.mz_tol_ppm);
    options.insert("rt_tol_seconds".to_string(), isotope_opts.rt_tol_seconds);
    options.insert(
        "max_isotope_shift".to_string(),
        isotope_opts.max_shift as f64,
    );
    options.insert(
        "max_label_shift".to_string(),
        pair_opts.max_label_shift as f64,
    );
    options.insert(
        "min_group_fraction".to_string(),
        pair_opts.min_group_fraction,
    );
    options.insert("min_enrichment".to_string(), pair_opts.min_enrichment);
    options.insert(
        "max_other_group_fraction".to_string(),
        pair_opts.max_other_group_fraction,
    );
    let summary = IsotopeRunSummary {
        consensus: consensus.display().to_string(),
        samples: table.samples.len(),
        sample_groups: table.group_counts(),
        isotope: isotope_summary,
        monoisotopic,
        pairing: pair_summary,
        options,
    };
    let file = File::create(out_dir.join("isotope-summary.json"))?;
    serde_json::to_writer_pretty(file, &summary)?;
    Ok(summary)
}

#[cfg(test)]
mod tests {
    use super::*;

    fn table() -> ConsensusTable {
        let samples = vec![
            SampleMeta {
                index: 0,
                id: "0".to_string(),
                filename: "neg/QC_01.mzML".to_string(),
                group: SampleGroup::Qc,
            },
            SampleMeta {
                index: 1,
                id: "1".to_string(),
                filename: "neg/soybean-C12-leaf-1.mzML".to_string(),
                group: SampleGroup::C12,
            },
            SampleMeta {
                index: 2,
                id: "2".to_string(),
                filename: "neg/soybean-C12-leaf-2.mzML".to_string(),
                group: SampleGroup::C12,
            },
            SampleMeta {
                index: 3,
                id: "3".to_string(),
                filename: "neg/soybean-C13-leaf-1.mzML".to_string(),
                group: SampleGroup::C13,
            },
            SampleMeta {
                index: 4,
                id: "4".to_string(),
                filename: "neg/soybean-C13-leaf-2.mzML".to_string(),
                group: SampleGroup::C13,
            },
        ];
        let features = vec![
            ConsensusFeature {
                index: 0,
                mz: 300.0000,
                rt_seconds: 100.0,
                charge: 1,
                intensities: vec![50.0, 100.0, 90.0, 0.0, 0.0],
                sample_mz: vec![300.0; 5],
                sample_rt_seconds: vec![100.0; 5],
                sample_charge: vec![1; 5],
            },
            ConsensusFeature {
                index: 1,
                mz: 300.0 + CARBON13_MASS_SHIFT,
                rt_seconds: 100.0,
                charge: 1,
                intensities: vec![3.0, 5.0, 4.0, 100.0, 90.0],
                sample_mz: vec![300.0 + CARBON13_MASS_SHIFT; 5],
                sample_rt_seconds: vec![100.0; 5],
                sample_charge: vec![1; 5],
            },
            ConsensusFeature {
                index: 2,
                mz: 300.0 + 6.0 * CARBON13_MASS_SHIFT,
                rt_seconds: 101.0,
                charge: 1,
                intensities: vec![0.0, 0.0, 0.0, 80.0, 70.0],
                sample_mz: vec![300.0 + 6.0 * CARBON13_MASS_SHIFT; 5],
                sample_rt_seconds: vec![101.0; 5],
                sample_charge: vec![1; 5],
            },
        ];
        ConsensusTable { samples, features }
    }

    #[test]
    fn detects_isotope_chain_and_pairs() {
        let table = table();
        let (annotations, iso) = annotate_isotopes(&table, &IsotopeOptions::default());
        assert_eq!(iso.features, 3);
        assert!(annotations[0].is_chain_start);
        assert_eq!(annotations[1].parent_index, Some(0));
        assert_eq!(annotations[1].shift_n, 1);
        assert_eq!(annotations[2].parent_index, None);

        let (pairs, pair_summary) = pair_light_heavy(
            &table,
            &annotations,
            &PairOptions {
                min_group_fraction: 0.5,
                ..PairOptions::default()
            },
        );
        assert!(
            pairs
                .iter()
                .any(|p| p.light_feature_index == 0 && p.heavy_feature_index == 2 && p.n_13c == 6)
        );
        assert!(
            pairs
                .iter()
                .any(|p| p.light_feature_index == 0 && p.heavy_feature_index == 1)
        );
        assert_eq!(pair_summary.light_candidates, 1);
        assert!(pair_summary.pair_candidates >= 2);
    }

    #[test]
    fn parses_consensus_header_and_intensities() {
        let dir = std::env::temp_dir().join(format!("imat-isotope-consensus-{}", std::process::id()));
        std::fs::create_dir_all(&dir).unwrap();
        let path = dir.join("consensus.tsv");
        let text = concat!(
            "#Consensus features extracted from test\n",
            "#CONSENSUS\trt_cf\tmz_cf\tintensity_cf\tcharge_cf\tintensity_0\tintensity_1\n",
            "MAP\t0\tneg/QC_01.mzML\t\t1\n",
            "MAP\t1\tneg/soybean-C12-leaf-1.mzML\t\t1\n",
            "CONSENSUS\t100.0\t300.0\t1000\t1\t50\t70\n"
        );
        std::fs::write(&path, text).unwrap();
        let table = ConsensusTable::read(&path).unwrap();
        assert_eq!(table.samples.len(), 2);
        assert_eq!(table.features.len(), 1);
        assert!((table.features[0].mz - 300.0).abs() < 1e-9);
        assert!((table.features[0].rt_seconds - 100.0).abs() < 1e-9);
        assert_eq!(table.features[0].intensities, vec![50.0, 70.0]);
        let _ = std::fs::remove_dir_all(dir);
    }

    #[test]
    fn writes_monoisotopic_table() {
        let table = table();
        let (annotations, _) = annotate_isotopes(&table, &IsotopeOptions::default());
        let dir = std::env::temp_dir().join(format!("imat-isotope-mono-{}", std::process::id()));
        std::fs::create_dir_all(&dir).unwrap();
        let summary = write_monoisotopic(&table, &annotations, &dir).unwrap();
        assert_eq!(summary.features_total, 3);
        assert_eq!(summary.monoisotopic_features, 2);
        assert_eq!(summary.isotope_children_removed, 1);
        let mut reader = csv::Reader::from_path(dir.join("monoisotopic-features.csv")).unwrap();
        let headers: Vec<String> = reader
            .headers()
            .unwrap()
            .iter()
            .map(str::to_string)
            .collect();
        assert!(headers.contains(&"QC_01".to_string()));
        assert_eq!(reader.records().count(), 2);
        let _ = std::fs::remove_dir_all(dir);
    }

    #[test]
    fn sample_groups() {
        assert_eq!(
            SampleGroup::from_filename("a/C12-leaf.mzML"),
            SampleGroup::C12
        );
        assert_eq!(
            SampleGroup::from_filename("a/C13-leaf.mzML"),
            SampleGroup::C13
        );
        assert_eq!(SampleGroup::from_filename("a/QC_01.mzML"), SampleGroup::Qc);
        assert_eq!(SampleGroup::from_filename("a/ISNEG.mzML"), SampleGroup::Is);
        assert_eq!(
            SampleGroup::from_filename("a/BK_05.mzML"),
            SampleGroup::Blank
        );
    }
    fn simple_table(feature_intensities: [(f64, f64); 2]) -> ConsensusTable {
        let samples = vec![
            SampleMeta {
                index: 0,
                id: "0".to_string(),
                filename: "neg/soybean-C12-leaf-1.mzML".to_string(),
                group: SampleGroup::C12,
            },
            SampleMeta {
                index: 1,
                id: "1".to_string(),
                filename: "neg/soybean-C13-leaf-1.mzML".to_string(),
                group: SampleGroup::C13,
            },
        ];
        let features = vec![
            ConsensusFeature {
                index: 0,
                mz: 300.0,
                rt_seconds: 100.0,
                charge: 1,
                intensities: vec![feature_intensities[0].0, feature_intensities[0].1],
                sample_mz: vec![300.0, 300.0],
                sample_rt_seconds: vec![100.0, 100.0],
                sample_charge: vec![1, 1],
            },
            ConsensusFeature {
                index: 1,
                mz: 300.0 + CARBON13_MASS_SHIFT,
                rt_seconds: 100.0,
                charge: 1,
                intensities: vec![feature_intensities[1].0, feature_intensities[1].1],
                sample_mz: vec![300.0 + CARBON13_MASS_SHIFT; 2],
                sample_rt_seconds: vec![100.0; 2],
                sample_charge: vec![1, 1],
            },
        ];
        ConsensusTable { samples, features }
    }

    #[test]
    fn zero_rt_tolerance_keeps_scores_finite_and_exact() {
        let table = table();
        let opts = IsotopeOptions {
            rt_tol_seconds: 0.0,
            ..IsotopeOptions::default()
        };
        let (annotations, _) = annotate_isotopes(&table, &opts);
        assert!(annotations[1].score.is_some_and(f64::is_finite));
        let (pairs, _) = pair_light_heavy(
            &table,
            &annotations,
            &PairOptions {
                rt_tol_seconds: 0.0,
                min_group_fraction: 0.5,
                ..PairOptions::default()
            },
        );
        assert!(pairs.iter().all(|pair| pair.score.is_finite()));

        let mut moved = table.clone();
        moved.features[1].rt_seconds = 100.5;
        let (moved_annotations, _) = annotate_isotopes(&moved, &opts);
        assert_eq!(moved_annotations[1].parent_index, None);
    }

    #[test]
    fn geometric_chain_is_not_automatically_natural_isotope() {
        let table = simple_table([(100.0, 0.0), (0.0, 100.0)]);
        let (annotations, _) = annotate_isotopes(&table, &IsotopeOptions::default());
        assert_eq!(annotations[1].relationship_evidence, "cross_group_only");
        let (pairs, _) = pair_light_heavy(
            &table,
            &annotations,
            &PairOptions {
                min_group_fraction: 0.5,
                ..PairOptions::default()
            },
        );
        let pair = pairs
            .iter()
            .find(|pair| pair.light_feature_index == 0 && pair.heavy_feature_index == 1)
            .expect("cross-group pair");
        assert!(!pair.flags.contains("natural_isotope_like"));
        assert!(pair.flags.contains("relationship_unresolved"));
        assert_ne!(pair.evidence_class, "clean");

        let dir = std::env::temp_dir().join(format!("imat-mono-cross-{}", std::process::id()));
        std::fs::create_dir_all(&dir).unwrap();
        let summary = write_monoisotopic(&table, &annotations, &dir).unwrap();
        assert_eq!(summary.monoisotopic_features, 2);
        assert_eq!(summary.unresolved_children_retained, 1);
        let text = std::fs::read_to_string(dir.join("monoisotopic-features.csv")).unwrap();
        assert!(text.contains("unresolved_isotope_child"));
        let _ = std::fs::remove_dir_all(dir);
    }

    #[test]
    fn coobserved_child_is_natural_and_removed_from_monoisotopic() {
        let table = simple_table([(100.0, 10.0), (10.0, 100.0)]);
        let (annotations, _) = annotate_isotopes(&table, &IsotopeOptions::default());
        assert_eq!(annotations[1].relationship_evidence, "coobserved");
        let dir = std::env::temp_dir().join(format!("imat-mono-co-{}", std::process::id()));
        std::fs::create_dir_all(&dir).unwrap();
        let summary = write_monoisotopic(&table, &annotations, &dir).unwrap();
        assert_eq!(summary.monoisotopic_features, 1);
        assert_eq!(summary.unresolved_children_retained, 0);
        let _ = std::fs::remove_dir_all(dir);
    }

    #[test]
    fn same_heavy_keeps_multiple_n_charge_hypotheses() {
        let table = simple_table([(100.0, 0.0), (0.0, 100.0)]);
        let mut table = table;
        table.features[1].mz = 300.0 + 6.0 * CARBON13_MASS_SHIFT;
        table.features[1].sample_mz = vec![table.features[1].mz; 2];
        table.features[0].charge = 0;
        table.features[1].charge = 0;
        let (annotations, _) = annotate_isotopes(&table, &IsotopeOptions::default());
        let (pairs, _) = pair_light_heavy(
            &table,
            &annotations,
            &PairOptions {
                min_group_fraction: 0.5,
                ..PairOptions::default()
            },
        );
        let hypotheses: Vec<_> = pairs
            .iter()
            .filter(|pair| pair.light_feature_index == 0 && pair.heavy_feature_index == 1)
            .collect();
        assert_eq!(hypotheses.len(), 3);
        assert_eq!(
            hypotheses
                .iter()
                .map(|pair| (pair.n_13c, pair.charge_used))
                .collect::<HashSet<_>>(),
            HashSet::from([(6, 1), (12, 2), (18, 3)])
        );
    }

    #[test]
    fn unresolved_light_still_needs_candidate_pairing() {
        let samples = vec![
            SampleMeta {
                index: 0,
                id: "0".to_string(),
                filename: "neg/soybean-C12-leaf-1.mzML".to_string(),
                group: SampleGroup::C12,
            },
            SampleMeta {
                index: 1,
                id: "1".to_string(),
                filename: "neg/soybean-C13-leaf-1.mzML".to_string(),
                group: SampleGroup::C13,
            },
        ];
        let feature = |index: usize, mz: f64, c12: f64, c13: f64| ConsensusFeature {
            index,
            mz,
            rt_seconds: 100.0,
            charge: 1,
            intensities: vec![c12, c13],
            sample_mz: vec![mz, mz],
            sample_rt_seconds: vec![100.0, 100.0],
            sample_charge: vec![1, 1],
        };
        let table = ConsensusTable {
            samples,
            features: vec![
                feature(0, 300.0, 0.0, 100.0),
                feature(1, 300.0 + CARBON13_MASS_SHIFT, 100.0, 0.0),
                feature(2, 300.0 + 7.0 * CARBON13_MASS_SHIFT, 0.0, 100.0),
            ],
        };
        let (annotations, _) = annotate_isotopes(&table, &IsotopeOptions::default());
        assert_eq!(annotations[1].relationship_evidence, "cross_group_only");
        assert!(!annotations[1].is_chain_start);
        let (pairs, summary) = pair_light_heavy(
            &table,
            &annotations,
            &PairOptions::default(),
        );
        assert_eq!(summary.unresolved_light_candidates, 1);
        assert_eq!(summary.light_candidates, 1);
        let pair = pairs
            .iter()
            .find(|pair| pair.light_feature_index == 1 && pair.heavy_feature_index == 2)
            .expect("unresolved light must still produce a candidate pair");
        assert!(pair.flags.contains("light_relationship_unresolved"));
        assert_ne!(pair.evidence_class, "clean");
    }

    #[test]
    fn truncation_does_not_change_tie_ambiguity() {
        let samples = vec![
            SampleMeta {
                index: 0,
                id: "0".to_string(),
                filename: "neg/soybean-C12-leaf-1.mzML".to_string(),
                group: SampleGroup::C12,
            },
            SampleMeta {
                index: 1,
                id: "1".to_string(),
                filename: "neg/soybean-C13-leaf-1.mzML".to_string(),
                group: SampleGroup::C13,
            },
        ];
        let feature = |index: usize, mz: f64, c12: f64, c13: f64| ConsensusFeature {
            index,
            mz,
            rt_seconds: 100.0,
            charge: 1,
            intensities: vec![c12, c13],
            sample_mz: vec![mz, mz],
            sample_rt_seconds: vec![100.0, 100.0],
            sample_charge: vec![1, 1],
        };
        let table = ConsensusTable {
            samples,
            features: vec![
                feature(0, 300.0, 100.0, 0.0),
                feature(1, 300.0 + CARBON13_MASS_SHIFT, 0.0, 100.0),
                feature(2, 300.0 + CARBON13_MASS_SHIFT, 0.0, 100.0),
            ],
        };
        let (annotations, _) = annotate_isotopes(&table, &IsotopeOptions::default());
        for max in [1, 10] {
            let (pairs, _) = pair_light_heavy(
                &table,
                &annotations,
                &PairOptions {
                    min_group_fraction: 0.5,
                    max_candidates_per_light: max,
                    ..PairOptions::default()
                },
            );
            let top = pairs
                .iter()
                .find(|pair| pair.light_feature_index == 0 && pair.rank == 1)
                .expect("top pair");
            assert_eq!(top.status, "ambiguous", "max={max}");
        }
    }

    #[test]
    fn signed_charge_uses_magnitude() {
        assert_eq!(charge_candidates(-1), vec![1]);
        assert_eq!(charge_candidates(2), vec![2]);
        assert_eq!(charge_candidates(0), vec![1, 2, 3]);
        assert!(charge_candidates(i32::MIN).is_empty());
        assert!(charge_compatible(1, -1));
        assert!(charge_compatible(2, 2));
        assert!(!charge_compatible(1, 2));
    }

    #[test]
    fn invalid_options_are_rejected_at_run_boundary() {
        let isotope = IsotopeOptions {
            mz_tol_ppm: 0.0,
            ..IsotopeOptions::default()
        };
        assert!(validate_options(&isotope, &PairOptions::default()).is_err());
        let pair = PairOptions {
            min_enrichment: 0.0,
            ..PairOptions::default()
        };
        assert!(validate_options(&IsotopeOptions::default(), &pair).is_err());
    }

}
