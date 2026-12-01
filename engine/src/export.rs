use std::fs::File;
use std::path::Path;
use std::sync::Arc;

use anyhow::Result;
use arrow::array::{ArrayRef, BooleanArray, Float64Array, Int32Array, StringArray, UInt64Array};
use arrow::datatypes::{DataType, Field, Schema};
use arrow::record_batch::RecordBatch;
use parquet::arrow::ArrowWriter;
use parquet::file::properties::WriterProperties;

use crate::associate::{AssignmentRow, AssociateSummary};

/// Column order must match `AssignmentRow` and the Parquet schema below.
const ASSIGNMENT_HEADERS: [&str; 26] = [
    "sample_id",
    "ms2_id",
    "ms2_scan_index",
    "ms2_rt_seconds",
    "precursor_mz",
    "precursor_charge",
    "precursor_source",
    "isolation_lower",
    "isolation_upper",
    "isolation_target",
    "feature_id",
    "feature_mz",
    "feature_rt_seconds",
    "feature_intensity",
    "feature_charge",
    "mz_error_ppm",
    "rt_error_seconds",
    "assignment_score",
    "candidate_rank",
    "candidate_count",
    "best_owner",
    "assignment_quality",
    "charge_match",
    "mz_tol_ppm",
    "rt_tol_seconds",
    "engine_version",
];

pub fn ensure_parent(path: &Path) -> Result<()> {
    if let Some(parent) = path.parent()
        && !parent.as_os_str().is_empty()
    {
        std::fs::create_dir_all(parent)?;
    }
    Ok(())
}

pub fn write_rows_csv(path: &Path, rows: &[AssignmentRow]) -> Result<()> {
    ensure_parent(path)?;
    // Write the header explicitly so an empty table still has a schema and a
    // non-empty table does not get a duplicated header.
    let mut writer = csv::WriterBuilder::new()
        .has_headers(false)
        .from_path(path)?;
    writer.write_record(ASSIGNMENT_HEADERS)?;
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
            rows.iter()
                .map(|r| r.ms2_scan_index as u64)
                .collect::<Vec<_>>(),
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
            rows.iter()
                .map(|r| r.feature_rt_seconds)
                .collect::<Vec<_>>(),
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
            rows.iter()
                .map(|r| r.candidate_rank as u64)
                .collect::<Vec<_>>(),
        )),
        Arc::new(UInt64Array::from(
            rows.iter()
                .map(|r| r.candidate_count as u64)
                .collect::<Vec<_>>(),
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
    use arrow::array::RecordBatchReader;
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

    fn test_path(name: &str, extension: &str) -> std::path::PathBuf {
        let dir = std::path::Path::new(env!("CARGO_MANIFEST_DIR")).join("target/test-tmp");
        std::fs::create_dir_all(&dir).unwrap();
        dir.join(format!("{}-{}.{}", name, std::process::id(), extension))
    }

    #[test]
    fn parquet_roundtrip() {
        let path = test_path("imat-engine-parquet-test", "parquet");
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

    #[test]
    fn empty_csv_has_header_and_reads_back() {
        let path = test_path("imat-engine-empty-csv", "csv");
        write_rows_csv(&path, &[]).unwrap();
        let mut reader = csv::Reader::from_path(&path).unwrap();
        let headers: Vec<String> = reader
            .headers()
            .unwrap()
            .iter()
            .map(str::to_string)
            .collect();
        assert_eq!(headers, ASSIGNMENT_HEADERS);
        assert_eq!(reader.records().count(), 0);
        let text = std::fs::read_to_string(&path).unwrap();
        assert_eq!(text.lines().count(), 1);
        let _ = std::fs::remove_file(path);
    }

    #[test]
    fn nonempty_csv_has_one_header_and_reads_back() {
        let path = test_path("imat-engine-one-csv", "csv");
        write_rows_csv(&path, &[sample_row()]).unwrap();
        let mut reader = csv::Reader::from_path(&path).unwrap();
        let headers: Vec<String> = reader
            .headers()
            .unwrap()
            .iter()
            .map(str::to_string)
            .collect();
        assert_eq!(headers, ASSIGNMENT_HEADERS);
        assert_eq!(reader.records().count(), 1);
        let text = std::fs::read_to_string(&path).unwrap();
        assert_eq!(text.lines().count(), 2); // header + one row
        let _ = std::fs::remove_file(path);
    }

    #[test]
    fn nullable_values_are_blank_in_csv() {
        let path = test_path("imat-engine-nullable-csv", "csv");
        let mut row = sample_row();
        row.feature_id = None;
        row.feature_mz = None;
        row.precursor_charge = None;
        write_rows_csv(&path, &[row]).unwrap();
        let mut reader = csv::Reader::from_path(&path).unwrap();
        let record = reader.records().next().unwrap().unwrap();
        assert_ne!(record.get(4), Some("")); // precursor_mz still present
        assert_eq!(record.get(5), Some("")); // precursor_charge null
        assert_eq!(record.get(10), Some("")); // feature_id null
        assert_eq!(record.get(11), Some("")); // feature_mz null
        let _ = std::fs::remove_file(path);
    }

    #[test]
    fn csv_and_parquet_schema_names_match() {
        let path = test_path("imat-engine-empty-parquet", "parquet");
        write_rows_parquet(&path, &[]).unwrap();
        let file = File::open(&path).unwrap();
        let reader = ParquetRecordBatchReaderBuilder::try_new(file)
            .unwrap()
            .build()
            .unwrap();
        let schema = reader.schema();
        let names: Vec<&str> = schema.fields().iter().map(|f| f.name().as_str()).collect();
        assert_eq!(names, ASSIGNMENT_HEADERS);
        let _ = std::fs::remove_file(path);
    }
}
