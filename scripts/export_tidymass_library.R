#!/usr/bin/env Rscript
# Export a tidymass/metid databaseClass object to flat TSVs.
#
# This is the R half of the tidymass adapter. It intentionally does not load
# the metid namespace: the slots of a databaseClass object are ordinary
# attributes (database.info, spectra.info, spectra.data), so they can be read
# with attr(). That keeps the exporter usable on machines where loading metid
# is slow, unavailable, or blocked by a network volume.
#
# Outputs (in --out-dir):
#   tidymass-compounds-raw.tsv  one row per unique compound (spectra.info)
#   tidymass-spectra-raw.tsv    one row per nested spectrum
#   tidymass-export-info.tsv    key/value provenance and counts
#   tidymass-export-warnings.txt
#
# The Python adapter (scripts/tidymass_adapter.py) maps these files to the
# canonical library-spectra.tsv and library-compounds.tsv schemas.

options(stringsAsFactors = FALSE, warn = 1)

args <- commandArgs(TRUE)
get_arg <- function(name, default = NULL) {
  key <- paste0("--", name)
  hit <- which(args == key)
  if (!length(hit)) return(default)
  if (hit[1] == length(args)) stop("missing value for ", key, call. = FALSE)
  args[hit[1] + 1L]
}
has_flag <- function(name) paste0("--", name) %in% args

if (has_flag("help")) {
  cat(
    "Usage: Rscript export_tidymass_library.R --input FILE --out-dir DIR [options]\n\n",
    "  --input FILE          .rda or .rds containing a databaseClass-like object\n",
    "  --out-dir DIR         output directory (created if needed)\n",
    "  --object NAME         object name inside a multi-object .rda\n",
    "  --source-version STR  override database.info$Version\n",
    "  --license STR         recorded in the export info (not enforced)\n",
    "  --exporter-version STR\n",
    sep = ""
  )
  quit(save = "no", status = 0)
}

input <- get_arg("input")
out_dir <- get_arg("out-dir")
if (is.null(input) || !nzchar(input)) stop("--input is required", call. = FALSE)
if (is.null(out_dir) || !nzchar(out_dir)) stop("--out-dir is required", call. = FALSE)
if (!file.exists(input)) stop("input does not exist: ", input, call. = FALSE)
dir.create(out_dir, recursive = TRUE, showWarnings = FALSE)

exporter_version <- get_arg("exporter-version", "0.1.0")
object_arg <- get_arg("object", NULL)
source_version_arg <- get_arg("source-version", NULL)
license_arg <- get_arg("license", "")

as_chr <- function(x) {
  x <- as.character(x)
  x[is.na(x)] <- ""
  x
}
first_chr <- function(x) {
  x <- as_chr(x)
  if (!length(x)) "" else x[1]
}
num_at <- function(info, idx, candidates) {
  if (is.na(idx) || idx < 1L || idx > nrow(info)) return(NA_real_)
  for (name in candidates) {
    if (name %in% names(info)) {
      value <- suppressWarnings(as.numeric(info[[name]][idx]))
      if (length(value) && !is.na(value)) return(value)
    }
  }
  NA_real_
}
text_at <- function(info, idx, candidates, default = "") {
  if (is.na(idx) || idx < 1L || idx > nrow(info)) return(default)
  for (name in candidates) {
    if (name %in% names(info)) {
      value <- as.character(info[[name]][idx])
      if (length(value) && !is.na(value) && nzchar(value)) return(value)
    }
  }
  default
}
get_slot <- function(obj, name) {
  value <- attr(obj, name, exact = TRUE)
  if (is.null(value) && is.list(obj) && !is.null(names(obj)) && name %in% names(obj)) {
    value <- obj[[name]]
  }
  value
}
split_brace <- function(x) {
  x <- as_chr(x)
  if (!nzchar(x)) return(character(0))
  strsplit(x, "{}", fixed = TRUE)[[1]]
}
parse_key <- function(key) {
  key <- as_chr(key)
  if (!nzchar(key)) return(list(source = "", lab = "", ce = ""))
  parts <- strsplit(key, "__", fixed = TRUE)[[1]]
  if (length(parts) >= 3L) {
    return(list(
      source = parts[1],
      lab = parts[2],
      ce = paste(parts[3:length(parts)], collapse = "__")
    ))
  }
  list(source = "", lab = "", ce = key)
}
detect_spectrum_type <- function(text) {
  text <- tolower(paste(as_chr(text), collapse = " "))
  if (grepl("in[ -]?silico|insilico", text)) return("in_silico")
  if (grepl("predicted|prediction", text)) return("predicted")
  "experimental"
}
format_peaks <- function(sp) {
  if (is.null(sp) || !(is.data.frame(sp) || is.matrix(sp))) return(NULL)
  if (ncol(sp) < 2L || nrow(sp) < 1L) return(NULL)
  mz <- suppressWarnings(as.numeric(sp[[1]]))
  intensity <- suppressWarnings(as.numeric(sp[[2]]))
  keep <- is.finite(mz) & is.finite(intensity) & mz > 0 & intensity >= 0
  if (!any(keep)) return(NULL)
  mz <- mz[keep]
  intensity <- intensity[keep]
  order_idx <- order(mz)
  mz <- mz[order_idx]
  intensity <- intensity[order_idx]
  list(
    text = paste(sprintf("%.6f", mz), sprintf("%.10g", intensity), sep = ":", collapse = " "),
    n = length(mz),
    max_intensity = max(intensity)
  )
}
collect_leaves <- function(entry, path = character(0), depth = 0L) {
  if (is.data.frame(entry) || is.matrix(entry)) {
    return(list(list(key = paste(path, collapse = "__"), df = entry)))
  }
  if (is.list(entry) && depth < 4L) {
    out <- list()
    entry_names <- names(entry)
    if (is.null(entry_names)) entry_names <- as.character(seq_along(entry))
    for (i in seq_along(entry)) {
      out <- c(out, collect_leaves(entry[[i]], c(path, entry_names[i]), depth + 1L))
    }
    return(out)
  }
  list()
}

# ---------------------------------------------------------------------------
# Load the object
# ---------------------------------------------------------------------------

object_file <- normalizePath(input, mustWork = TRUE)
object_name <- object_arg
if (grepl("\\.rds$", input, ignore.case = TRUE)) {
  obj <- readRDS(input)
  if (is.null(object_name) || !nzchar(object_name)) {
    object_name <- sub("\\.rds$", "", basename(input), ignore.case = TRUE)
  }
} else if (grepl("\\.rda$", input, ignore.case = TRUE)) {
  env <- new.env(parent = emptyenv())
  loaded <- load(input, envir = env)
  if (!length(loaded)) stop("no objects in ", input, call. = FALSE)
  if (!is.null(object_name) && nzchar(object_name)) {
    if (!exists(object_name, envir = env, inherits = FALSE)) {
      stop("object '", object_name, "' not found in ", input, call. = FALSE)
    }
    obj <- get(object_name, envir = env, inherits = FALSE)
  } else {
    candidates <- loaded[vapply(
      loaded,
      function(name) {
        value <- get(name, envir = env, inherits = FALSE)
        !is.null(get_slot(value, "spectra.info")) && !is.null(get_slot(value, "spectra.data"))
      },
      logical(1)
    )]
    if (!length(candidates)) {
      stop("no databaseClass-like object (spectra.info/spectra.data) in ", input, call. = FALSE)
    }
    if (length(candidates) > 1L) {
      stop(
        "multiple databaseClass-like objects in ", input, ": ",
        paste(candidates, collapse = ", "), "; use --object",
        call. = FALSE
      )
    }
    object_name <- candidates[1]
    obj <- get(object_name, envir = env, inherits = FALSE)
  }
} else {
  stop("input must be .rda or .rds: ", input, call. = FALSE)
}

info <- get_slot(obj, "spectra.info")
data <- get_slot(obj, "spectra.data")
db_info <- get_slot(obj, "database.info")
if (is.null(info) || !is.data.frame(info)) {
  stop("object has no data.frame spectra.info; is it a databaseClass?", call. = FALSE)
}
if (is.null(data) || !is.list(data)) {
  stop("object has no list spectra.data; is it a databaseClass?", call. = FALSE)
}
if (!"Lab.ID" %in% names(info)) {
  stop("spectra.info has no Lab.ID column", call. = FALSE)
}

info[] <- lapply(info, function(column) {
  if (is.factor(column)) as.character(column) else column
})
info$Lab.ID <- as_chr(info$Lab.ID)
info_index <- new.env(hash = TRUE, parent = emptyenv())
for (i in seq_len(nrow(info))) {
  key <- info$Lab.ID[i]
  if (nzchar(key) && !exists(key, info_index, inherits = FALSE)) {
    assign(key, i, info_index)
  }
}
if (!is.null(db_info) && is.list(db_info)) {
  db_version <- first_chr(db_info$Version)
  db_source <- first_chr(db_info$Source)
  db_link <- first_chr(db_info$Link)
  db_rt <- first_chr(db_info$RT)
} else {
  db_version <- ""
  db_source <- ""
  db_link <- ""
  db_rt <- ""
}
if (!is.null(source_version_arg) && nzchar(source_version_arg)) {
  db_version <- source_version_arg
}
object_class <- paste(class(obj), collapse = ",")

# ---------------------------------------------------------------------------
# Raw compound table
# ---------------------------------------------------------------------------

drop_columns <- grepl("^from_which_", names(info)) | names(info) %in% c("Description", "Comments")
keep_columns <- names(info)[!drop_columns]
raw_compounds <- info[, keep_columns, drop = FALSE]
atomic_columns <- vapply(raw_compounds, is.atomic, logical(1))
raw_compounds <- raw_compounds[, atomic_columns, drop = FALSE]
duplicate_lab_ids <- sum(duplicated(raw_compounds$Lab.ID))
raw_compounds <- raw_compounds[!duplicated(raw_compounds$Lab.ID), , drop = FALSE]
raw_compounds$object_name <- rep(object_name, nrow(raw_compounds))
raw_compounds$object_file <- rep(basename(object_file), nrow(raw_compounds))
raw_compounds$object_class <- rep(object_class, nrow(raw_compounds))
raw_compounds$database_version <- rep(db_version, nrow(raw_compounds))
raw_compounds$database_source <- rep(db_source, nrow(raw_compounds))
raw_compounds$database_link <- rep(db_link, nrow(raw_compounds))
raw_compounds$database_rt <- rep(db_rt, nrow(raw_compounds))
write.table(
  raw_compounds,
  file = file.path(out_dir, "tidymass-compounds-raw.tsv"),
  sep = "\t", quote = TRUE, qmethod = "double", row.names = FALSE,
  na = "", fileEncoding = "UTF-8"
)

# ---------------------------------------------------------------------------
# Flatten spectra
# ---------------------------------------------------------------------------

leaves <- list()
for (mode_name in intersect(c("Spectra.positive", "Spectra.negative"), names(data))) {
  entries <- data[[mode_name]]
  if (!is.list(entries)) next
  mode <- sub("^Spectra\\.", "", mode_name)
  for (i in seq_along(entries)) {
    compound_lab_id <- names(entries)[i]
    if (is.null(compound_lab_id) || is.na(compound_lab_id) || !nzchar(compound_lab_id)) {
      compound_lab_id <- as.character(i)
    }
    entry <- entries[[i]]
    for (leaf in collect_leaves(entry)) {
      leaves[[length(leaves) + 1L]] <- list(
        mode = mode,
        compound_lab_id = compound_lab_id,
        key = leaf$key,
        df = leaf$df
      )
    }
  }
}

n <- length(leaves)
fields <- c(
  "spectrum_id", "source_record_id", "spectrum_key", "compound_lab_id", "source_database",
  "source_lab_id", "ce_raw", "compound_name", "formula", "exact_mass",
  "neutral_mz", "precursor_mz", "precursor_mz_type", "adduct", "polarity",
  "instrument", "instrument_type", "inchikey", "smiles", "inchi", "cas",
  "hmdb_id", "kegg_id", "pubchem_id", "chebi_id", "knapsack_id", "splash",
  "spectrum_type", "intensity_scale", "num_peaks", "peaks", "submitter",
  "status", "massbank_id", "author", "comment_confidence", "submitter_team"
)
out <- setNames(lapply(fields, function(field) character(n)), fields)
warnings <- character(0)
seen_ids <- new.env(hash = TRUE, parent = emptyenv())
object_stem <- gsub("[^A-Za-z0-9]+", "_", sub("\\.(rda|rds)$", "", basename(input), ignore.case = TRUE))
if (!is.null(object_name) && nzchar(object_name)) {
  object_stem <- gsub("[^A-Za-z0-9]+", "_", object_name)
}
object_stem <- gsub("^_+|_+$", "", object_stem)
if (!nzchar(object_stem)) object_stem <- "library"
skipped <- 0L
duplicate_keys <- 0L

for (i in seq_len(n)) {
  leaf <- leaves[[i]]
  idx <- if (
    nzchar(leaf$compound_lab_id) &&
      exists(leaf$compound_lab_id, info_index, inherits = FALSE)
  ) {
    get(leaf$compound_lab_id, info_index, inherits = FALSE)
  } else {
    NA_integer_
  }
  parsed <- parse_key(leaf$key)
  formatted <- format_peaks(leaf$df)
  if (is.null(formatted)) {
    skipped <- skipped + 1L
    if (skipped <= 20L) {
      warnings <- c(warnings, paste0(
        "skipped spectrum with no valid peaks: ", leaf$compound_lab_id,
        " / ", leaf$key
      ))
    }
    next
  }
  key_id <- if (nzchar(leaf$key)) {
    gsub("[^A-Za-z0-9_.()+-]+", "_", leaf$key)
  } else {
    sprintf("scan%06d", i)
  }
  spectrum_id <- paste("tidymass", object_stem, leaf$mode, leaf$compound_lab_id, key_id, sep = ":")
  if (exists(spectrum_id, envir = seen_ids, inherits = FALSE)) {
    duplicate_keys <- duplicate_keys + 1L
    suffix <- 2L
    candidate <- paste0(spectrum_id, "#", suffix)
    while (exists(candidate, envir = seen_ids, inherits = FALSE)) {
      suffix <- suffix + 1L
      candidate <- paste0(spectrum_id, "#", suffix)
    }
    spectrum_id <- candidate
  }
  assign(spectrum_id, TRUE, envir = seen_ids)

  source_database <- parsed$source
  source_lab_id <- parsed$lab
  if (nzchar(source_database) || nzchar(source_lab_id)) {
    source_databases <- split_brace(text_at(info, idx, "source_database"))
    source_labs <- split_brace(text_at(info, idx, "source_lab_id"))
    match_idx <- match(source_lab_id, source_labs)
    # The nested key prefix is authoritative (HMDB__... vs MassBank__...).
    # The source_lab_id list can repeat across sources, so use it only when
    # the key did not carry a source prefix.
    if (!nzchar(source_database) && !is.na(match_idx) && match_idx <= length(source_databases)) {
      source_database <- source_databases[match_idx]
    }
    if (!nzchar(source_lab_id)) source_lab_id <- leaf$compound_lab_id
  } else {
    source_lab_id <- leaf$compound_lab_id
    source_database <- text_at(info, idx, "source_database", db_source)
  }
  if (!nzchar(source_database)) source_database <- db_source

  ce_raw <- parsed$ce
  if (!nzchar(ce_raw)) ce_raw <- text_at(info, idx, "CE")
  precursor_mz <- num_at(info, idx, "Precursor_mz")
  precursor_mz_type <- if (!is.na(precursor_mz)) "observed" else "missing"
  if (is.na(precursor_mz)) {
    alternate <- if (identical(leaf$mode, "positive")) "mz.pos" else "mz.neg"
    precursor_mz <- num_at(info, idx, alternate)
    if (!is.na(precursor_mz)) precursor_mz_type <- "calculated"
  }
  exact_mass <- num_at(info, idx, c("monoisotopic_molecular_weight", "exact_mass"))
  intensity_scale <- if (!is.finite(formatted$max_intensity) || formatted$max_intensity <= 0) {
    "unknown"
  } else if (formatted$max_intensity <= 100.5) {
    "relative_100"
  } else {
    "raw"
  }
  spectrum_type <- detect_spectrum_type(c(
    text_at(info, idx, "status"),
    text_at(info, idx, "Comments"),
    text_at(info, idx, "Description")
  ))

  out$spectrum_id[i] <- spectrum_id
  out$source_record_id[i] <- paste(object_name, leaf$mode, leaf$compound_lab_id, leaf$key, sep = ":")
  out$spectrum_key[i] <- leaf$key
  out$compound_lab_id[i] <- leaf$compound_lab_id
  out$source_database[i] <- source_database
  out$source_lab_id[i] <- source_lab_id
  out$ce_raw[i] <- ce_raw
  out$compound_name[i] <- text_at(info, idx, "Compound.name", leaf$compound_lab_id)
  out$formula[i] <- text_at(info, idx, "Formula")
  out$exact_mass[i] <- if (is.na(exact_mass)) "" else format(exact_mass, digits = 12, scientific = FALSE)
  out$neutral_mz[i] <- {
    value <- num_at(info, idx, "mz")
    if (is.na(value)) "" else format(value, digits = 12, scientific = FALSE)
  }
  out$precursor_mz[i] <- if (is.na(precursor_mz)) "" else format(precursor_mz, digits = 12, scientific = FALSE)
  out$precursor_mz_type[i] <- precursor_mz_type
  out$adduct[i] <- text_at(info, idx, c("Adduct", "adduct"))
  out$polarity[i] <- leaf$mode
  out$instrument[i] <- text_at(info, idx, "Instrument")
  out$instrument_type[i] <- text_at(info, idx, "Instrument_type")
  out$inchikey[i] <- text_at(info, idx, c("INCHIKEY.ID", "InChIKey"))
  out$smiles[i] <- text_at(info, idx, "SMILES.ID")
  out$inchi[i] <- text_at(info, idx, "INCHI.ID")
  out$cas[i] <- text_at(info, idx, "CAS.ID")
  out$hmdb_id[i] <- text_at(info, idx, "HMDB.ID")
  out$kegg_id[i] <- text_at(info, idx, "KEGG.ID")
  out$pubchem_id[i] <- text_at(info, idx, c("PUBCHEM.ID", "PubChem.ID"))
  out$chebi_id[i] <- text_at(info, idx, c("CHEBI.ID", "ChEBI.ID"))
  out$knapsack_id[i] <- text_at(info, idx, "KNApSAcK.ID")
  out$splash[i] <- text_at(info, idx, "Splash")
  out$spectrum_type[i] <- spectrum_type
  out$intensity_scale[i] <- intensity_scale
  out$num_peaks[i] <- as.character(formatted$n)
  out$peaks[i] <- formatted$text
  out$submitter[i] <- text_at(info, idx, "Submitter")
  out$status[i] <- text_at(info, idx, "status")
  out$massbank_id[i] <- text_at(info, idx, "MASSBANK.ID")
  out$author[i] <- text_at(info, idx, "Author")
  out$comment_confidence[i] <- text_at(info, idx, "Comment_confidence")
  out$submitter_team[i] <- text_at(info, idx, "Submitter_team")
}

keep_rows <- nzchar(out$spectrum_id)
out <- lapply(out, function(column) column[keep_rows])
raw_spectra <- as.data.frame(out, stringsAsFactors = FALSE)
write.table(
  raw_spectra,
  file = file.path(out_dir, "tidymass-spectra-raw.tsv"),
  sep = "\t", quote = TRUE, qmethod = "double", row.names = FALSE,
  na = "", fileEncoding = "UTF-8"
)

# ---------------------------------------------------------------------------
# Provenance and warnings
# ---------------------------------------------------------------------------

positive_spectra <- sum(raw_spectra$polarity == "positive")
negative_spectra <- sum(raw_spectra$polarity == "negative")
info_out <- data.frame(
  key = c(
    "exporter", "exporter_version", "generated_at", "object_file", "object_name",
    "object_class", "database_version", "database_source", "database_link",
    "database_rt", "license", "info_rows", "compound_rows", "spectra_rows",
    "positive_spectra", "negative_spectra", "skipped_spectra",
    "duplicate_lab_ids", "duplicate_spectrum_keys", "metid_loaded", "note"
  ),
  value = c(
    "scripts/export_tidymass_library.R", exporter_version,
    format(Sys.time(), "%Y-%m-%dT%H:%M:%S%z"),
    object_file, object_name, object_class, db_version, db_source, db_link,
    db_rt, license_arg, as.character(nrow(info)), as.character(nrow(raw_compounds)),
    as.character(nrow(raw_spectra)), as.character(positive_spectra),
    as.character(negative_spectra), as.character(skipped),
    as.character(duplicate_lab_ids), as.character(duplicate_keys), "FALSE",
    "Slots read via attributes; the metid namespace was not loaded."
  ),
  stringsAsFactors = FALSE
)
write.table(
  info_out,
  file = file.path(out_dir, "tidymass-export-info.tsv"),
  sep = "\t", quote = TRUE, qmethod = "double", row.names = FALSE,
  na = "", fileEncoding = "UTF-8"
)
if (length(warnings)) {
  writeLines(warnings, file.path(out_dir, "tidymass-export-warnings.txt"), useBytes = TRUE)
}

cat(
  "exported", object_name, "class", object_class,
  "compounds", nrow(raw_compounds), "spectra", nrow(raw_spectra),
  "skipped", skipped, "\n"
)
