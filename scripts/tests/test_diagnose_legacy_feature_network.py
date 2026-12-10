#!/usr/bin/env python3
"""Synthetic regressions for the legacy feature-network diagnosis script."""

from __future__ import annotations

import contextlib
import csv
import io
import json
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SCRIPTS = ROOT / "scripts"
sys.path.insert(0, str(SCRIPTS))

import diagnose_legacy_feature_network as dg  # noqa: E402


def write_csv(path: Path, fieldnames: list[str], rows: list[dict[str, object]]) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    with path.open("w", newline="", encoding="utf-8") as fh:
        writer = csv.DictWriter(fh, fieldnames=fieldnames)
        writer.writeheader()
        writer.writerows(rows)


def audit_row(input_index: int, output_index: object, passed: bool) -> dict[str, object]:
    row: dict[str, object] = {
        "input_feature_index": input_index,
        "output_feature_index": output_index,
        "passed": str(passed).lower(),
        "pass_qc": "true",
        "pass_c12_fraction": "true",
        "pass_c13_fraction": "true",
        "pass_labeled_group_fraction": "true" if passed else "false",
        "pass_biological_fraction": "true",
        "pass_intensity": "true",
        "pass_blank_fraction": "true",
        "pass_blank_ratio": "true",
    }
    return row


class DiagnoseLegacyTests(unittest.TestCase):
    def test_node_and_edge_classification(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            root = Path(tmp)
            legacy = root / "legacy"
            current = root / "current"
            out = root / "out"

            write_csv(
                legacy / "network_nodes.csv",
                [
                    "variable_id",
                    "mz",
                    "rt",
                    "sub_network",
                    "network_role",
                    "mock_area",
                    "mock_ms2",
                ],
                [
                    {"variable_id": "L1", "mz": "100.0", "rt": "10.0", "sub_network": "S1", "network_role": "mono", "mock_area": "100", "mock_ms2": "0"},
                    {"variable_id": "L2", "mz": "101.0034", "rt": "10.0", "sub_network": "S1", "network_role": "isotope", "mock_area": "10", "mock_ms2": "0"},
                    {"variable_id": "L3", "mz": "200.0", "rt": "20.0", "sub_network": "", "network_role": "mono", "mock_area": "5", "mock_ms2": "0"},
                    {"variable_id": "L4", "mz": "300.0", "rt": "30.0", "sub_network": "", "network_role": "mono", "mock_area": "1", "mock_ms2": "0"},
                ],
            )
            write_csv(
                legacy / "network_edges.csv",
                [
                    "from",
                    "to",
                    "type",
                    "annotation",
                    "charge",
                    "rt_diff",
                    "mass_error_da",
                    "mz_error_ppm",
                    "peak_shape_cor",
                    "sub_network",
                ],
                [
                    {"from": "L1", "to": "L2", "type": "Isotope", "annotation": "M+1 z=1", "charge": "1", "rt_diff": "0", "mass_error_da": "0.0001", "mz_error_ppm": "1.0", "peak_shape_cor": "0.99", "sub_network": "S1"},
                    {"from": "L1", "to": "L3", "type": "Isotope", "annotation": "M+1 z=1", "charge": "1", "rt_diff": "0", "mass_error_da": "0.0001", "mz_error_ppm": "1.0", "peak_shape_cor": "0.99", "sub_network": ""},
                    {"from": "L2", "to": "L4", "type": "Isotope", "annotation": "M+1 z=1", "charge": "1", "rt_diff": "0", "mass_error_da": "0.0001", "mz_error_ppm": "1.0", "peak_shape_cor": "0.99", "sub_network": ""},
                ],
            )
            write_csv(
                current / "network-nodes.csv",
                ["feature_index", "mz", "rt_seconds", "component_id", "component_size"],
                [
                    {"feature_index": "0", "mz": "100.0", "rt_seconds": "10.0", "component_id": "C1", "component_size": "2"},
                    {"feature_index": "1", "mz": "101.0034", "rt_seconds": "10.0", "component_id": "C1", "component_size": "2"},
                ],
            )
            write_csv(
                current / "network-edges.csv",
                [
                    "from",
                    "to",
                    "kind",
                    "status",
                    "core_edge",
                    "annotation",
                    "mz_error_ppm",
                    "mass_error_da",
                    "rt_diff_seconds",
                    "correlation",
                    "shared_samples",
                    "cooccurrence_fraction",
                    "intensity_ratio",
                    "component_id",
                ],
                [
                    {
                        "from": "0",
                        "to": "1",
                        "kind": "isotope",
                        "status": "strong",
                        "core_edge": "true",
                        "annotation": "M+1 z=1",
                        "mz_error_ppm": "1.0",
                        "mass_error_da": "0.0001",
                        "rt_diff_seconds": "0.0",
                        "correlation": "0.95",
                        "shared_samples": "5",
                        "cooccurrence_fraction": "0.6",
                        "intensity_ratio": "0.1",
                        "component_id": "C1",
                    }
                ],
            )
            write_csv(
                root / "all-audit.csv",
                ["input_feature_index", "mz", "rt_seconds"],
                [
                    {"input_feature_index": "0", "mz": "100.0", "rt_seconds": "10.0"},
                    {"input_feature_index": "1", "mz": "101.0034", "rt_seconds": "10.0"},
                    {"input_feature_index": "2", "mz": "200.0", "rt_seconds": "20.0"},
                ],
            )
            write_csv(
                root / "preset-audit.csv",
                list(audit_row(0, 0, True).keys()),
                [
                    audit_row(0, 0, True),
                    audit_row(1, 1, True),
                    audit_row(2, "", False),
                ],
            )

            argv = [
                "--legacy-dir",
                str(legacy),
                "--current-run",
                str(current),
                "--all-features-audit",
                str(root / "all-audit.csv"),
                "--preset-audit",
                str(root / "preset-audit.csv"),
                "--out-dir",
                str(out),
            ]
            with contextlib.redirect_stdout(io.StringIO()):
                self.assertEqual(dg.main(argv), 0)

            with (out / "legacy-node-diagnosis.csv").open(
                encoding="utf-8", newline=""
            ) as fh:
                node_rows = list(csv.DictReader(fh))
            by_id = {row["legacy_id"]: row for row in node_rows}
            self.assertEqual(by_id["L1"]["classification"], "in_component")
            self.assertEqual(by_id["L2"]["classification"], "in_component")
            self.assertEqual(
                by_id["L3"]["classification"], "filtered_out:labeled_group_fraction"
            )
            self.assertEqual(by_id["L4"]["classification"], "unmatched_consensus")

            with (out / "legacy-edge-diagnosis.csv").open(
                encoding="utf-8", newline=""
            ) as fh:
                edge_rows = list(csv.DictReader(fh))
            by_pair = {(row["legacy_from"], row["legacy_to"]): row for row in edge_rows}
            self.assertEqual(by_pair[("L1", "L2")]["classification"], "current_strong_core")
            self.assertEqual(by_pair[("L1", "L3")]["classification"], "endpoint_filtered")
            self.assertEqual(by_pair[("L2", "L4")]["classification"], "endpoint_unmatched")

            summary = json.loads(
                (out / "legacy-diagnosis-summary.json").read_text(encoding="utf-8")
            )
            self.assertEqual(summary["nodes"]["total"], 4)
            self.assertEqual(summary["nodes"]["matched"], 3)
            self.assertEqual(summary["nodes"]["retained"], 2)
            self.assertEqual(summary["nodes"]["in_component"], 2)
            self.assertEqual(summary["edges"]["total"], 3)
            self.assertEqual(summary["legacy_clusters"]["total"], 1)
            self.assertEqual(
                summary["legacy_clusters"]["with_any_node_in_current_component"], 1
            )


if __name__ == "__main__":
    unittest.main()
