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
    parse_featurexml(&text).with_context(|| format!("parsing featureXML {}", path.display()))
}

fn parse_featurexml(text: &str) -> Result<Vec<Feature>> {
    let doc = roxmltree::Document::parse(text)?;

    // OpenMS writes <featureMap><featureList><feature .../></featureList>.
    // A subordinate feature nested inside a top-level feature is part of that
    // feature, not an independent feature row, so only direct children of the
    // featureList are accepted.
    let root = doc.root_element();
    let feature_list = if root.tag_name().name() == "featureMap" {
        root.children()
            .find(|n| n.is_element() && n.tag_name().name() == "featureList")
    } else if root.tag_name().name() == "featureList" {
        Some(root)
    } else {
        None
    };

    let mut out = Vec::new();
    let Some(feature_list) = feature_list else {
        return Ok(out);
    };

    for node in feature_list
        .children()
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

#[cfg(test)]
mod tests {
    use super::*;

    const XML: &str = r#"<featureMap>
      <featureList>
        <feature id="parent">
          <position dim="0">100</position>
          <position dim="1">300</position>
          <intensity>10</intensity>
          <charge>1</charge>
          <subordinate>
            <feature id="child">
              <position dim="0">101</position>
              <position dim="1">301</position>
            </feature>
          </subordinate>
        </feature>
        <feature id="top2">
          <position dim="0">200</position>
          <position dim="1">400</position>
        </feature>
      </featureList>
    </featureMap>"#;

    #[test]
    fn ignores_subordinate_features() {
        let features = parse_featurexml(XML).unwrap();
        let ids: Vec<&str> = features.iter().map(|f| f.id.as_str()).collect();
        assert_eq!(ids, ["parent", "top2"]);
        assert_eq!(features[0].mz, 300.0);
        assert_eq!(features[0].rt_seconds, 100.0);
    }

    #[test]
    fn accepts_bare_feature_list() {
        let features = parse_featurexml(
            r#"<featureList><feature id="a"><position dim="0">1</position><position dim="1">2</position></feature></featureList>"#,
        )
        .unwrap();
        assert_eq!(features.len(), 1);
    }

    #[test]
    fn rejects_unknown_root_without_features() {
        let features = parse_featurexml("<other><feature id='x'/></other>").unwrap();
        assert!(features.is_empty());
    }
}
