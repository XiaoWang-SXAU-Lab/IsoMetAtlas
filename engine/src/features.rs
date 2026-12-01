use std::path::Path;

use anyhow::{Context, Result};
use serde::{Deserialize, Serialize};

/// A feature parsed from OpenMS featureXML.
#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct Feature {
    pub id: String,
    pub mz: f64,
    /// OpenMS feature position dim 0 is retention time in seconds.
    pub rt_seconds: f64,
    pub intensity: f64,
    /// 0 means unknown/unassigned.
    pub charge: i32,
}

/// Parse the top-level `<feature>` elements of an OpenMS featureXML file.
///
/// We intentionally do not interpret peptides, convex hulls, subordinate
/// features or quality metadata here. The association engine only needs the
/// feature centroid (RT, m/z), intensity and charge.
pub fn read_featurexml(path: &Path) -> Result<Vec<Feature>> {
    let text = std::fs::read_to_string(path)
        .with_context(|| format!("reading featureXML {}", path.display()))?;
    let doc = roxmltree::Document::parse(&text)
        .with_context(|| format!("parsing featureXML {}", path.display()))?;

    let mut out = Vec::new();
    for node in doc
        .descendants()
        .filter(|n| n.is_element() && n.tag_name().name() == "feature")
    {
        let id = node.attribute("id").unwrap_or("").to_string();
        let mut rt = None;
        let mut mz = None;
        let mut intensity = 0.0_f64;
        let mut charge = 0_i32;

        for child in node.children().filter(|c| c.is_element()) {
            match child.tag_name().name() {
                "position" => {
                    let value = child.text().unwrap_or("").trim().parse::<f64>().ok();
                    match child.attribute("dim") {
                        Some("0") => rt = value,
                        Some("1") => mz = value,
                        _ => {}
                    }
                }
                "intensity" => {
                    intensity = child.text().unwrap_or("").trim().parse().unwrap_or(0.0);
                }
                "charge" => {
                    charge = child.text().unwrap_or("").trim().parse().unwrap_or(0);
                }
                _ => {}
            }
        }

        if let (Some(rt_seconds), Some(mz)) = (rt, mz) {
            out.push(Feature {
                id,
                mz,
                rt_seconds,
                intensity,
                charge,
            });
        }
    }
    Ok(out)
}
