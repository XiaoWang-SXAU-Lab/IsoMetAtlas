//! Co-elution feature network.
//!
//! This module builds auditable MS1 relation hypotheses from an OpenMS
//! consensus table:
//!
//! - natural isotope ladders;
//! - adduct pairs with the same neutral mass;
//! - in-source fragments via neutral losses;
//! - recurrent ions: same m/z at different retention times.
//!
//! It deliberately produces *candidate* relationships and a deduplication
//! grouping, not compound identities. Strong edges are used for connected
//! components; candidate/unresolved edges remain visible as context.

use std::collections::{BTreeMap, HashMap};
use std::path::Path;

use anyhow::{Context, Result, bail};
use serde::{Deserialize, Serialize};

use crate::isotope::{
    ConsensusFeature, ConsensusTable, IsotopeOptions, SampleGroup, annotate_isotopes,
};

#[derive(Debug, Clone, Deserialize)]
struct AdductRecord {
    annotation: String,
    mass_offset: f64,
    charge: i32,
}

#[derive(Debug, Clone, Deserialize)]
struct LossRecord {
    annotation: String,
    mass: f64,
}

#[derive(Debug, Clone)]
struct Adduct {
    annotation: String,
    mass_offset: f64,
    charge: i32,
}

#[derive(Debug, Clone)]
struct Loss {
    annotation: String,
    mass: f64,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct NetworkOptions {
    pub mz_tol_ppm: f64,
    pub rt_tol_seconds: f64,
    pub isotope_max_shift: usize,
    pub min_shared_samples: usize,
    pub min_correlation: f64,
    pub strong_correlation: f64,
    pub recurrent_mz_tol_ppm: f64,
    pub recurrent_rt_gap_seconds: f64,
}

impl Default for NetworkOptions {
    fn default() -> Self {
        Self {
            mz_tol_ppm: 5.0,
            rt_tol_seconds: 3.0,
            isotope_max_shift: 3,
            min_shared_samples: 3,
            min_correlation: 0.75,
            strong_correlation: 0.90,
            recurrent_mz_tol_ppm: 5.0,
            recurrent_rt_gap_seconds: 6.0,
        }
    }
}

impl NetworkOptions {
    fn validate(&self) -> Result<()> {
        if !self.mz_tol_ppm.is_finite() || self.mz_tol_ppm <= 0.0 {
            bail!("mz_tol_ppm must be finite and > 0");
        }
        if !self.rt_tol_seconds.is_finite() || self.rt_tol_seconds < 0.0 {
            bail!("rt_tol_seconds must be finite and >= 0");
        }
        if self.isotope_max_shift == 0 {
            bail!("isotope_max_shift must be >= 1");
        }
        if self.min_shared_samples == 0 {
            bail!("min_shared_samples must be >= 1");
        }
        if !self.min_correlation.is_finite()
            || !self.strong_correlation.is_finite()
            || !(0.0..=1.0).contains(&self.min_correlation)
            || !(0.0..=1.0).contains(&self.strong_correlation)
            || self.strong_correlation < self.min_correlation
        {
            bail!("correlation thresholds must be finite, in 0..=1, and strong >= minimum");
        }
        if !self.recurrent_mz_tol_ppm.is_finite() || self.recurrent_mz_tol_ppm <= 0.0 {
            bail!("recurrent_mz_tol_ppm must be finite and > 0");
        }
        if !self.recurrent_rt_gap_seconds.is_finite() || self.recurrent_rt_gap_seconds < 0.0 {
            bail!("recurrent_rt_gap_seconds must be finite and >= 0");
        }
        Ok(())
    }
}

#[derive(Debug, Clone, Default)]
struct PairEvidence {
    shared_samples: usize,
    correlation: Option<f64>,
    cooccurrence_fraction: f64,
    intensity_ratio: Option<f64>,
}

#[derive(Debug, Clone)]
struct Node {
    feature_index: usize,
    mz: f64,
    rt_seconds: f64,
    charge: i32,
    intensities: Vec<f64>,
    sample_mz: Vec<f64>,
    sample_rt_seconds: Vec<f64>,
    c12_fraction: f64,
    c13_fraction: f64,
    median_intensity: f64,
    isotope_chain_start: bool,
    isotope_relationship_evidence: String,
    isotope_parent_index: Option<usize>,
    recurrent_cluster_id: Option<String>,
    recurrent_member_count: usize,
    recurrent_rt_span: f64,
    component_id: Option<String>,
    component_size: usize,
    representative: bool,
    representative_reason: String,
}

#[derive(Debug, Clone, Serialize)]
pub struct NetworkNodeRow {
    pub feature_index: usize,
    pub mz: f64,
    pub rt_seconds: f64,
    pub charge: i32,
    pub c12_fraction: f64,
    pub c13_fraction: f64,
    pub median_intensity: f64,
    pub isotope_chain_start: bool,
    pub isotope_relationship_evidence: String,
    pub isotope_parent_index: Option<usize>,
    pub component_id: Option<String>,
    pub component_size: usize,
    pub representative: bool,
    pub representative_reason: String,
    pub recurrent_cluster_id: Option<String>,
    pub recurrent_member_count: usize,
    pub recurrent_rt_span: f64,
}

#[derive(Debug, Clone, Serialize)]
pub struct NetworkEdge {
    pub from: usize,
    pub to: usize,
    pub kind: String,
    pub annotation: String,
    pub charge: Option<i32>,
    pub mz_error_ppm: f64,
    pub mass_error_da: f64,
    pub rt_diff_seconds: f64,
    pub correlation: Option<f64>,
    pub shared_samples: usize,
    pub cooccurrence_fraction: f64,
    pub intensity_ratio: Option<f64>,
    pub status: String,
    pub core_edge: bool,
    pub component_id: Option<String>,
    #[serde(skip)]
    pub adduct_from_offset: Option<f64>,
    #[serde(skip)]
    pub adduct_to_offset: Option<f64>,
    #[serde(skip)]
    pub adduct_from_charge: Option<i32>,
    #[serde(skip)]
    pub adduct_to_charge: Option<i32>,
}

#[derive(Debug, Clone, Serialize)]
pub struct NetworkComponent {
    pub component_id: String,
    pub member_count: usize,
    pub member_indices: String,
    pub representative_index: usize,
    pub representative_mz: f64,
    pub representative_rt_seconds: f64,
    pub representative_reason: String,
    pub rt_min: f64,
    pub rt_max: f64,
    pub mz_min: f64,
    pub mz_max: f64,
    pub edge_types: String,
}

#[derive(Debug, Clone, Serialize)]
pub struct RecurrentCluster {
    pub recurrent_cluster_id: String,
    pub mz_median: f64,
    pub charge: i32,
    pub member_count: usize,
    pub rt_min: f64,
    pub rt_max: f64,
    pub feature_indices: String,
}

#[derive(Debug, Clone, Serialize)]
pub struct NetworkSummary {
    pub features: usize,
    pub edges: usize,
    pub strong_edges: usize,
    pub candidate_edges: usize,
    pub unresolved_edges: usize,
    pub recurrent_edges: usize,
    pub core_edges: usize,
    pub edges_by_kind: BTreeMap<String, usize>,
    pub components: usize,
    pub multi_feature_components: usize,
    pub dedup_groups: usize,
    pub dedup_features: usize,
    pub recurrent_clusters: usize,
    pub recurrent_features: usize,
    pub options: NetworkOptions,
    pub notes: Vec<String>,
}

struct NetworkResult {
    nodes: Vec<Node>,
    edges: Vec<NetworkEdge>,
    components: Vec<NetworkComponent>,
    recurrent: Vec<RecurrentCluster>,
    summary: NetworkSummary,
}

pub fn run(
    consensus_path: &Path,
    adducts_path: &Path,
    losses_path: &Path,
    out_dir: &Path,
    opts: &NetworkOptions,
) -> Result<NetworkSummary> {
    opts.validate()?;
    if out_dir.exists() && std::fs::read_dir(out_dir)?.next().is_some() {
        bail!(
            "output directory exists and is not empty: {}",
            out_dir.display()
        );
    }
    let table = ConsensusTable::read(consensus_path)?;
    let adducts = read_adducts(adducts_path)?;
    let losses = read_losses(losses_path)?;
    let result = build_network(&table, &adducts, &losses, opts);

    std::fs::create_dir_all(out_dir)?;
    write_nodes(out_dir.join("network-nodes.csv"), &result.nodes)?;
    write_edges(out_dir.join("network-edges.csv"), &result.edges)?;
    write_components(out_dir.join("network-components.csv"), &result.components)?;
    write_recurrent(
        out_dir.join("recurrent-ion-clusters.csv"),
        &result.recurrent,
    )?;
    let summary_file = std::fs::File::create(out_dir.join("network-summary.json"))?;
    serde_json::to_writer_pretty(summary_file, &result.summary)?;
    Ok(result.summary)
}

fn read_adducts(path: &Path) -> Result<Vec<Adduct>> {
    let mut reader = csv::ReaderBuilder::new()
        .flexible(true)
        .from_path(path)
        .with_context(|| format!("opening adduct table {}", path.display()))?;
    let mut out = Vec::new();
    for row in reader.deserialize::<AdductRecord>() {
        let row = row.with_context(|| format!("parsing adduct row in {}", path.display()))?;
        if !row.mass_offset.is_finite() || row.charge == 0 {
            bail!("invalid adduct row: {}", row.annotation);
        }
        out.push(Adduct {
            annotation: row.annotation,
            mass_offset: row.mass_offset,
            charge: row.charge,
        });
    }
    if out.is_empty() {
        bail!("adduct table is empty: {}", path.display());
    }
    Ok(out)
}

fn read_losses(path: &Path) -> Result<Vec<Loss>> {
    let mut reader = csv::ReaderBuilder::new()
        .flexible(true)
        .from_path(path)
        .with_context(|| format!("opening neutral-loss table {}", path.display()))?;
    let mut out = Vec::new();
    for row in reader.deserialize::<LossRecord>() {
        let row = row.with_context(|| format!("parsing neutral-loss row in {}", path.display()))?;
        if !row.mass.is_finite() || row.mass <= 0.0 {
            bail!("invalid neutral-loss row: {}", row.annotation);
        }
        out.push(Loss {
            annotation: row.annotation,
            mass: row.mass,
        });
    }
    if out.is_empty() {
        bail!("neutral-loss table is empty: {}", path.display());
    }
    Ok(out)
}

fn charge_abs(charge: i32) -> Option<i32> {
    if charge == 0 {
        return None;
    }
    let magnitude = charge.unsigned_abs();
    (magnitude <= i32::MAX as u32).then_some(magnitude as i32)
}

fn charges_compatible(a: i32, b: i32) -> bool {
    a == 0 || b == 0 || charge_abs(a) == charge_abs(b)
}

fn presence_fraction(feature: &ConsensusFeature, positions: &[usize]) -> f64 {
    if positions.is_empty() {
        return 0.0;
    }
    let present = positions
        .iter()
        .filter(|&&index| feature.intensities.get(index).copied().unwrap_or(0.0) > 0.0)
        .count();
    present as f64 / positions.len() as f64
}

fn median_positive(values: impl Iterator<Item = f64>) -> f64 {
    let mut values: Vec<f64> = values.filter(|value| *value > 0.0).collect();
    if values.is_empty() {
        return 0.0;
    }
    values.sort_by(f64::total_cmp);
    let mid = values.len() / 2;
    if values.len().is_multiple_of(2) {
        (values[mid - 1] + values[mid]) / 2.0
    } else {
        values[mid]
    }
}

fn median(values: &[f64]) -> Option<f64> {
    if values.is_empty() {
        return None;
    }
    let mut values = values.to_vec();
    values.sort_by(f64::total_cmp);
    let mid = values.len() / 2;
    if values.len().is_multiple_of(2) {
        Some((values[mid - 1] + values[mid]) / 2.0)
    } else {
        Some(values[mid])
    }
}

fn pair_evidence(a: &Node, b: &Node, opts: &NetworkOptions) -> PairEvidence {
    pair_evidence_indices(a, b, opts, 0..a.intensities.len().min(b.intensities.len()))
}

fn pair_evidence_indices(
    a: &Node,
    b: &Node,
    opts: &NetworkOptions,
    indices: impl Iterator<Item = usize>,
) -> PairEvidence {
    let mut xs = Vec::new();
    let mut ys = Vec::new();
    let mut ratios = Vec::new();
    let mut shared = 0usize;
    let mut union = 0usize;
    for index in indices {
        let Some((&x, &y)) = a.intensities.get(index).zip(b.intensities.get(index)) else {
            continue;
        };
        if x > 0.0 || y > 0.0 {
            union += 1;
        }
        if x > 0.0 && y > 0.0 {
            shared += 1;
            xs.push(x.ln_1p());
            ys.push(y.ln_1p());
            ratios.push(y / x);
        }
    }
    let correlation = if shared >= opts.min_shared_samples {
        pearson(&xs, &ys)
    } else {
        None
    };
    PairEvidence {
        shared_samples: shared,
        correlation,
        cooccurrence_fraction: if union == 0 {
            0.0
        } else {
            shared as f64 / union as f64
        },
        intensity_ratio: median(&ratios),
    }
}

fn pearson(x: &[f64], y: &[f64]) -> Option<f64> {
    if x.len() < 2 || x.len() != y.len() {
        return None;
    }
    let n = x.len() as f64;
    let mx = x.iter().sum::<f64>() / n;
    let my = y.iter().sum::<f64>() / n;
    let mut cov = 0.0;
    let mut vx = 0.0;
    let mut vy = 0.0;
    for (&xv, &yv) in x.iter().zip(y) {
        let dx = xv - mx;
        let dy = yv - my;
        cov += dx * dy;
        vx += dx * dx;
        vy += dy * dy;
    }
    if vx <= 0.0 || vy <= 0.0 {
        return None;
    }
    Some((cov / (vx.sqrt() * vy.sqrt())).clamp(-1.0, 1.0))
}

fn classify(evidence: &PairEvidence, opts: &NetworkOptions) -> Option<&'static str> {
    let correlation = evidence.correlation?;
    if evidence.shared_samples >= opts.min_shared_samples
        && correlation >= opts.strong_correlation
        && evidence.cooccurrence_fraction >= 0.5
    {
        Some("strong")
    } else if (evidence.shared_samples >= opts.min_shared_samples
        && correlation >= opts.min_correlation)
        || (evidence.cooccurrence_fraction >= 0.75 && correlation >= 0.0)
    {
        Some("candidate")
    } else {
        None
    }
}

fn status_rank(status: &str) -> u8 {
    match status {
        "strong" => 3,
        "candidate" => 2,
        "unresolved" => 1,
        _ => 0,
    }
}

type EdgeKey = (usize, usize, String, String);

fn edge_key(edge: &NetworkEdge) -> EdgeKey {
    (
        edge.from,
        edge.to,
        edge.kind.clone(),
        edge.annotation.clone(),
    )
}

fn add_edge(edges: &mut HashMap<EdgeKey, NetworkEdge>, edge: NetworkEdge) {
    let key = edge_key(&edge);
    match edges.get(&key) {
        Some(existing)
            if status_rank(&existing.status) > status_rank(&edge.status)
                || (status_rank(&existing.status) == status_rank(&edge.status)
                    && existing.correlation.unwrap_or(-1.0) >= edge.correlation.unwrap_or(-1.0)) => {}
        _ => {
            edges.insert(key, edge);
        }
    }
}

/// Select a consistent isotope chain forest. Each parent gets at most one
/// immediate child and each child at most one parent, matching the legacy core
/// network and preventing conflicting isotope roles from being merged.
fn select_isotope_core(edges: &mut [NetworkEdge], n: usize) -> Vec<Option<usize>> {
    let mut candidates: Vec<usize> = edges
        .iter()
        .enumerate()
        .filter(|(_, edge)| edge.kind == "isotope" && edge.status == "strong")
        .map(|(index, _)| index)
        .collect();
    candidates.sort_by(|&a, &b| {
        edges[b]
            .correlation
            .unwrap_or(-1.0)
            .total_cmp(&edges[a].correlation.unwrap_or(-1.0))
            .then_with(|| edges[a].mass_error_da.total_cmp(&edges[b].mass_error_da))
            .then_with(|| edges[a].from.cmp(&edges[b].from))
            .then_with(|| edges[a].to.cmp(&edges[b].to))
            .then_with(|| edges[a].annotation.cmp(&edges[b].annotation))
    });
    let mut parent_of = vec![None; n];
    let mut child_of = vec![None; n];
    let mut charge_of = vec![None; n];
    for index in candidates {
        let edge = &edges[index];
        let Some(charge) = edge.charge.and_then(charge_abs) else {
            continue;
        };
        if parent_of[edge.to].is_some() || child_of[edge.from].is_some() {
            continue;
        }
        if charge_of[edge.from].is_some_and(|value| value != charge)
            || charge_of[edge.to].is_some_and(|value| value != charge)
        {
            continue;
        }
        parent_of[edge.to] = Some(edge.from);
        child_of[edge.from] = Some(edge.to);
        charge_of[edge.from] = Some(charge);
        charge_of[edge.to] = Some(charge);
        edges[index].core_edge = true;
    }
    parent_of
}

/// Select adduct clusters that satisfy all-pair neutral-mass compatibility.
/// This intentionally is stricter than connected components: an edge that
/// would create an inconsistent cluster stays in the edge table as context but
/// is not used for de-duplication.
fn select_adduct_core(
    edges: &mut [NetworkEdge],
    nodes: &[Node],
    natural_child: &[bool],
    opts: &NetworkOptions,
) -> Vec<Option<f64>> {
    let n = natural_child.len();
    let mut candidates: Vec<usize> = edges
        .iter()
        .enumerate()
        .filter(|(_, edge)| edge.kind == "adduct" && edge.status == "strong")
        .map(|(index, _)| index)
        .collect();
    candidates.sort_by(|&a, &b| {
        edges[b]
            .correlation
            .unwrap_or(-1.0)
            .total_cmp(&edges[a].correlation.unwrap_or(-1.0))
            .then_with(|| edges[a].mass_error_da.total_cmp(&edges[b].mass_error_da))
            .then_with(|| edges[a].from.cmp(&edges[b].from))
            .then_with(|| edges[a].to.cmp(&edges[b].to))
            .then_with(|| edges[a].annotation.cmp(&edges[b].annotation))
    });

    let mut dsu = Dsu::new(n);
    let mut cluster_members: HashMap<usize, Vec<usize>> = HashMap::new();
    let mut offset: Vec<Option<f64>> = vec![None; n];
    let mut role_charge: Vec<Option<i32>> = vec![None; n];
    for index in candidates {
        let edge = &edges[index];
        if natural_child[edge.from] || natural_child[edge.to] {
            continue;
        }
        let (Some(from_offset), Some(to_offset), Some(from_charge), Some(to_charge)) = (
            edge.adduct_from_offset,
            edge.adduct_to_offset,
            edge.adduct_from_charge.and_then(charge_abs),
            edge.adduct_to_charge.and_then(charge_abs),
        ) else {
            continue;
        };
        let ra = dsu.find(edge.from);
        let rb = dsu.find(edge.to);
        let mut members = if ra == rb {
            cluster_members.get(&ra).cloned().unwrap_or_else(|| vec![ra])
        } else {
            let mut values = cluster_members.get(&ra).cloned().unwrap_or_else(|| vec![ra]);
            values.extend(
                cluster_members
                    .get(&rb)
                    .cloned()
                    .unwrap_or_else(|| vec![rb]),
            );
            values
        };
        members.sort_unstable();
        members.dedup();
        if !members.contains(&edge.from) {
            members.push(edge.from);
        }
        if !members.contains(&edge.to) {
            members.push(edge.to);
        }

        let mut proposed_offsets: HashMap<usize, (f64, i32)> = HashMap::new();
        let mut valid = true;
        for &member in &members {
            let proposed = if member == edge.from {
                Some((from_offset, from_charge))
            } else if member == edge.to {
                Some((to_offset, to_charge))
            } else {
                match (offset[member], role_charge[member]) {
                    (Some(value), Some(charge)) => Some((value, charge)),
                    _ => None,
                }
            };
            let Some((value, charge)) = proposed else {
                valid = false;
                break;
            };
            if let Some(existing) = offset[member] {
                if (existing - value).abs() > 1e-9
                    || role_charge[member].is_some_and(|old| old != charge)
                {
                    valid = false;
                    break;
                }
            }
            if let Some(existing) = proposed_offsets.get(&member) {
                if (existing.0 - value).abs() > 1e-9 || existing.1 != charge {
                    valid = false;
                    break;
                }
            }
            proposed_offsets.insert(member, (value, charge));
        }
        if !valid {
            continue;
        }
        let mut offsets_seen: Vec<f64> = proposed_offsets.values().map(|value| value.0).collect();
        offsets_seen.sort_by(f64::total_cmp);
        if offsets_seen
            .windows(2)
            .any(|pair| (pair[1] - pair[0]).abs() <= 1e-9)
        {
            continue;
        }

        let mut neutral_masses = Vec::with_capacity(members.len());
        let mut rt_min = f64::INFINITY;
        let mut rt_max = f64::NEG_INFINITY;
        for &member in &members {
            let Some((value, charge)) = proposed_offsets.get(&member) else {
                valid = false;
                break;
            };
            let neutral = nodes[member].mz * *charge as f64 - *value;
            if !neutral.is_finite() || neutral <= 0.0 {
                valid = false;
                break;
            }
            neutral_masses.push(neutral);
            let rt = nodes[member].rt_seconds;
            rt_min = rt_min.min(rt);
            rt_max = rt_max.max(rt);
        }
        if !valid || rt_max - rt_min > opts.rt_tol_seconds {
            continue;
        }
        let Some(median_neutral) = median(&neutral_masses) else {
            continue;
        };
        let tolerance = (median_neutral * opts.mz_tol_ppm * 1e-6).min(0.005);
        if neutral_masses
            .iter()
            .fold(f64::NEG_INFINITY, |acc, value| acc.max(*value))
            - neutral_masses
                .iter()
                .fold(f64::INFINITY, |acc, value| acc.min(*value))
            > tolerance
        {
            continue;
        }

        if ra != rb {
            dsu.union(edge.from, edge.to);
            let root = dsu.find(edge.from);
            cluster_members.remove(&ra);
            cluster_members.remove(&rb);
            cluster_members.insert(root, members.clone());
        } else {
            cluster_members.insert(ra, members.clone());
        }
        for &member in &members {
            if let Some((value, charge)) = proposed_offsets.get(&member) {
                offset[member] = Some(*value);
                role_charge[member] = Some(*charge);
            }
        }
        edges[index].core_edge = true;
    }
    offset
}


fn build_network(
    table: &ConsensusTable,
    adducts: &[Adduct],
    losses: &[Loss],
    opts: &NetworkOptions,
) -> NetworkResult {
    let c12_positions = table.group_positions(SampleGroup::C12);
    let c13_positions = table.group_positions(SampleGroup::C13);
    let mut nodes: Vec<Node> = table
        .features
        .iter()
        .map(|feature| Node {
            feature_index: feature.index,
            mz: feature.mz,
            rt_seconds: feature.rt_seconds,
            charge: feature.charge,
            intensities: feature.intensities.clone(),
            sample_mz: feature.sample_mz.clone(),
            sample_rt_seconds: feature.sample_rt_seconds.clone(),
            c12_fraction: presence_fraction(feature, &c12_positions),
            c13_fraction: presence_fraction(feature, &c13_positions),
            median_intensity: median_positive(feature.intensities.iter().copied()),
            isotope_chain_start: true,
            isotope_relationship_evidence: "chain_start".to_string(),
            isotope_parent_index: None,
            recurrent_cluster_id: None,
            recurrent_member_count: 0,
            recurrent_rt_span: 0.0,
            component_id: None,
            component_size: 1,
            representative: true,
            representative_reason: "singleton".to_string(),
        })
        .collect();

    // Isotope annotations are computed first so the network can carry the
    // natural/unresolved relationship distinction from the isotope module.
    let isotope_options = IsotopeOptions {
        mz_tol_ppm: opts.mz_tol_ppm,
        rt_tol_seconds: opts.rt_tol_seconds,
        max_shift: opts.isotope_max_shift,
    };
    let (annotations, _) = annotate_isotopes(table, &isotope_options);
    for annotation in &annotations {
        if let Some(node) = nodes.get_mut(annotation.feature_index) {
            node.isotope_chain_start = annotation.is_chain_start;
            node.isotope_relationship_evidence = annotation.relationship_evidence.clone();
            node.isotope_parent_index = annotation.parent_index;
        }
    }

    let mut edges: HashMap<(usize, usize, String, String), NetworkEdge> = HashMap::new();

    // Natural isotope edges. Coobserved children are eligible for components;
    // geometrically linked cross-group children stay unresolved context.
    for annotation in annotations.iter().filter(|a| a.parent_index.is_some()) {
        if annotation.relationship_evidence == "no_signal" {
            continue;
        }
        let Some(child) = nodes.get(annotation.feature_index) else {
            continue;
        };
        let Some(parent_index) = annotation.parent_index else {
            continue;
        };
        let Some(parent) = nodes.get(parent_index) else {
            continue;
        };
        let mut evidence = pair_evidence(parent, child, opts);
        if !c12_positions.is_empty() {
            // The unlabeled group gives the cleaner natural-isotope ratio; keep
            // correlation across all samples so labeled samples still
            // contribute co-elution support.
            let c12_evidence =
                pair_evidence_indices(parent, child, opts, c12_positions.iter().copied());
            evidence.intensity_ratio = c12_evidence.intensity_ratio.or(evidence.intensity_ratio);
        }
        let status = if annotation.relationship_evidence == "coobserved" {
            // A natural M+1 child should be a minor peak relative to its
            // parent. This ratio guard is the same broad guard used in the
            // legacy network rules and prevents dense, equal-intensity
            // coeluting features from being chained as isotope ladders.
            if !evidence
                .intensity_ratio
                .is_some_and(|ratio| (0.005..=0.8).contains(&ratio))
            {
                continue;
            }
            match classify(&evidence, opts) {
                Some(status) => status.to_string(),
                None => continue,
            }
        } else {
            "unresolved".to_string()
        };
        let mz_error_ppm = annotation.mass_error_ppm.unwrap_or(0.0);
        let mass_error_da = mz_error_ppm * child.mz * 1e-6;
        add_edge(
            &mut edges,
            NetworkEdge {
                from: parent_index,
                to: annotation.feature_index,
                kind: "isotope".to_string(),
                annotation: format!("M+{} z={}", annotation.shift_n, annotation.charge_used),
                charge: Some(annotation.charge_used),
                mz_error_ppm,
                mass_error_da,
                rt_diff_seconds: (parent.rt_seconds - child.rt_seconds).abs(),
                correlation: evidence.correlation,
                shared_samples: evidence.shared_samples,
                cooccurrence_fraction: evidence.cooccurrence_fraction,
                intensity_ratio: evidence.intensity_ratio,
                status,
                core_edge: false,
                component_id: None,
                adduct_from_offset: None,
                adduct_to_offset: None,
                adduct_from_charge: None,
                adduct_to_charge: None,
            },
        );
    }

    let mut order: Vec<usize> = (0..nodes.len()).collect();
    order.sort_by(|&a, &b| nodes[a].mz.total_cmp(&nodes[b].mz));
    let mzs: Vec<f64> = order.iter().map(|&index| nodes[index].mz).collect();

    // Adduct pairs: neutral mass of feature i under adduct a must equal neutral
    // mass of feature j under adduct b.
    for a in adducts {
        let Some(za) = charge_abs(a.charge) else {
            continue;
        };
        for b in adducts {
            let Some(zb) = charge_abs(b.charge) else {
                continue;
            };
            if a.annotation == b.annotation {
                continue;
            }
            for &i in &order {
                let parent = &nodes[i];
                if !charges_compatible(parent.charge, a.charge) {
                    continue;
                }
                let target = (parent.mz * za as f64 - a.mass_offset + b.mass_offset) / zb as f64;
                if target <= 0.0 {
                    continue;
                }
                let tolerance = target * opts.mz_tol_ppm * 1e-6;
                let lo = target - tolerance;
                let hi = target + tolerance;
                let start = mzs.partition_point(|&mz| mz < lo);
                let end = mzs.partition_point(|&mz| mz <= hi);
                for &j in &order[start..end] {
                    if i == j || !charges_compatible(nodes[j].charge, b.charge) {
                        continue;
                    }
                    let rt_diff = (parent.rt_seconds - nodes[j].rt_seconds).abs();
                    if rt_diff > opts.rt_tol_seconds {
                        continue;
                    }
                    let mass_error_da = (nodes[j].mz - target).abs();
                    if mass_error_da > tolerance {
                        continue;
                    }
                    let evidence = pair_evidence(parent, &nodes[j], opts);
                    let Some(status) = classify(&evidence, opts) else {
                        continue;
                    };
                    add_edge(
                        &mut edges,
                        NetworkEdge {
                            from: i,
                            to: j,
                            kind: "adduct".to_string(),
                            annotation: format!("{} -> {}", a.annotation, b.annotation),
                            charge: Some(b.charge),
                            mz_error_ppm: mass_error_da / target * 1e6,
                            mass_error_da,
                            rt_diff_seconds: rt_diff,
                            correlation: evidence.correlation,
                            shared_samples: evidence.shared_samples,
                            cooccurrence_fraction: evidence.cooccurrence_fraction,
                            intensity_ratio: evidence.intensity_ratio,
                            status: status.to_string(),
                            core_edge: false,
                            component_id: None,
                            adduct_from_offset: Some(a.mass_offset),
                            adduct_to_offset: Some(b.mass_offset),
                            adduct_from_charge: Some(a.charge),
                            adduct_to_charge: Some(b.charge),
                        },
                    );
                }
            }
        }
    }

    // In-source fragments: parent m/z minus a neutral loss gives the child.
    for loss in losses {
        for &i in &order {
            let parent = &nodes[i];
            let target = parent.mz - loss.mass;
            if target <= 0.0 {
                continue;
            }
            let tolerance = target * opts.mz_tol_ppm * 1e-6;
            let lo = target - tolerance;
            let hi = target + tolerance;
            let start = mzs.partition_point(|&mz| mz < lo);
            let end = mzs.partition_point(|&mz| mz <= hi);
            for &j in &order[start..end] {
                if i == j || !charges_compatible(parent.charge, nodes[j].charge) {
                    continue;
                }
                let rt_diff = (parent.rt_seconds - nodes[j].rt_seconds).abs();
                if rt_diff > opts.rt_tol_seconds {
                    continue;
                }
                let mass_error_da = ((parent.mz - nodes[j].mz) - loss.mass).abs();
                if mass_error_da > tolerance {
                    continue;
                }
                let evidence = pair_evidence(parent, &nodes[j], opts);
                let Some(status) = classify(&evidence, opts) else {
                    continue;
                };
                add_edge(
                    &mut edges,
                    NetworkEdge {
                        from: i,
                        to: j,
                        kind: "isf".to_string(),
                        annotation: format!("-{}", loss.annotation),
                        charge: Some(nodes[j].charge),
                        mz_error_ppm: mass_error_da / target * 1e6,
                        mass_error_da,
                        rt_diff_seconds: rt_diff,
                        correlation: evidence.correlation,
                        shared_samples: evidence.shared_samples,
                        cooccurrence_fraction: evidence.cooccurrence_fraction,
                        intensity_ratio: evidence.intensity_ratio,
                        status: status.to_string(),
                        core_edge: false,
                        component_id: None,
                        adduct_from_offset: None,
                        adduct_to_offset: None,
                        adduct_from_charge: None,
                        adduct_to_charge: None,
                    },
                );
            }
        }
    }

    // Recurrent ions: same m/z at different RT. They are flagged and linked for
    // audit but never merged into the same molecule component.
    let recurrent = build_recurrent(&mut nodes, &order, opts);
    for edge in &recurrent.edges {
        add_edge(&mut edges, edge.clone());
    }

    let mut edges: Vec<NetworkEdge> = edges.into_values().collect();
    let _isotope_parent_core = select_isotope_core(&mut edges, nodes.len());
    let mut natural_child = vec![false; nodes.len()];
    for annotation in &annotations {
        if annotation.relationship_evidence == "coobserved" {
            natural_child[annotation.feature_index] = true;
        }
    }
    let _adduct_offsets = select_adduct_core(&mut edges, &nodes, &natural_child, opts);
    let mut dsu = Dsu::new(nodes.len());
    for edge in &edges {
        if edge.core_edge && (edge.kind == "isotope" || edge.kind == "adduct") {
            dsu.union(edge.from, edge.to);
        }
    }
    let mut component_members: HashMap<usize, Vec<usize>> = HashMap::new();
    for index in 0..nodes.len() {
        component_members
            .entry(dsu.find(index))
            .or_default()
            .push(index);
    }
    let mut component_members: Vec<Vec<usize>> = component_members
        .into_values()
        .filter(|members| members.len() >= 2)
        .collect();
    for members in &mut component_members {
        members.sort_unstable();
    }
    component_members.sort_by_key(|members| members[0]);

    let mut drafts: Vec<(String, Vec<usize>, usize, String)> = Vec::new();
    for (offset, members) in component_members.into_iter().enumerate() {
        let component_id = format!("C{:06}", offset + 1);
        let (representative, representative_reason) = choose_representative(&nodes, &members);
        let reason = representative_reason.to_string();
        for &member in &members {
            nodes[member].component_id = Some(component_id.clone());
            nodes[member].component_size = members.len();
            nodes[member].representative = member == representative;
            nodes[member].representative_reason = if member == representative {
                reason.clone()
            } else {
                "component_member".to_string()
            };
        }
        drafts.push((component_id, members, representative, reason));
    }

    let mut edge_types_by_component: BTreeMap<String, std::collections::BTreeSet<String>> =
        BTreeMap::new();
    for edge in &mut edges {
        if edge.kind == "recurrent" {
            continue;
        }
        if let (Some(a), Some(b)) = (
            nodes[edge.from].component_id.as_ref(),
            nodes[edge.to].component_id.as_ref(),
        ) {
            if a == b {
                edge.component_id = Some(a.clone());
                edge_types_by_component
                    .entry(a.clone())
                    .or_default()
                    .insert(edge.kind.clone());
            }
        }
    }

    let components: Vec<NetworkComponent> = drafts
        .into_iter()
        .map(|(component_id, members, representative, reason)| {
            let rt_min = members
                .iter()
                .map(|&i| nodes[i].rt_seconds)
                .fold(f64::INFINITY, f64::min);
            let rt_max = members
                .iter()
                .map(|&i| nodes[i].rt_seconds)
                .fold(f64::NEG_INFINITY, f64::max);
            let mz_min = members
                .iter()
                .map(|&i| nodes[i].mz)
                .fold(f64::INFINITY, f64::min);
            let mz_max = members
                .iter()
                .map(|&i| nodes[i].mz)
                .fold(f64::NEG_INFINITY, f64::max);
            let edge_types = edge_types_by_component
                .get(&component_id)
                .map(|kinds| kinds.iter().cloned().collect::<Vec<_>>().join(";"))
                .unwrap_or_default();
            NetworkComponent {
                component_id,
                member_count: members.len(),
                member_indices: members
                    .iter()
                    .map(|i| i.to_string())
                    .collect::<Vec<_>>()
                    .join(";"),
                representative_index: representative,
                representative_mz: nodes[representative].mz,
                representative_rt_seconds: nodes[representative].rt_seconds,
                representative_reason: reason,
                rt_min,
                rt_max,
                mz_min,
                mz_max,
                edge_types,
            }
        })
        .collect();
    edges.sort_by(|a, b| {
        a.kind
            .cmp(&b.kind)
            .then(a.from.cmp(&b.from))
            .then(a.to.cmp(&b.to))
            .then(a.annotation.cmp(&b.annotation))
    });

    let mut edges_by_kind: BTreeMap<String, usize> = BTreeMap::new();
    let mut strong_edges = 0usize;
    let mut candidate_edges = 0usize;
    let mut unresolved_edges = 0usize;
    let mut recurrent_edges = 0usize;
    let mut core_edges = 0usize;
    for edge in &edges {
        *edges_by_kind.entry(edge.kind.clone()).or_insert(0) += 1;
        if edge.core_edge {
            core_edges += 1;
        }
        match edge.status.as_str() {
            "strong" => strong_edges += 1,
            "candidate" => candidate_edges += 1,
            "unresolved" => unresolved_edges += 1,
            _ => {}
        }
        if edge.kind == "recurrent" {
            recurrent_edges += 1;
        }
    }
    let recurrent_features = nodes
        .iter()
        .filter(|node| node.recurrent_cluster_id.is_some())
        .count();
    let multi_feature_components = components.len();
    let dedup_features: usize = components.iter().map(|component| component.member_count).sum();
    let summary = NetworkSummary {
        features: nodes.len(),
        edges: edges.len(),
        strong_edges,
        candidate_edges,
        unresolved_edges,
        recurrent_edges,
        core_edges,
        edges_by_kind,
        components: components.len(),
        multi_feature_components,
        dedup_groups: components.len(),
        dedup_features,
        recurrent_clusters: recurrent.clusters.len(),
        recurrent_features,
        options: opts.clone(),
        notes: vec![
            "Edges are MS1 relationship hypotheses, not compound identities.".to_string(),
            "Only strong, consistent natural-isotope and all-pair-compatible adduct edges are merged into components.".to_string(),
            "Strong ISF edges are evidence context and are not used for molecule merging.".to_string(),
            "Recurrent ions share m/z at different RT and are flagged, never merged.".to_string(),
            "Correlation is Pearson on log1p intensities over samples positive for both features.".to_string(),
            "Natural-isotope intensity ratio prefers C12 samples and uses a 0.005-0.8 guard.".to_string(),
            "ISF edges use the intact-ion m/z minus a neutral loss and assume the same adduct/charge family.".to_string(),
        ],
    };

    NetworkResult {
        nodes,
        edges,
        components,
        recurrent: recurrent.clusters,
        summary,
    }
}

struct RecurrentResult {
    clusters: Vec<RecurrentCluster>,
    edges: Vec<NetworkEdge>,
}

fn co_injection_recurrence(a: &Node, b: &Node, opts: &NetworkOptions) -> bool {
    let samples = a.sample_mz.len().min(b.sample_mz.len());
    for sample in 0..samples {
        let (ma, mb) = (a.sample_mz[sample], b.sample_mz[sample]);
        if ma <= 0.0 || mb <= 0.0 {
            continue;
        }
        let tolerance = ((ma + mb) / 2.0) * opts.recurrent_mz_tol_ppm * 1e-6;
        if (ma - mb).abs() > tolerance {
            continue;
        }
        let rt_a = a.sample_rt_seconds.get(sample).copied().unwrap_or(0.0);
        let rt_b = b.sample_rt_seconds.get(sample).copied().unwrap_or(0.0);
        let rt_diff = if rt_a > 0.0 && rt_b > 0.0 {
            (rt_a - rt_b).abs()
        } else {
            (a.rt_seconds - b.rt_seconds).abs()
        };
        if rt_diff >= opts.recurrent_rt_gap_seconds {
            return true;
        }
    }
    false
}

fn build_recurrent(nodes: &mut [Node], order: &[usize], opts: &NetworkOptions) -> RecurrentResult {
    let mut clusters: Vec<Vec<usize>> = Vec::new();
    for &index in order {
        if clusters.is_empty() {
            clusters.push(vec![index]);
            continue;
        }
        let current = clusters.last_mut().expect("cluster exists");
        let first = current[0];
        let tolerance = nodes[first].mz * opts.recurrent_mz_tol_ppm * 1e-6;
        if (nodes[index].mz - nodes[first].mz).abs() <= tolerance
            && charges_compatible(nodes[index].charge, nodes[first].charge)
            && co_injection_recurrence(&nodes[index], &nodes[first], opts)
        {
            current.push(index);
        } else {
            clusters.push(vec![index]);
        }
    }

    let mut clusters_out = Vec::new();
    let mut edges = Vec::new();
    let mut next_cluster = 1usize;
    for mut members in clusters {
        if members.len() < 2 {
            continue;
        }
        members.sort_by(|&a, &b| nodes[a].rt_seconds.total_cmp(&nodes[b].rt_seconds));
        let rt_min = nodes[members[0]].rt_seconds;
        let rt_max = nodes[*members.last().expect("members")].rt_seconds;
        let span = rt_max - rt_min;
        if span < opts.recurrent_rt_gap_seconds {
            continue;
        }
        let cluster_id = format!("R{:06}", next_cluster);
        next_cluster += 1;
        let mz_median = median(&members.iter().map(|&i| nodes[i].mz).collect::<Vec<_>>())
            .unwrap_or(nodes[members[0]].mz);
        for &member in &members {
            nodes[member].recurrent_cluster_id = Some(cluster_id.clone());
            nodes[member].recurrent_member_count = members.len();
            nodes[member].recurrent_rt_span = span;
        }
        for pair in members.windows(2) {
            let from = pair[0];
            let to = pair[1];
            edges.push(NetworkEdge {
                from,
                to,
                kind: "recurrent".to_string(),
                annotation: "recurrent_ion".to_string(),
                charge: Some(nodes[from].charge),
                mz_error_ppm: (nodes[to].mz - mz_median).abs() / mz_median * 1e6,
                mass_error_da: (nodes[to].mz - nodes[from].mz).abs(),
                rt_diff_seconds: (nodes[to].rt_seconds - nodes[from].rt_seconds).abs(),
                correlation: None,
                shared_samples: 0,
                cooccurrence_fraction: 0.0,
                intensity_ratio: None,
                status: "recurrent".to_string(),
                core_edge: false,
                component_id: None,
                adduct_from_offset: None,
                adduct_to_offset: None,
                adduct_from_charge: None,
                adduct_to_charge: None,
            });
        }
        clusters_out.push(RecurrentCluster {
            recurrent_cluster_id: cluster_id,
            mz_median,
            charge: nodes[members[0]].charge,
            member_count: members.len(),
            rt_min,
            rt_max,
            feature_indices: members
                .iter()
                .map(|i| i.to_string())
                .collect::<Vec<_>>()
                .join(";"),
        });
    }
    RecurrentResult {
        clusters: clusters_out,
        edges,
    }
}

fn choose_representative(nodes: &[Node], members: &[usize]) -> (usize, &'static str) {
    let mut parents: Vec<usize> = members
        .iter()
        .copied()
        .filter(|&parent| {
            members.iter().any(|&child| {
                nodes[child].isotope_parent_index == Some(parent)
                    && nodes[child].isotope_relationship_evidence == "coobserved"
            })
        })
        .collect();
    if !parents.is_empty() {
        parents.sort_by(|&a, &b| {
            nodes[b]
                .median_intensity
                .total_cmp(&nodes[a].median_intensity)
                .then_with(|| nodes[a].mz.total_cmp(&nodes[b].mz))
        });
        return (parents[0], "isotope_parent_most_intense");
    }
    let representative = *members
        .iter()
        .min_by(|&&a, &&b| nodes[a].mz.total_cmp(&nodes[b].mz))
        .expect("nonempty component");
    (representative, "lowest_mz")
}

struct Dsu {
    parent: Vec<usize>,
    size: Vec<usize>,
}

impl Dsu {
    fn new(n: usize) -> Self {
        Self {
            parent: (0..n).collect(),
            size: vec![1; n],
        }
    }

    fn find(&mut self, x: usize) -> usize {
        if self.parent[x] != x {
            let root = self.find(self.parent[x]);
            self.parent[x] = root;
        }
        self.parent[x]
    }

    fn union(&mut self, a: usize, b: usize) {
        let mut ra = self.find(a);
        let mut rb = self.find(b);
        if ra == rb {
            return;
        }
        if self.size[ra] < self.size[rb] {
            std::mem::swap(&mut ra, &mut rb);
        }
        self.parent[rb] = ra;
        self.size[ra] += self.size[rb];
    }
}

fn write_nodes(path: std::path::PathBuf, nodes: &[Node]) -> Result<()> {
    let mut writer = csv::Writer::from_path(path)?;
    for node in nodes {
        writer.serialize(NetworkNodeRow {
            feature_index: node.feature_index,
            mz: node.mz,
            rt_seconds: node.rt_seconds,
            charge: node.charge,
            c12_fraction: node.c12_fraction,
            c13_fraction: node.c13_fraction,
            median_intensity: node.median_intensity,
            isotope_chain_start: node.isotope_chain_start,
            isotope_relationship_evidence: node.isotope_relationship_evidence.clone(),
            isotope_parent_index: node.isotope_parent_index,
            component_id: node.component_id.clone(),
            component_size: node.component_size,
            representative: node.representative,
            representative_reason: node.representative_reason.clone(),
            recurrent_cluster_id: node.recurrent_cluster_id.clone(),
            recurrent_member_count: node.recurrent_member_count,
            recurrent_rt_span: node.recurrent_rt_span,
        })?;
    }
    writer.flush()?;
    Ok(())
}

fn write_edges(path: std::path::PathBuf, edges: &[NetworkEdge]) -> Result<()> {
    let mut writer = csv::Writer::from_path(path)?;
    for edge in edges {
        writer.serialize(edge)?;
    }
    writer.flush()?;
    Ok(())
}

fn write_components(path: std::path::PathBuf, components: &[NetworkComponent]) -> Result<()> {
    let mut writer = csv::Writer::from_path(path)?;
    for component in components {
        writer.serialize(component)?;
    }
    writer.flush()?;
    Ok(())
}

fn write_recurrent(path: std::path::PathBuf, clusters: &[RecurrentCluster]) -> Result<()> {
    let mut writer = csv::Writer::from_path(path)?;
    for cluster in clusters {
        writer.serialize(cluster)?;
    }
    writer.flush()?;
    Ok(())
}

#[cfg(test)]
mod tests {
    use std::collections::HashSet;

    use super::*;
    use crate::isotope::{
        CARBON13_MASS_SHIFT, ConsensusFeature, ConsensusTable, SampleGroup, SampleMeta,
    };

    fn node_mz_rt(index: usize, mz: f64, rt: f64, intensities: [f64; 4]) -> ConsensusFeature {
        ConsensusFeature {
            index,
            mz,
            rt_seconds: rt,
            charge: 1,
            intensities: intensities.to_vec(),
            sample_mz: vec![mz; 4],
            sample_rt_seconds: vec![rt; 4],
            sample_charge: vec![1; 4],
        }
    }

    fn table() -> ConsensusTable {
        let samples = vec![
            SampleMeta {
                index: 0,
                id: "0".to_string(),
                filename: "neg/C12-1.mzML".to_string(),
                group: SampleGroup::C12,
            },
            SampleMeta {
                index: 1,
                id: "1".to_string(),
                filename: "neg/C12-2.mzML".to_string(),
                group: SampleGroup::C12,
            },
            SampleMeta {
                index: 2,
                id: "2".to_string(),
                filename: "neg/C13-1.mzML".to_string(),
                group: SampleGroup::C13,
            },
            SampleMeta {
                index: 3,
                id: "3".to_string(),
                filename: "neg/C13-2.mzML".to_string(),
                group: SampleGroup::C13,
            },
        ];
        let adduct = 300.0 - (-1.007276) + 34.969402;
        let features = vec![
            node_mz_rt(0, 300.0, 100.0, [100.0, 90.0, 100.0, 95.0]),
            node_mz_rt(
                1,
                300.0 + CARBON13_MASS_SHIFT,
                100.0,
                [10.0, 9.0, 10.0, 9.5],
            ),
            node_mz_rt(2, adduct, 100.0, [30.0, 28.0, 31.0, 29.0]),
            node_mz_rt(3, 300.0 - 18.010565, 100.0, [50.0, 45.0, 48.0, 47.0]),
            node_mz_rt(4, 300.0, 200.0, [40.0, 35.0, 38.0, 36.0]),
        ];
        ConsensusTable { samples, features }
    }

    fn adducts() -> Vec<Adduct> {
        vec![
            Adduct {
                annotation: "[M-H]-".to_string(),
                mass_offset: -1.007276,
                charge: -1,
            },
            Adduct {
                annotation: "[M+Cl]-".to_string(),
                mass_offset: 34.969402,
                charge: -1,
            },
        ]
    }

    fn losses() -> Vec<Loss> {
        vec![Loss {
            annotation: "H2O".to_string(),
            mass: 18.010565,
        }]
    }

    #[test]
    fn builds_four_relation_classes_and_components() {
        let table = table();
        let mut opts = NetworkOptions::default();
        opts.min_shared_samples = 2;
        let result = build_network(&table, &adducts(), &losses(), &opts);
        let kinds: HashSet<String> = result.edges.iter().map(|edge| edge.kind.clone()).collect();
        assert!(kinds.contains("isotope"));
        assert!(kinds.contains("adduct"));
        assert!(kinds.contains("isf"));
        assert!(kinds.contains("recurrent"));
        assert!(result
            .components
            .iter()
            .any(|component| component.member_count >= 3));
        let component = result
            .components
            .iter()
            .find(|component| component.member_count >= 3)
            .expect("multi component");
        assert_eq!(component.representative_index, 0);
        assert!(component.member_indices.split(';').any(|index| index == "1"));
        assert!(component.member_indices.split(';').any(|index| index == "2"));
        assert!(!component.member_indices.split(';').any(|index| index == "3"));
        assert!(!component.member_indices.split(';').any(|index| index == "4"));
        assert_eq!(result.summary.recurrent_clusters, 1);
        assert!(result.summary.core_edges >= 2);
    }

    #[test]
    fn recurrent_requires_same_injection_mz_match() {
        let mut table = table();
        table.features[4].sample_mz = vec![301.0; 4];
        let result = build_network(&table, &adducts(), &losses(), &NetworkOptions::default());
        assert_eq!(result.summary.recurrent_clusters, 0);
        assert!(!result
            .edges
            .iter()
            .any(|edge| edge.kind == "recurrent"));
    }

    #[test]
    fn conflicting_adduct_roles_do_not_chain_into_one_component() {
        let mut table = table();
        let mz_b = table.features[2].mz;
        let mz_c = mz_b - (-1.007276) + 34.969402;
        table
            .features
            .push(node_mz_rt(5, mz_c, 100.0, [30.0, 28.0, 31.0, 29.0]));
        let mut opts = NetworkOptions::default();
        opts.min_shared_samples = 2;
        let result = build_network(&table, &adducts(), &losses(), &opts);
        assert!(!result.components.iter().any(|component| {
            let members: HashSet<&str> = component.member_indices.split(';').collect();
            members.contains("0") && members.contains("2") && members.contains("5")
        }));
    }

    #[test]
    fn all_zero_comparison_does_not_create_relation_edge() {
        let mut table = table();
        for feature in &mut table.features {
            feature.intensities = vec![0.0; 4];
        }
        let result = build_network(&table, &adducts(), &losses(), &NetworkOptions::default());
        assert_eq!(
            result
                .edges
                .iter()
                .filter(|edge| edge.kind != "recurrent")
                .count(),
            0
        );
        assert!(result.components.is_empty());
    }
}
