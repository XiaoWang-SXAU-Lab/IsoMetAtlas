# Spectral library schema and source converters

Date: 2026-12-10

Status: **schema and converters implemented and tested.** Spectral-library
search/annotation is not implemented yet. This layer only normalizes public
library records into a canonical table; it does not score, annotate or admit
compounds.

## Why a canonical schema

HMDB, GNPS, MassBank and MoNA publish structurally different files:

| Source | Primary bulk format | Record granularity | Notes |
|---|---|---|---|
| HMDB | ZIP of one XML file per MS/MS spectrum | one spectrum per file | spectrum XML has peaks, ion mode, CE, instrument, SPLASH; **no precursor m/z, name or formula** |
| GNPS | MGF (`ALL_GNPS.mgf`), plus per-library MGF/MSP/JSON | one `BEGIN IONS` block per spectrum | rich MGF metadata: `PEPMASS`, `CHARGE`, `IONMODE`, `NAME`, `SMILES`, `INCHI`, `SPECTRUMID`, `LIBRARYQUALITY` |
| MassBank | text records (`Tag: value`, records end with `//`), also MSP | one text record per spectrum | `CH$`, `AC$`, `MS$`, `PK$` tags; `PK$PEAK` holds peaks |
| MoNA | JSON array (also MSP/SDF exports) | one JSON object per spectrum | `metaData` key/value pairs, `spectrum` string, `splash`, `compound`, `kind` |
| RIKEN ReSpect | MassBank-format records (also PMM MSP) | one record per spectrum | ReSpect records are in MassBank under `MSBNK-RIKEN_ReSpect-*`; PMM uses MSP |

A single record model keeps this variability out of the Rust scoring engine.
The canonical model is language-neutral; the Python implementation uses
dataclasses with validation, and the future Rust reader will mirror the same
columns. It is not an R S4 object; the project does not run R.

## Source details verified in this round

- HMDB downloads: <https://hmdb.ca/downloads> — MS/MS spectra are distributed
  as ZIP archives of individual XML files named like
  `HMDB0000162_ms_ms_spectrum_2235954_experimental.xml`. Tags include `id`,
  `database-id`, `ionization-mode`, `collision-energy-voltage`,
  `instrument-type`, `notes`, `predicted`, `splash-key`, and
  `ms-ms-peaks/ms-ms-peak/{mass-charge,intensity}`. The spectrum XML has no
  precursor m/z and no compound name/formula; those need a separate compound
  metadata join or a neutral-mass/adduct hypothesis.
- GNPS external libraries: <https://external.gnps2.org/gnpslibrary> — the full
  public MGF is `https://external.gnps2.org/gnpslibrary/ALL_GNPS.mgf`; metadata
  keys observed in the real file include `PEPMASS`, `CHARGE`, `MSLEVEL`,
  `SOURCE_INSTRUMENT`, `IONMODE`, `NAME`, `SMILES`, `INCHI`, `INCHIAUX`,
  `SPECTRUMID`, `LIBRARYQUALITY`, `USI`, `SCANS`.
- MassBank record format: <https://massbank.github.io/MassBank-documentation/>
  — records use `Tag: value` lines, multi-line peak blocks and `//`
  terminators. Real example: `MSBNK-AAFC-AC000001` with `CH$NAME`,
  `CH$FORMULA`, `CH$EXACT_MASS`, `CH$LINK: INCHIKEY`,
  `AC$MASS_SPECTROMETRY: ION_MODE`, `COLLISION_ENERGY`,
  `MS$FOCUSED_ION: PRECURSOR_M/Z`, `PRECURSOR_TYPE`, `PK$PEAK`.
- RIKEN ReSpect/PMM: ReSpect is distributed in MassBank-compatible format and
  now appears in MassBank under `MSBNK-RIKEN_ReSpect-*`; PMM distributes MSP
  and raw/peak files. Use `--source riken` for MassBank text or MSP. These are
  MS2 spectra; MS1-level PlantCyc/KEGG/KNApSAcK are in
  [compound-library-schema.md](compound-library-schema.md).
- MoNA downloads: <https://mona.fiehnlab.ucdavis.edu/downloads> — JSON
  (`MoNA-export-All_Spectra.json`) and MSP/SDF exports. JSON records contain
  `compound` (names, InChI/InChIKey, compound `metaData`), top-level
  `metaData` (`precursor m/z`, `precursor type`, `collision energy`,
  `instrument`), a `spectrum` string of `mz:intensity` pairs, `splash`,
  `kind` (for example `In-Silico`) and `library`.

## Canonical record

One row per spectrum in `library-spectra.tsv`:

| Column | Meaning |
|---|---|
| `schema_version` | canonical schema version (`1.0`) |
| `spectrum_id` | source-prefixed unique ID, e.g. `hmdb:HMDB0000001:1`, `gnps:CCMSLIB...`, `massbank:MSBNK-...`, `mona:...`, `msp:...` |
| `source` | `hmdb`, `gnps`, `massbank`, `mona`, `msp` |
| `source_version` / `source_record_id` | source release and native record ID |
| `compound_id` | source-specific compound key (see gaps below) |
| `compound_name`, `formula`, `exact_mass`, `inchikey`, `smiles`, `inchi` | compound metadata when present |
| `adduct` | normalized adduct string, e.g. `[M+H]+`, `[M-H]-` |
| `polarity` | `positive`, `negative`, `unknown` |
| `charge` | signed fragment/precursor charge if known |
| `precursor_mz`, `precursor_mz_type` | observed precursor m/z; type `observed`, `calculated`, `missing` |
| `collision_energy`, `collision_energy_unit` | numeric CE and unit (`NCE`, `eV`, `V`, `%`) |
| `instrument`, `instrument_type` | source metadata |
| `ms_level` | MS level (normally 2) |
| `spectrum_type` | `experimental`, `predicted`, `in_silico`, `unknown` |
| `intensity_scale` | `raw`, `relative_100`, `relative_999`, `unknown` |
| `num_peaks`, `peaks` | peak count and space-separated `mz:intensity` pairs |
| `splash` | SPLASH hash when available |
| `license`, `source_url`, `quality` | provenance and source quality fields |
| `flags` | semicolon-separated warnings, e.g. `missing_precursor_mz`, `missing_adduct`, `predicted_spectrum`, `in_silico_spectrum` |
| `metadata_json` | source-specific metadata preserved as JSON |

Peaks are sorted by m/z. The TSV is written by a standard CSV writer with a tab
delimiter; `metadata_json` and `SMILES` may contain quoted fields, tabs or
newlines. Readers must use a CSV parser, not `line.split("\t")`.

`library-peaks.tsv` (optional, `--write-peaks`) is a long table
`spectrum_id, mz, intensity` for inspection. `library-manifest.json` records
the schema version, source, source version, license, input fingerprint, counts
by polarity/spectrum type/source, and output SHA-256 hashes.

## Source mapping and gaps

| Canonical field | HMDB | GNPS MGF | MassBank | MoNA JSON |
|---|---|---|---|---|
| spectrum id | `database-id` + `id` | `SPECTRUMID`/`SCANS` | `ACCESSION` | `id` |
| compound id | `hmdb:<database-id>` | `gnps:<spectrum id>` (GNPS has no stable compound key in MGF) | `massbank:<InChIKey>` when present, else `massbank:<ACCESSION>` | `mona:<InChIKey>` when present, else record id |
| name/formula/exact mass | **missing in spectrum XML** | `NAME`; formula/exact mass only if present | `CH$NAME`, `CH$FORMULA`, `CH$EXACT_MASS` | `compound.names`, compound `metaData` |
| precursor | **missing** | `PEPMASS` | `MS$FOCUSED_ION: PRECURSOR_M/Z` | `metaData: precursor m/z` |
| adduct | **missing** | `ADDUCT` or name suffix | `PRECURSOR_TYPE` | `metaData: precursor type` |
| polarity | `ionization-mode` | `IONMODE` | `AC$MASS_SPECTROMETRY: ION_MODE` | `metaData: ionization mode`, else adduct sign |
| CE | `collision-energy-voltage` | `COLLISION_ENERGY` if present | `COLLISION_ENERGY` | `metaData: collision energy` |
| predicted/in-silico | `predicted` tag | library quality/name heuristic | usually experimental | `kind`/tags |
| intensity scale | raw | raw | raw (`int.` column) | relative 0–100 |

Important gaps:

- **HMDB spectrum XML has no precursor m/z, name or formula.** The converter
  emits these as missing and adds flags. A usable HMDB search input needs a
  second join to HMDB compound metadata plus an adduct hypothesis. This is a
  deliberate, visible gap, not silently filled with a guessed precursor.
- **GNPS MGF has no stable compound ID.** `compound_id` is the spectrum ID;
  grouping by InChIKey/name must happen later.
- **MassBank `CH$NAME` is multi-valued**; the first name is canonical, all
  tags remain in `metadata_json`.
- **MoNA records can be in-silico** (`kind: In-Silico`); they are flagged and
  should not be mixed with experimental spectra without a policy decision.
- **Licences differ by source and record.** The converter takes
  `--license`; the manifest records it. Do not redistribute restricted
  libraries with the product.

## Usage

```bash
# HMDB: one XML or a directory/ZIP of XML files
python3 -X utf8 scripts/spectral_library.py convert \
  --source hmdb --input hmdb_all_spectra.zip \
  --out-dir libraries/hmdb --source-version hmdb5.0 \
  --license "HMDB academic/non-commercial; verify" \
  --drop-predicted

# GNPS: public MGF
python3 -X utf8 scripts/spectral_library.py convert \
  --source gnps --input ALL_GNPS.mgf \
  --out-dir libraries/gnps --source-version 2026-12 \
  --license "per GNPS library metadata"

# MassBank: one .txt or a directory of records
python3 -X utf8 scripts/spectral_library.py convert \
  --source massbank --input MassBank-data/ \
  --out-dir libraries/massbank --source-version 2026-12 \
  --license "per record (e.g. CC BY-SA)"

# RIKEN ReSpect MassBank records or PMM MSP
python3 -X utf8 scripts/spectral_library.py convert \
  --source riken --input MSBNK-RIKEN_ReSpect-records/ \
  --out-dir libraries/riken --source-version 2026-12 \
  --license "per MassBank/RIKEN record"

# MoNA: JSON array/JSONL, or MSP
python3 -X utf8 scripts/spectral_library.py convert \
  --source mona --input MoNA-export-All_Spectra.json \
  --out-dir libraries/mona --source-version 2026-12 \
  --license "per record"

# generic MSP
python3 -X utf8 scripts/spectral_library.py convert \
  --source msp --input library.msp --out-dir libraries/msp

# validate a canonical table
python3 -X utf8 scripts/spectral_library.py validate \
  --input libraries/mona/library-spectra.tsv
```

`--limit`, `--write-peaks`, `--hash-inputs` are available for smoke tests and
audits. `--hash-inputs` hashes every source file; without it the manifest
stores a path/size fingerprint (much faster for MassBank's tens of thousands of
records).

## Policy decisions

1. **One row per spectrum**, not one row per compound. Multiple spectra per
   compound, CE or adduct are preserved; aggregation happens in annotation.
2. **Missing is explicit.** A missing precursor/adduct/compound name is a flag
   and an empty field, never zero or a guessed value.
3. **No silent filtering.** Predicted and in-silico spectra are converted and
   flagged; `--drop-predicted` is an explicit HMDB option. Annotation must
   choose its evidence policy separately.
4. **Source provenance is required.** The manifest records source, source
   version, licence and input fingerprint; output hashes are recorded.
5. **Canonical IDs are source-prefixed and stable.** Duplicate `spectrum_id`
   values abort the conversion rather than overwrite.
6. **The canonical table is the Rust boundary.** The next engine step is a
   `library.rs` reader and precursor/adduct index over this schema.
7. **MS1 metadata is a separate table.** PlantCyc/KEGG/KNApSAcK and other
   exact-mass resources live in `library-compounds.tsv`
   ([compound-library-schema.md](compound-library-schema.md)); join by InChIKey
   or formula + exact mass, never by row order.

## Next

1. Reuse existing tidymass/metid `databaseClass` objects through
   [tidymass-library-adapter.md](tidymass-library-adapter.md) instead of
   re-downloading HMDB/MassBank/MoNA; the adapter writes this same canonical
   table and flags the metid neutral-mass contract.
2. HMDB compound metadata join (name/formula/exact mass) and an explicit
   precursor/adduct hypothesis policy for HMDB spectra that lack both.
3. Rust reader/index over `library-spectra.tsv`; validate schema and peak
   parsing against this Python writer.
4. Annotation scoring and target-decoy FDR (separate document).
5. A library provenance report that records source release, licence, record
   counts and exclusions per run.

## References

- HMDB downloads: <https://hmdb.ca/downloads>
- GNPS external libraries: <https://external.gnps2.org/gnpslibrary>
- MassBank record format: <https://massbank.github.io/MassBank-documentation/>
- MoNA downloads: <https://mona.fiehnlab.ucdavis.edu/downloads>
- Implementation: `scripts/spectral_library.py`;
  tests: `scripts/tests/test_spectral_library.py`.
