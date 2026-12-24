#!/usr/bin/env python3
"""Build the clean 3:2 results figure (a-e) with a blank title band.

This is a *work figure* only: no slide title, no deck header, no page number.
The top 1.30 in (of the 13.333 x 8.889 in canvas) is deliberately blank so the
presenter can draw their own title there. The rendered PNG is the deliverable:
  docs/frontend-v1/IsoMetAtlas_results_figure_clean_3x2.png
The temporary 3:2 pptx is only a build intermediate (rendered via LibreOffice).
"""
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import build_two_slide_ppt as B  # noqa: E402
from pptx import Presentation
from pptx.enum.text import MSO_ANCHOR, PP_ALIGN
from pptx.util import Inches  # noqa: E402

ASSETS = B.ASSETS
OUT = HERE / "_clean_figure_3x2_source.pptx"
SLIDE_W = 13.3333
SLIDE_H = 8.8889


def badge_header(slide, x, y, w, letter, title, metric):
    B.add_badge(slide, x + 0.13, y + 0.105, letter)
    B.add_text(slide, x + 0.39, y + 0.085, 1.75, 0.22, title, size=10.8, color=B.INK, bold=True)
    B.add_text(slide, x + w - 2.25, y + 0.10, 2.13, 0.18, metric, size=6.9, color=B.TEAL_DEEP,
               bold=True, align=PP_ALIGN.RIGHT)


def stat_strip(slide, x, y, w, items):
    """3-up compact stats row; items = [(value, label), ...]."""
    B.add_line(slide, x, y, x + w, y, color=B.LINE_STRONG, width=0.6)
    n = len(items)
    colw = w / n
    for i, (value, label) in enumerate(items):
        cx = x + i * colw
        pad = 0.0 if i == 0 else 0.10
        if i > 0:
            B.add_line(slide, cx, y + 0.075, cx, y + 0.35, color=B.LINE, width=0.5)
        B.add_text(slide, cx + pad, y + 0.065, colw - pad - 0.03, 0.19, value,
                   size=11.2, color=B.INK, bold=True, font=B.MONO)
        B.add_text(slide, cx + pad, y + 0.235, colw - pad - 0.03, 0.13, label,
                   size=5.85, color=B.MUTED)


def rail_item(slide, rx, y, color, label, *, dot=True, width=1.55, size=6.1):
    if dot:
        B.add_dot(slide, rx + 0.005, y + 0.032, 0.075, color=color)
    else:
        B.add_line(slide, rx + 0.005, y + 0.083, rx + 0.095, y + 0.083, color=color, width=1.5)
    B.add_text(slide, rx + 0.105, y, width, 0.14, label, size=size, color=B.INK_SOFT)


def build():
    prs = Presentation()
    prs.slide_width = Inches(SLIDE_W)
    prs.slide_height = Inches(SLIDE_H)
    slide = prs.slides.add_slide(prs.slide_layouts[6])
    slide.shapes.add_picture(str(ASSETS / "paper-bg-3x2.png"), 0, 0, prs.slide_width, prs.slide_height)

    # Geometry: top 1.30 in is intentionally BLANK (title area).
    XA, WA = 0.28, 3.62
    XB = 4.04
    XC, WC = 7.80, 5.25
    YT, HT = 1.34, 3.05
    YB, HB = 4.53, 3.86
    HC = 7.05
    CHART_W = 3.30

    # ============================== a ======================================
    B.add_rect(slide, XA, YT, WA, HT)
    badge_header(slide, XA, YT, WA, "a", "Peak picking", "baseline retained")
    ah = B.add_pic(
        slide, ASSETS / "peak-heatmap.png", XA + (WA - CHART_W) / 2, YT + 0.40, CHART_W,
        descr="Real RT x m/z feature landscape: 2D histogram of 34,551 legacy xcms CentWave features; densest in the 100-500 m/z and 400-750 s region.",
    )
    stat_strip(slide, XA + 0.12, YT + 2.29, 3.38, [
        ("34,551", "features"),
        ("52,041", "peak detections"),
        ("473", "features in all 4 runs"),
    ])
    B.add_text(
        slide, XA + 0.12, YT + 2.75, 3.38, 0.32,
        [
            ("Real xcms CentWave RT × m/z feature landscape (44 × 36 bins). Four one-factor pilot profiles; ", {}),
            ("baseline retained", {"bold": True, "color": B.INK_SOFT}),
            (", not auto-applied.", {}),
        ],
        size=6.25, color=B.MUTED, line=1.12,
    )

    # ============================== b ======================================
    B.add_rect(slide, XB, YT, WA, HT)
    badge_header(slide, XB, YT, WA, "b", "Light–heavy pairing", "2,561 candidates")
    bh = B.add_pic(
        slide, ASSETS / "pairing-eic.png", XB + (WA - CHART_W) / 2, YT + 0.40, CHART_W,
        descr="Real selected-pair EIC overlay for P01092 daidzin: mock-light, label-heavy, QC-light, QC-heavy and blank-light traces over native retention time; light apex 310.615 s at 105.2M, heavy apex 311.045 s at 31.2M.",
    )
    stat_strip(slide, XB + 0.12, YT + 2.29, 3.38, [
        ("522", "annotated candidates"),
        ("0.9647", "label p"),
        ("21", "¹³C count"),
    ])
    B.add_text(
        slide, XB + 0.12, YT + 2.75, 3.38, 0.32,
        [
            ("P01092 daidzin · real mock-light, label-heavy, QC & blank EIC traces. Light ", {}),
            ("461.1105 → 482.1810 m/z", {"bold": True, "color": B.INK_SOFT}),
            ("; uniform envelope candidate.", {}),
        ],
        size=6.25, color=B.MUTED, line=1.12,
    )

    # ============================== c (tall) ===============================
    B.add_rect(slide, XC, YT, WC, HC)
    badge_header(slide, XC, YT, WC, "c", "Feature network", "13,903 nodes  ·  2,105 clusters")

    CW3 = 3.15
    CX = XC + 0.12
    CT = YT + 0.40
    gh = B.add_pic(
        slide, ASSETS / "network-graph.png", CX, CT, CW3,
        descr="Focused real feature network CL0007: 8 cluster nodes plus one ISF context node, 12 drawn edges. Node fill is annotation level; edge colour is isotope, adduct or ISF; highlighted selected node CP26086 and adduct relation E02666.",
    )
    eh = B.add_pic(
        slide, ASSETS / "network-eic.png", CX, CT + gh + 0.05, CW3,
        descr="Mock EIC overlay for CL0007: selected M461T312_3_NEG apex 310.62 s at 105.2M plus five cluster member traces; native RT, +/-8 ppm, 72 MS1 scans; selected trace emphasised.",
    )
    mh = B.add_pic(
        slide, ASSETS / "network-ms1.png", CX, CT + gh + 0.05 + eh + 0.05, CW3,
        descr="Real A/B MS1 overlay for relation E02666: mock MS1 spectrum at scan 2632, A M415T312_NEG and B M461T312_3_NEG, with dashed m/z markers at 415.1049 and 461.1105 and the adduct arrow [M-H]- -> [M+FA-H]-.",
    )
    caption_y = CT + gh + 0.05 + eh + 0.05 + mh + 0.04
    B.add_text(
        slide, CX, caption_y, 5.01, 0.34,
        [
            ("Focused CL0007: 8 cluster nodes + 1 ISF context. Node fill = annotation level; edge = isotope / adduct / ISF. Real mock EIC (selected + 5 members; native RT, ±8 ppm) and A/B MS1 relation ", {}),
            ("E02666", {"bold": True, "color": B.INK_SOFT}),
            (" from mock scan 2632 (RT 312.27 s; top 500 peaks, ±300 m/z).", {}),
        ],
        size=6.25, color=B.MUTED, line=1.12,
    )

    # ------------------------------ c rail ---------------------------------
    RX, RW = 11.20, 1.72

    B.add_text(slide, RX, 1.74, RW, 0.18, "CL0007", size=8.8, color=B.INK, bold=True, font=B.MONO)
    B.add_text(slide, RX, 1.925, RW, 0.14, "8 nodes + 1 ISF context", size=6.1, color=B.MUTED)
    B.add_text(slide, RX, 2.05, RW, 0.14, "11 intra · 4 incident", size=6.1, color=B.MUTED)
    B.add_line(slide, RX, 2.20, RX + RW, 2.20, color=B.LINE, width=0.55)

    B.add_text(slide, RX, 2.29, RW, 0.13, "NODE FILL", size=5.4, color=B.MUTED, bold=True, spc=55)
    for i, (col, label) in enumerate([(B.TEAL, "MS2-level"), (B.ORANGE, "MS1 C-conflict"), (B.SLATE, "Unannotated")]):
        rail_item(slide, RX, 2.455 + i * 0.155, col, label)

    B.add_text(slide, RX, 2.97, RW, 0.13, "EDGE", size=5.4, color=B.MUTED, bold=True, spc=55)
    for i, (col, label) in enumerate([(B.TEAL, "Isotope"), (B.ORANGE, "Adduct"), (B.VIOLET, "ISF · context")]):
        rail_item(slide, RX, 3.135 + i * 0.155, col, label, dot=False)
    B.add_line(slide, RX, 3.66, RX + RW, 3.66, color=B.LINE, width=0.55)

    B.add_text(slide, RX, 3.75, RW, 0.13, "FOCUS NODE", size=5.4, color=B.MUTED, bold=True, spc=55)
    B.add_text(slide, RX, 3.915, RW, 0.17, "CP26086", size=7.4, color=B.INK, bold=True, font=B.MONO)
    B.add_text(slide, RX, 4.10, RW, 0.14, "daidzin · MS2-level", size=6.3, color=B.INK_SOFT, bold=True)
    B.add_text(slide, RX, 4.24, RW, 0.14, "461.1105 m/z · RT 311.92 s", size=6.0, color=B.MUTED)
    B.add_text(slide, RX, 4.37, RW, 0.14, "C21H20O9 · degree 4", size=6.0, color=B.MUTED)
    B.add_line(slide, RX, 4.560, RX + RW, 4.560, color=B.LINE, width=0.55)

    B.add_text(slide, RX, 4.65, RW, 0.13, "SELECTED RELATION", size=5.4, color=B.MUTED, bold=True, spc=55)
    B.add_text(slide, RX, 4.81, RW, 0.15, "E02666 · core adduct", size=6.6, color=B.INK, bold=True)
    B.add_text(slide, RX, 4.98, RW, 0.14, "M415T312_NEG →", size=6.0, color=B.INK_SOFT, font=B.MONO)
    B.add_text(slide, RX, 5.105, RW, 0.14, "M461T312_3_NEG", size=6.0, color=B.INK_SOFT, font=B.MONO)
    B.add_text(slide, RX, 5.27, RW, 0.17, "[M-H]⁻ → [M+FA-H]⁻", size=6.5, color=B.TEAL_DEEP, bold=True)
    B.add_text(slide, RX, 5.45, RW, 0.14, "Δm/z +46.0057 · 0.43 ppm", size=6.0, color=B.MUTED, font=B.MONO)
    B.add_text(slide, RX, 5.58, RW, 0.14, "mock scan 2632 · RT 312.27 s", size=5.85, color=B.MUTED)
    B.add_line(slide, RX, 5.80, RX + RW, 5.80, color=B.LINE, width=0.55)

    # tinted EIC apex callout in the rail
    B.add_rect(slide, RX - 0.02, 5.90, RW + 0.04, 1.14, fill="F2F8F5", line="D7E8E2", radius=0.09, line_width=0.6)
    B.add_text(slide, RX + 0.08, 5.995, RW - 0.13, 0.12, "MOCK EIC · SELECTED", size=5.2, color=B.MUTED, bold=True, spc=35)
    B.add_text(slide, RX + 0.08, 6.14, RW - 0.13, 0.21, "310.62 s", size=7.8, color=B.TEAL_DEEP, bold=True, font=B.MONO)
    B.add_text(slide, RX + 0.08, 6.37, RW - 0.13, 0.13, "apex · 105.2M · 72 native scans", size=5.7, color=B.INK_SOFT)
    B.add_text(slide, RX + 0.08, 6.51, RW - 0.13, 0.13, "1.30 s before the feature RT", size=5.7, color=B.MUTED)
    B.add_text(slide, RX + 0.08, 6.65, RW - 0.13, 0.13, "EIC ±8 ppm · ±30 s window", size=5.5, color=B.MUTED)
    B.add_text(slide, RX + 0.08, 6.79, RW - 0.13, 0.13, "9 real MS1 spectra; top 500 peaks", size=5.5, color=B.MUTED)

    B.add_text(slide, RX, 7.22, RW, 0.13, "TRACE READOUT", size=5.3, color=B.MUTED, bold=True, spc=50)
    B.add_text(slide, RX, 7.37, RW, 0.14, "EIC: 6 of 8 CL0007 traces shown", size=5.8, color=B.INK_SOFT)
    B.add_text(slide, RX, 7.52, RW, 0.14, "MS1: A/B single mock scan; ±300 m/z", size=5.8, color=B.INK_SOFT)

    # ============================== d ======================================
    B.add_rect(slide, XA, YB, WA, HB)
    badge_header(slide, XA, YB, WA, "d", "Metabolite annotation", "522 accepted · 64 MS2-level")
    dh = B.add_pic(
        slide, ASSETS / "annotation-mirror.png", XA + 0.16, YB + 0.40, 3.30,
        descr="MS2 mirror for CP26086 daidzin: real observed MS2 (28 peaks, mock, scan 2628, CE 40) above the axis and the 12-peak PlantCyc-gma library mirror below; 9 of 12 library peaks match at +/-10 ppm.",
    )
    stat_strip(slide, XA + 0.12, YB + 2.76, 3.38, [
        ("9/12", "library peaks matched"),
        ("0.769", "library score"),
        ("3.45 ppm", "mass error"),
    ])
    B.add_text(
        slide, XA + 0.12, YB + 3.20, 3.38, 0.55,
        [
            ("CP26086 daidzin MS2 mirror: 28 real observed peaks (mock, scan 2628, RT 311.904 s, CE 40) vs the 12-peak library spectrum; ±10 ppm matching, no cosine recomputed. ", {}),
            ("Putative — no standards, no FDR.", {"bold": True, "color": B.INK_SOFT}),
        ],
        size=6.25, color=B.MUTED, line=1.12,
    )

    # ============================== e ======================================
    B.add_rect(slide, XB, YB, WA, HB)
    badge_header(slide, XB, YB, WA, "e", "Functional annotation", "132 mapped · 1 significant")
    eh2 = B.add_pic(
        slide, ASSETS / "pathway-bubble.png", XB + 0.12, YB + 0.40, 3.38,
        descr="KEGG-gmx pathway enrichment bubble chart: top 16 of 106 tested pathways, x rich factor, bubble size hits, colour BH FDR; phenylpropanoid biosynthesis is the only significant pathway (10 hits, FDR 0.00529).",
    )
    stat_strip(slide, XB + 0.12, YB + 2.55, 3.38, [
        ("85", "KEGG IDs mapped"),
        ("106", "pathways tested"),
        ("1,308", "background compounds"),
    ])
    B.add_text(
        slide, XB + 0.12, YB + 2.99, 3.38, 0.70,
        [
            ("Derived KEGG-gmx ORA from 132 mapped accepted annotations (25.3%). ", {}),
            ("Phenylpropanoid biosynthesis", {"bold": True, "color": B.INK_SOFT}),
            (" is the only pathway below BH FDR 0.05 (10/36 hits, FDR 0.00529); next is 0.0505 (ns). ClassyFire not run.", {}),
        ],
        size=6.25, color=B.MUTED, line=1.12,
    )

    # ============================== footer =================================
    B.add_line(slide, 0.28, 8.48, 13.05, 8.48, color=B.LINE_STRONG, width=0.6)
    B.add_text(
        slide, 0.28, 8.525, 11.55, 0.16,
        "Real legacy 4-run negative-mode export (BK_05 · QC_01 · C12 leaf · C13 leaf) · stored evidence, not recomputed · annotations putative (no standards / no FDR) · ClassyFire not run.",
        size=6.15, color=B.MUTED, line=1.0,
    )
    B.add_text(slide, 11.75, 8.525, 1.30, 0.16, "IsoMetAtlas · real run", size=6.25, color=B.INK_SOFT, bold=True, align=PP_ALIGN.RIGHT)

    prs.core_properties.title = "IsoMetAtlas — clean 3:2 results figure (a–e)"
    prs.core_properties.author = "IsoMetAtlas"
    prs.save(OUT)
    print("wrote", OUT)


if __name__ == "__main__":
    build()
