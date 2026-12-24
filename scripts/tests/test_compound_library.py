#!/usr/bin/env python3
"""Synthetic regressions for the MS1 compound metadata converters."""

from __future__ import annotations

import contextlib
import io
import json
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SCRIPTS = ROOT / "scripts"
sys.path.insert(0, str(SCRIPTS))

import compound_library as cl  # noqa: E402


KNAPSACK_CSV = """knapsack_id,compound_name,molecular_formula,exact_mass,cas,inchikey
C00000001,"Gibberellin A1,GA1",C19H24O6,348.1572885,545-97-1,ABCDEFGHIJKLMN-UHFFFAOYSA-N
"""

KEGG_TXT = """ENTRY       C00031                      Compound
NAME        D-Glucose;
            Grape sugar;
            Dextrose
FORMULA     C6H12O6
EXACT_MASS  180.0634
MOL_WEIGHT  180.16
DBLINKS     CAS: 50-99-7
            PubChem: 5793
            ChEBI: 4167
PATHWAY     map00010  Glycolysis / Gluconeogenesis
            map00030  Pentose phosphate pathway
///
"""

PLANTCYC_DAT = """# compounds.dat
UNIQUE-ID - CPD-123
COMMON-NAME - Test compound
SYNONYMS - Synonym A
SYNONYMS - Synonym B
CHEMICAL-FORMULA - (C 6)
(H 12)
(O 6)
MONOISOTOPIC-MW - 180.063
MOLECULAR-WEIGHT - 180.16
INCHI - InChI=1S/C6H12O6/test
INCHI-KEY - ABCDEFGHIJKLMN-UHFFFAOYSA-N
SMILES - CCO
DBLINKS - (CAS 50-99-7)
DBLINKS - (PUBCHEM 5793)
DBLINKS - (KEGG C00031)
PATHWAYS - map00010
//
"""


class CompoundLibraryTests(unittest.TestCase):
    def test_knapsack_csv(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "knapsack.csv"
            path.write_text(KNAPSACK_CSV, encoding="utf-8")
            records = list(cl.parse_knapsack(path))
        self.assertEqual(len(records), 1)
        record = records[0]
        self.assertEqual(record.compound_id, "knapsack:C00000001")
        self.assertEqual(record.compound_name, "Gibberellin A1")
        self.assertEqual(record.synonyms, ["GA1"])
        self.assertEqual(record.formula, "C19H24O6")
        self.assertEqual(record.exact_mass, 348.1572885)
        self.assertEqual(record.mass_type, "monoisotopic")
        self.assertEqual(record.cas, "545-97-1")
        self.assertEqual(record.inchikey, "ABCDEFGHIJKLMN-UHFFFAOYSA-N")

    def test_kegg_flatfile(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "compound.kegg"
            path.write_text(KEGG_TXT, encoding="utf-8")
            records = list(cl.parse_kegg(path))
        self.assertEqual(len(records), 1)
        record = records[0]
        self.assertEqual(record.compound_id, "kegg:C00031")
        self.assertEqual(record.compound_name, "D-Glucose")
        self.assertIn("Grape sugar", record.synonyms)
        self.assertEqual(record.formula, "C6H12O6")
        self.assertEqual(record.exact_mass, 180.0634)
        self.assertEqual(record.mass_type, "monoisotopic")
        self.assertEqual(record.kegg_id, "C00031")
        self.assertEqual(record.cas, "50-99-7")
        self.assertEqual(record.pubchem_id, "5793")
        self.assertEqual(record.chebi_id, "4167")
        self.assertEqual(len(record.pathways), 2)

    def test_plantcyc_dat(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "compounds.dat"
            path.write_text(PLANTCYC_DAT, encoding="utf-8")
            records = list(cl.parse_plantcyc(path))
        self.assertEqual(len(records), 1)
        record = records[0]
        self.assertEqual(record.compound_id, "plantcyc:CPD-123")
        self.assertEqual(record.compound_name, "Test compound")
        self.assertEqual(record.synonyms, ["Synonym A", "Synonym B"])
        self.assertEqual(record.formula, "C6H12O6")
        self.assertEqual(record.exact_mass, 180.063)
        self.assertEqual(record.mass_type, "monoisotopic")
        self.assertEqual(record.inchikey, "ABCDEFGHIJKLMN-UHFFFAOYSA-N")
        self.assertEqual(record.cas, "50-99-7")
        self.assertEqual(record.pubchem_id, "5793")
        self.assertEqual(record.kegg_id, "C00031")
        self.assertEqual(record.pathways, ["map00010"])

    def test_write_validate_and_manifest(self) -> None:
        records = [
            cl.CompoundRecord(
                compound_id="test:1",
                source="test",
                compound_name="One",
                formula="C6H12O6",
                exact_mass=180.0634,
                mass_type="monoisotopic",
                inchikey="ABC",
            ),
            cl.CompoundRecord(
                compound_id="test:2",
                source="test",
                compound_name="Two",
                formula="C10H10O3",
                exact_mass=178.06299,
                mass_type="monoisotopic",
            ),
        ]
        with tempfile.TemporaryDirectory() as tmp:
            manifest = cl.write_compounds(records, Path(tmp), source="test")
            self.assertEqual(manifest["compounds"], 2)
            self.assertEqual(manifest["with_formula"], 2)
            self.assertEqual(manifest["with_exact_mass"], 2)
            self.assertEqual(manifest["with_inchikey"], 1)
            result = cl.validate_compound_tsv(Path(tmp) / "library-compounds.tsv")
        self.assertEqual(result["compounds"], 2)
        self.assertEqual(result["invalid"], [])

    def test_duplicate_compound_rejected(self) -> None:
        record = cl.CompoundRecord(compound_id="test:1", source="test")
        with tempfile.TemporaryDirectory() as tmp:
            with self.assertRaises(cl.CompoundFormatError):
                cl.write_compounds([record, record], Path(tmp), source="test")

    def test_cli_convert_and_validate(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            source = Path(tmp) / "knapsack.csv"
            source.write_text(KNAPSACK_CSV, encoding="utf-8")
            out = Path(tmp) / "out"
            with contextlib.redirect_stdout(io.StringIO()):
                rc = cl.main(
                    [
                        "convert",
                        "--source",
                        "knapsack",
                        "--input",
                        str(source),
                        "--out-dir",
                        str(out),
                    ]
                )
            self.assertEqual(rc, 0)
            self.assertTrue((out / "library-compounds.tsv").exists())
            self.assertTrue((out / "library-compound-manifest.json").exists())
            result = cl.validate_compound_tsv(out / "library-compounds.tsv")
        self.assertEqual(result["compounds"], 1)
        self.assertEqual(result["invalid"], [])


if __name__ == "__main__":
    unittest.main()
