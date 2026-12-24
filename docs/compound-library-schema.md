# MS1 compound metadata schema and converters

Date: 2026-12-10

Status: **schema and converters implemented and tested.** This is the
compound-metadata layer used for exact-mass/adduct candidate search and for
enriching MS2 library records. It does not perform annotation, FDR or library
admission.

## Why a separate MS1 schema

PlantCyc, KEGG COMPOUND and KNApSAcK are not spectral libraries. They provide
compound names, formulas, monoisotopic/exact masses and identifiers, but no
fragment spectra. Forcing them into the MS2 `LibrarySpectrum` table would mix
two different kinds of evidence.

The project therefore has two canonical tables:

| Table | Unit | Use |
|---|---|---|
| `library-spectra.tsv` | one MS2 spectrum | fragment/library matching |
| `library-compounds.tsv` | one compound record | exact-mass/adduct candidate search, identifier enrichment |

They are joined explicitly, not merged silently. The preferred join key is
InChIKey, then KEGG/PubChem/CAS identifiers, then formula + exact mass within a
declared ppm tolerance.

## Source formats verified in this round

### KNApSAcK

- KNApSAcK Core / ToyoDB exports are CSV/TSV. The ToyoDB mirror exposes the
  `knapsack_core` table as CSV/JSON/RDF; the community `Knapsack__V1_1.csv`
  dump uses the header
  `knapsack_id,compound_name,molecular_formula,exact_mass,cas,inchikey`.
- The official export may provide `C_ID`, `Metabolite`, `Molecular Formula`,
  `Organism`, `Kingdom`, `Family`, `Genus`, `SMILES`, `InChI`, `InChIKey`, but
  may not include a separate exact-mass column. The converter uses the exact
  mass column when present; otherwise it leaves `exact_mass` empty and flags
  `missing_exact_mass` rather than guessing from formula.
- Copyright/redistribution restrictions apply; the converter records the
  `--license` string.

### KEGG COMPOUND

- KEGG REST `https://rest.kegg.jp/get/<id>` returns a flat-file entry;
  `https://rest.kegg.jp/list/compound` returns a tab-delimited ID/name list.
  Bulk flat files are also available from KEGG FTP (licence required).
- COMPOUND entries use `ENTRY`, `NAME` (multi-line, `;`-separated), `FORMULA`,
  `EXACT_MASS`, `MOL_WEIGHT`, `DBLINKS` (CAS, PubChem, ChEBI, etc.), `PATHWAY`,
  `COMMENT`, and `///` record terminators.
- The flat file does not provide InChIKey or SMILES directly; use DBLINKS
  (CAS/PubChem/ChEBI) for later enrichment. The converter records these links
  and flags missing InChIKey/SMILES.

### PlantCyc / Pathway Tools

- PlantCyc complete databases are available after a free licence agreement.
  Pathway Tools flat files include `compounds.dat`; BioPAX/Ocelot and
  SmartTable exports are alternatives.
- `compounds.dat` is attribute-value text: `ATTRIBUTE - value` records
  terminated by `//`. Relevant attributes: `UNIQUE-ID`, `COMMON-NAME`,
  `SYNONYMS`, `CHEMICAL-FORMULA`, `MONOISOTOPIC-MW`, `MOLECULAR-WEIGHT`,
  `INCHI`, `INCHI-KEY` (when present), `SMILES`, `DBLINKS`, `PATHWAYS`,
  `TYPES`, `SPECIES`.
- `CHEMICAL-FORMULA` is often element-pair syntax such as
  `(C 6) (H 12) (O 6)`, not `C6H12O6`; the converter normalizes it.
- PlantCyc is a pathway database: many compounds lack spectra, and the
  `compounds.dat` file contains only compounds used in that database's
  pathways. Licence terms are recorded in the manifest.

### RIKEN plant resources

- **RIKEN ReSpect** (plant MS/MS spectra) is distributed in MassBank-compatible
  format. The records now appear in MassBank under accessions prefixed
  `MSBNK-RIKEN_ReSpect-` (for example `PM...`, `PS...`, `PT...`). Use the MS2
  converter with `--source riken` on MassBank text or MSP.
- **RIKEN Plant Metabolome MetaDatabase (PMM)** distributes mass spectra as
  NIST MSP (often zipped), plus raw/peak files. Use `--source riken` for MSP.
- These are MS2 resources; they are handled by `library-spectra.tsv`, not by
  the MS1 compound table. RIKEN compound metadata, if needed, should be
  exported separately.

## Canonical compound columns

One row per compound record in `library-compounds.tsv`:

| Column | Meaning |
|---|---|
| `schema_version` | compound schema version (`1.0`) |
| `compound_id` | source-prefixed stable ID, e.g. `knapsack:C00000001`, `kegg:C00031`, `plantcyc:CPD-123` |
| `source` / `source_version` / `source_record_id` | provenance |
| `compound_name` | preferred name |
| `synonyms` | JSON list |
| `formula` | normalized formula (e.g. `C6H12O6`) |
| `exact_mass` | monoisotopic mass when available |
| `mass_type` | `monoisotopic`, `average`, `unknown` |
| `mass_source` | which field/source supplied the mass |
| `inchikey`, `smiles`, `inchi` | structure identifiers when available |
| `cas`, `pubchem_id`, `kegg_id`, `chebi_id`, `hmdb_id` | cross-reference IDs |
| `links` | JSON dict of all source cross-references |
| `compound_class` | source class/type, when present |
| `pathways` | JSON list of pathway identifiers/names |
| `taxonomy` | JSON list of organism/family/genus values (KNApSAcK) |
| `license`, `source_url` | provenance |
| `flags` | e.g. `missing_formula`, `missing_exact_mass`, `missing_inchikey`, `mass_type_unknown` |
| `metadata_json` | source-specific fields preserved verbatim |

`library-compound-manifest.json` records source, version, licence, input
fingerprint, counts by source/mass type, and coverage of formula/exact
mass/InChIKey/KEGG/PubChem/CAS plus output SHA-256.

## Source mapping

| Canonical field | KNApSAcK | KEGG COMPOUND | PlantCyc |
|---|---|---|---|
| id | `C_ID` (or `knapsack_id`) | `ENTRY` | `UNIQUE-ID` |
| name | `Metabolite` / `compound_name` | `NAME` (first) | `COMMON-NAME` |
| synonyms | name splits | remaining `NAME` values | `SYNONYMS` |
| formula | `Molecular Formula` | `FORMULA` | `CHEMICAL-FORMULA` normalized |
| exact mass | `exact_mass` / `monoisotopic_mass` | `EXACT_MASS` | `MONOISOTOPIC-MW` |
| average mass | `Molecular Weight` | `MOL_WEIGHT` | `MOLECULAR-WEIGHT` |
| InChIKey | `InChIKey` | via DBLINKS enrichment | `INCHI-KEY` when present |
| SMILES / InChI | columns | not in flat file | `SMILES` / `INCHI` |
| cross-refs | CAS | `DBLINKS` | `DBLINKS` |
| pathways | none | `PATHWAY` | `PATHWAYS` |
| taxonomy | Organism/Kingdom/Family/Genus | none | `SPECIES` when present |

## Usage

```bash
# KNApSAcK CSV/TSV
python3 -X utf8 scripts/compound_library.py convert \
  --source knapsack --input Knapsack__V1_1.csv \
  --out-dir libraries/knapsack --source-version 2026-12 \
  --license "KNApSAcK terms; verify redistribution"

# KEGG COMPOUND flat files (one file or a directory)
python3 -X utf8 scripts/compound_library.py convert \
  --source kegg --input kegg-compound/ \
  --out-dir libraries/kegg --source-version 2026-12 \
  --license "KEGG academic/non-commercial"

# PlantCyc compounds.dat (file or directory)
python3 -X utf8 scripts/compound_library.py convert \
  --source plantcyc --input plantcyc_compounds.dat \
  --out-dir libraries/plantcyc --source-version 2026-12 \
  --license "PlantCyc licence agreement"

python3 -X utf8 scripts/compound_library.py validate \
  --input libraries/kegg/library-compounds.tsv

# RIKEN ReSpect / PMM spectra (MS2 layer)
python3 -X utf8 scripts/spectral_library.py convert \
  --source riken --input MSBNK-RIKEN_ReSpect-records/ \
  --out-dir libraries/riken --source-version 2026-12 \
  --license "per MassBank/RIKEN record"
```

## Design decisions and gaps

1. **MS1 and MS2 stay separate.** A compound table row is not a spectrum; a
   spectrum row is not a compound identity. Join explicitly.
2. **No mass guessing.** If a source provides only a formula and no exact mass,
   `exact_mass` stays empty. Computing it requires a formula parser and a
   monoisotopic mass table; that is a separate, testable step.
3. **Mass type is explicit.** `EXACT_MASS` / `MONOISOTOPIC-MW` are
   monoisotopic; `MOL_WEIGHT` is average; `mw` without a documented meaning is
   `unknown` and flagged.
4. **KNApSAcK exact mass coverage varies by export.** Check
   `library-compound-manifest.json` before relying on it.
5. **KEGG lacks InChIKey/SMILES in COMPOUND flat files.** Use CAS/PubChem/
   ChEBI links for enrichment; do not infer structures.
6. **PlantCyc is licence-gated and pathway-scoped.** The compounds file is not
   a complete phytochemical library; document the release and scope.
7. **RIKEN ReSpect is MS2, not MS1.** It is handled by the spectral converter
   with `--source riken`; do not put it in the compound table.

## Next

1. A `join` step: link `library-spectra.tsv` to `library-compounds.tsv` by
   InChIKey, then KEGG/PubChem/CAS, then formula + exact mass within ppm;
   write an auditable `library-links.tsv`.
2. Reuse tidymass/metid compound metadata via
   [tidymass-library-adapter.md](tidymass-library-adapter.md); it merges
   spectrum-level HMDB/MoNA records by InChIKey/HMDB/KEGG ID before writing
   `library-compounds.tsv`.
3. Rust exact-mass/adduct candidate search over `library-compounds.tsv`.
4. HMDB compound metadata join to fill the HMDB spectrum table's missing
   name/formula/precursor.
5. RIKEN PMM/ReSpect provenance report (record counts, accession prefixes,
   licence) and RIKEN compound metadata if a machine-readable export exists.

## References

- KNApSAcK Core / ToyoDB: <https://www.knapsackfamily.com/knapsack_core/top.php>,
  <http://togodb.biosciencedbc.jp/togodb/view/knapsack_core>
- KEGG API and entry format: <https://www.kegg.jp/kegg/docs/keggapi.html>,
  <https://www.kegg.jp/kegg/docs/dbentry.html>
- Pathway Tools flat-file format:
  <https://www.pathwaytools.net/flatfile-format.html>
- PlantCyc downloads: <https://plantcyc.org/data-downloads/>
- RIKEN ReSpect/MassBank and PMM:
  <https://massbank.eu/MassBank/>, <https://metabobank.riken.jp/>
- Implementation: `scripts/compound_library.py`;
  tests: `scripts/tests/test_compound_library.py`.
