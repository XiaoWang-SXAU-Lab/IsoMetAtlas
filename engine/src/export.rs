use std::fs::File;
use std::path::Path;
use std::sync::Arc;

use anyhow::Result;
use arrow::array::{
    ArrayRef, BooleanArray, Float64Array, Int32Array, StringArray, UInt64Array,
};
use arrow::datatypes::{DataType, Field, Schema};
use arrow::record_batch::RecordBatch;
use parquet::arrow::ArrowWriter;
use parquet::file::properties::WriterProperties;

use crate::associate::{AssociateSummary, AssignmentRow};

pub fn ensure_parent(path: &Path) -> Result<()> {
    if let Some(parent) = path.parent() {
        if !parent.as_os_str().is_empty() {
            std::fs::create_dir_all(parent)?;
        }
    }
    Ok(())
}

pub fn write_rows_csv(path: &Path, rows: &[AssignmentRow]) -> Result<()> {
    ensure_parent(path)?;
    let mut writer = csv::Writer::from_path(path)?;
    for row in rows {
        writer.serialize(row)?;
    }
    writer.flush()?;
    Ok(())
}

pub fn write_rows_json(path: &Path, rows: &[AssignmentRow]) -> Result<()> {
    ensure_parent(path)?;
    let file = std::fs::File::create(path)?;
    serde_json::to_writer_pretty(file, rows)?;
    Ok(())
}

pub fn write_summary_json(path: &Path, summary: &AssociateSummary) -> Result<()> {
    ensure_parent(path)?;
    let file = std::fs::File::create(path)?;
    serde_json::to_writer_pretty(file, summary)?;
    Ok(())
}

pub fn write_rows_parquet(path: &Path, rows: &[AssignmentRow]) -> Result<()> {
    ensure_parent(path)?;
    let schema = Arc::new(Schema::new(vec![
        Field::new("sample_id", DataType::Utf8, false),
        Field::new("ms2_id", DataType::Utf8, false),
        Field::new("ms2_scan_index", DataType::UInt64, false),
        Field::new("ms2_rt_seconds", DataType::Float64, false),
        Field::new("precursor_mz", DataType::Float64, true),
        Field::new("precursor_charge", DataType::Int32, true),
        Field::new("precursor_source", DataType::Utf8, false),
        Field::new("isolation_lower", DataType::Float64, true),
        Field::new("isolation_upper", DataType::Float64, true),
        Field::new("isolation_target", DataType::Float64, true),
        Field::new("feature_id", DataType::Utf8, true),
        Field::new("feature_mz", DataType::Float64, true),
        Field::new("feature_rt_seconds", DataType::Float64, true),
        Field::new("feature_intensity", DataType::Float64, true),
        Field::new("feature_charge", DataType::Int32, true),
        Field::new("mz_error_ppm", DataType::Float64, true),
        Field::new("rt_error_seconds", DataType::Float64, true),
        Field::new("assignment_score", DataType::Float64, true),
        Field::new("candidate_rank", DataType::UInt64, false),
        Field::new("candidate_count", DataType::UInt64, false),
        Field::new("best_owner", DataType::Boolean, false),
        Field::new("assignment_quality", DataType::Utf8, false),
        Field::new("charge_match", DataType::Boolean, true),
        Field::new("mz_tol_ppm", DataType::Float64, false),
        Field::new("rt_tol_seconds", DataType::Float64, false),
        Field::new("engine_version", DataType::Utf8, false),
    ]));

    let columns: Vec<ArrayRef> = vec![
        Arc::new(StringArray::from_iter_values(
            rows.iter().map(|r| r.sample_id.as_str()),
        )),
        Arc::new(StringArray::from_iter_values(
            rows.iter().map(|r| r.ms2_id.as_str()),
        )),
        Arc::new(UInt64Array::from(
            rows.iter().map(|r| r.ms2_scan_index as u64).collect::<Vec<_>>(),
        )),
        Arc::new(Float64Array::from(
            rows.iter().map(|r| r.ms2_rt_seconds).collect::<Vec<_>>(),
        )),
        Arc::new(Float64Array::from(
            rows.iter().map(|r| r.precursor_mz).collect::<Vec<_>>(),
        )),
        Arc::new(Int32Array::from(
            rows.iter().map(|r| r.precursor_charge).collect::<Vec<_>>(),
        )),
        Arc::new(StringArray::from_iter_values(
            rows.iter().map(|r| r.precursor_source.as_str()),
        )),
        Arc::new(Float64Array::from(
            rows.iter().map(|r| r.isolation_lower).collect::<Vec<_>>(),
        )),
        Arc::new(Float64Array::from(
            rows.iter().map(|r| r.isolation_upper).collect::<Vec<_>>(),
        )),
        Arc::new(Float64Array::from(
            rows.iter().map(|r| r.isolation_target).collect::<Vec<_>>(),
        )),
        Arc::new(StringArray::from_iter(
            rows.iter().map(|r| r.feature_id.as_deref()),
        )),
        Arc::new(Float64Array::from(
            rows.iter().map(|r| r.feature_mz).collect::<Vec<_>>(),
        )),
        Arc::new(Float64Array::from(
            rows.iter().map(|r| r.feature_rt_seconds).collect::<Vec<_>>(),
        )),
        Arc::new(Float64Array::from(
            rows.iter().map(|r| r.feature_intensity).collect::<Vec<_>>(),
        )),
        Arc::new(Int32Array::from(
            rows.iter().map(|r| r.feature_charge).collect::<Vec<_>>(),
        )),
        Arc::new(Float64Array::from(
            rows.iter().map(|r| r.mz_error_ppm).collect::<Vec<_>>(),
        )),
        Arc::new(Float64Array::from(
            rows.iter().map(|r| r.rt_error_seconds).collect::<Vec<_>>(),
        )),
        Arc::new(Float64Array::from(
            rows.iter().map(|r| r.assignment_score).collect::<Vec<_>>(),
        )),
        Arc::new(UInt64Array::from(
            rows.iter().map(|r| r.candidate_rank as u64).collect::<Vec<_>>(),
        )),
        Arc::new(UInt64Array::from(
            rows.iter().map(|r| r.candidate_count as u64).collect::<Vec<_>>(),
        )),
        Arc::new(BooleanArray::from(
            rows.iter().map(|r| r.best_owner).collect::<Vec<_>>(),
        )),
        Arc::new(StringArray::from_iter_values(
            rows.iter().map(|r| r.assignment_quality.as_str()),
        )),
        Arc::new(BooleanArray::from(
            rows.iter().map(|r| r.charge_match).collect::<Vec<_>>(),
        )),
        Arc::new(Float64Array::from(
            rows.iter().map(|r| r.mz_tol_ppm).collect::<Vec<_>>(),
        )),
        Arc::new(Float64Array::from(
            rows.iter().map(|r| r.rt_tol_seconds).collect::<Vec<_>>(),
        )),
        Arc::new(StringArray::from_iter_values(
            rows.iter().map(|r| r.engine_version.as_str()),
        )),
    ];

    let batch = RecordBatch::try_new(schema.clone(), columns)?;
    let file = File::create(path)?;
    let props = WriterProperties::builder().build();
    let mut writer = ArrowWriter::try_new(file, schema, Some(props))?;
    writer.write(&batch)?;
    writer.close()?;
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;
    use parquet::arrow::arrow_reader::ParquetRecordBatchReaderBuilder;

    fn sample_row() -> AssignmentRow {
        AssignmentRow {
            sample_id: "neg:QC_01".to_string(),
            ms2_id: "neg:QC_01|scan=42".to_string(),
            ms2_scan_index: 42,
            ms2_rt_seconds: 123.5,
            precursor_mz: Some(300.1),
            precursor_charge: Some(1),
            precursor_source: "selected_ion".to_string(),
            isolation_lower: Some(299.6),
            isolation_upper: Some(300.6),
            isolation_target: Some(300.1),
            feature_id: Some("7".to_string()),
            feature_mz: Some(300.1001),
            feature_rt_seconds: Some(124.0),
            feature_intensity: Some(1000.0),
            feature_charge: Some(1),
            mz_error_ppm: Some(0.33),
            rt_error_seconds: Some(0.5),
            assignment_score: Some(0.001),
            candidate_rank: 1,
            candidate_count: 1,
            best_owner: true,
            assignment_quality: "unique".to_string(),
            charge_match: Some(true),
            mz_tol_ppm: 10.0,
            rt_tol_seconds: 30.0,
            engine_version: "0.1.0".to_string(),
        }
    }

    #[test]
    fn parquet_roundtrip() {
        let path = std::env::temp_dir().join(format!(
            "imat-engine-parquet-test-{}.parquet",
            std::process::id()
        ));
        write_rows_parquet(&path, &[sample_row()]).unwrap();
        let file = File::open(&path).unwrap();
        let reader = ParquetRecordBatchReaderBuilder::try_new(file)
            .unwrap()
            .build()
            .unwrap();
        let batch = reader.into_iter().next().unwrap().unwrap();
        assert_eq!(batch.num_rows(), 1);
        assert_eq!(batch.num_columns(), 26);
        let schema = batch.schema();
        assert_eq!(schema.field(0).name(), "sample_id");
        assert_eq!(schema.field(20).name(), "best_owner");
        assert_eq!(schema.field(25).name(), "engine_version");
        let _ = std::fs::remove_file(path);
    }
}
