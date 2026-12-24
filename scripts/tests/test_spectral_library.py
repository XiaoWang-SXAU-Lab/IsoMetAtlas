#!/usr/bin/env python3
"""Synthetic regressions for the canonical spectral-library converters."""

from __future__ import annotations

import io
import json
import sys
import contextlib
import tempfile
import unittest
import zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SCRIPTS = ROOT / "scripts"
sys.path.insert(0, str(SCRIPTS))

import spectral_library as sl  # noqa: E402


HMDB_XML = """<?xml version="1.0" encoding="UTF-8"?>
<ms-ms>
  <id>7</id>
  <notes>delivery=LC
analyzer=Triple_Quad</notes>
  <instrument-type>LC-ESI-QQ</instrument-type>
  <collision-energy-voltage>20</collision-energy-voltage>
  <ionization-mode>Negative</ionization-mode>
  <predicted>false</predicted>
  <splash-key>splash10-test-hmdb</splash-key>
  <database-id>HMDB0000001</database-id>
  <ms-ms-peaks>
    <ms-ms-peak><mass-charge>100.1</mass-charge><intensity>10</intensity></ms-ms-peak>
    <ms-ms-peak><mass-charge>150.2</mass-charge><intensity>20</intensity></ms-ms-peak>
  </ms-ms-peaks>
</ms-ms>
"""

HMDB_PREDICTED_XML = HMDB_XML.replace("<id>7</id>", "<id>8</id>").replace(
    "<predicted>false</predicted>", "<predicted>true</predicted>"
).replace("<database-id>HMDB0000001</database-id>", "<database-id>HMDB0000002</database-id>")

GNPS_MGF = """BEGIN IONS
PEPMASS=300.1 1234
CHARGE=1+
IONMODE=Positive
NAME=Test compound M+H
SPECTRUMID=CCMSLIBTEST
SMILES=CCO
INCHIKEY=ABC
LIBRARYQUALITY=1
MSLEVEL=2
100.0 10
150.0 20
END IONS
"""

MASSBANK_TXT = """ACCESSION: MSBNK-TEST-000001
RECORD_TITLE: Test compound; LC-ESI-ITFT; MS2; CE: 10; [M+H]+
LICENSE: CC BY-SA
CH$NAME: Test compound
CH$FORMULA: C10H10O3
CH$EXACT_MASS: 178.06299
CH$SMILES: CC1CC2=C(C(=CC=C2)O)C(=O)O1
CH$LINK: INCHIKEY ABCDEFGHIJKLMN-UHFFFAOYSA-N
AC$INSTRUMENT: Test instrument
AC$INSTRUMENT_TYPE: LC-ESI-ITFT
AC$MASS_SPECTROMETRY: ION_MODE POSITIVE
AC$MASS_SPECTROMETRY: COLLISION_ENERGY 10(NCE)
MS$FOCUSED_ION: PRECURSOR_M/Z 179.0697
MS$FOCUSED_ION: PRECURSOR_TYPE [M+H]+
PK$SPLASH: splash10-test-massbank
PK$NUM_PEAK: 3
PK$PEAK: m/z int. rel.int.
  100.1 1000 100
  150.2 500 50
  179.1 2000 200
//
"""

MONA_JSON = [
    {
        "id": "MoNA000001",
        "compound": [
            {
                "inchi": "InChI=1S/test",
                "inchiKey": "ABCDEFGHIJKLMN-UHFFFAOYSA-N",
                "metaData": [
                    {"name": "molecular formula", "value": "C10H10O3"},
                    {"name": "total exact mass", "value": 178.06299},
                    {"name": "SMILES", "value": "CCO"},
                ],
                "names": [{"name": "Test compound"}],
            }
        ],
        "metaData": [
            {"name": "precursor m/z", "value": 179.0697},
            {"name": "precursor type", "value": "[M+H]+"},
            {"name": "collision energy", "value": "10 eV"},
            {"name": "instrument", "value": "Test instrument"},
        ],
        "spectrum": "100.1:10 150.2:20",
        "splash": {"splash": "splash10-test-mona"},
        "kind": "In-Silico",
        "tags": [{"text": "In-Silico"}],
        "library": {"library": "Test library"},
    }
]

MSP_TXT = """Name: Test compound
PrecursorMZ: 179.0697
Precursor_type: [M+H]+
Ion_mode: Positive
Collision_energy: 10 eV
Formula: C10H10O3
ExactMass: 178.06299
InChIKey: ABCDEFGHIJKLMN-UHFFFAOYSA-N
Instrument: Test instrument
Comments: see http://example.org/record
Num Peaks: 2
100.1 10
150.2 20
//
"""


class SpectralLibraryTests(unittest.TestCase):
    def test_hmdb_xml(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "HMDB0000001_ms_ms_spectrum_7_experimental.xml"
            path.write_text(HMDB_XML, encoding="utf-8")
            spectrum = sl.parse_hmdb_xml(path, license="HMDB terms")
        self.assertEqual(spectrum.spectrum_id, "hmdb:HMDB0000001:7")
        self.assertEqual(spectrum.polarity, "negative")
        self.assertEqual(spectrum.collision_energy, 20.0)
        self.assertEqual(spectrum.instrument, "Triple_Quad")
        self.assertEqual(spectrum.instrument_type, "LC-ESI-QQ")
        self.assertEqual(len(spectrum.peaks), 2)
        self.assertIsNone(spectrum.precursor_mz)
        self.assertIn("missing_precursor_mz", spectrum.flags)
        self.assertIn("missing_compound_metadata", spectrum.flags)
        self.assertIn("missing_adduct", spectrum.flags)

    def test_hmdb_zip_drop_predicted(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            archive = Path(tmp) / "hmdb.zip"
            with zipfile.ZipFile(archive, "w") as handle:
                handle.writestr("HMDB0000001_ms_ms_spectrum_7_experimental.xml", HMDB_XML)
                handle.writestr("HMDB0000002_ms_ms_spectrum_8_predicted.xml", HMDB_PREDICTED_XML)
            kept = list(sl.iter_hmdb(archive, drop_predicted=True))
            all_rows = list(sl.iter_hmdb(archive))
        self.assertEqual(len(all_rows), 2)
        self.assertEqual([row.spectrum_id for row in kept], ["hmdb:HMDB0000001:7"])

    def test_gnps_mgf(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "library.mgf"
            path.write_text(GNPS_MGF, encoding="utf-8")
            spectra = list(sl.parse_gnps_mgf(path, license="GNPS"))
        self.assertEqual(len(spectra), 1)
        spectrum = spectra[0]
        self.assertEqual(spectrum.spectrum_id, "gnps:CCMSLIBTEST")
        self.assertEqual(spectrum.compound_name, "Test compound")
        self.assertEqual(spectrum.adduct, "[M+H]+")
        self.assertEqual(spectrum.polarity, "positive")
        self.assertEqual(spectrum.charge, 1)
        self.assertEqual(spectrum.precursor_mz, 300.1)
        self.assertEqual(len(spectrum.peaks), 2)
        self.assertNotIn("missing_adduct", spectrum.flags)

    def test_massbank_record(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "MSBNK-TEST-000001.txt"
            path.write_text(MASSBANK_TXT, encoding="utf-8")
            spectra = list(sl.parse_massbank_text(path))
        self.assertEqual(len(spectra), 1)
        spectrum = spectra[0]
        self.assertEqual(spectrum.spectrum_id, "massbank:MSBNK-TEST-000001")
        self.assertEqual(spectrum.compound_name, "Test compound")
        self.assertEqual(spectrum.formula, "C10H10O3")
        self.assertEqual(spectrum.adduct, "[M+H]+")
        self.assertEqual(spectrum.polarity, "positive")
        self.assertEqual(spectrum.charge, 1)
        self.assertEqual(spectrum.precursor_mz, 179.0697)
        self.assertEqual(spectrum.collision_energy, 10.0)
        self.assertEqual(spectrum.collision_energy_unit, "NCE")
        self.assertEqual(spectrum.inchikey, "ABCDEFGHIJKLMN-UHFFFAOYSA-N")
        self.assertEqual(len(spectrum.peaks), 3)

    def test_riken_massbank_source(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "MSBNK-RIKEN_ReSpect-TEST.txt"
            path.write_text(MASSBANK_TXT, encoding="utf-8")
            spectra = list(sl.parse_massbank_text(path, source="riken"))
        self.assertEqual(len(spectra), 1)
        self.assertEqual(spectra[0].source, "riken")
        self.assertEqual(spectra[0].spectrum_id, "riken:MSBNK-TEST-000001")

    def test_mona_json(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "mona.json"
            path.write_text(json.dumps(MONA_JSON), encoding="utf-8")
            spectra = list(sl.iter_mona(path))
        self.assertEqual(len(spectra), 1)
        spectrum = spectra[0]
        self.assertEqual(spectrum.spectrum_id, "mona:MoNA000001")
        self.assertEqual(spectrum.compound_id, "mona:ABCDEFGHIJKLMN-UHFFFAOYSA-N")
        self.assertEqual(spectrum.compound_name, "Test compound")
        self.assertEqual(spectrum.formula, "C10H10O3")
        self.assertEqual(spectrum.adduct, "[M+H]+")
        self.assertEqual(spectrum.polarity, "positive")
        self.assertEqual(spectrum.precursor_mz, 179.0697)
        self.assertEqual(spectrum.spectrum_type, "in_silico")
        self.assertEqual(spectrum.intensity_scale, "relative_100")
        self.assertEqual(spectrum.splash, "splash10-test-mona")
        self.assertEqual(len(spectrum.peaks), 2)

    def test_mona_jsonl(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "mona.jsonl"
            path.write_text(json.dumps(MONA_JSON[0]) + "\n", encoding="utf-8")
            spectra = list(sl.iter_mona(path))
        self.assertEqual(len(spectra), 1)
        self.assertEqual(spectra[0].spectrum_id, "mona:MoNA000001")

    def test_msp(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "library.msp"
            path.write_text(MSP_TXT, encoding="utf-8")
            spectra = list(sl.iter_msp(path))
        self.assertEqual(len(spectra), 1)
        spectrum = spectra[0]
        self.assertEqual(spectrum.compound_name, "Test compound")
        self.assertEqual(spectrum.adduct, "[M+H]+")
        self.assertEqual(spectrum.polarity, "positive")
        self.assertEqual(spectrum.precursor_mz, 179.0697)
        self.assertEqual(spectrum.collision_energy, 10.0)
        self.assertEqual(len(spectrum.peaks), 2)

    def test_cli_convert_and_validate(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            source = Path(tmp) / "library.msp"
            source.write_text(MSP_TXT, encoding="utf-8")
            out = Path(tmp) / "out"
            with contextlib.redirect_stdout(io.StringIO()):
                rc = sl.main(
                    [
                        "convert",
                        "--source",
                        "msp",
                        "--input",
                        str(source),
                        "--out-dir",
                        str(out),
                        "--source-version",
                        "test",
                    ]
                )
            self.assertEqual(rc, 0)
            self.assertTrue((out / "library-spectra.tsv").exists())
            self.assertTrue((out / "library-manifest.json").exists())
            result = sl.validate_library_tsv(out / "library-spectra.tsv")
        self.assertEqual(result["spectra"], 1)
        self.assertEqual(result["invalid"], [])

    def test_write_validate_and_manifest(self) -> None:
        spectra = [
            sl.LibrarySpectrum(
                spectrum_id="test:1",
                source="test",
                compound_id="C1",
                compound_name="One",
                polarity="positive",
                adduct="[M+H]+",
                precursor_mz=100.0,
                precursor_mz_type="observed",
                spectrum_type="experimental",
                intensity_scale="raw",
                peaks=[sl.Peak(50.0, 10.0), sl.Peak(60.0, 20.0)],
            ),
            sl.LibrarySpectrum(
                spectrum_id="test:2",
                source="test",
                compound_id="C2",
                compound_name="Two",
                polarity="negative",
                adduct="[M-H]-",
                precursor_mz=200.0,
                precursor_mz_type="observed",
                spectrum_type="experimental",
                intensity_scale="raw",
                peaks=[sl.Peak(70.0, 5.0)],
            ),
        ]
        with tempfile.TemporaryDirectory() as tmp:
            manifest = sl.write_library(
                spectra,
                Path(tmp),
                source="test",
                source_version="1",
                license="test",
                write_peaks=True,
            )
            self.assertEqual(manifest["spectra"], 2)
            self.assertEqual(manifest["compounds"], 2)
            self.assertEqual(manifest["peaks"], 3)
            self.assertEqual(manifest["by_polarity"], {"negative": 1, "positive": 1})
            self.assertTrue((Path(tmp) / "library-spectra.tsv").exists())
            self.assertTrue((Path(tmp) / "library-peaks.tsv").exists())
            result = sl.validate_library_tsv(Path(tmp) / "library-spectra.tsv")
        self.assertEqual(result["spectra"], 2)
        self.assertEqual(result["invalid"], [])

    def test_duplicate_spectrum_id_rejected(self) -> None:
        spectrum = sl.LibrarySpectrum(
            spectrum_id="test:1",
            source="test",
            polarity="positive",
            spectrum_type="experimental",
            intensity_scale="raw",
            peaks=[sl.Peak(100.0, 1.0)],
        )
        with tempfile.TemporaryDirectory() as tmp:
            with self.assertRaises(sl.LibraryFormatError):
                sl.write_library([spectrum, spectrum], Path(tmp), source="test")

    def test_invalid_peak_rejected(self) -> None:
        spectrum = sl.LibrarySpectrum(
            spectrum_id="test:1",
            source="test",
            polarity="positive",
            spectrum_type="experimental",
            intensity_scale="raw",
            peaks=[sl.Peak(0.0, 1.0)],
        )
        with self.assertRaises(sl.LibraryFormatError):
            spectrum.finalize().validate()


if __name__ == "__main__":
    unittest.main()
