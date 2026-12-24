use std::path::PathBuf;

use anyhow::{Context, Result};
use clap::{Args, Parser, Subcommand};

use imat_engine::associate::{AssociateOptions, associate, validate_tolerances};
use imat_engine::batch::{BatchOptions, DatasetManifest, run_batch};
use imat_engine::export::{write_rows_csv, write_rows_json, write_summary_json};
use imat_engine::features::read_featurexml;
use imat_engine::isotope::{self, IsotopeOptions, PairOptions};
use imat_engine::ms2_mirror::{self, MirrorOptions};
use imat_engine::mzml::{read_ms2, read_ms2_spectrum};
use imat_engine::network::{self, NetworkOptions};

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
    /// Recognize isotope chains and propose light/heavy pairs from a consensus table.
    Isotope(IsotopeArgs),
    /// Validate light/heavy pair candidates with MS2 mirror spectra.
    Ms2Mirror(Ms2MirrorArgs),
    /// Print one MS2 scan as tab-separated m/z and intensity values.
    Ms2Spectrum(Ms2SpectrumArgs),
    /// Build a co-elution feature network (isotopes, adducts, ISF, recurrent ions).
    FeatureNetwork(FeatureNetworkArgs),
    /// Search canonical spectral/compound libraries against consensus features and MS2 scans.
    LibraryMatch(LibraryMatchArgs),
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
    #[arg(long, default_value = "{polarity}/features/{normalized_id}.featureXML")]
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

#[derive(Debug, Args)]
struct IsotopeArgs {
    /// OpenMS TextExporter consensus table (TSV).
    #[arg(long)]
    consensus: PathBuf,
    /// Output directory; must be new or empty.
    #[arg(long)]
    out_dir: PathBuf,
    /// Isotope m/z tolerance in ppm.
    #[arg(long, default_value_t = 10.0)]
    mz_tol_ppm: f64,
    /// Isotope/partner RT tolerance in seconds.
    #[arg(long, default_value_t = 3.0)]
    rt_tol_seconds: f64,
    /// Maximum natural-isotope spacing to consider (M+1..M+n).
    #[arg(long, default_value_t = 3)]
    max_isotope_shift: usize,
    /// Maximum 13C label shift to consider for light/heavy pairs.
    #[arg(long, default_value_t = 20)]
    max_label_shift: usize,
    /// Minimum fraction of C12 or C13 group samples required for a pair candidate.
    #[arg(long, default_value_t = 0.2)]
    min_group_fraction: f64,
    /// Minimum C12/C13 median enrichment for a clean pair.
    #[arg(long, default_value_t = 1.5)]
    min_enrichment: f64,
    /// Maximum fraction of the opposite group allowed in a clean pair.
    #[arg(long, default_value_t = 0.5)]
    max_other_group_fraction: f64,
    /// Maximum pair candidates emitted per light feature.
    #[arg(long, default_value_t = 10)]
    max_candidates_per_light: usize,
}

#[derive(Debug, Args)]
struct LibraryMatchArgs {
    /// OpenMS consensus TSV with feature m/z/RT and sample intensities.
    #[arg(long)]
    consensus: PathBuf,
    /// Canonical spectral library TSV (library-spectra.tsv).
    #[arg(long)]
    spectra: PathBuf,
    /// Optional canonical compound metadata TSV (library-compounds.tsv).
    #[arg(long)]
    compounds: Option<PathBuf>,
    /// Directory containing `<polarity>/<sample>.assignments.csv` (from associate-batch).
    #[arg(long)]
    assignments_dir: Option<PathBuf>,
    /// Local work root used to resolve mzML paths from consensus MAP rows.
    #[arg(long)]
    work_root: Option<PathBuf>,
    /// Output directory; must be new or empty.
    #[arg(long)]
    out_dir: PathBuf,
    /// Query polarity: neg, pos or both.
    #[arg(long, default_value = "neg")]
    polarity: String,
    /// Precursor m/z tolerance in ppm.
    #[arg(long, default_value_t = 10.0)]
    precursor_tol_ppm: f64,
    /// MS2 fragment m/z tolerance in ppm.
    #[arg(long, default_value_t = 20.0)]
    fragment_tol_ppm: f64,
    /// Minimum MS2 cosine for a supported candidate.
    #[arg(long, default_value_t = 0.5)]
    min_cosine: f64,
    /// Minimum matched fragment fraction for a supported candidate.
    #[arg(long, default_value_t = 0.1)]
    min_matched_fraction: f64,
    /// Maximum candidate rows retained per feature.
    #[arg(long, default_value_t = 5)]
    top_candidates: usize,
    /// Maximum compound-ion candidates retained per feature.
    #[arg(long, default_value_t = 3)]
    top_compounds: usize,
    /// Maximum MS2 scans compared per feature.
    #[arg(long, default_value_t = 2)]
    max_scans_per_feature: usize,
    /// Top peaks retained from each observed MS2 scan.
    #[arg(long, default_value_t = 100)]
    top_peaks: usize,
    /// Assignment feature/query m/z tolerance in ppm.
    #[arg(long, default_value_t = 10.0)]
    assignment_mz_tol_ppm: f64,
    /// Assignment feature/query RT tolerance in seconds.
    #[arg(long, default_value_t = 5.0)]
    assignment_rt_tol_seconds: f64,
    /// Include predicted/in-silico library spectra (excluded by default).
    #[arg(long, default_value_t = false)]
    include_predicted: bool,
    /// Also emit precursor-matched candidates for features without observed MS2.
    #[arg(long, default_value_t = false)]
    include_no_ms2: bool,
    /// Optional RT model TSV (key_type,key,adduct,polarity,rt_model_seconds,rt_tolerance_seconds,...).
    #[arg(long)]
    rt_model: Option<PathBuf>,
}

fn run_library_match(args: LibraryMatchArgs) -> Result<()> {
    let opts = imat_engine::library::LibraryMatchOptions {
        polarity: args.polarity,
        precursor_tol_ppm: args.precursor_tol_ppm,
        fragment_tol_ppm: args.fragment_tol_ppm,
        min_cosine: args.min_cosine,
        min_matched_fraction: args.min_matched_fraction,
        top_candidates: args.top_candidates,
        top_compounds: args.top_compounds,
        max_scans_per_feature: args.max_scans_per_feature,
        top_peaks: args.top_peaks,
        assignment_mz_tol_ppm: args.assignment_mz_tol_ppm,
        assignment_rt_tol_seconds: args.assignment_rt_tol_seconds,
        include_predicted: args.include_predicted,
        include_no_ms2: args.include_no_ms2,
        rt_model: args.rt_model,
    };
    let summary = imat_engine::library::run(
        &args.consensus,
        &args.spectra,
        args.compounds.as_deref(),
        args.assignments_dir.as_deref(),
        args.work_root.as_deref(),
        &args.out_dir,
        &opts,
    )?;
    println!("{}", serde_json::to_string_pretty(&summary)?);
    Ok(())
}

fn run_isotope(args: IsotopeArgs) -> Result<()> {
    validate_tolerances(args.mz_tol_ppm, args.rt_tol_seconds)?;
    if args.max_isotope_shift == 0 || args.max_label_shift == 0 {
        anyhow::bail!("isotope/label shifts must be >= 1");
    }
    if args.max_candidates_per_light == 0 {
        anyhow::bail!("max candidates per light feature must be >= 1");
    }
    if !(0.0..=1.0).contains(&args.min_group_fraction)
        || !(0.0..=1.0).contains(&args.max_other_group_fraction)
    {
        anyhow::bail!("min_group_fraction and max_other_group_fraction must be between 0 and 1");
    }
    if !args.min_enrichment.is_finite() || args.min_enrichment <= 0.0 {
        anyhow::bail!("min_enrichment must be a finite value > 0");
    }
    let isotope_opts = IsotopeOptions {
        mz_tol_ppm: args.mz_tol_ppm,
        rt_tol_seconds: args.rt_tol_seconds,
        max_shift: args.max_isotope_shift,
    };
    let pair_opts = PairOptions {
        mz_tol_ppm: args.mz_tol_ppm,
        rt_tol_seconds: args.rt_tol_seconds,
        max_label_shift: args.max_label_shift,
        min_group_fraction: args.min_group_fraction,
        min_enrichment: args.min_enrichment,
        max_other_group_fraction: args.max_other_group_fraction,
        max_candidates_per_light: args.max_candidates_per_light,
    };
    let summary = isotope::run(&args.consensus, &args.out_dir, &isotope_opts, &pair_opts)?;
    println!("{}", serde_json::to_string_pretty(&summary)?);
    eprintln!("Wrote {}", args.out_dir.display());
    Ok(())
}

#[derive(Debug, Args)]
struct Ms2MirrorArgs {
    /// Pair CSV produced by `imat-engine isotope`.
    #[arg(long)]
    pairs: PathBuf,
    /// Consensus TSV used to create the pair table.
    #[arg(long)]
    consensus: PathBuf,
    /// Directory containing `<polarity>/<sample>.assignments.csv`.
    #[arg(long)]
    assignments_dir: PathBuf,
    /// Local work root used to resolve `/work/mzml/...` paths.
    #[arg(long)]
    work_root: PathBuf,
    /// Output directory; must be new or empty.
    #[arg(long)]
    out_dir: PathBuf,
    /// Feature/assignment m/z tolerance in ppm.
    #[arg(long, default_value_t = 10.0)]
    mz_tol_ppm: f64,
    /// Feature/assignment RT tolerance in seconds.
    #[arg(long, default_value_t = 3.0)]
    rt_tol_seconds: f64,
    /// Fragment m/z tolerance for mirror matching.
    #[arg(long, default_value_t = 20.0)]
    peak_tol_ppm: f64,
    /// Minimum shifted-fragment cosine for a supported pair.
    #[arg(long, default_value_t = 0.5)]
    min_cosine: f64,
    /// Minimum matched fragment fraction for a supported pair.
    #[arg(long, default_value_t = 0.1)]
    min_matched_fraction: f64,
    /// Maximum MS2 scans compared per feature/sample.
    #[arg(long, default_value_t = 2)]
    max_scans_per_feature: usize,
    /// Maximum C12 samples compared per pair.
    #[arg(long, default_value_t = 3)]
    max_light_samples: usize,
    /// Maximum C13 samples compared per pair.
    #[arg(long, default_value_t = 3)]
    max_heavy_samples: usize,
    /// Top fragment peaks retained per MS2 spectrum.
    #[arg(long, default_value_t = 100)]
    top_peaks: usize,
    /// Also search per-fragment 13C label counts (1..=n_13c) instead of only
    /// applying the precursor shift to every fragment.
    #[arg(long, default_value_t = false)]
    fragment_shifts: bool,
    /// Minimum matched fragments with at least one label before a
    /// fragment-shift comparison can support a pair.
    #[arg(long, default_value_t = 3)]
    min_labeled_fragments: usize,
}

fn run_ms2_mirror(args: Ms2MirrorArgs) -> Result<()> {
    for (name, value) in [
        ("mz_tol_ppm", args.mz_tol_ppm),
        ("peak_tol_ppm", args.peak_tol_ppm),
    ] {
        if !value.is_finite() || value <= 0.0 {
            anyhow::bail!("{name} must be a finite value > 0");
        }
    }
    if !args.rt_tol_seconds.is_finite() || args.rt_tol_seconds < 0.0 {
        anyhow::bail!("rt_tol_seconds must be a finite non-negative value");
    }
    for (name, value) in [
        ("min_cosine", args.min_cosine),
        ("min_matched_fraction", args.min_matched_fraction),
    ] {
        if !value.is_finite() || !(0.0..=1.0).contains(&value) {
            anyhow::bail!("{name} must be between 0 and 1");
        }
    }
    if args.max_scans_per_feature == 0
        || args.max_light_samples == 0
        || args.max_heavy_samples == 0
        || args.top_peaks < 3
    {
        anyhow::bail!("scan/sample limits must be >= 1 and top_peaks >= 3");
    }
    if args.fragment_shifts && args.min_labeled_fragments == 0 {
        anyhow::bail!("min_labeled_fragments must be >= 1 when fragment_shifts is enabled");
    }
    let opts = MirrorOptions {
        mz_tol_ppm: args.mz_tol_ppm,
        rt_tol_seconds: args.rt_tol_seconds,
        peak_tol_ppm: args.peak_tol_ppm,
        min_cosine: args.min_cosine,
        min_matched_fraction: args.min_matched_fraction,
        max_scans_per_feature: args.max_scans_per_feature,
        max_light_samples: args.max_light_samples,
        max_heavy_samples: args.max_heavy_samples,
        top_peaks: args.top_peaks,
        fragment_shifts: args.fragment_shifts,
        min_labeled_fragments: args.min_labeled_fragments,
    };
    let summary = ms2_mirror::run(
        &args.pairs,
        &args.consensus,
        &args.assignments_dir,
        &args.work_root,
        &args.out_dir,
        &opts,
    )?;
    println!("{}", serde_json::to_string_pretty(&summary)?);
    eprintln!("Wrote {}", args.out_dir.display());
    Ok(())
}

#[derive(Debug, Args)]
struct Ms2SpectrumArgs {
    /// mzML file containing the scan.
    #[arg(long)]
    mzml: PathBuf,
    /// mzML spectrum index (same index used in assignment tables).
    #[arg(long)]
    scan: usize,
    /// Maximum number of peaks retained by intensity.
    #[arg(long, default_value_t = 120)]
    top: usize,
}

fn run_ms2_spectrum(args: Ms2SpectrumArgs) -> Result<()> {
    if args.top == 0 {
        anyhow::bail!("--top must be >= 1");
    }
    let peaks = read_ms2_spectrum(&args.mzml, args.scan, args.top)?;
    if peaks.is_empty() {
        anyhow::bail!(
            "no MS2 peaks found for scan {} in {}",
            args.scan,
            args.mzml.display()
        );
    }
    for (mz, intensity) in peaks {
        println!("{mz}\t{intensity}");
    }
    Ok(())
}

#[derive(Debug, Args)]
struct FeatureNetworkArgs {
    /// OpenMS TextExporter consensus table (TSV).
    #[arg(long)]
    consensus: PathBuf,
    /// Adduct offset table.
    #[arg(long, default_value = "configs/relations/adducts-negative.csv")]
    adducts: PathBuf,
    /// Neutral-loss table for in-source fragments.
    #[arg(long, default_value = "configs/relations/neutral-losses.csv")]
    losses: PathBuf,
    /// Output directory; must be new or empty.
    #[arg(long)]
    out_dir: PathBuf,
    /// m/z tolerance for isotope/adduct/ISF matches, in ppm.
    #[arg(long, default_value_t = 5.0)]
    mz_tol_ppm: f64,
    /// Co-elution RT tolerance in seconds.
    #[arg(long, default_value_t = 3.0)]
    rt_tol_seconds: f64,
    /// Maximum natural-isotope spacing (M+1..M+n).
    #[arg(long, default_value_t = 3)]
    isotope_max_shift: usize,
    /// Minimum samples positive for both features before correlation is used.
    #[arg(long, default_value_t = 3)]
    min_shared_samples: usize,
    /// Minimum log-intensity Pearson correlation for a candidate edge.
    #[arg(long, default_value_t = 0.75)]
    min_correlation: f64,
    /// Minimum log-intensity Pearson correlation for a strong (merging) edge.
    #[arg(long, default_value_t = 0.90)]
    strong_correlation: f64,
    /// m/z tolerance for grouping recurrent ions, in ppm.
    #[arg(long, default_value_t = 5.0)]
    recurrent_mz_tol_ppm: f64,
    /// Minimum apex RT span for a recurrent-ion cluster, in seconds.
    #[arg(long, default_value_t = 6.0)]
    recurrent_rt_gap_seconds: f64,
}

fn run_feature_network(args: FeatureNetworkArgs) -> Result<()> {
    let opts = NetworkOptions {
        mz_tol_ppm: args.mz_tol_ppm,
        rt_tol_seconds: args.rt_tol_seconds,
        isotope_max_shift: args.isotope_max_shift,
        min_shared_samples: args.min_shared_samples,
        min_correlation: args.min_correlation,
        strong_correlation: args.strong_correlation,
        recurrent_mz_tol_ppm: args.recurrent_mz_tol_ppm,
        recurrent_rt_gap_seconds: args.recurrent_rt_gap_seconds,
    };
    let summary = network::run(
        &args.consensus,
        &args.adducts,
        &args.losses,
        &args.out_dir,
        &opts,
    )?;
    println!("{}", serde_json::to_string_pretty(&summary)?);
    eprintln!("Wrote {}", args.out_dir.display());
    Ok(())
}

fn run_associate(args: AssociateArgs) -> Result<()> {
    let sample_id = args.sample_id.unwrap_or_else(|| {
        args.mzml
            .file_stem()
            .and_then(|s| s.to_str())
            .unwrap_or("sample")
            .to_string()
    });

    validate_tolerances(args.mz_tol_ppm, args.rt_tol_seconds)?;

    let features = read_featurexml(&args.features)
        .with_context(|| format!("reading features {}", args.features.display()))?;
    let mzml =
        read_ms2(&args.mzml).with_context(|| format!("reading mzML {}", args.mzml.display()))?;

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
    )?;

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
    validate_tolerances(args.mz_tol_ppm, args.rt_tol_seconds)?;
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
    eprintln!(
        "Wrote {}",
        opts.out_dir.join("batch-summary.json").display()
    );
    Ok(())
}

fn main() -> Result<()> {
    let cli = Cli::parse();
    match cli.command {
        Command::Associate(args) => run_associate(args),
        Command::AssociateBatch(args) => run_associate_batch(args),
        Command::Isotope(args) => run_isotope(args),
        Command::Ms2Mirror(args) => run_ms2_mirror(args),
        Command::Ms2Spectrum(args) => run_ms2_spectrum(args),
        Command::FeatureNetwork(args) => run_feature_network(args),
        Command::LibraryMatch(args) => run_library_match(args),
    }
}
