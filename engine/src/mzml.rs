use std::path::Path;

use anyhow::{Context, Result, bail};
use mzdata::MZReader;
use mzdata::prelude::*;
use serde::{Deserialize, Serialize};

/// One MS2 scan and its precursor metadata.
#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct Ms2Record {
    pub scan_index: usize,
    pub spectrum_id: String,
    /// mzdata reports scan start time in minutes; this field is seconds.
    pub rt_seconds: f64,
    pub precursor_mz: Option<f64>,
    pub precursor_charge: Option<i32>,
    /// selected_ion, isolation_target or none
    pub precursor_source: String,
    pub isolation_lower: Option<f64>,
    pub isolation_upper: Option<f64>,
    pub isolation_target: Option<f64>,
}

#[derive(Debug, Clone, Serialize, Deserialize)]
pub struct MzmlSummary {
    pub ms1_count: usize,
    pub ms2_count: usize,
    pub ms2_with_selected_ion: usize,
    pub ms2_with_any_precursor: usize,
    pub ms2: Vec<Ms2Record>,
}

/// Read all MS2 scans from an mzML file.
///
/// DDA files carry `precursor → selectedIon` m/z/charge on each MS2 scan. If a
/// selected ion is missing we fall back to the isolation-window target and mark
/// the source, rather than silently dropping the spectrum.
pub fn read_ms2(path: &Path) -> Result<MzmlSummary> {
    let reader =
        MZReader::open_path(path).with_context(|| format!("opening mzML {}", path.display()))?;

    let mut ms1_count = 0;
    let mut ms2 = Vec::new();
    let mut with_selected = 0;
    let mut with_any = 0;

    for spectrum in reader {
        match spectrum.ms_level() {
            1 => {
                ms1_count += 1;
            }
            2 => {
                let mut record = Ms2Record {
                    scan_index: spectrum.index(),
                    spectrum_id: spectrum.id().to_string(),
                    rt_seconds: spectrum.start_time() * 60.0,
                    precursor_mz: None,
                    precursor_charge: None,
                    precursor_source: "none".to_string(),
                    isolation_lower: None,
                    isolation_upper: None,
                    isolation_target: None,
                };

                if let Some(precursor) = spectrum.precursor() {
                    let iw = precursor.isolation_window();
                    record.isolation_lower = Some(iw.lower_bound as f64);
                    record.isolation_upper = Some(iw.upper_bound as f64);
                    record.isolation_target = Some(iw.target as f64);

                    if let Some(ion) = precursor.ion() {
                        record.precursor_mz = Some(ion.mz());
                        record.precursor_charge = ion.charge();
                        record.precursor_source = "selected_ion".to_string();
                        with_selected += 1;
                    } else if iw.target > 0.0 {
                        record.precursor_mz = Some(iw.target as f64);
                        record.precursor_source = "isolation_target".to_string();
                    }
                }
                if record.precursor_mz.is_some() {
                    with_any += 1;
                }
                ms2.push(record);
            }
            _ => {}
        }
    }

    Ok(MzmlSummary {
        ms1_count,
        ms2_count: ms2.len(),
        ms2_with_selected_ion: with_selected,
        ms2_with_any_precursor: with_any,
        ms2,
    })
}

/// Read the centroid peaks of one MS2 scan, keeping the most intense peaks.
pub fn read_ms2_spectrum(
    path: &Path,
    scan_index: usize,
    top_peaks: usize,
) -> Result<Vec<(f64, f64)>> {
    let reader =
        MZReader::open_path(path).with_context(|| format!("opening mzML {}", path.display()))?;
    for spectrum in reader {
        if spectrum.ms_level() != 2 || spectrum.index() != scan_index {
            continue;
        }
        let mut peaks: Vec<(f64, f64)> = spectrum
            .peaks()
            .iter()
            .filter(|peak| peak.mz > 0.0 && peak.intensity > 0.0)
            .map(|peak| (peak.mz, peak.intensity as f64))
            .collect();
        peaks.sort_by(|a, b| b.1.total_cmp(&a.1));
        peaks.truncate(top_peaks.max(1));
        peaks.sort_by(|a, b| a.0.total_cmp(&b.0));
        return Ok(peaks);
    }
    bail!("MS2 scan {} not found in {}", scan_index, path.display())
}
