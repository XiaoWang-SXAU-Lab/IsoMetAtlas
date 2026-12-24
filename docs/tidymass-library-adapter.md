# tidymass / metid library adapter

Date: 2026-12-10

Status: **adapter implemented and tested.** This layer converts an existing
tidymass/metid `databaseClass` object into the project's canonical spectral and
compound tables. It does not perform library matching, scoring or annotation.

## Why this adapter

The legacy tidymass pipelines already produced useful `databaseClass` objects:

- `massdbbuildin/data/{hmdb_ms2,massbank_ms2,mona_ms2}.rda` (published public
  spectra);
- `MetMiner-KEGG-gmx-001/{kegg_gmx_ms1,kegg_gmx_ms2}.rda` (soybean KEGG
  organism database; the MS2 object is KEGG-ID-linked HMDB/MassBank/MoNA
  spectra, not KEGG spectra);
- any other library built with `metid::construct_database()` or
  `metid::construct_mona_database()`.

Re-downloading and re-parsing the same public records would waste time and
could change versions. The adapter instead reads those objects once, records
their provenance, and writes the canonical tables used by the new engine.

**No metid runtime dependency.** A `databaseClass` S4 object stores its slots
as attributes (`database.info`, `spectra.info`, `spectra.data`). The R exporter
reads those attributes directly with `attr()`; it never calls `library(metid)`
or `methods::slot()`. This matters on macOS/Synology volumes where loading the
full metid namespace (Bioconductor/MSnbase dependency tree) can take minutes or
stall. The only R requirement is a working `Rscript`.

## Two-stage contract

```text
.rda / .rds  (databaseClass)
      │  scripts/export_tidymass_library.R   (R, no metid namespace)
      ▼
tidymass-compounds-raw.tsv
tidymass-spectra-raw.tsv
tidymass-export-info.tsv
      │  scripts/tidymass_adapter.py          (Python, canonical mapping)
      ▼
library-spectra.tsv                       (MS2 schema 1.0)
library-compounds.tsv                     (compound schema 1.0)
library-manifest.json
library-compound-manifest.json
tidymass-adapter-manifest.json
```

The intermediate files are deliberately retained under
`<out-dir>/tidymass-export/` by default. They are the audit trail for the R
mapping and can be re-fed to Python without re-running R:

```bash
python3 -X utf8 scripts/tidymass_adapter.py convert \
  --input libraries/mona-tidymass/tidymass-export \
  --out-dir libraries/mona-tidymass-recheck --license "same terms"
```

## `databaseClass` structure observed

All tested objects use the metid slots:

| Slot | Type | Meaning |
|---|---|---|
| `database.info` | list | `Version`, `Source`, `Link`, `Creater`, `Email`, `RT`, sometimes `Organism`/`Description` |
| `spectra.info` | data.frame | one row per spectrum (massdbbuildin HMDB/MassBank/MoNA) or one row per compound (KEGG gmx MS2) |
| `spectra.data` | list | `Spectra.positive` and `Spectra.negative`; nested by compound ID and CE |

Nested spectrum lookup:

```r
spectra.data$Spectra.positive[[compound_id]][[collision_energy]]
# a data.frame with columns mz, intensity
```

For KEGG gmx MS2 the second key is not a bare CE but
`<source_database>__<source_lab_id>__<CE>`, for example
`HMDB__HMDB0000002_1_shen__10`. The exporter splits on `__` into source, lab ID
and CE. A compound-level `spectra.info` row may contain `{}`-joined lists in
`source_database`, `source_lab_id` and `source_compound_name`; the key's source
prefix is authoritative, and those lists are used only when the nested key has
no source prefix (the source-list order is not a reliable join).

Observed object shapes:

| Object | `spectra.info` rows | Nested spectra | Shape |
|---|---:|---:|---|
| `kegg_gmx_ms1` | 1,308 | 0 | MS1-only; `spectra.data` has empty positive/negative lists |
| `kegg_gmx_ms2` | 628 (compound-level) | 25,426 (15,539 pos / 9,887 neg) | compound row + `source__lab__CE` keys |
| `mona_ms2` | 5,000 (spectrum-level) | 5,000 (2,868 pos / 2,132 neg) | one row and one nested spectrum per record |
| `hmdb_ms2` | 64,720 (spectrum-level) | 64,720 | one row and one nested spectrum per record |
| `massbank_ms2` | 89,826 (spectrum-level) | 89,826 | one row and one nested spectrum per record |

An MS1-only object such as `kegg_gmx_ms1` writes 1,308 compound rows and a
header-only `library-spectra.tsv`; pass `--skip-spectra` if you do not want the
empty table.

Full exports on the Mac (local `/tmp`, no metid namespace loaded) took 34.7 s
for HMDB and 48.2 s for MassBank. Canonical results:

| Object | Spectra | Compounds after merge | Peaks | Missing precursor |
|---|---:|---:|---:|---:|
| `hmdb_ms2` | 64,720 | 4,050 | 2,235,091 | 30,600 |
| `massbank_ms2` | 89,826 | 17,943 | 3,459,262 | 20,359 |
| `mona_ms2` | 5,000 | 1,865 | 294,511 | 0 |
| `kegg_gmx_ms2` | 25,426 | 628 | 762,506 | 25,426 |

The HMDB/MassBank missing-precursor cases are records whose upstream adduct
field is empty or not in the recognized adduct table; the adapter leaves them
missing rather than guessing. Run these full exports as a preparation job, not
inside an interactive analysis.

## Intermediate columns

`tidymass-compounds-raw.tsv` keeps the structured `spectra.info` fields (it
drops only very large free-text/`from_which_*` columns; the original `.rda`
remains the full source) and adds:

| Column | Meaning |
|---|---|
| `object_name`, `object_file`, `object_class` | source object provenance |
| `database_version`, `database_source`, `database_link`, `database_rt` | `database.info` values |

`tidymass-spectra-raw.tsv` has one row per nested spectrum:

| Column | Meaning |
|---|---|
| `spectrum_id` | stable adapter ID `tidymass:<object>:<mode>:<compound>:<key>` |
| `source_record_id` | `<object>:<mode>:<compound>:<nested key>` |
| `spectrum_key` | nested `spectra.data` key (CE, or `source__lab__CE`) |
| `compound_lab_id` | outer `spectra.data` name (metid `Lab.ID`) |
| `source_database`, `source_lab_id` | upstream source parsed from the nested key |
| `ce_raw` | collision energy as stored (may be `10`, `30(NCE)`, `15 eV`, `Unknown_1`, `Ramp_5-60_V`) |
| `compound_name`, `formula`, `exact_mass`, `neutral_mz` | compound metadata |
| `precursor_mz`, `precursor_mz_type` | observed precursor, polarity-specific `mz.pos`/`mz.neg`, or `missing` |
| `adduct`, `polarity`, `instrument`, `instrument_type` | spectrum metadata |
| `inchikey`, `smiles`, `inchi`, `cas`, `hmdb_id`, `kegg_id`, `pubchem_id`, `chebi_id`, `knapsack_id` | cross-references |
| `splash`, `spectrum_type`, `intensity_scale` | quality/type |
| `num_peaks`, `peaks` | sorted space-separated `mz:intensity` pairs |
| `submitter`, `status`, `massbank_id`, `author`, `comment_confidence`, `submitter_team` | selected metadata |

`tidymass-export-info.tsv` is a key/value table with exporter version,
generated time, object name/class, database info, counts and
`metid_loaded=FALSE`.

## Canonical mapping and semantics

| Canonical field | tidymass source | Rule |
|---|---|---|
| `source` | adapter | always `tidymass`; upstream source is in `metadata_json` |
| `spectrum_id` | nested spectrum | `tidymass:<object>:<mode>:<compound>:<key>`; duplicate IDs get `#2` |
| `compound_id` | stable key | `tidymass:<object>:<key>`; key priority InChIKey → HMDB ID → KEGG ID → `Lab.ID` |
| `exact_mass` | `monoisotopic_molecular_weight` → `exact_mass` → `mz` | `mz` is metid's **neutral mass** contract; using it adds `tidymass_mz_neutral_mass_contract` |
| `precursor_mz` | `Precursor_mz` → `mz.pos`/`mz.neg` → neutral + adduct | observed / calculated / missing; never silently set from row order |
| `adduct` | `Adduct` / `adduct` | normalized to `[M+H]+`, `[M-H]-`, ... |
| `polarity` | `Spectra.positive`/`Spectra.negative` | mode name is authoritative; `Polarity` is not trusted to override it |
| `collision_energy` | `CE` or nested key | numeric part parsed; unit `NCE`, `eV`, `V`, `%` when present |
| `spectrum_type` | `status`, `Comments`, `Description` | `in_silico`/`predicted` detected; otherwise `experimental` |
| `intensity_scale` | nested intensities | `relative_100` when max ≤ 100.5, else `raw` |
| `compound_class` | `Kingdom > Super_class > Class > Sub_class` | joined with ` > ` |
| `synonyms` | `Synonyms` | split on `{}` or spaced ` // ` |
| `links` | CAS/PubChem/KEGG/ChEBI/HMDB/KNApSAcK/MassBank IDs | non-empty only |

### Compound identity is separate from spectrum identity

`Lab.ID` in HMDB and MoNA is a **spectrum** identifier
(`HMDB0000001_1_shen`, `EMBL-MCF_spec10104`), not a compound identifier. Using
it for `compound_id` would create one compound row per spectrum. The adapter
therefore uses a stable key in this order:

1. InChIKey → `tidymass:<object>:inchikey:<InChIKey>`;
2. HMDB ID → `tidymass:<object>:hmdb:<HMDB.ID>`;
3. KEGG ID → `tidymass:<object>:kegg:<KEGG.ID>`;
4. `Lab.ID` only when none of the above exists.

Multiple spectra with the same key are folded into one compound row; missing
fields are filled from later records, synonyms/taxonomy/links are unioned, and
the source record IDs are kept in
`metadata_json.tidymass_merged_source_record_ids`. Examples from the old
objects:

- MoNA: 5,000 spectra → **1,865** InChIKey compounds in the canonical table.
- KEGG gmx MS2: 25,426 spectra → **628** KEGG compounds.
- HMDB: 64,720 spectra; `INCHIKEY.ID`/`HMDB.ID` are present in `spectra.info`,
  so spectra of the same compound merge instead of producing 64,720 compound
  rows (the canonical table has 4,050).

Important limitations:

- **KEGG gmx MS2 has no precursor m/z.** Its `spectra.info` retains the neutral
  `mz` but not the source adduct. The adapter therefore writes
  `precursor_mz_type=missing` for all 25,426 KEGG gmx MS2 spectra. Do not invent
  an adduct from the KEGG compound alone; the upstream spectrum may have been
  [M+H]+, [M-H]-, [M+Na]+ or another species.
  - **Recovery opportunity:** the MetMiner builder (`fct_api_kegg.R`) stores
    `source_database`, `source_lab_id` and the nested CE key, but drops the
    source spectrum's `Adduct`/`Precursor_mz`. Those three values are enough to
    look the spectrum up again in the original `massdbbuildin` object and
    recover its precursor/adduct. The current adapter does not perform this
    join automatically; it should be an explicit enrichment step with its own
    manifest and mismatch counts.
- **`mz` is not precursor m/z.** In metid's contract it is the neutral mass.
  Treating it as a precursor would shift every search by the adduct mass. The
  adapter uses it only as an exact-mass fallback and flags that choice.
- **`precursor_calculated_from_neutral_mass`** is set only for recognizable
  1:1/2:1 adducts (`[M+H]+`, `[M+Na]+`, `[M+NH4]+`, `[M-H]-`, `[M+Cl]-`,
  `[M+HCOO]-`, `[M+CH3COO]-`, `[M+2H]2+`, ...). The result is marked
  `precursor_mz_type=calculated`; it is not observed evidence.
- **Free-text metadata is not duplicated.** `Description`, `Comments` and
  `from_which_*` columns are omitted from the raw compound TSV to keep the
  intermediate manageable. The original `.rda` and the canonical
  `metadata_json` keep the selected provenance needed for audits.
- **Licences remain upstream.** `--license` is recorded in both canonical
  manifests, but the adapter cannot grant redistribution rights for HMDB,
  MassBank, MoNA or KEGG content.
- **`mass_dataset` is not a library.** A tidymass `mass_dataset` object stores
  project measurements (`expression_data`, `sample_info`, `variable_info`,
  `ms2_data`); it is not a `databaseClass` library. The adapter deliberately
  accepts `databaseClass`-like objects with `spectra.info`/`spectra.data` and
  rejects a `mass_dataset` rather than treating its slots as spectra.

## Usage

Convert one object:

```bash
python3 -X utf8 scripts/tidymass_adapter.py convert \
  --input /path/to/mona_ms2.rda \
  --out-dir libraries/mona-tidymass \
  --license "MoNA record licences; verify redistribution"
```

Convert a directory of objects (for example all three `massdbbuildin`
libraries) into one canonical pair:

```bash
python3 -X utf8 scripts/tidymass_adapter.py convert \
  --input /path/to/massdbbuildin/data \
  --out-dir libraries/tidymass-builtin \
  --license "per upstream record"
```

Convert an existing intermediate directory without R:

```bash
python3 -X utf8 scripts/tidymass_adapter.py convert \
  --input libraries/mona-tidymass/tidymass-export \
  --out-dir libraries/mona-tidymass \
  --license "MoNA record licences"
```

Validate the canonical outputs:

```bash
python3 -X utf8 scripts/tidymass_adapter.py validate \
  --input libraries/tidymass-builtin
```

Useful options:

| Option | Effect |
|---|---|
| `--object NAME` | select one object from a multi-object `.rda` |
| `--skip-spectra` / `--skip-compounds` | write only one canonical table |
| `--limit-spectra N` / `--limit-compounds N` | smoke tests |
| `--drop-predicted` | drop `predicted`/`in_silico` spectra |
| `--write-peaks` | also write `library-peaks.tsv` |
| `--intermediate-dir DIR` | keep R exports somewhere other than `<out-dir>/tidymass-export` |
| `--no-keep-intermediate` | delete a newly created R export after conversion; an input export directory or an explicit `--intermediate-dir` is never deleted |
| `--force-export` | re-run R even if a complete export exists |
| `--rscript PATH` | use a specific R installation |
| `--rscript-timeout SECONDS` | guard against a stalled R process (default 3600) |

## Verification

```bash
python3 -I -m unittest discover -s scripts/tests -p 'test_tidymass_adapter.py' -v
python3 -I -m unittest discover -s scripts/tests -v
```

The adapter tests cover:

- compound exact-mass fallback and flags;
- missing-precursor calculation from neutral mass + adduct;
- merging multiple spectrum-level records that share an InChIKey;
- canonical write/validate and adapter manifest counts;
- the CLI convert/validate path;
- an optional R round-trip using a synthetic `.rds` object (skipped when
  `Rscript` is not installed).

The full Python suite is 56 tests as of 2026-12-10.

## Next

1. Run full HMDB and MassBank exports as a preparation job and record counts,
   timing and output hashes in the manifest. The full canonical TSVs are large
   (about 130 MB for HMDB and 190 MB for MassBank), so the future Rust reader
   should stream rows/index by precursor rather than load the whole table.
2. Add an optional KEGG pathway export from `kegg_gmx_pathway.rda` if pathway
   evidence becomes part of candidate review.
3. Add an explicit KEGG gmx source-repair step: use
   `source_database + source_lab_id + CE` to re-read the original
   `massdbbuildin` object and recover `adduct`/`precursor_mz`, with mismatch
   counts and a separate manifest.
4. Decide whether a missing precursor on KEGG gmx MS2 should be excluded from
   spectral matching or matched only by neutral-loss/fragment evidence.
5. Join `library-spectra.tsv` to `library-compounds.tsv` by InChIKey, then
   cross-reference IDs, then formula + exact mass.

## References

- metid: <https://github.com/tidymass/metid>
- tidymass: <https://www.tidymass.org/>
- Implementation: `scripts/export_tidymass_library.R`,
  `scripts/tidymass_adapter.py`;
  tests: `scripts/tests/test_tidymass_adapter.py`.
- Canonical schemas: [spectral-library-schema.md](spectral-library-schema.md),
  [compound-library-schema.md](compound-library-schema.md).
