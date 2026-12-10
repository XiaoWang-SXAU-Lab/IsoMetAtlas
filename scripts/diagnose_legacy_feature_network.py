#!/usr/bin/env python3
"""Diagnose why legacy feature-network nodes/edges do not enter current components.

The legacy prototype (``feature-network-v2/network_nodes.csv`` and
``network_edges.csv``) used xcms Mock features and peak-shape correlation. The
current engine uses OpenMS consensus features and cross-sample
log-intensity correlation. This tool matches legacy nodes to current consensus
features and classifies each legacy node/edge by where it stops:

Node classes:
  * ``unmatched_consensus`` - no current feature within ppm/RT tolerance;
  * ``filtered_out:<criteria>`` - matched but dropped by the filter preset;
  * ``in_component`` - matched and retained, and in a current component;
  * ``no_edges`` - retained but has no current network edge;
  * ``isf_or_recurrent_only`` - only context edges;
  * ``isotope_candidate`` / ``adduct_candidate`` - has candidate/unresolved
    edges but no strong core edge;
  * ``isotope_strong_noncore`` / ``adduct_strong_noncore`` - strong edge that
    failed a core consistency rule;
  * ``strong_core_but_no_component`` - an internal inconsistency flag.

Edge classes:
  * ``endpoint_unmatched`` / ``endpoint_filtered``;
  * ``same_current_feature`` (many legacy nodes can map to one feature);
  * ``current_<status>_core|noncore`` for the same relationship kind;
  * ``current_other_kind_<kind>_<status>`` if only another kind exists;
  * ``no_current_edge``.

This is diagnostic evidence, not identity, FDR or a recall estimate.

Example:
  python -X utf8 scripts/diagnose_legacy_feature_network.py \
    --legacy-dir ../IsoMetAtlas_handoff_20261119_1852/05-IsoMetAtlas/03_Analysis_Artifacts/reference-prototypes/feature-network-v2 \
    --current-run work/full-c18/feature-network-filtered/neg-labeled-no-blank \
    --all-features-audit work/full-c18/filtered/neg-diag/filter-audit.csv \
    --preset-audit work/full-c18/filtered/neg-labeled-no-blank/filter-audit.csv \
    --out-dir work/full-c18/feature-network-filtered/analysis
"""

from __future__ import annotations

import argparse
import bisect
import csv
import json
from collections import Counter, defaultdict
from pathlib import Path
from typing import Any

FAIL_FIELDS = [
    "pass_qc",
    "pass_c12_fraction",
    "pass_c13_fraction",
    "pass_labeled_group_fraction",
    "pass_biological_fraction",
    "pass_intensity",
    "pass_blank_fraction",
    "pass_blank_ratio",
]


def read_rows(path: Path) -> list[dict[str, str]]:
    with path.open(encoding="utf-8", newline="") as fh:
        return list(csv.DictReader(fh))


def write_rows(path: Path, rows: list[dict[str, Any]]) -> None:
    with path.open("w", encoding="utf-8", newline="") as fh:
        writer = csv.DictWriter(fh, fieldnames=list(rows[0].keys()))
        writer.writeheader()
        writer.writerows(rows)


def match_consensus(
    features: list[tuple[float, float, int]],
    mz_index: list[float],
    mz: float,
    rt: float,
    mz_tol_ppm: float,
    rt_tol_seconds: float,
) -> dict[str, float] | None:
    window = mz * mz_tol_ppm * 1e-6
    start = bisect.bisect_left(mz_index, mz - window)
    stop = bisect.bisect_right(mz_index, mz + window)
    best: tuple[tuple[float, float], int, float, float] | None = None
    for candidate_mz, candidate_rt, index in features[start:stop]:
        rt_diff = abs(candidate_rt - rt)
        if rt_diff <= rt_tol_seconds:
            key = (rt_diff, abs(candidate_mz - mz))
            if best is None or key < best[0]:
                best = (key, index, candidate_mz, candidate_rt)
    if best is None:
        return None
    key, index, candidate_mz, candidate_rt = best
    return {
        "input_index": index,
        "mz": candidate_mz,
        "rt": candidate_rt,
        "rt_diff": key[0],
        "mz_ppm": abs(candidate_mz - mz) / mz * 1e6,
    }


def classify_node(
    legacy: dict[str, str],
    matched: dict[str, float] | None,
    preset_audit_by_input: dict[int, dict[str, str]],
    input_to_output: dict[int, int],
    node_by_index: dict[int, dict[str, str]],
    incident: dict[int, list[dict[str, str]]],
) -> dict[str, Any]:
    record: dict[str, Any] = {
        "legacy_id": legacy["variable_id"],
        "legacy_sub_network": legacy["sub_network"],
        "legacy_role": legacy["network_role"],
        "legacy_mz": legacy["mz"],
        "legacy_rt": legacy["rt"],
        "legacy_area": legacy["mock_area"],
        "legacy_ms2": legacy["mock_ms2"],
        "matched": "false",
        "match_input_index": "",
        "match_mz": "",
        "match_rt": "",
        "match_mz_ppm": "",
        "match_rt_seconds": "",
        "retained": "false",
        "filter_failed": "",
        "current_output_index": "",
        "current_component_id": "",
        "component_size": "",
        "isotope_edges": "",
        "isotope_candidate": "",
        "isotope_strong_core": "",
        "isotope_strong_noncore": "",
        "adduct_edges": "",
        "adduct_candidate": "",
        "adduct_strong_core": "",
        "adduct_strong_noncore": "",
        "isf_edges": "",
        "recurrent_edges": "",
        "classification": "unmatched_consensus",
    }
    if matched is None:
        return record

    record.update(
        {
            "matched": "true",
            "match_input_index": matched["input_index"],
            "match_mz": f"{matched['mz']:.8g}",
            "match_rt": f"{matched['rt']:.8g}",
            "match_mz_ppm": f"{matched['mz_ppm']:.4f}",
            "match_rt_seconds": f"{matched['rt_diff']:.4f}",
        }
    )
    audit = preset_audit_by_input.get(matched["input_index"])
    if audit is None or audit["passed"] != "true":
        failed = [
            field.removeprefix("pass_")
            for field in FAIL_FIELDS
            if audit is not None and audit.get(field) == "false"
        ]
        record["filter_failed"] = ";".join(failed)
        record["classification"] = "filtered_out:" + (
            ";".join(failed) if failed else "unknown"
        )
        return record

    record["retained"] = "true"
    output_index = input_to_output[matched["input_index"]]
    record["current_output_index"] = output_index
    record["current_component_id"] = node_by_index.get(output_index, {}).get(
        "component_id", ""
    )
    record["component_size"] = node_by_index.get(output_index, {}).get(
        "component_size", ""
    )
    by_kind: dict[str, list[dict[str, str]]] = defaultdict(list)
    for edge in incident.get(output_index, []):
        by_kind[edge["kind"]].append(edge)

    record["isotope_edges"] = len(by_kind["isotope"])
    record["adduct_edges"] = len(by_kind["adduct"])
    record["isf_edges"] = len(by_kind["isf"])
    record["recurrent_edges"] = len(by_kind["recurrent"])
    record["isotope_candidate"] = sum(
        1 for e in by_kind["isotope"] if e["status"] in ("candidate", "unresolved")
    )
    record["isotope_strong_core"] = sum(
        1
        for e in by_kind["isotope"]
        if e["status"] == "strong" and e["core_edge"] == "true"
    )
    record["isotope_strong_noncore"] = sum(
        1
        for e in by_kind["isotope"]
        if e["status"] == "strong" and e["core_edge"] != "true"
    )
    record["adduct_candidate"] = sum(
        1 for e in by_kind["adduct"] if e["status"] in ("candidate", "unresolved")
    )
    record["adduct_strong_core"] = sum(
        1
        for e in by_kind["adduct"]
        if e["status"] == "strong" and e["core_edge"] == "true"
    )
    record["adduct_strong_noncore"] = sum(
        1
        for e in by_kind["adduct"]
        if e["status"] == "strong" and e["core_edge"] != "true"
    )

    if record["current_component_id"]:
        record["classification"] = "in_component"
        return record

    categories: list[str] = []
    if record["isotope_strong_noncore"]:
        categories.append("isotope_strong_noncore")
    if record["adduct_strong_noncore"]:
        categories.append("adduct_strong_noncore")
    if record["isotope_candidate"]:
        categories.append("isotope_candidate")
    if record["adduct_candidate"]:
        categories.append("adduct_candidate")
    if not categories:
        if record["isf_edges"] or record["recurrent_edges"]:
            categories.append("isf_or_recurrent_only")
        else:
            categories.append("no_edges")
    if record["isotope_strong_core"] or record["adduct_strong_core"]:
        categories.append("strong_core_but_no_component")
    record["classification"] = "+".join(categories)
    return record


def classify_edge(
    legacy: dict[str, str],
    node_map: dict[str, dict[str, float] | None],
    input_to_output: dict[int, int],
    component_of: dict[int, str],
    edge_same_kind: dict[tuple[int, int, str], list[dict[str, str]]],
    edge_any_kind: dict[tuple[int, int], list[dict[str, str]]],
) -> dict[str, Any]:
    kind = "isotope" if legacy["type"] == "Isotope" else "adduct"
    record: dict[str, Any] = {
        "legacy_from": legacy["from"],
        "legacy_to": legacy["to"],
        "legacy_type": legacy["type"],
        "legacy_annotation": legacy["annotation"],
        "legacy_charge": legacy["charge"],
        "legacy_rt_diff": legacy["rt_diff"],
        "legacy_mass_error_da": legacy["mass_error_da"],
        "legacy_mz_error_ppm": legacy["mz_error_ppm"],
        "legacy_peak_shape_corr": legacy["peak_shape_cor"],
        "legacy_sub_network": legacy["sub_network"],
        "from_input_index": "",
        "to_input_index": "",
        "from_output_index": "",
        "to_output_index": "",
        "from_retained": "",
        "to_retained": "",
        "from_component": "",
        "to_component": "",
        "current_kind": "",
        "current_status": "",
        "current_core": "",
        "current_annotation": "",
        "current_mz_error_ppm": "",
        "current_mass_error_da": "",
        "current_rt_diff_seconds": "",
        "current_correlation": "",
        "current_shared_samples": "",
        "current_cooccurrence_fraction": "",
        "current_intensity_ratio": "",
        "current_component_id": "",
        "same_current_component": "",
        "classification": "",
    }
    from_match = node_map.get(legacy["from"])
    to_match = node_map.get(legacy["to"])
    if not from_match or not to_match:
        record["classification"] = "endpoint_unmatched"
        return record

    record["from_input_index"] = from_match["input_index"]
    record["to_input_index"] = to_match["input_index"]
    from_output = input_to_output.get(from_match["input_index"])
    to_output = input_to_output.get(to_match["input_index"])
    record["from_retained"] = str(from_output is not None).lower()
    record["to_retained"] = str(to_output is not None).lower()
    if from_output is not None:
        record["from_output_index"] = from_output
        record["from_component"] = component_of.get(from_output, "")
    if to_output is not None:
        record["to_output_index"] = to_output
        record["to_component"] = component_of.get(to_output, "")
    if from_output is None or to_output is None:
        record["classification"] = "endpoint_filtered"
        return record
    if from_output == to_output:
        record["classification"] = "same_current_feature"
        return record

    key = (min(from_output, to_output), max(from_output, to_output))

    def apply_current_edge(edge: dict[str, str]) -> None:
        record.update(
            {
                "current_kind": edge["kind"],
                "current_status": edge["status"],
                "current_core": edge["core_edge"],
                "current_annotation": edge["annotation"],
                "current_mz_error_ppm": edge["mz_error_ppm"],
                "current_mass_error_da": edge["mass_error_da"],
                "current_rt_diff_seconds": edge["rt_diff_seconds"],
                "current_correlation": edge["correlation"],
                "current_shared_samples": edge["shared_samples"],
                "current_cooccurrence_fraction": edge["cooccurrence_fraction"],
                "current_intensity_ratio": edge["intensity_ratio"],
                "current_component_id": edge["component_id"],
            }
        )

    matches = edge_same_kind.get((key[0], key[1], kind), [])
    if matches:
        edge = matches[0]
        apply_current_edge(edge)
        record["classification"] = f"current_{edge['status']}_" + (
            "core" if edge["core_edge"] == "true" else "noncore"
        )
    else:
        any_matches = edge_any_kind.get(key, [])
        if any_matches:
            edge = any_matches[0]
            apply_current_edge(edge)
            record["classification"] = f"current_other_kind_{edge['kind']}_{edge['status']}"
        else:
            record["classification"] = "no_current_edge"
    record["same_current_component"] = str(
        bool(record["from_component"])
        and record["from_component"] == record["to_component"]
    ).lower()
    return record


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--legacy-dir", required=True)
    parser.add_argument("--current-run", required=True)
    parser.add_argument("--all-features-audit", required=True)
    parser.add_argument("--preset-audit", required=True)
    parser.add_argument("--out-dir", required=True)
    parser.add_argument("--mz-tol-ppm", type=float, default=5.0)
    parser.add_argument("--rt-tol-seconds", type=float, default=3.0)
    args = parser.parse_args(argv)

    out_dir = Path(args.out_dir)
    out_dir.mkdir(parents=True, exist_ok=True)

    legacy_nodes = read_rows(Path(args.legacy_dir) / "network_nodes.csv")
    legacy_edges = read_rows(Path(args.legacy_dir) / "network_edges.csv")
    current_nodes = read_rows(Path(args.current_run) / "network-nodes.csv")
    current_edges = read_rows(Path(args.current_run) / "network-edges.csv")

    node_by_index = {int(row["feature_index"]): row for row in current_nodes}
    component_of = {
        int(row["feature_index"]): row["component_id"] for row in current_nodes
    }
    incident: dict[int, list[dict[str, str]]] = defaultdict(list)
    edge_same_kind: dict[tuple[int, int, str], list[dict[str, str]]] = defaultdict(list)
    edge_any_kind: dict[tuple[int, int], list[dict[str, str]]] = defaultdict(list)
    for edge in current_edges:
        start = int(edge["from"])
        stop = int(edge["to"])
        incident[start].append(edge)
        incident[stop].append(edge)
        key = (min(start, stop), max(start, stop))
        edge_same_kind[(key[0], key[1], edge["kind"])].append(edge)
        edge_any_kind[key].append(edge)

    all_audit = read_rows(Path(args.all_features_audit))
    features = sorted(
        (float(row["mz"]), float(row["rt_seconds"]), int(row["input_feature_index"]))
        for row in all_audit
    )
    mz_index = [feature[0] for feature in features]

    preset_audit = read_rows(Path(args.preset_audit))
    preset_audit_by_input = {
        int(row["input_feature_index"]): row for row in preset_audit
    }
    input_to_output = {
        int(row["input_feature_index"]): int(row["output_feature_index"])
        for row in preset_audit
        if row["passed"] == "true"
    }

    node_map: dict[str, dict[str, float] | None] = {}
    node_rows: list[dict[str, Any]] = []
    for legacy in legacy_nodes:
        matched = match_consensus(
            features,
            mz_index,
            float(legacy["mz"]),
            float(legacy["rt"]),
            args.mz_tol_ppm,
            args.rt_tol_seconds,
        )
        node_map[legacy["variable_id"]] = matched
        node_rows.append(
            classify_node(
                legacy,
                matched,
                preset_audit_by_input,
                input_to_output,
                node_by_index,
                incident,
            )
        )

    edge_rows = [
        classify_edge(
            legacy,
            node_map,
            input_to_output,
            component_of,
            edge_same_kind,
            edge_any_kind,
        )
        for legacy in legacy_edges
    ]

    write_rows(out_dir / "legacy-node-diagnosis.csv", node_rows)
    write_rows(out_dir / "legacy-edge-diagnosis.csv", edge_rows)

    clustered = [row for row in node_rows if row["legacy_sub_network"]]
    clusters: dict[str, list[dict[str, Any]]] = defaultdict(list)
    for row in clustered:
        clusters[row["legacy_sub_network"]].append(row)

    node_counts = Counter(row["classification"] for row in node_rows)
    clustered_counts = Counter(row["classification"] for row in clustered)
    edge_counts = Counter(row["classification"] for row in edge_rows)
    edge_type_counts = Counter(
        (row["legacy_type"], row["classification"]) for row in edge_rows
    )
    summary = {
        "tool": "diagnose_legacy_feature_network.py",
        "legacy_dir": str(Path(args.legacy_dir).resolve()),
        "current_run": str(Path(args.current_run).resolve()),
        "match_tolerances": {
            "mz_tol_ppm": args.mz_tol_ppm,
            "rt_tol_seconds": args.rt_tol_seconds,
        },
        "nodes": {
            "total": len(node_rows),
            "clustered": len(clustered),
            "matched": sum(1 for row in node_rows if row["matched"] == "true"),
            "retained": sum(1 for row in node_rows if row["retained"] == "true"),
            "in_component": sum(
                1 for row in node_rows if row["classification"] == "in_component"
            ),
            "classification": dict(node_counts.most_common()),
            "clustered_classification": dict(clustered_counts.most_common()),
        },
        "edges": {
            "total": len(edge_rows),
            "by_type": dict(Counter(row["legacy_type"] for row in edge_rows)),
            "classification": dict(edge_counts.most_common()),
            "by_type_classification": {
                f"{legacy_type}|{classification}": count
                for (legacy_type, classification), count in edge_type_counts.most_common()
            },
        },
        "legacy_clusters": {
            "total": len(clusters),
            "with_any_retained_node": sum(
                1
                for rows in clusters.values()
                if any(row["retained"] == "true" for row in rows)
            ),
            "with_any_node_in_current_component": sum(
                1
                for rows in clusters.values()
                if any(row["classification"] == "in_component" for row in rows)
            ),
            "with_all_nodes_retained": sum(
                1
                for rows in clusters.values()
                if all(row["retained"] == "true" for row in rows)
            ),
        },
    }
    with (out_dir / "legacy-diagnosis-summary.json").open(
        "w", encoding="utf-8"
    ) as fh:
        json.dump(summary, fh, indent=2)
        fh.write("\n")

    print(json.dumps(summary, indent=2))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
