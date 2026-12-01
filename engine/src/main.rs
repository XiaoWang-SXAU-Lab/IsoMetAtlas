use std::path::PathBuf;

use anyhow::{Context, Result};
use clap::{Args, Parser, Subcommand};

use imat_engine::associate::{associate, AssociateOptions};
use imat_engine::batch::{run_batch, BatchOptions, DatasetManifest};
use imat_engine::export::{write_rows_csv, write_rows_json, write_summary_json};
use imat_engine::features::read_featurexml;
use imat_engine::mzml::read_ms2;

#[derive(Debug, Parser)]
#[command(
    name = "imat-engine",
    version,
    about = "IsoMetAtlas Rust data engine: mzML MS2 to OpenMS feature association"
)]
struct Cli {
    #[command(subcommand)]
    command: Command,
}

#[derive(Debug, Subcommand)]
enum Command {
    /// Associate MS2 scans to OpenMS features within one sample.
    Associate(AssociateArgs),
    /// Associate all samples in a dataset manifest (per-sample, parallel).
    AssociateBatch(AssociateBatchArgs),
}

#[derive(Debug, Args)]
struct AssociateArgs {
    /// mzML file for the sample.
    #[arg(long)]
    mzml: PathBuf,
    /// OpenMS featureXML for the same sample.
    #[arg(long)]
    features: PathBuf,
    /// Output assignment table (.csv or .json).
    #[arg(long)]
    out: PathBuf,
    /// Optional summary JSON path; defaults to <out>.summary.json.
    #[arg(long)]
    summary: Option<PathBuf>,
    /// Sample ID; defaults to the mzML file stem.
    #[arg(long)]
    sample_id: Option<String>,
    /// Precursor m/z tolerance in ppm.
    #[arg(long, default_value_t = 10.0)]
    mz_tol_ppm: f64,
    /// Feature apex vs MS2 scan RT tolerance in seconds.
    #[arg(long, default_value_t = 30.0)]
    rt_tol_seconds: f64,
    /// Emit only the best candidate per MS2 (still emits no_feature/no_precursor).
    #[arg(long, default_value_t = false)]
    only_best: bool,
    /// Ignore charge mismatch between precursor and feature.
    #[arg(long, default_value_t = false)]
    ignore_charge: bool,
}

#[derive(Debug, Args)]
struct AssociateBatchArgs {
    /// Dataset manifest produced by scripts/dataset_inventory.py.
    #[arg(long)]
    manifest: PathBuf,
    /// Root containing per-sample OpenMS featureXML files.
    #[arg(long)]
    features_root: PathBuf,
    /// Output run directory; must be new or empty.
    #[arg(long)]
    out_dir: PathBuf,
    /// Path template relative to --features-root.
    #[arg(
        long,
        default_value = "{polarity}/features/{normalized_id}.featureXML"
    )]
    features_template: String,
    /// Precursor m/z tolerance in ppm.
    #[arg(long, default_value_t = 10.0)]
    mz_tol_ppm: f64,
    /// Feature apex vs MS2 scan RT tolerance in seconds.
    #[arg(long, default_value_t = 30.0)]
    rt_tol_seconds: f64,
    /// Emit only the best candidate per MS2 (still emits no_feature/no_precursor).
    #[arg(long, default_value_t = false)]
    only_best: bool,
    /// Ignore charge mismatch between precursor and feature.
    #[arg(long, default_value_t = false)]
    ignore_charge: bool,
    /// Worker threads; 0 = auto (available CPUs, capped at 8).
    #[arg(long, default_value_t = 0)]
    workers: usize,
    /// Restrict to one polarity: pos, neg, or both.
    #[arg(long, default_value = "both")]
    polarity: String,
    /// Limit the number of selected samples (smoke tests).
    #[arg(long)]
    max_samples: Option<usize>,
    /// Restrict to sample IDs (sample_id or normalized_id); comma-separated.
    #[arg(long = "sample", value_delimiter = ',')]
    sample_ids: Vec<String>,
    /// Do not write Parquet assignment tables.
    #[arg(long, default_value_t = false)]
    no_parquet: bool,
}

fn run_associate(args: AssociateArgs) -> Result<()> {
    let sample_id = args.sample_id.unwrap_or_else(|| {
        args.mzml
            .file_stem()
            .and_then(|s| s.to_str())
            .unwrap_or("sample")
            .to_string()
    });

    let features = read_featurexml(&args.features)
        .with_context(|| format!("reading features {}", args.features.display()))?;
    let mzml = read_ms2(&args.mzml)
        .with_context(|| format!("reading mzML {}", args.mzml.display()))?;

    let opts = AssociateOptions {
        sample_id: sample_id.clone(),
        mz_tol_ppm: args.mz_tol_ppm,
        rt_tol_seconds: args.rt_tol_seconds,
        only_best: args.only_best,
        ignore_charge: args.ignore_charge,
    };
    let (rows, summary) = associate(
        &features,
        &mzml.ms2,
        mzml.ms1_count,
        mzml.ms2_with_selected_ion,
        mzml.ms2_with_any_precursor,
        &opts,
    );

    let is_json = args
        .out
        .extension()
        .and_then(|s| s.to_str())
        .map(|s| s.eq_ignore_ascii_case("json"))
        .unwrap_or(false);
    if is_json {
        write_rows_json(&args.out, &rows)?;
    } else {
        write_rows_csv(&args.out, &rows)?;
    }
    let summary_path = args
        .summary
        .unwrap_or_else(|| args.out.with_extension("summary.json"));
    write_summary_json(&summary_path, &summary)?;

    println!("{}", serde_json::to_string_pretty(&summary)?);
    eprintln!("Wrote {}", args.out.display());
    eprintln!("Wrote {}", summary_path.display());
    Ok(())
}

fn run_associate_batch(args: AssociateBatchArgs) -> Result<()> {
    if !matches!(args.polarity.as_str(), "pos" | "neg" | "both") {
        anyhow::bail!(
            "--polarity must be pos, neg, or both (got {})",
            args.polarity
        );
    }
    let workers = if args.workers == 0 {
        std::thread::available_parallelism()
            .map(|n| n.get())
            .unwrap_or(4)
            .min(8)
    } else {
        args.workers
    };
    let manifest_text = std::fs::read_to_string(&args.manifest)
        .with_context(|| format!("reading manifest {}", args.manifest.display()))?;
    let manifest: DatasetManifest = serde_json::from_str(&manifest_text)
        .with_context(|| format!("parsing manifest {}", args.manifest.display()))?;
    let opts = BatchOptions {
        features_root: args.features_root,
        features_template: args.features_template,
        out_dir: args.out_dir,
        mz_tol_ppm: args.mz_tol_ppm,
        rt_tol_seconds: args.rt_tol_seconds,
        only_best: args.only_best,
        ignore_charge: args.ignore_charge,
        workers,
        write_parquet: !args.no_parquet,
        polarity: args.polarity,
        max_samples: args.max_samples,
        sample_ids: args.sample_ids,
    };
    let summary = run_batch(&args.manifest, &manifest, &opts)?;
    println!("{}", serde_json::to_string_pretty(&summary)?);
    eprintln!("Wrote {}", opts.out_dir.join("batch-summary.json").display());
    Ok(())
}

fn main() -> Result<()> {
    let cli = Cli::parse();
    match cli.command {
        Command::Associate(args) => run_associate(args),
        Command::AssociateBatch(args) => run_associate_batch(args),
    }
}
