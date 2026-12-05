#!/usr/bin/env python3
"""Filter an OpenMS consensus TSV with blank/QC/intensity evidence.

The input is the TSV written by OpenMS ``TextExporter`` for a consensusXML.
The output is a new TSV with the same comment, ``#CONSENSUS`` header and
``MAP`` lines and only the ``CONSENSUS`` data rows that pass the selected
filters. A per-feature audit CSV and a JSON summary are written next to it.

Filter layers (all opt-in; the defaults keep every feature):

``--min-qc-fraction``
    Keep features detected in at least this fraction of QC samples.
``--min-biological-fraction``
    Keep features detected in at least this fraction of C12+C13 samples.
``--min-c12-fraction`` / ``--min-c13-fraction``
    Keep features detected in at least this fraction of C12 or C13 samples.
``--min-labeled-group-fraction``
    Keep features detected in at least this fraction of their own labeling
    group, i.e. max(C12 fraction, C13 fraction). This is appropriate for
    light/heavy data, where a heavy feature is expected to be absent from C12.
``--min-bio-median-intensity``
    Absolute floor on the median positive C12/C13 intensity.
``--min-bio-median-quantile``
    Dataset-relative floor: the q-quantile (0..1) of the per-feature median
    positive C12/C13 intensity across the input table.
``--max-blank-fraction``
    Drop features detected in more than this fraction of blank featureXML
    files (1.0 disables the blank-fraction filter).
``--max-blank-ratio``
    Drop features whose maximum blank intensity divided by the median positive
    C12/C13 intensity exceeds this ratio (disabled by default).

Blank matching compares the consensus ``mz_cf``/``rt_cf`` with top-level
features in each blank featureXML within ``--blank-mz-tol-ppm`` and
``--blank-rt-tol-seconds``. A blank hit counts only when its intensity is > 0.
Subordinate features are ignored, matching the engine's featureXML parser.

This is a filtering/audit layer, not an identity, FDR or library-admission
step. Threshold choices are exploratory until validated on held-out data.

Example:
  python -X utf8 scripts/filter_consensus.py \
    --consensus work/full-c18/consensus/consensus-neg-002/neg.tsv \
    --out-dir work/full-c18/filtered/neg-qc-blank \
    --blank-featurexml \
      work/full-c18/baseline/baseline-both-002/neg/features/BK_05.featureXML \
      work/full-c18/baseline/baseline-both-002/neg/features/BK_06.featureXML \
      work/full-c18/baseline/baseline-both-002/neg/features/BK_07.featureXML \
    --blank-mz-tol-ppm 10 --blank-rt-tol-seconds 6 \
    --min-labeled-group-fraction 0.5 --max-blank-fraction 0.0
"""

from __future__ import annotations

import argparse
import bisect
import csv
import hashlib
import json
import math
import statistics
import xml.etree.ElementTree as ET
from dataclasses import dataclass
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

AUDIT_FIELDS = [
    "input_feature_index",
    "output_feature_index",
    "mz",
    "rt_seconds",
    "charge",
    "c12_fraction",
    "c13_fraction",
    "labeled_group_fraction",
    "qc_fraction",
    "biological_fraction",
    "biological_positive",
    "biological_median_intensity",
    "blank_samples",
    "blank_samples_matched",
    "blank_fraction",
    "blank_max_intensity",
    "blank_ratio",
    "pass_qc",
    "pass_c12_fraction",
    "pass_c13_fraction",
    "pass_labeled_group_fraction",
    "pass_biological_fraction",
    "pass_intensity",
    "pass_blank_fraction",
    "pass_blank_ratio",
    "passed",
]


@dataclass
class BlankFeature:
    mz: float
    rt_seconds: float
    intensity: float


@dataclass
class BlankSample:
    path: Path
    features: list[BlankFeature]
    mz_index: list[float]


@dataclass
class ConsensusSample:
    index: int
    filename: str
    group: str


@dataclass
class ConsensusRecord:
    line_index: int
    input_feature_index: int
    mz: float
    rt_seconds: float
    charge: int
    intensities: dict[int, float]
    audit: dict[str, Any] | None = None


def sha256_file(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as fh:
        for chunk in iter(lambda: fh.read(1024 * 1024), b""):
            digest.update(chunk)
    return digest.hexdigest()


def sample_group(filename: str) -> str:
    """Mirror engine/src/isotope.rs SampleGroup::from_filename."""
    name = filename.lower()
    if "c12" in name:
        return "c12"
    if "c13" in name:
        return "c13"
    if "qc" in name:
        return "qc"
    if "isneg" in name or "ispos" in name or "/is" in name:
        return "is"
    if "bk" in name or "blank" in name:
        return "blank"
    return "other"


def read_blank_features(path: Path) -> BlankSample:
    """Read top-level features from one OpenMS featureXML file."""
    features: list[BlankFeature] = []
    stack: list[str] = []
    for event, elem in ET.iterparse(path, events=("start", "end")):
        if event == "start":
            stack.append(elem.tag)
            continue
        if elem.tag == "feature":
            is_top_level = len(stack) >= 2 and stack[-2] == "featureList"
            if is_top_level:
                rt: float | None = None
                mz: float | None = None
                intensity = 0.0
                for child in elem:
                    if child.tag == "position":
                        try:
                            value = float((child.text or "").strip())
                        except ValueError:
                            continue
                        if child.get("dim") == "0":
                            rt = value
                        elif child.get("dim") == "1":
                            mz = value
                    elif child.tag == "intensity":
                        try:
                            intensity = float((child.text or "").strip())
                        except ValueError:
                            intensity = 0.0
                if (
                    mz is not None
                    and rt is not None
                    and math.isfinite(mz)
                    and math.isfinite(rt)
                    and mz > 0.0
                    and rt >= 0.0
                ):
                    features.append(
                        BlankFeature(mz=mz, rt_seconds=rt, intensity=intensity)
                    )
            elem.clear()
        stack.pop()
    features.sort(key=lambda feature: feature.mz)
    return BlankSample(
        path=path,
        features=features,
        mz_index=[feature.mz for feature in features],
    )


def parse_consensus(
    path: Path,
) -> tuple[list[str], list[ConsensusSample], list[ConsensusRecord], int]:
    with path.open("r", encoding="utf-8", newline="") as fh:
        lines = fh.readlines()

    header: list[str] | None = None
    columns: dict[str, int] = {}
    samples: list[ConsensusSample] = []
    records: list[ConsensusRecord] = []
    invalid_rows = 0
    input_index = 0

    for line_index, line in enumerate(lines):
        body = line.rstrip("\r\n")
        if body.startswith("#CONSENSUS\t"):
            header = body.split("\t")[1:]
            columns = {name: i for i, name in enumerate(header)}
            continue
        if body.startswith("MAP\t"):
            fields = body.split("\t")
            if len(fields) >= 3:
                try:
                    sample_index = int(fields[1])
                except ValueError:
                    continue
                samples.append(
                    ConsensusSample(
                        index=sample_index,
                        filename=fields[2],
                        group=sample_group(fields[2]),
                    )
                )
            continue
        if not body.startswith("CONSENSUS\t"):
            continue

        if header is None:
            raise ValueError("consensus data row appears before the #CONSENSUS header")
        fields = body.split("\t")[1:]

        def field(name: str) -> str:
            position = columns.get(name)
            if position is None or position >= len(fields):
                return ""
            return fields[position]

        try:
            mz = float(field("mz_cf"))
            rt_seconds = float(field("rt_cf"))
        except ValueError:
            invalid_rows += 1
            continue
        if not math.isfinite(mz) or not math.isfinite(rt_seconds) or mz <= 0 or rt_seconds < 0:
            invalid_rows += 1
            continue

        try:
            charge = int(round(float(field("charge_cf"))))
        except ValueError:
            charge = 0

        intensities: dict[int, float] = {}
        for sample in samples:
            try:
                value = float(field(f"intensity_{sample.index}"))
            except ValueError:
                value = 0.0
            if math.isfinite(value) and value > 0.0:
                intensities[sample.index] = value

        records.append(
            ConsensusRecord(
                line_index=line_index,
                input_feature_index=input_index,
                mz=mz,
                rt_seconds=rt_seconds,
                charge=charge,
                intensities=intensities,
            )
        )
        input_index += 1

    if header is None:
        raise ValueError("consensus table has no #CONSENSUS header")
    if not samples:
        raise ValueError("consensus table has no MAP sample rows")
    return lines, samples, records, invalid_rows


def fraction(values: list[float]) -> float:
    if not values:
        return 0.0
    return sum(1 for value in values if value > 0.0) / len(values)


def quantile(sorted_values: list[float], q: float) -> float:
    """Linear-interpolated quantile over an already sorted list."""
    if not sorted_values or q <= 0.0:
        return 0.0
    position = (len(sorted_values) - 1) * q
    lower = math.floor(position)
    upper = min(lower + 1, len(sorted_values) - 1)
    weight = position - lower
    return sorted_values[lower] + (
        sorted_values[upper] - sorted_values[lower]
    ) * weight


def blank_match_intensity(
    blank: BlankSample,
    mz: float,
    rt_seconds: float,
    mz_tol_ppm: float,
    rt_tol_seconds: float,
) -> float:
    window = mz * mz_tol_ppm * 1e-6
    start = bisect.bisect_left(blank.mz_index, mz - window)
    stop = bisect.bisect_right(blank.mz_index, mz + window)
    best = 0.0
    for feature in blank.features[start:stop]:
        if abs(feature.rt_seconds - rt_seconds) <= rt_tol_seconds:
            if feature.intensity > best:
                best = feature.intensity
    return best


def run(args: argparse.Namespace) -> dict[str, Any]:
    consensus_path = Path(args.consensus)
    out_dir = Path(args.out_dir)
    if out_dir.exists() and any(out_dir.iterdir()):
        raise SystemExit(f"output directory is not empty: {out_dir}")
    out_dir.mkdir(parents=True, exist_ok=True)

    blanks_requested = args.max_blank_fraction < 1.0 or args.max_blank_ratio is not None
    if blanks_requested and not args.blank_featurexml:
        raise SystemExit(
            "--blank-featurexml is required when --max-blank-fraction < 1 "
            "or --max-blank-ratio is set"
        )

    lines, samples, records, invalid_rows = parse_consensus(consensus_path)
    groups: dict[str, list[ConsensusSample]] = {}
    for sample in samples:
        groups.setdefault(sample.group, []).append(sample)

    biological = sorted(groups.get("c12", []) + groups.get("c13", []), key=lambda s: s.index)
    c12 = groups.get("c12", [])
    c13 = groups.get("c13", [])
    qc = groups.get("qc", [])
    standard = groups.get("is", [])
    other = groups.get("other", [])
    if args.min_qc_fraction > 0.0 and not qc:
        raise SystemExit("--min-qc-fraction is set but the table has no QC samples")
    if args.min_biological_fraction > 0.0 and not biological:
        raise SystemExit(
            "--min-biological-fraction is set but the table has no C12/C13 samples"
        )
    if args.min_c12_fraction > 0.0 and not c12:
        raise SystemExit("--min-c12-fraction is set but the table has no C12 samples")
    if args.min_c13_fraction > 0.0 and not c13:
        raise SystemExit("--min-c13-fraction is set but the table has no C13 samples")
    if args.min_labeled_group_fraction > 0.0 and not (c12 or c13):
        raise SystemExit(
            "--min-labeled-group-fraction is set but the table has no C12/C13 samples"
        )

    blank_samples = [read_blank_features(Path(path)) for path in args.blank_featurexml or []]

    medians: list[float] = []
    for record in records:
        values = [
            record.intensities[sample.index]
            for sample in biological
            if record.intensities.get(sample.index, 0.0) > 0.0
        ]
        medians.append(statistics.median(values) if values else 0.0)
    positive_medians = sorted(value for value in medians if value > 0.0)
    quantile_value = quantile(positive_medians, args.min_bio_median_quantile)
    intensity_floor = max(args.min_bio_median_intensity, quantile_value)

    audit_rows: list[dict[str, Any]] = []
    output_index = 0
    dropped = {
        "qc_fraction": 0,
        "c12_fraction": 0,
        "c13_fraction": 0,
        "labeled_group_fraction": 0,
        "biological_fraction": 0,
        "intensity": 0,
        "blank_fraction": 0,
        "blank_ratio": 0,
        "any": 0,
    }
    passed_records: set[int] = set()

    for record, median_intensity in zip(records, medians):
        c12_fraction = fraction(
            [record.intensities.get(sample.index, 0.0) for sample in c12]
        )
        c13_fraction = fraction(
            [record.intensities.get(sample.index, 0.0) for sample in c13]
        )
        labeled_group_fraction = max(c12_fraction, c13_fraction)
        biological_fraction = fraction(
            [record.intensities.get(sample.index, 0.0) for sample in biological]
        )
        qc_fraction = fraction(
            [record.intensities.get(sample.index, 0.0) for sample in qc]
        )
        biological_positive = sum(
            1 for sample in biological if record.intensities.get(sample.index, 0.0) > 0.0
        )

        blank_max = 0.0
        blank_matched = 0
        for blank in blank_samples:
            value = blank_match_intensity(
                blank,
                record.mz,
                record.rt_seconds,
                args.blank_mz_tol_ppm,
                args.blank_rt_tol_seconds,
            )
            if value > 0.0:
                blank_matched += 1
                blank_max = max(blank_max, value)
        blank_fraction = blank_matched / len(blank_samples) if blank_samples else 0.0
        if blank_samples and median_intensity > 0.0:
            blank_ratio: float | None = blank_max / median_intensity
        elif blank_samples:
            blank_ratio = None
        else:
            blank_ratio = 0.0

        pass_qc = qc_fraction >= args.min_qc_fraction
        pass_c12 = c12_fraction >= args.min_c12_fraction
        pass_c13 = c13_fraction >= args.min_c13_fraction
        pass_labeled_group = (
            labeled_group_fraction >= args.min_labeled_group_fraction
        )
        pass_biological = biological_fraction >= args.min_biological_fraction
        pass_intensity = median_intensity >= intensity_floor
        pass_blank_fraction = blank_fraction <= args.max_blank_fraction
        if args.max_blank_ratio is None:
            pass_blank_ratio = True
        else:
            pass_blank_ratio = (
                blank_ratio is not None and blank_ratio <= args.max_blank_ratio
            )

        passed = (
            pass_qc
            and pass_c12
            and pass_c13
            and pass_labeled_group
            and pass_biological
            and pass_intensity
            and pass_blank_fraction
            and pass_blank_ratio
        )
        if not pass_qc:
            dropped["qc_fraction"] += 1
        if not pass_c12:
            dropped["c12_fraction"] += 1
        if not pass_c13:
            dropped["c13_fraction"] += 1
        if not pass_labeled_group:
            dropped["labeled_group_fraction"] += 1
        if not pass_biological:
            dropped["biological_fraction"] += 1
        if not pass_intensity:
            dropped["intensity"] += 1
        if not pass_blank_fraction:
            dropped["blank_fraction"] += 1
        if not pass_blank_ratio:
            dropped["blank_ratio"] += 1
        if not passed:
            dropped["any"] += 1
        else:
            passed_records.add(record.line_index)

        audit = {
            "input_feature_index": record.input_feature_index,
            "output_feature_index": output_index if passed else "",
            "mz": f"{record.mz:.10g}",
            "rt_seconds": f"{record.rt_seconds:.10g}",
            "charge": record.charge,
            "c12_fraction": f"{c12_fraction:.6g}",
            "c13_fraction": f"{c13_fraction:.6g}",
            "labeled_group_fraction": f"{labeled_group_fraction:.6g}",
            "qc_fraction": f"{qc_fraction:.6g}",
            "biological_fraction": f"{biological_fraction:.6g}",
            "biological_positive": biological_positive,
            "biological_median_intensity": f"{median_intensity:.10g}",
            "blank_samples": len(blank_samples),
            "blank_samples_matched": blank_matched,
            "blank_fraction": f"{blank_fraction:.6g}",
            "blank_max_intensity": f"{blank_max:.10g}",
            "blank_ratio": "" if blank_ratio is None else f"{blank_ratio:.6g}",
            "pass_qc": str(pass_qc).lower(),
            "pass_c12_fraction": str(pass_c12).lower(),
            "pass_c13_fraction": str(pass_c13).lower(),
            "pass_labeled_group_fraction": str(pass_labeled_group).lower(),
            "pass_biological_fraction": str(pass_biological).lower(),
            "pass_intensity": str(pass_intensity).lower(),
            "pass_blank_fraction": str(pass_blank_fraction).lower(),
            "pass_blank_ratio": str(pass_blank_ratio).lower(),
            "passed": str(passed).lower(),
        }
        record.audit = audit
        audit_rows.append(audit)
        if passed:
            output_index += 1

    filtered_path = out_dir / "filtered-consensus.tsv"
    valid_line_indices = {record.line_index for record in records}
    with filtered_path.open("w", encoding="utf-8", newline="") as fh:
        for line_index, line in enumerate(lines):
            if (
                line_index in valid_line_indices
                and line_index not in passed_records
            ):
                continue
            fh.write(line)

    audit_path = out_dir / "filter-audit.csv"
    with audit_path.open("w", encoding="utf-8", newline="") as fh:
        writer = csv.DictWriter(fh, fieldnames=AUDIT_FIELDS, lineterminator="\n")
        writer.writeheader()
        writer.writerows(audit_rows)

    summary = {
        "tool": "filter_consensus.py",
        "generated_at": datetime.now(timezone.utc).isoformat(),
        "input": str(consensus_path.resolve()),
        "input_sha256": sha256_file(consensus_path),
        "output": str(filtered_path.resolve()),
        "output_sha256": sha256_file(filtered_path),
        "notes": (
            "Candidate-evidence filtering only; not identity, FDR or "
            "library-admission validation."
        ),
        "samples": {
            "total": len(samples),
            "c12": len(c12),
            "c13": len(c13),
            "qc": len(qc),
            "is": len(standard),
            "other": len(other),
        },
        "blank_featurexml": [
            {
                "path": str(blank.path.resolve()),
                "sha256": sha256_file(blank.path),
                "features": len(blank.features),
            }
            for blank in blank_samples
        ],
        "options": {
            "blank_mz_tol_ppm": args.blank_mz_tol_ppm,
            "blank_rt_tol_seconds": args.blank_rt_tol_seconds,
            "min_qc_fraction": args.min_qc_fraction,
            "min_c12_fraction": args.min_c12_fraction,
            "min_c13_fraction": args.min_c13_fraction,
            "min_labeled_group_fraction": args.min_labeled_group_fraction,
            "min_biological_fraction": args.min_biological_fraction,
            "min_bio_median_intensity": args.min_bio_median_intensity,
            "min_bio_median_quantile": args.min_bio_median_quantile,
            "max_blank_fraction": args.max_blank_fraction,
            "max_blank_ratio": args.max_blank_ratio,
        },
        "intensity_threshold": {
            "quantile_value": quantile_value,
            "effective_floor": intensity_floor,
            "positive_biological_medians": len(positive_medians),
        },
        "counts": {
            "features_in": len(records),
            "features_out": len(records) - dropped["any"],
            "invalid_rows": invalid_rows,
            "dropped_by_filter": dropped,
        },
    }
    with (out_dir / "filter-summary.json").open("w", encoding="utf-8") as fh:
        json.dump(summary, fh, indent=2)
        fh.write("\n")
    return summary


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        description=(
            "Filter an OpenMS consensus TSV with blank/QC/intensity evidence "
            "and write a filtered TSV plus audit artifacts."
        )
    )
    parser.add_argument("--consensus", required=True, help="OpenMS TextExporter TSV")
    parser.add_argument("--out-dir", required=True, help="new or empty output directory")
    parser.add_argument(
        "--blank-featurexml",
        nargs="+",
        default=[],
        help="one or more blank-sample featureXML files",
    )
    parser.add_argument(
        "--blank-mz-tol-ppm",
        type=float,
        default=10.0,
        help="m/z tolerance for matching consensus features to blank features",
    )
    parser.add_argument(
        "--blank-rt-tol-seconds",
        type=float,
        default=6.0,
        help="RT tolerance for matching consensus features to blank features",
    )
    parser.add_argument("--min-qc-fraction", type=float, default=0.0)
    parser.add_argument("--min-c12-fraction", type=float, default=0.0)
    parser.add_argument("--min-c13-fraction", type=float, default=0.0)
    parser.add_argument("--min-labeled-group-fraction", type=float, default=0.0)
    parser.add_argument("--min-biological-fraction", type=float, default=0.0)
    parser.add_argument("--min-bio-median-intensity", type=float, default=0.0)
    parser.add_argument("--min-bio-median-quantile", type=float, default=0.0)
    parser.add_argument("--max-blank-fraction", type=float, default=1.0)
    parser.add_argument("--max-blank-ratio", type=float, default=None)
    return parser


def validate_args(parser: argparse.ArgumentParser, args: argparse.Namespace) -> None:
    if not 0.0 <= args.min_qc_fraction <= 1.0:
        parser.error("--min-qc-fraction must be in 0..1")
    if not 0.0 <= args.min_c12_fraction <= 1.0:
        parser.error("--min-c12-fraction must be in 0..1")
    if not 0.0 <= args.min_c13_fraction <= 1.0:
        parser.error("--min-c13-fraction must be in 0..1")
    if not 0.0 <= args.min_labeled_group_fraction <= 1.0:
        parser.error("--min-labeled-group-fraction must be in 0..1")
    if not 0.0 <= args.min_biological_fraction <= 1.0:
        parser.error("--min-biological-fraction must be in 0..1")
    if not 0.0 <= args.min_bio_median_quantile <= 1.0:
        parser.error("--min-bio-median-quantile must be in 0..1")
    if not 0.0 <= args.max_blank_fraction <= 1.0:
        parser.error("--max-blank-fraction must be in 0..1")
    if args.min_bio_median_intensity < 0.0:
        parser.error("--min-bio-median-intensity must be >= 0")
    if args.max_blank_ratio is not None and args.max_blank_ratio < 0.0:
        parser.error("--max-blank-ratio must be >= 0")
    if args.blank_mz_tol_ppm <= 0.0:
        parser.error("--blank-mz-tol-ppm must be > 0")
    if args.blank_rt_tol_seconds < 0.0:
        parser.error("--blank-rt-tol-seconds must be >= 0")


def main(argv: list[str] | None = None) -> int:
    parser = build_parser()
    args = parser.parse_args(argv)
    validate_args(parser, args)
    summary = run(args)
    counts = summary["counts"]
    print(
        f"features_in={counts['features_in']} "
        f"features_out={counts['features_out']} "
        f"dropped={counts['dropped_by_filter']['any']}"
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
