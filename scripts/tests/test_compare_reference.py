#!/usr/bin/env python3
"""Small synthetic regressions for the MS2 comparison harnesses.

These tests use tiny CSVs only; they do not require Docker, raw data or a
CD/tidymass export.
"""

from __future__ import annotations

import argparse
import csv
import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SCRIPTS = ROOT / "scripts"
sys.path.insert(0, str(SCRIPTS))

import compare_assignment_runs as car  # noqa: E402
import compare_ms2_reference as cmr  # noqa: E402

TMP_ROOT = Path(__file__).resolve().parent / "tmp"
TMP_ROOT.mkdir(parents=True, exist_ok=True)


def write_csv(path: Path, fieldnames: list[str], rows: list[dict[str, str]]) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    with path.open("w", newline="", encoding="utf-8") as fh:
        writer = csv.DictWriter(fh, fieldnames=fieldnames)
        writer.writeheader()
        writer.writerows(rows)


def make_ours(run_dir: Path) -> Path:
    rows = [
        {
            "ms2_id": "neg:s|scan=1",
            "sample_id": "neg:s",
            "best_owner": "false",
            "assignment_quality": "no_feature",
            "feature_id": "",
            "feature_mz": "",
            "feature_rt_seconds": "",
        },
        {
            "ms2_id": "neg:s|scan=2",
            "sample_id": "neg:s",
            "best_owner": "false",
            "assignment_quality": "ambiguous",
            "feature_id": "F1",
            "feature_mz": "300.0",
            "feature_rt_seconds": "100",
        },
        {
            "ms2_id": "neg:s|scan=2",
            "sample_id": "neg:s",
            "best_owner": "false",
            "assignment_quality": "ambiguous",
            "feature_id": "F2",
            "feature_mz": "300.1",
            "feature_rt_seconds": "101",
        },
        {
            "ms2_id": "neg:s|scan=3",
            "sample_id": "neg:s",
            "best_owner": "true",
            "assignment_quality": "unique",
            "feature_id": "F3",
            "feature_mz": "400.0",
            "feature_rt_seconds": "200",
        },
        {
            "ms2_id": "neg:s|scan=4",
            "sample_id": "neg:s",
            "best_owner": "true",
            "assignment_quality": "shared_best_owner",
            "feature_id": "F4",
            "feature_mz": "500.0",
            "feature_rt_seconds": "300",
        },
        {
            "ms2_id": "neg:s|scan=4",
            "sample_id": "neg:s",
            "best_owner": "false",
            "assignment_quality": "shared_non_owner",
            "feature_id": "F5",
            "feature_mz": "500.1",
            "feature_rt_seconds": "301",
        },
    ]
    write_csv(
        run_dir / "assignments" / "neg" / "s.assignments.csv",
        [
            "ms2_id",
            "sample_id",
            "best_owner",
            "assignment_quality",
            "feature_id",
            "feature_mz",
            "feature_rt_seconds",
        ],
        rows,
    )
    (run_dir / "batch-summary.json").write_text(
        json.dumps({"samples": [{"sample_id": "neg:s"}]}), encoding="utf-8"
    )
    return run_dir


class HarnessCase(unittest.TestCase):
    def setUp(self) -> None:
        TMP_ROOT.mkdir(parents=True, exist_ok=True)
        self._tmp = tempfile.TemporaryDirectory(dir=TMP_ROOT)
        self.tmp = Path(self._tmp.name)
        self.run_dir = make_ours(self.tmp / "ours")

    def tearDown(self) -> None:
        self._tmp.cleanup()

    def run_cli(self, ref: Path, out: Path, *extra: str) -> subprocess.CompletedProcess[str]:
        cmd = [
            sys.executable,
            str(SCRIPTS / "compare_ms2_reference.py"),
            "--ours-run",
            str(self.run_dir),
            "--reference",
            str(ref),
            "--out",
            str(out),
            *extra,
        ]
        return subprocess.run(cmd, cwd=ROOT, capture_output=True, text=True)

    def summary(self, ref: Path, name: str, *extra: str) -> dict:
        out = self.tmp / f"out-{name}"
        result = self.run_cli(ref, out, *extra)
        self.assertEqual(result.returncode, 0, result.stderr)
        return json.loads((out / "reference-comparison-summary.json").read_text())

    def test_no_feature_is_not_assigned(self) -> None:
        ref = self.tmp / "no_feature.csv"
        write_csv(
            ref,
            ["sample_id", "ms2_id", "assignment_quality", "feature_id"],
            [
                {
                    "sample_id": "neg:s",
                    "ms2_id": "neg:s|scan=1",
                    "assignment_quality": "no_feature",
                    "feature_id": "",
                }
            ],
        )
        counts = self.summary(ref, "no_feature")["counts"]
        self.assertEqual(counts["ref_assigned"], 0)
        self.assertEqual(counts["ref_no_feature"], 1)

    def test_no_precursor_is_not_assigned(self) -> None:
        ref = self.tmp / "no_precursor.csv"
        write_csv(
            ref,
            ["sample_id", "ms2_id", "assignment_quality", "feature_id"],
            [
                {
                    "sample_id": "neg:s",
                    "ms2_id": "neg:s|scan=1",
                    "assignment_quality": "no_precursor",
                    "feature_id": "",
                }
            ],
        )
        counts = self.summary(ref, "no_precursor")["counts"]
        self.assertEqual(counts["ref_assigned"], 0)
        self.assertEqual(counts["ref_no_precursor"], 1)

    def test_ambiguous_and_shared_non_owner_are_not_assigned(self) -> None:
        for quality in ("ambiguous", "shared_non_owner"):
            ref = self.tmp / f"{quality}.csv"
            write_csv(
                ref,
                ["sample_id", "ms2_id", "assignment_quality", "feature_id"],
                [
                    {
                        "sample_id": "neg:s",
                        "ms2_id": "neg:s|scan=2",
                        "assignment_quality": quality,
                        "feature_id": "F1",
                    }
                ],
            )
            counts = self.summary(ref, quality)["counts"]
            self.assertEqual(counts["ref_assigned"], 0, quality)
            self.assertEqual(counts[f"ref_{quality}"], 1, quality)

    def test_best_owner_geometry_matches(self) -> None:
        ref = self.tmp / "best.csv"
        write_csv(
            ref,
            [
                "sample_id",
                "ms2_id",
                "assignment_quality",
                "feature_id",
                "feature_mz",
                "feature_rt_seconds",
            ],
            [
                {
                    "sample_id": "neg:s",
                    "ms2_id": "neg:s|scan=3",
                    "assignment_quality": "unique",
                    "feature_id": "F3",
                    "feature_mz": "400.0",
                    "feature_rt_seconds": "200",
                }
            ],
        )
        summary = self.summary(ref, "best")
        counts = summary["counts"]
        self.assertEqual(counts["ref_assigned"], 1)
        self.assertEqual(counts["both_assigned"], 1)
        self.assertEqual(counts["same_feature_geometry"], 1)
        self.assertEqual(counts["different_feature_geometry"], 0)

    def test_multiple_candidates_without_quality_are_unresolved(self) -> None:
        ref = self.tmp / "multi.csv"
        write_csv(
            ref,
            ["sample_id", "ms2_id", "feature_id"],
            [
                {"sample_id": "neg:s", "ms2_id": "neg:s|scan=5", "feature_id": "F6"},
                {"sample_id": "neg:s", "ms2_id": "neg:s|scan=5", "feature_id": "F7"},
            ],
        )
        counts = self.summary(ref, "multi")["counts"]
        self.assertEqual(counts["ref_assigned"], 0)
        self.assertEqual(counts["ref_unresolved_multi_candidate"], 1)
        self.assertEqual(counts["ref_multi_feature_ms2"], 1)

    def test_duplicate_rows_do_not_create_multiple_features(self) -> None:
        ref = self.tmp / "duplicates.csv"
        write_csv(
            ref,
            ["sample_id", "ms2_id", "feature_id"],
            [
                {"sample_id": "neg:s", "ms2_id": "neg:s|scan=3", "feature_id": "F3"},
                {"sample_id": "neg:s", "ms2_id": "neg:s|scan=3", "feature_id": "F3"},
            ],
        )
        summary = self.summary(ref, "duplicates")
        counts = summary["counts"]
        self.assertEqual(counts["ref_assigned"], 1)
        self.assertEqual(counts["ref_multi_feature_ms2"], 0)
        self.assertEqual(counts["ref_duplicate_candidate_rows"], 1)

    def test_missing_geometry_is_excluded_from_denominator(self) -> None:
        ref = self.tmp / "no_geometry.csv"
        write_csv(
            ref,
            ["sample_id", "ms2_id", "feature_id"],
            [{"sample_id": "neg:s", "ms2_id": "neg:s|scan=3", "feature_id": "F3"}],
        )
        summary = self.summary(ref, "no_geometry")
        counts = summary["counts"]
        self.assertEqual(counts["both_assigned"], 1)
        self.assertEqual(counts["feature_geometry_unknown"], 1)
        self.assertEqual(summary["rates"]["same_feature_geometry_rate"], 0.0)

    def test_is_best_metadata_is_used_when_quality_is_absent(self) -> None:
        ref = self.tmp / "is_best.csv"
        write_csv(
            ref,
            ["sample_id", "ms2_id", "feature_id", "is_best"],
            [
                {
                    "sample_id": "neg:s",
                    "ms2_id": "neg:s|scan=5",
                    "feature_id": "F6",
                    "is_best": "1",
                },
                {
                    "sample_id": "neg:s",
                    "ms2_id": "neg:s|scan=5",
                    "feature_id": "F7",
                    "is_best": "0",
                },
            ],
        )
        counts = self.summary(ref, "is_best")["counts"]
        self.assertEqual(counts["ref_assigned"], 1)
        self.assertEqual(counts["ref_multi_feature_ms2"], 1)

    def test_only_no_feature_and_details_output(self) -> None:
        ref = self.tmp / "only_no_feature.csv"
        write_csv(
            ref,
            ["sample_id", "ms2_id", "feature_id"],
            [{"sample_id": "neg:s", "ms2_id": "neg:s|scan=1", "feature_id": ""}],
        )
        out = self.tmp / "out-details"
        result = self.run_cli(ref, out, "--details")
        self.assertEqual(result.returncode, 0, result.stderr)
        with (out / "reference-comparison-ms2.csv").open() as fh:
            details = list(csv.DictReader(fh))
        self.assertEqual(len(details), 4)  # union of four ours scans
        self.assertTrue(any(row["ref_status"] == "no_feature" for row in details))

    def test_empty_reference_fails_cleanly(self) -> None:
        ref = self.tmp / "empty.csv"
        write_csv(ref, ["sample_id", "ms2_id", "feature_id"], [])
        result = self.run_cli(ref, self.tmp / "out-empty")
        self.assertNotEqual(result.returncode, 0)
        self.assertNotIn("Traceback", result.stderr)
        self.assertIn("No reference rows", result.stderr)

    def test_explicit_missing_column_fails_cleanly(self) -> None:
        ref = self.tmp / "missing_col.csv"
        write_csv(
            ref,
            ["sample_id", "ms2_id", "feature_id"],
            [{"sample_id": "neg:s", "ms2_id": "neg:s|scan=3", "feature_id": "F3"}],
        )
        result = self.run_cli(
            ref, self.tmp / "out-missing", "--ref-quality-col", "not_there"
        )
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("not found", result.stderr)


class KeyNormalizationCase(unittest.TestCase):
    def ns(self, **overrides: object) -> argparse.Namespace:
        values = {
            "ref_sample_col": "sample_id",
            "ref_ms2_col": None,
            "ref_scan_col": "scan",
            "sample_prefix": "neg:",
        }
        values.update(overrides)
        return argparse.Namespace(**values)

    def test_scan_column_works_without_ms2_id(self) -> None:
        key = cmr.normalize_key(
            {"sample_id": "s", "scan": "001"},
            2,
            source="ref",
            sample_col="sample_id",
            ms2_col=None,
            scan_col="scan",
            sample_prefix="neg:",
        )
        self.assertEqual(key, "neg:s|scan=1")

    def test_full_key_gets_sample_prefix(self) -> None:
        key = cmr.normalize_key(
            {"sample_id": "s", "ms2_id": "s|scan=1"},
            2,
            source="ref",
            sample_col="sample_id",
            ms2_col="ms2_id",
            scan_col=None,
            sample_prefix="neg:",
        )
        self.assertEqual(key, "neg:s|scan=1")

    def test_scan_equals_form_is_normalized(self) -> None:
        key = cmr.normalize_key(
            {"sample_id": "s", "ms2_id": "scan=04"},
            2,
            source="ref",
            sample_col="sample_id",
            ms2_col="ms2_id",
            scan_col=None,
            sample_prefix="neg:",
        )
        self.assertEqual(key, "neg:s|scan=4")

    def test_invalid_ms2_value_fails(self) -> None:
        with self.assertRaises(SystemExit):
            cmr.normalize_key(
                {"sample_id": "s", "ms2_id": "not-a-scan"},
                2,
                source="ref",
                sample_col="sample_id",
                ms2_col="ms2_id",
                scan_col=None,
                sample_prefix="neg:",
            )

    def test_conflicting_sample_fails(self) -> None:
        with self.assertRaises(SystemExit):
            cmr.normalize_key(
                {"sample_id": "s", "ms2_id": "other|scan=1"},
                2,
                source="ref",
                sample_col="sample_id",
                ms2_col="ms2_id",
                scan_col=None,
                sample_prefix="neg:",
            )

    def test_conflicting_scan_fails(self) -> None:
        with self.assertRaises(SystemExit):
            cmr.normalize_key(
                {"sample_id": "s", "ms2_id": "neg:s|scan=1", "scan": "2"},
                2,
                source="ref",
                sample_col="sample_id",
                ms2_col="ms2_id",
                scan_col="scan",
                sample_prefix="neg:",
            )


class AssignmentRunsCase(unittest.TestCase):
    def test_empty_ms2_id_is_rejected(self) -> None:
        with tempfile.TemporaryDirectory(dir=TMP_ROOT) as tmp:
            run = Path(tmp)
            write_csv(
                run / "assignments" / "neg" / "s.assignments.csv",
                ["ms2_id", "sample_id", "best_owner", "assignment_quality"],
                [
                    {
                        "ms2_id": "",
                        "sample_id": "neg:s",
                        "best_owner": "false",
                        "assignment_quality": "no_feature",
                    }
                ],
            )
            with self.assertRaises(SystemExit):
                car.load_run(run)

    def test_load_ours_rejects_empty_key(self) -> None:
        with tempfile.TemporaryDirectory(dir=TMP_ROOT) as tmp:
            run = Path(tmp)
            write_csv(
                run / "assignments" / "neg" / "s.assignments.csv",
                ["ms2_id", "sample_id", "best_owner", "assignment_quality"],
                [
                    {
                        "ms2_id": "",
                        "sample_id": "neg:s",
                        "best_owner": "false",
                        "assignment_quality": "no_feature",
                    }
                ],
            )
            with self.assertRaises(SystemExit):
                cmr.load_ours(run)


if __name__ == "__main__":
    unittest.main(verbosity=2)
