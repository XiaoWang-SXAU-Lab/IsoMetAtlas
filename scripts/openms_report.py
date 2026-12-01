#!/usr/bin/env python3
"""Generate a readable Markdown + HTML report for an OpenMS M1 run.

Usage:
  python -X utf8 scripts/openms_report.py --run-dir work/openms-demo-002
  python -X utf8 scripts/openms_report.py --run-dir work/openms-demo-002 \
      --legacy-peak-table ../IsoMetAtlas_handoff_.../01_Demo/NEG/Result/Peak_table.csv
"""

from __future__ import annotations

import argparse
import collections
import csv
import html
import json
import os
import xml.etree.ElementTree as ET
from pathlib import Path
from typing import Any

PROJECT_ROOT = Path(__file__).resolve().parents[1]


def feature_stats(feature_xml: Path) -> dict[str, Any]:
    root = ET.parse(feature_xml).getroot()
    features = [e for e in root.iter() if e.tag.endswith("feature")]
    rts: list[float] = []
    mzs: list[float] = []
    for ft in features:
        positions = {p.get("dim"): p.text for p in ft.iter() if p.tag.endswith("position")}
        if positions.get("0"):
            rts.append(float(positions["0"]))
        if positions.get("1"):
            mzs.append(float(positions["1"]))
    return {
        "features": len(features),
        "rt_min": min(rts) if rts else None,
        "rt_max": max(rts) if rts else None,
        "mz_min": min(mzs) if mzs else None,
        "mz_max": max(mzs) if mzs else None,
    }


def trafo_stats(trafo_xml: Path) -> dict[str, Any]:
    root = ET.parse(trafo_xml).getroot()
    tr = root.find("Transformation")
    if tr is None:
        return {"type": None, "slope": None, "intercept": None, "pairs": None}
    params = {p.get("name"): p.get("value") for p in tr.findall("Param")}
    pairs = tr.find("Pairs")
    return {
        "type": tr.get("name"),
        "slope": params.get("slope"),
        "intercept": params.get("intercept"),
        "pairs": pairs.get("count") if pairs is not None else None,
    }


def consensus_stats(consensus_tsv: Path) -> dict[str, Any]:
    lines = consensus_tsv.read_text(encoding="utf-8-sig").splitlines()
    header = None
    rows: list[list[str]] = []
    for line in lines:
        if line.startswith("#CONSENSUS\t"):
            header = line.lstrip("#").split("\t")
        elif line.startswith("CONSENSUS\t"):
            rows.append(line.split("\t"))
    if header is None:
        return {"rows": 0, "sizes": {}, "present": {}}
    idx = {name: i for i, name in enumerate(header)}
    sizes: collections.Counter[int] = collections.Counter()
    present: collections.Counter[int] = collections.Counter()
    for row in rows:
        n = 0
        for s in range(4):
            col = f"intensity_{s}"
            if col in idx and idx[col] < len(row):
                value = row[idx[col]].strip().lower()
                if value not in ("", "nan", "na"):
                    n += 1
                    present[s] += 1
        sizes[n] += 1
    return {"rows": len(rows), "sizes": dict(sorted(sizes.items())), "present": dict(sorted(present.items()))}


def legacy_stats(path: Path) -> dict[str, Any]:
    rows = list(csv.DictReader(path.open(encoding="utf-8-sig")))
    npeaks = collections.Counter(str(r.get("npeaks", "")).strip() for r in rows)
    return {"rows": len(rows), "npeaks": dict(sorted(npeaks.items(), key=lambda kv: (kv[0] == "", kv[0])))}


def fmt(value: Any) -> str:
    if value is None:
        return "—"
    if isinstance(value, float):
        return f"{value:.3f}"
    return str(value)


def md_table(headers: list[str], rows: list[list[Any]]) -> str:
    out = ["| " + " | ".join(headers) + " |", "| " + " | ".join("---" for _ in headers) + " |"]
    for row in rows:
        out.append("| " + " | ".join(fmt(v) for v in row) + " |")
    return "\n".join(out)


def html_table(headers: list[str], rows: list[list[Any]]) -> str:
    out = ["<table><thead><tr>"]
    out += [f"<th>{html.escape(h)}</th>" for h in headers]
    out.append("</tr></thead><tbody>")
    for row in rows:
        out.append("<tr>" + "".join(f"<td>{html.escape(fmt(v))}</td>" for v in row) + "</tr>")
    out.append("</tbody></table>")
    return "".join(out)


def main() -> int:
    parser = argparse.ArgumentParser(description="Generate Markdown/HTML report for an OpenMS run")
    parser.add_argument("--run-dir", required=True)
    parser.add_argument("--legacy-peak-table", default="")
    parser.add_argument("--out-prefix", default="")
    args = parser.parse_args()

    run_dir = Path(args.run_dir)
    if not run_dir.is_absolute():
        run_dir = PROJECT_ROOT / run_dir
    manifest = json.loads((run_dir / "manifest.json").read_text(encoding="utf-8"))
    status = manifest.get("status")
    openms = manifest.get("openms", {})
    warnings = manifest.get("warnings", [])

    feature_rows = []
    feature_dir = run_dir / "features"
    if feature_dir.exists():
        for f in sorted(feature_dir.glob("*.featureXML")):
            st = feature_stats(f)
            feature_rows.append([f.stem, st["features"], st["rt_min"], st["rt_max"], st["mz_min"], st["mz_max"]])

    trafo_rows = []
    trafo_warnings: list[str] = []
    trafo_dir = run_dir / "aligned" / "trafo"
    if trafo_dir.exists():
        for f in sorted(trafo_dir.glob("*.trafoXML")):
            if "__ref_" in f.name:
                continue
            st = trafo_stats(f)
            trafo_rows.append([f.stem, st["type"], st["slope"], st["intercept"], st["pairs"]])
            try:
                slope = float(st["slope"])
                intercept = float(st["intercept"])
                if st["type"] != "linear" or not (0.95 <= slope <= 1.05) or abs(intercept) > 60:
                    trafo_warnings.append(
                        f"{f.stem}: implausible transformation (model={st['type']}, slope={slope:.4f}, intercept={intercept:.1f} s, pairs={st['pairs']})"
                    )
            except (TypeError, ValueError):
                trafo_warnings.append(f"{f.stem}: non-numeric or identity transformation (model={st['type']}, pairs={st['pairs']})")

    consensus = consensus_stats(run_dir / "exports" / "consensus.tsv") if (run_dir / "exports" / "consensus.tsv").exists() else None
    step_rows = [[s.get("step"), s.get("exit_code"), s.get("elapsed_seconds")] for s in manifest.get("steps", [])]
    total_seconds = sum(float(s.get("elapsed_seconds") or 0) for s in manifest.get("steps", []))

    legacy = None
    if args.legacy_peak_table:
        lp = Path(args.legacy_peak_table)
        if not lp.is_absolute():
            lp = PROJECT_ROOT / lp
        if lp.exists():
            legacy = legacy_stats(lp)

    lines: list[str] = []
    lines.append(f"# OpenMS run report: `{run_dir.name}`")
    lines.append("")
    lines.append(f"- Status: **{status}**")
    lines.append(f"- OpenMS: `{openms.get('version')}`")
    lines.append(f"- Image: `{openms.get('image')}`")
    lines.append(f"- Image ID: `{openms.get('image_id')}`")
    lines.append(f"- Steps: {len(step_rows)}; sum of step time: {total_seconds:.1f} s")
    if warnings:
        lines.append("- Warnings:")
        lines += [f"  - {w}" for w in warnings]
    if trafo_warnings:
        lines.append("- Transformation warnings:")
        lines += [f"  - {w}" for w in trafo_warnings]
    lines.append("")
    lines.append("## Feature detection")
    lines.append("")
    lines.append(md_table(["sample", "features", "RT min (s)", "RT max (s)", "m/z min", "m/z max"], feature_rows))
    lines.append("")
    lines.append("## RT alignment")
    lines.append("")
    if trafo_rows:
        lines.append(md_table(["sample", "model", "slope", "intercept (s)", "pairs"], trafo_rows))
        lines.append("")
        lines.append("Non-reference samples only. Inspect slope/intercept/pairs; identity or implausible values must be flagged, not silently accepted.")
    else:
        lines.append("No non-reference trafoXML found.")
    lines.append("")
    lines.append("## Consensus")
    lines.append("")
    if consensus:
        lines.append(f"- Consensus features: **{consensus['rows']:,}**")
        lines.append(md_table(["presence in N samples", "features"], [[k, v] for k, v in sorted(consensus["sizes"].items())]))
        lines.append("")
        lines.append(md_table(["input index", "features present"], [[k, v] for k, v in sorted(consensus["present"].items())]))
    else:
        lines.append("consensus.tsv not found.")
    lines.append("")
    if legacy:
        lines.append("## Legacy Peak_table (descriptive only)")
        lines.append("")
        lines.append(f"- Rows: {legacy['rows']:,}")
        lines.append(f"- `npeaks` distribution: `{legacy['npeaks']}`")
        lines.append("")
        lines.append("This is **not** a parity target. The legacy table is an xcms/tidymass grouping with different feature detection, filters and semantics.")
        lines.append("")
    lines.append("## Steps")
    lines.append("")
    lines.append(md_table(["step", "exit", "seconds"], step_rows))
    lines.append("")
    lines.append("## Boundaries")
    lines.append("")
    lines.append("- Candidate evidence only; no compound identity or calibrated FDR.")
    lines.append("- Parameter-dependent feature boundaries; this is not a validated quantitative method.")
    lines.append("- Blank samples are for blank filtering and are not alignment anchors.")
    lines.append("")

    md = "\n".join(lines)
    prefix = Path(args.out_prefix) if args.out_prefix else run_dir / "report"
    md_path = prefix.with_suffix(".md")
    html_path = prefix.with_suffix(".html")
    if not prefix.is_absolute():
        md_path = run_dir / (str(prefix) + ".md")
        html_path = run_dir / (str(prefix) + ".html")
    md_path.write_text(md, encoding="utf-8")

    body = [
        "<!doctype html><html><head><meta charset='utf-8'>",
        "<title>OpenMS run report</title>",
        "<style>body{font-family:system-ui,sans-serif;max-width:1100px;margin:2rem auto;padding:0 1rem;line-height:1.5}"
        "table{border-collapse:collapse;margin:1rem 0}th,td{border:1px solid #ccc;padding:.35rem .6rem;text-align:left}"
        "th{background:#f3f3f3}code{background:#f6f6f6;padding:0 .2rem}.warn{background:#fff4e5;padding:.75rem;border-left:4px solid #e0a000}</style>",
        "</head><body>",
        f"<h1>OpenMS run report: <code>{html.escape(run_dir.name)}</code></h1>",
        f"<p>Status: <strong>{html.escape(str(status))}</strong><br>",
        f"OpenMS: <code>{html.escape(str(openms.get('version')))}</code><br>",
        f"Image: <code>{html.escape(str(openms.get('image')))}</code><br>",
        f"Steps: {len(step_rows)}; sum of step time: {total_seconds:.1f} s</p>",
    ]
    if warnings or trafo_warnings:
        body.append("<div class='warn'><strong>Warnings</strong><ul>")
        body += [f"<li>{html.escape(w)}</li>" for w in warnings]
        body += [f"<li>{html.escape(w)}</li>" for w in trafo_warnings]
        body.append("</ul></div>")
    body.append("<h2>Feature detection</h2>")
    body.append(html_table(["sample", "features", "RT min (s)", "RT max (s)", "m/z min", "m/z max"], feature_rows))
    body.append("<h2>RT alignment</h2>")
    if trafo_rows:
        body.append(html_table(["sample", "model", "slope", "intercept (s)", "pairs"], trafo_rows))
        body.append("<p>Non-reference samples only. Inspect slope/intercept/pairs; identity or implausible values must be flagged.</p>")
    else:
        body.append("<p>No non-reference trafoXML found.</p>")
    body.append("<h2>Consensus</h2>")
    if consensus:
        body.append(f"<p>Consensus features: <strong>{consensus['rows']:,}</strong></p>")
        body.append(html_table(["presence in N samples", "features"], [[k, v] for k, v in sorted(consensus["sizes"].items())]))
        body.append(html_table(["input index", "features present"], [[k, v] for k, v in sorted(consensus["present"].items())]))
    if legacy:
        body.append("<h2>Legacy Peak_table (descriptive only)</h2>")
        body.append(f"<p>Rows: {legacy['rows']:,}<br><code>npeaks</code>: {html.escape(str(legacy['npeaks']))}</p>")
        body.append("<p>Not a parity target: xcms/tidymass grouping differs in feature detection, filters and semantics.</p>")
    body.append("<h2>Steps</h2>")
    body.append(html_table(["step", "exit", "seconds"], step_rows))
    body.append("<h2>Boundaries</h2><ul>")
    body.append("<li>Candidate evidence only; no compound identity or calibrated FDR.</li>")
    body.append("<li>Parameter-dependent feature boundaries; not a validated quantitative method.</li>")
    body.append("<li>Blank samples are for blank filtering and are not alignment anchors.</li>")
    body.append("</ul></body></html>")
    html_path.write_text("".join(body), encoding="utf-8")

    print(f"Wrote {md_path}")
    print(f"Wrote {html_path}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
