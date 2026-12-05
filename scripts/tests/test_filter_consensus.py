#!/usr/bin/env python3
"""Synthetic regressions for the consensus blank/QC/intensity filter."""

from __future__ import annotations

import csv
import json
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SCRIPTS = ROOT / "scripts"
sys.path.insert(0, str(SCRIPTS))

import filter_consensus as fc  # noqa: E402


def write_consensus(
    path: Path,
    samples: list[tuple[int, str]],
    rows: list[dict[str, object]],
) -> None:
    header = ["#CONSENSUS", "rt_cf", "mz_cf", "intensity_cf", "charge_cf", "width_cf", "quality_cf"]
    for index, _ in samples:
        header.extend(
            [
                f"rt_{index}",
                f"mz_{index}",
                f"intensity_{index}",
                f"charge_{index}",
                f"width_{index}",
            ]
        )
    lines = [
        "#Consensus features extracted from synthetic.consensusXML\n",
        "#MAP\tid\tfilename\tlabel\tsize\n",
        "\t".join(header) + "\n",
    ]
    for index, filename in samples:
        lines.append(f"MAP\t{index}\t{filename}\t\t10\n")
    for row in rows:
        fields: list[object] = [
            "CONSENSUS",
            row["rt_cf"],
            row["mz_cf"],
            row.get("intensity_cf", 1000),
            row.get("charge_cf", 1),
            1.0,
            1.0,
        ]
        intensities = row.get("intensities", {})
        for index, _ in samples:
            fields.extend([row["rt_cf"], row["mz_cf"], intensities.get(index, 0), 1, 1.0])
        lines.append("\t".join(str(value) for value in fields) + "\n")
    path.write_text("".join(lines), encoding="utf-8", newline="")


def write_blank(path: Path, features: list[tuple[float, float, float]]) -> None:
    items = []
    for mz, rt, intensity in features:
        items.append(
            "<feature id=\"blank\">"
            f"<position dim=\"0\">{rt}</position>"
            f"<position dim=\"1\">{mz}</position>"
            f"<intensity>{intensity}</intensity>"
            "</feature>"
        )
    path.write_text(
        "<featureMap><featureList>" + "".join(items) + "</featureList></featureMap>",
        encoding="utf-8",
    )


def run_filter(argv: list[str]) -> dict[str, object]:
    parser = fc.build_parser()
    args = parser.parse_args(argv)
    fc.validate_args(parser, args)
    return fc.run(args)


class FilterConsensusTests(unittest.TestCase):
    def test_qc_fraction_drops_feature_and_preserves_table(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            consensus = root / "neg.tsv"
            samples = [
                (0, "/work/mzml/neg/soybean-C12-leaf-1.mzML"),
                (1, "/work/mzml/neg/soybean-C13-leaf-1.mzML"),
                (2, "/work/mzml/neg/QC_01.mzML"),
                (3, "/work/mzml/neg/QC_02.mzML"),
                (4, "/work/mzml/neg/ISNEG.mzML"),
            ]
            rows = [
                {
                    "rt_cf": 100.0,
                    "mz_cf": 300.0,
                    "intensities": {0: 1000, 1: 800, 2: 500, 3: 400},
                },
                {
                    "rt_cf": 110.0,
                    "mz_cf": 310.0,
                    "intensities": {0: 1000, 1: 0, 2: 0, 3: 0},
                },
            ]
            write_consensus(consensus, samples, rows)
            out_dir = root / "filtered"
            summary = run_filter(
                [
                    "--consensus",
                    str(consensus),
                    "--out-dir",
                    str(out_dir),
                    "--min-qc-fraction",
                    "0.5",
                ]
            )

            filtered = (out_dir / "filtered-consensus.tsv").read_text(encoding="utf-8")
            self.assertIn("#Consensus features extracted from synthetic", filtered)
            self.assertIn("#MAP\tid\tfilename", filtered)
            self.assertIn("#CONSENSUS\trt_cf", filtered)
            self.assertEqual(filtered.count("\nMAP\t"), 5)
            data_rows = [
                line for line in filtered.splitlines() if line.startswith("CONSENSUS\t")
            ]
            self.assertEqual(len(data_rows), 1)
            self.assertIn("\t300.0\t", data_rows[0])

            with (out_dir / "filter-audit.csv").open(encoding="utf-8", newline="") as fh:
                audit = list(csv.DictReader(fh))
            self.assertEqual(len(audit), 2)
            self.assertEqual(audit[0]["passed"], "true")
            self.assertEqual(audit[0]["output_feature_index"], "0")
            self.assertEqual(audit[1]["passed"], "false")
            self.assertEqual(audit[1]["output_feature_index"], "")
            self.assertEqual(summary["counts"]["features_in"], 2)
            self.assertEqual(summary["counts"]["features_out"], 1)
            saved = json.loads((out_dir / "filter-summary.json").read_text(encoding="utf-8"))
            self.assertEqual(saved["counts"]["dropped_by_filter"]["qc_fraction"], 1)

    def test_blank_ratio_and_subordinate_feature_is_ignored(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            consensus = root / "neg.tsv"
            samples = [
                (0, "/work/mzml/neg/soybean-C12-leaf-1.mzML"),
                (1, "/work/mzml/neg/soybean-C13-leaf-1.mzML"),
            ]
            rows = [
                {
                    "rt_cf": 100.0,
                    "mz_cf": 300.0,
                    "intensities": {0: 1000, 1: 1000},
                },
                {
                    "rt_cf": 200.0,
                    "mz_cf": 400.0005,
                    "intensities": {0: 1000, 1: 1000},
                },
            ]
            write_consensus(consensus, samples, rows)
            blank = root / "BK_05.featureXML"
            blank.write_text(
                "<featureMap><featureList>"
                "<feature id=\"a\">"
                "<position dim=\"0\">100</position>"
                "<position dim=\"1\">300.0</position>"
                "<intensity>50</intensity>"
                "</feature>"
                "<feature id=\"parent\">"
                "<position dim=\"0\">200</position>"
                "<position dim=\"1\">400.0</position>"
                "<intensity>10</intensity>"
                "<subordinate><feature id=\"child\">"
                "<position dim=\"0\">200</position>"
                "<position dim=\"1\">400.0005</position>"
                "<intensity>999</intensity>"
                "</feature></subordinate>"
                "</feature>"
                "</featureList></featureMap>",
                encoding="utf-8",
            )
            out_dir = root / "filtered"
            run_filter(
                [
                    "--consensus",
                    str(consensus),
                    "--out-dir",
                    str(out_dir),
                    "--blank-featurexml",
                    str(blank),
                    "--max-blank-fraction",
                    "1.0",
                    "--max-blank-ratio",
                    "0.02",
                ]
            )
            with (out_dir / "filter-audit.csv").open(encoding="utf-8", newline="") as fh:
                audit = list(csv.DictReader(fh))
            self.assertEqual(audit[0]["passed"], "false")
            self.assertEqual(audit[0]["blank_max_intensity"], "50")
            self.assertEqual(audit[1]["passed"], "true")
            self.assertEqual(audit[1]["blank_max_intensity"], "10")
            self.assertEqual(audit[1]["blank_ratio"], "0.01")

    def test_blank_fraction_uses_all_blank_files(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            consensus = root / "neg.tsv"
            samples = [
                (0, "/work/mzml/neg/soybean-C12-leaf-1.mzML"),
                (1, "/work/mzml/neg/soybean-C13-leaf-1.mzML"),
            ]
            write_consensus(
                consensus,
                samples,
                [
                    {
                        "rt_cf": 100.0,
                        "mz_cf": 300.0,
                        "intensities": {0: 1000, 1: 1000},
                    }
                ],
            )
            hit = root / "BK_05.featureXML"
            miss = root / "BK_06.featureXML"
            write_blank(hit, [(300.0, 100.0, 50.0)])
            write_blank(miss, [(900.0, 900.0, 50.0)])
            out_dir = root / "filtered"
            summary = run_filter(
                [
                    "--consensus",
                    str(consensus),
                    "--out-dir",
                    str(out_dir),
                    "--blank-featurexml",
                    str(hit),
                    str(miss),
                    "--max-blank-fraction",
                    "0.4",
                ]
            )
            with (out_dir / "filter-audit.csv").open(encoding="utf-8", newline="") as fh:
                audit = list(csv.DictReader(fh))
            self.assertEqual(audit[0]["blank_samples"], "2")
            self.assertEqual(audit[0]["blank_samples_matched"], "1")
            self.assertEqual(audit[0]["blank_fraction"], "0.5")
            self.assertEqual(audit[0]["passed"], "false")
            self.assertEqual(summary["counts"]["features_out"], 0)

    def test_intensity_quantile_is_dataset_relative(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            consensus = root / "neg.tsv"
            samples = [
                (0, "/work/mzml/neg/soybean-C12-leaf-1.mzML"),
                (1, "/work/mzml/neg/soybean-C13-leaf-1.mzML"),
            ]
            write_consensus(
                consensus,
                samples,
                [
                    {
                        "rt_cf": 100.0,
                        "mz_cf": 300.0,
                        "intensities": {0: 100, 1: 100},
                    },
                    {
                        "rt_cf": 110.0,
                        "mz_cf": 310.0,
                        "intensities": {0: 1000, 1: 1000},
                    },
                ],
            )
            out_dir = root / "filtered"
            run_filter(
                [
                    "--consensus",
                    str(consensus),
                    "--out-dir",
                    str(out_dir),
                    "--min-bio-median-quantile",
                    "0.75",
                ]
            )
            with (out_dir / "filter-audit.csv").open(encoding="utf-8", newline="") as fh:
                audit = list(csv.DictReader(fh))
            self.assertEqual(audit[0]["passed"], "false")
            self.assertEqual(audit[1]["passed"], "true")
            summary = json.loads((out_dir / "filter-summary.json").read_text(encoding="utf-8"))
            self.assertAlmostEqual(summary["intensity_threshold"]["quantile_value"], 775.0)

    def test_c12_fraction_is_independent_of_union_fraction(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            consensus = root / "neg.tsv"
            samples = [
                (0, "/work/mzml/neg/soybean-C12-leaf-1.mzML"),
                (1, "/work/mzml/neg/soybean-C12-leaf-2.mzML"),
                (2, "/work/mzml/neg/soybean-C13-leaf-1.mzML"),
            ]
            write_consensus(
                consensus,
                samples,
                [
                    {
                        "rt_cf": 100.0,
                        "mz_cf": 300.0,
                        "intensities": {0: 100, 1: 100, 2: 0},
                    },
                    {
                        "rt_cf": 110.0,
                        "mz_cf": 310.0,
                        "intensities": {0: 100, 2: 0},
                    },
                    {
                        "rt_cf": 120.0,
                        "mz_cf": 320.0,
                        "intensities": {2: 100},
                    },
                ],
            )
            out_dir = root / "filtered"
            run_filter(
                [
                    "--consensus",
                    str(consensus),
                    "--out-dir",
                    str(out_dir),
                    "--min-c12-fraction",
                    "0.75",
                ]
            )
            with (out_dir / "filter-audit.csv").open(encoding="utf-8", newline="") as fh:
                audit = list(csv.DictReader(fh))
            self.assertEqual(audit[0]["passed"], "true")
            self.assertEqual(audit[1]["passed"], "false")
            self.assertEqual(audit[2]["passed"], "false")
            self.assertEqual(audit[2]["c12_fraction"], "0")
            self.assertEqual(audit[2]["c13_fraction"], "1")

    def test_labeled_group_fraction_keeps_either_group(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            consensus = root / "neg.tsv"
            samples = [
                (0, "/work/mzml/neg/soybean-C12-leaf-1.mzML"),
                (1, "/work/mzml/neg/soybean-C12-leaf-2.mzML"),
                (2, "/work/mzml/neg/soybean-C13-leaf-1.mzML"),
                (3, "/work/mzml/neg/soybean-C13-leaf-2.mzML"),
            ]
            write_consensus(
                consensus,
                samples,
                [
                    {
                        "rt_cf": 100.0,
                        "mz_cf": 300.0,
                        "intensities": {0: 100, 1: 100},
                    },
                    {
                        "rt_cf": 110.0,
                        "mz_cf": 310.0,
                        "intensities": {0: 100},
                    },
                    {
                        "rt_cf": 120.0,
                        "mz_cf": 320.0,
                        "intensities": {2: 100, 3: 100},
                    },
                ],
            )
            out_dir = root / "filtered"
            run_filter(
                [
                    "--consensus",
                    str(consensus),
                    "--out-dir",
                    str(out_dir),
                    "--min-labeled-group-fraction",
                    "0.75",
                ]
            )
            with (out_dir / "filter-audit.csv").open(encoding="utf-8", newline="") as fh:
                audit = list(csv.DictReader(fh))
            self.assertEqual(audit[0]["passed"], "true")
            self.assertEqual(audit[1]["passed"], "false")
            self.assertEqual(audit[2]["passed"], "true")
            self.assertEqual(audit[2]["c12_fraction"], "0")
            self.assertEqual(audit[2]["labeled_group_fraction"], "1")

    def test_malformed_rows_are_preserved_and_counted(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            consensus = root / "neg.tsv"
            write_consensus(
                consensus,
                [(0, "/work/mzml/neg/soybean-C12-leaf-1.mzML")],
                [{"rt_cf": 100.0, "mz_cf": 300.0, "intensities": {0: 1000}}],
            )
            with consensus.open("a", encoding="utf-8", newline="") as fh:
                fh.write("CONSENSUS\tnot-a-number\trow\n")
            out_dir = root / "filtered"
            run_filter(
                ["--consensus", str(consensus), "--out-dir", str(out_dir)]
            )
            filtered = (out_dir / "filtered-consensus.tsv").read_text(encoding="utf-8")
            self.assertIn("CONSENSUS\tnot-a-number\trow", filtered)
            summary = json.loads((out_dir / "filter-summary.json").read_text(encoding="utf-8"))
            self.assertEqual(summary["counts"]["features_in"], 1)
            self.assertEqual(summary["counts"]["invalid_rows"], 1)

    def test_blank_filter_requires_blank_inputs(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            consensus = root / "neg.tsv"
            write_consensus(
                consensus,
                [(0, "/work/mzml/neg/soybean-C12-leaf-1.mzML")],
                [{"rt_cf": 100.0, "mz_cf": 300.0, "intensities": {0: 1000}}],
            )
            with self.assertRaises(SystemExit):
                run_filter(
                    [
                        "--consensus",
                        str(consensus),
                        "--out-dir",
                        str(root / "filtered"),
                        "--max-blank-fraction",
                        "0.5",
                    ]
                )


if __name__ == "__main__":
    unittest.main()
