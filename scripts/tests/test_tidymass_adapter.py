#!/usr/bin/env python3
"""Tests for the tidymass/metid databaseClass adapter."""

from __future__ import annotations

import contextlib
import csv
import io
import json
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SCRIPTS = ROOT / "scripts"
sys.path.insert(0, str(SCRIPTS))

import tidymass_adapter as ta  # noqa: E402


def write_tsv(path: Path, rows: list[dict[str, str]], fieldnames: list[str]) -> None:
    with path.open("w", encoding="utf-8", newline="") as handle:
        writer = csv.DictWriter(handle, fieldnames=fieldnames, delimiter="\t")
        writer.writeheader()
        writer.writerows(rows)


INFO = {
    "object_name": "synthetic_ms2",
    "object_file": "/tmp/synthetic_ms2.rda",
    "object_class": "databaseClass",
    "database_version": "2026-01-01",
    "database_source": "Synthetic",
    "database_link": "https://example.invalid/",
    "database_rt": "FALSE",
}

COMPOUND_FIELDS = [
    "Lab.ID",
    "Compound.name",
    "Formula",
    "monoisotopic_molecular_weight",
    "mz",
    "Synonyms",
    "INCHIKEY.ID",
    "SMILES.ID",
    "INCHI.ID",
    "CAS.ID",
    "HMDB.ID",
    "KEGG.ID",
    "PUBCHEM.ID",
    "CHEBI.ID",
    "KNApSAcK.ID",
    "Kingdom",
    "Super_class",
    "Class",
    "Sub_class",
    "status",
]

COMPOUNDS = [
    {
        "Lab.ID": "C001",
        "Compound.name": "Alpha",
        "Formula": "C6H12O6",
        "monoisotopic_molecular_weight": "180.0634",
        "mz": "180.0634",
        "Synonyms": "Alpha{}A",
        "INCHIKEY.ID": "ALPHAKEY",
        "SMILES.ID": "CCO",
        "INCHI.ID": "InChI=1S/alpha",
        "CAS.ID": "50-99-7",
        "HMDB.ID": "HMDB0000001",
        "KEGG.ID": "C001",
        "PUBCHEM.ID": "5793",
        "CHEBI.ID": "4167",
        "KNApSAcK.ID": "C00000001",
        "Kingdom": "Organic compounds",
        "Super_class": "Organic oxygen compounds",
        "Class": "Organooxygen compounds",
        "Sub_class": "Carbohydrates",
        "status": "",
    },
    {
        "Lab.ID": "C002",
        "Compound.name": "Beta",
        "Formula": "",
        "monoisotopic_molecular_weight": "",
        "mz": "200.0",
        "Synonyms": "",
        "INCHIKEY.ID": "",
        "SMILES.ID": "",
        "INCHI.ID": "",
        "CAS.ID": "",
        "HMDB.ID": "",
        "KEGG.ID": "C002",
        "PUBCHEM.ID": "",
        "CHEBI.ID": "",
        "KNApSAcK.ID": "",
        "Kingdom": "",
        "Super_class": "",
        "Class": "",
        "Sub_class": "",
        "status": "",
    },
]

SPECTRUM_FIELDS = [
    "spectrum_id",
    "source_record_id",
    "spectrum_key",
    "compound_lab_id",
    "source_database",
    "source_lab_id",
    "ce_raw",
    "compound_name",
    "formula",
    "exact_mass",
    "neutral_mz",
    "precursor_mz",
    "precursor_mz_type",
    "adduct",
    "polarity",
    "instrument",
    "instrument_type",
    "inchikey",
    "smiles",
    "inchi",
    "cas",
    "hmdb_id",
    "kegg_id",
    "pubchem_id",
    "chebi_id",
    "knapsack_id",
    "splash",
    "spectrum_type",
    "intensity_scale",
    "num_peaks",
    "peaks",
    "submitter",
    "status",
    "massbank_id",
    "author",
    "comment_confidence",
    "submitter_team",
]


def spectrum_row(**overrides: str) -> dict[str, str]:
    row = {field: "" for field in SPECTRUM_FIELDS}
    row.update(
        {
            "spectrum_id": "tidymass:synthetic_ms2:positive:C001:10_eV",
            "source_record_id": "synthetic_ms2:positive:C001:10 eV",
            "spectrum_key": "10 eV",
            "compound_lab_id": "C001",
            "source_database": "HMDB",
            "source_lab_id": "HMDB0000001",
            "ce_raw": "10 eV",
            "compound_name": "Alpha",
            "formula": "C6H12O6",
            "exact_mass": "180.0634",
            "neutral_mz": "180.0634",
            "precursor_mz": "181.070676",
            "precursor_mz_type": "observed",
            "adduct": "[M+H]+",
            "polarity": "positive",
            "instrument": "QTOF",
            "instrument_type": "LC-ESI-QTOF",
            "inchikey": "ALPHAKEY",
            "smiles": "CCO",
            "inchi": "InChI=1S/alpha",
            "cas": "50-99-7",
            "hmdb_id": "HMDB0000001",
            "kegg_id": "C001",
            "pubchem_id": "5793",
            "chebi_id": "4167",
            "splash": "splash10-test",
            "spectrum_type": "experimental",
            "intensity_scale": "relative_100",
            "num_peaks": "2",
            "peaks": "100.000000:50 50.000000:100",
            "submitter": "Tester",
        }
    )
    row.update(overrides)
    return row


def make_export(root: Path) -> Path:
    root.mkdir(parents=True, exist_ok=True)
    write_tsv(
        root / ta.EXPORT_INFO,
        [{"key": key, "value": value} for key, value in INFO.items()],
        ["key", "value"],
    )
    write_tsv(root / ta.RAW_COMPOUNDS, COMPOUNDS, COMPOUND_FIELDS)
    write_tsv(
        root / ta.RAW_SPECTRA,
        [
            spectrum_row(),
            spectrum_row(
                spectrum_id="tidymass:synthetic_ms2:positive:C002:unknown",
                source_record_id="synthetic_ms2:positive:C002:unknown",
                compound_lab_id="C002",
                compound_name="Beta",
                formula="",
                exact_mass="",
                neutral_mz="200.0",
                precursor_mz="",
                precursor_mz_type="missing",
                adduct="[M+H]+",
                ce_raw="Unknown_1",
                instrument="",
                instrument_type="",
                inchikey="",
                smiles="",
                inchi="",
                cas="",
                hmdb_id="",
                kegg_id="C002",
                pubchem_id="",
                chebi_id="",
                splash="",
                num_peaks="1",
                peaks="60.000000:100",
            ),
            spectrum_row(
                spectrum_id="tidymass:synthetic_ms2:negative:C002:20_eV",
                source_record_id="synthetic_ms2:negative:C002:20 eV",
                compound_lab_id="C002",
                compound_name="Beta",
                polarity="negative",
                adduct="[M-H]-",
                precursor_mz="199.0",
                precursor_mz_type="observed",
                spectrum_type="in_silico",
                peaks="80.000000:100",
                num_peaks="1",
            ),
        ],
        SPECTRUM_FIELDS,
    )
    return root


class TidymassAdapterTests(unittest.TestCase):
    def test_build_compound_falls_back_to_neutral_mz(self) -> None:
        context = ta.ExportContext(INFO, Path("/tmp/export"))
        first = ta.build_compound(COMPOUNDS[0], context, license="test")
        second = ta.build_compound(COMPOUNDS[1], context, license="test")
        assert first is not None and second is not None
        self.assertEqual(first.compound_id, "tidymass:synthetic_ms2:inchikey:ALPHAKEY")
        self.assertEqual(second.compound_id, "tidymass:synthetic_ms2:kegg:C002")
        self.assertEqual(first.exact_mass, 180.0634)
        self.assertEqual(first.mass_source, "monoisotopic_molecular_weight")
        self.assertEqual(first.synonyms, ["Alpha", "A"])
        self.assertEqual(first.compound_class, "Organic compounds > Organic oxygen compounds > Organooxygen compounds > Carbohydrates")
        self.assertEqual(second.exact_mass, 200.0)
        self.assertEqual(second.mass_source, "tidymass_mz_neutral_contract")
        self.assertIn("tidymass_mz_neutral_mass_contract", second.flags)
        self.assertIn("missing_formula", second.flags)

    def test_build_spectrum_calculates_missing_precursor(self) -> None:
        context = ta.ExportContext(INFO, Path("/tmp/export"))
        first = ta.build_spectrum(spectrum_row(), context, license="test")
        second = ta.build_spectrum(
            spectrum_row(
                spectrum_id="tidymass:synthetic_ms2:positive:C002:unknown",
                compound_lab_id="C002",
                compound_name="Beta",
                formula="",
                exact_mass="",
                neutral_mz="200.0",
                precursor_mz="",
                precursor_mz_type="missing",
                adduct="[M+H]+",
                ce_raw="Unknown_1",
                inchikey="",
                hmdb_id="",
                kegg_id="C002",
                cas="",
                pubchem_id="",
                chebi_id="",
                peaks="60.000000:100",
            ),
            context,
            license="test",
        )
        assert first is not None and second is not None
        self.assertEqual(first.polarity, "positive")
        self.assertEqual(first.collision_energy, 10.0)
        self.assertEqual(first.collision_energy_unit, "eV")
        self.assertEqual(first.compound_id, "tidymass:synthetic_ms2:inchikey:ALPHAKEY")
        self.assertEqual(second.compound_id, "tidymass:synthetic_ms2:kegg:C002")
        self.assertAlmostEqual(second.precursor_mz or 0, 201.007276466621, places=6)
        self.assertEqual(second.precursor_mz_type, "calculated")
        self.assertIn("precursor_calculated_from_neutral_mass", second.flags)
        self.assertEqual(second.exact_mass, 200.0)
        self.assertIn("tidymass_mz_neutral_mass_contract", second.flags)

    def test_convert_intermediate_writes_and_validates(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            source = make_export(root / "export")
            out = root / "out"
            result = ta.convert_exports(
                [source],
                out,
                license="test",
                source_version="",
                drop_predicted=True,
            )
            self.assertEqual(result["spectra"], 2)
            self.assertEqual(result["compounds"], 2)
            self.assertEqual(result["spectra_validation"]["invalid"], [])
            self.assertEqual(result["compound_validation"]["invalid"], [])
            with (out / "library-spectra.tsv").open(encoding="utf-8", newline="") as handle:
                rows = list(csv.DictReader(handle, delimiter="\t"))
            self.assertEqual([row["spectrum_id"] for row in rows], [
                "tidymass:synthetic_ms2:positive:C001:10_eV",
                "tidymass:synthetic_ms2:positive:C002:unknown",
            ])
            self.assertEqual(rows[0]["peaks"], "50.000000:100 100.000000:50")
            manifest = json.loads((out / "tidymass-adapter-manifest.json").read_text(encoding="utf-8"))
            self.assertEqual(manifest["counts"]["spectra"], 2)
            self.assertEqual(manifest["counts"]["by_source_database"], {"HMDB": 2})

    def test_compounds_with_same_inchikey_are_merged(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            source = make_export(root / "export")
            # A second spectrum-level Lab.ID for the same InChIKey must not
            # create a second compound row.
            duplicate = dict(COMPOUNDS[0])
            duplicate["Lab.ID"] = "C001_spectrum_2"
            duplicate["Synonyms"] = "Second"
            write_tsv(source / ta.RAW_COMPOUNDS, COMPOUNDS + [duplicate], COMPOUND_FIELDS)
            out = root / "out"
            result = ta.convert_exports([source], out, license="test", source_version="")
            self.assertEqual(result["compounds"], 2)
            with (out / "library-compounds.tsv").open(encoding="utf-8", newline="") as handle:
                rows = {row["compound_id"]: row for row in csv.DictReader(handle, delimiter="\t")}
            merged = rows["tidymass:synthetic_ms2:inchikey:ALPHAKEY"]
            self.assertIn("Second", json.loads(merged["synonyms"]))
            metadata = json.loads(merged["metadata_json"])
            self.assertEqual(metadata["tidymass_merged_source_record_ids"], ["synthetic_ms2:C001_spectrum_2"])

    def test_cli_convert_and_validate(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            source = make_export(root / "export")
            out = root / "out"
            with contextlib.redirect_stdout(io.StringIO()):
                rc = ta.main(
                    [
                        "convert",
                        "--input",
                        str(source),
                        "--out-dir",
                        str(out),
                        "--license",
                        "test",
                    ]
                )
            self.assertEqual(rc, 0)
            self.assertTrue((out / "library-spectra.tsv").exists())
            self.assertTrue((out / "library-compounds.tsv").exists())
            with contextlib.redirect_stdout(io.StringIO()):
                rc = ta.main(["validate", "--input", str(out)])
            self.assertEqual(rc, 0)

    @unittest.skipUnless(shutil.which("Rscript"), "Rscript is not installed")
    def test_r_export_roundtrip(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            rds = root / "synthetic.rds"
            create = r'''
args <- commandArgs(TRUE)
info <- data.frame(
  Lab.ID = "A1", Compound.name = "Alpha", Formula = "C6H12O6",
  monoisotopic_molecular_weight = 180.0634, mz = 180.0634,
  stringsAsFactors = FALSE
)
data <- list(
  Spectra.positive = list(A1 = list("10 eV" = data.frame(
    mz = c(100, 50), intensity = c(50, 100)
  ))),
  Spectra.negative = list()
)
obj <- structure(
  list(),
  database.info = list(Version = "test-v1", Source = "Synthetic", Link = "", RT = "FALSE"),
  spectra.info = info,
  spectra.data = data
)
class(obj) <- "databaseClass"
saveRDS(obj, args[1])
'''
            subprocess.run(
                ["Rscript", "-e", create, str(rds)],
                check=True,
                capture_output=True,
                text=True,
            )
            out = root / "out"
            with contextlib.redirect_stdout(io.StringIO()):
                rc = ta.main(
                    [
                        "convert",
                        "--input",
                        str(rds),
                        "--out-dir",
                        str(out),
                        "--license",
                        "test",
                    ]
                )
            self.assertEqual(rc, 0)
            self.assertTrue((out / "tidymass-export" / ta.EXPORT_INFO).exists())
            with (out / "library-spectra.tsv").open(encoding="utf-8", newline="") as handle:
                rows = list(csv.DictReader(handle, delimiter="\t"))
            self.assertEqual(len(rows), 1)
            self.assertEqual(rows[0]["compound_id"], "tidymass:synthetic:A1")
            self.assertEqual(rows[0]["source_version"], "test-v1")
            self.assertEqual(rows[0]["precursor_mz"], "")
            self.assertIn("missing_precursor_mz", rows[0]["flags"])


if __name__ == "__main__":
    unittest.main()
