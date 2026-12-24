#!/usr/bin/env python3
"""Build the two-slide IsoMetAtlas deck.

Slide 1: native 16:9 homepage screenshot (1600x900 CSS @2x -> 3200x1800 px).
Slide 2: a five-panel (a-e) paper-style results figure from the real evidence
export: peak picking -> light-heavy pairing -> feature network -> annotation
-> functional annotation.

Run with the bundled python-pptx environment:
  /usr/bin/env python3 .../build_two_slide_ppt.py
"""
from pathlib import Path

from PIL import Image
from pptx import Presentation
from pptx.dml.color import RGBColor
from pptx.enum.shapes import MSO_CONNECTOR, MSO_SHAPE
from pptx.enum.text import MSO_ANCHOR, PP_ALIGN
from pptx.util import Emu, Inches, Pt

HERE = Path(__file__).resolve().parent
ASSETS = HERE / "assets"
OUT = HERE.parents[2] / "IsoMetAtlas_two_slide_overview.pptx"

# ---------------------------------------------------------------------------
# Palette (same semantic palette as the app)
# ---------------------------------------------------------------------------
PAPER = "F2EFE7"
SURFACE = "FFFDF8"
INK = "0B1F2E"
INK_SOFT = "3D5262"
MUTED = "596C78"
FAINT = "8B979E"
LINE = "E6DFD2"
LINE_STRONG = "D7CFC0"
TEAL = "0C8F85"
TEAL_DEEP = "096F69"
TEAL_BRIGHT = "35C9BA"
ORANGE = "EF6A3B"
ORANGE_DEEP = "D4552A"
GOLD = "CF982E"
VIOLET = "7365C8"
SLATE = "7C8F99"
NAVY = "0E2738"

SANS = "Avenir Next"
SERIF = "Iowan Old Style"
MONO = "Menlo"

SLIDE_W = 13.3333
SLIDE_H = 7.5


def rgb(hex_value):
    return RGBColor.from_string(hex_value)


# ---------------------------------------------------------------------------
# Shape / text primitives
# ---------------------------------------------------------------------------
def set_run(run, *, size=9, color=INK, bold=False, italic=False, font=SANS, spc=None):
    run.font.size = Pt(size)
    run.font.bold = bold
    run.font.italic = italic
    run.font.name = font
    run.font.color.rgb = rgb(color)
    if spc is not None:
        run._r.get_or_add_rPr().set("spc", str(int(spc)))


def add_text(slide, x, y, w, h, runs, *, size=9, color=INK, bold=False,
             italic=False, font=SANS, align=PP_ALIGN.LEFT, anchor=MSO_ANCHOR.TOP,
             line=1.0, wrap=True, spc=None, space_after=0):
    """runs: str or list of (text, overrides-dict)."""
    box = slide.shapes.add_textbox(Inches(x), Inches(y), Inches(w), Inches(h))
    tf = box.text_frame
    tf.word_wrap = wrap
    tf.margin_left = tf.margin_right = tf.margin_top = tf.margin_bottom = 0
    tf.vertical_anchor = anchor
    p = tf.paragraphs[0]
    p.alignment = align
    p.line_spacing = line
    p.space_after = Pt(space_after)
    items = [(runs, {})] if isinstance(runs, str) else runs
    for text, over in items:
        run = p.add_run()
        run.text = text
        opts = dict(size=size, color=color, bold=bold, italic=italic, font=font, spc=spc)
        opts.update(over or {})
        set_run(run, **opts)
    return box


def add_rect(slide, x, y, w, h, *, fill=SURFACE, line=LINE, radius=0.055, line_width=0.75):
    shape = slide.shapes.add_shape(MSO_SHAPE.ROUNDED_RECTANGLE, Inches(x), Inches(y), Inches(w), Inches(h))
    shape.adjustments[0] = radius
    shape.fill.solid()
    shape.fill.fore_color.rgb = rgb(fill)
    if line:
        shape.line.color.rgb = rgb(line)
        shape.line.width = Pt(line_width)
    else:
        shape.line.fill.background()
    shape.shadow.inherit = False
    shape.text_frame.word_wrap = False
    return shape


def add_line(slide, x1, y1, x2, y2, *, color=LINE_STRONG, width=0.75):
    conn = slide.shapes.add_connector(MSO_CONNECTOR.STRAIGHT, Inches(x1), Inches(y1), Inches(x2), Inches(y2))
    conn.line.color.rgb = rgb(color)
    conn.line.width = Pt(width)
    return conn


def add_dot(slide, x, y, d, *, color):
    shp = slide.shapes.add_shape(MSO_SHAPE.OVAL, Inches(x), Inches(y), Inches(d), Inches(d))
    shp.fill.solid()
    shp.fill.fore_color.rgb = rgb(color)
    shp.line.fill.background()
    shp.shadow.inherit = False
    return shp


def add_badge(slide, x, y, letter, *, d=0.20, fill=INK, color="FFFDF8"):
    shp = slide.shapes.add_shape(MSO_SHAPE.OVAL, Inches(x), Inches(y), Inches(d), Inches(d))
    shp.fill.solid()
    shp.fill.fore_color.rgb = rgb(fill)
    shp.line.fill.background()
    shp.shadow.inherit = False
    tf = shp.text_frame
    tf.word_wrap = False
    tf.margin_left = tf.margin_right = tf.margin_top = tf.margin_bottom = 0
    tf.vertical_anchor = MSO_ANCHOR.MIDDLE
    p = tf.paragraphs[0]
    p.alignment = PP_ALIGN.CENTER
    p.line_spacing = 0.9
    run = p.add_run()
    run.text = letter
    set_run(run, size=8.6, color=color, bold=True, font=SANS)
    return shp


def add_pic(slide, path, x, y, w, *, descr, h=None):
    """Add a picture with fixed width, height derived from source aspect."""
    im = Image.open(path)
    aspect = im.height / im.width
    height = h if h is not None else w * aspect
    pic = slide.shapes.add_picture(str(path), Inches(x), Inches(y), Inches(w), Inches(height))
    try:
        pic._element.nvPicPr.cNvPr.set("descr", descr)
    except Exception:
        pass
    return height


def add_notes(slide, text):
    slide.notes_slide.notes_text_frame.text = text


# ---------------------------------------------------------------------------
# Slide 1 — homepage screenshot, native 16:9
# ---------------------------------------------------------------------------
def build_slide_1(prs):
    slide = prs.slides.add_slide(prs.slide_layouts[6])
    # Full-bleed: the capture is 1600x900 CSS at deviceScaleFactor 2 (3200x1800 px),
    # exactly 16:9, so nothing is cropped or letterboxed.
    pic = slide.shapes.add_picture(
        str(ASSETS / "homepage-1600x900.png"), 0, 0, prs.slide_width, prs.slide_height
    )
    try:
        pic._element.nvPicPr.cNvPr.set(
            "descr",
            "IsoMetAtlas homepage at 1600x900. Editorial hero: From isotope envelope to pathway. "
            "With the evidence in view. A real P01092 daidzin evidence card shows real light/heavy m/z, "
            "library score 0.769, label p 0.9647, 9/12 MS2 match and a real EIC sparkline.",
        )
    except Exception:
        pass
    # Tiny slide number, placed over the blank paper margin below the screenshot's
    # "REAL REFERENCE EXPORT · 2026-11-20" label so the screenshot content is intact.
    add_text(slide, 12.35, 7.17, 0.70, 0.18, "01 / 02", size=6.6, color=MUTED, bold=True, align=PP_ALIGN.RIGHT)
    add_notes(
        slide,
        "Slide 1 — IsoMetAtlas homepage (real reference workbench). "
        "Screenshot captured at 1600x900 CSS px, deviceScaleFactor 2 (3200x1800) from "
        "http://127.0.0.1:4173/ with reduced-motion so the EIC sparkline and hero are in their "
        "final state. The card is P01092 daidzin: real light 461.1105 -> heavy 482.1810 m/z, "
        "library score 0.769, label p 0.9647, 9/12 library peaks matching at +/-10 ppm. "
        "The run is a real 4-run negative-mode legacy export (BK_05, QC_01, C12 leaf, C13 leaf); "
        "ISNEG exists in the 29-run manifest but is not in this slice.",
    )
    return slide


# ---------------------------------------------------------------------------
# Slide 2 — five-panel evidence figure
# ---------------------------------------------------------------------------
def build_slide_2(prs):
    slide = prs.slides.add_slide(prs.slide_layouts[6])
    slide.shapes.add_picture(str(ASSETS / "paper-bg.png"), 0, 0, prs.slide_width, prs.slide_height)

    # ----------------------------- header ---------------------------------
    add_text(
        slide, 0.28, 0.29, 8.6, 0.18,
        "ISOMETATLAS   /   REAL REFERENCE RUN   /   FIGURE 1",
        size=7.7, color=INK_SOFT, bold=True, spc=95,
    )
    add_text(
        slide, 0.28, 0.455, 9.9, 0.42,
        [
            ("From feature to function: ", {"size": 24, "bold": True, "color": INK}),
            ("the evidence chain.", {"size": 24.5, "bold": False, "italic": True, "font": SERIF, "color": TEAL_DEEP}),
        ],
        size=24, color=INK, bold=True, font=SANS, line=1.0, wrap=False,
    )
    add_text(
        slide, 9.75, 0.415, 3.30, 0.18,
        "REAL 4-RUN NEGATIVE-MODE EXPORT",
        size=7.5, color=INK_SOFT, bold=True, align=PP_ALIGN.RIGHT, spc=70,
    )
    add_text(
        slide, 8.9, 0.615, 4.15, 0.18,
        "4 mzML  ·  5,231 MS1 / 31,062 MS2 scans  ·  legacy export 2026-11-20",
        size=7.0, color=MUTED, align=PP_ALIGN.RIGHT,
    )

    add_line(slide, 0.28, 0.90, 13.05, 0.90, color=LINE_STRONG, width=0.8)

    # Sequence rail a -> b -> c -> d -> e
    chain = [
        ("a", {"bold": True, "color": TEAL_DEEP, "size": 8.8}),
        ("  Peak picking", {"bold": True, "color": INK_SOFT, "size": 8.1}),
        ("      →      ", {"color": "A79B87", "size": 8.1}),
        ("b", {"bold": True, "color": TEAL_DEEP, "size": 8.8}),
        ("  Light–heavy pairing", {"bold": True, "color": INK_SOFT, "size": 8.1}),
        ("      →      ", {"color": "A79B87", "size": 8.1}),
        ("c", {"bold": True, "color": TEAL_DEEP, "size": 8.8}),
        ("  Feature network", {"bold": True, "color": INK_SOFT, "size": 8.1}),
        ("      →      ", {"color": "A79B87", "size": 8.1}),
        ("d", {"bold": True, "color": TEAL_DEEP, "size": 8.8}),
        ("  Metabolite annotation", {"bold": True, "color": INK_SOFT, "size": 8.1}),
        ("      →      ", {"color": "A79B87", "size": 8.1}),
        ("e", {"bold": True, "color": TEAL_DEEP, "size": 8.8}),
        ("  Functional annotation", {"bold": True, "color": INK_SOFT, "size": 8.1}),
    ]
    add_text(slide, 0.28, 0.985, 12.72, 0.20, chain, size=8.1, color=INK_SOFT, line=1.0, wrap=False)
    add_line(slide, 0.28, 1.245, 13.05, 1.245, color=LINE, width=0.6)

    # ----------------------------- geometry --------------------------------
    XA, WA = 0.28, 3.62
    XB = 4.04
    XC, WC = 7.80, 5.25
    YT, HT = 1.34, 2.56
    YB, HB = 4.02, 3.10
    HC = 5.78

    # ------------------------------- panel a -------------------------------
    add_rect(slide, XA, YT, WA, HT)
    add_badge(slide, XA + 0.13, YT + 0.095, "a")
    add_text(slide, XA + 0.39, YT + 0.075, 1.65, 0.22, "Peak picking", size=10.4, color=INK, bold=True)
    add_text(slide, XA + WA - 2.12, YT + 0.09, 2.00, 0.18, "34,551 features", size=6.9, color=TEAL_DEEP, bold=True, align=PP_ALIGN.RIGHT)
    ah = add_pic(
        slide, ASSETS / "peak-heatmap.png", XA + 0.12, YT + 0.37, 3.38,
        descr="Real RT x m/z feature landscape: 2D histogram of 34,551 legacy xcms CentWave features; densest in the 100-500 m/z and 400-750 s region.",
    )
    add_text(
        slide, XA + 0.12, YT + 0.37 + ah + 0.055, 3.38, 0.32,
        [
            ("Real xcms CentWave RT × m/z feature landscape (44 × 36 bins). ", {}),
            ("Baseline retained", {"bold": True, "color": INK_SOFT}),
            (" after the one-factor pilot; ", {}),
            ("473", {"bold": True, "color": INK_SOFT}),
            (" features appear in all four runs.", {}),
        ],
        size=6.15, color=MUTED, line=1.12,
    )

    # ------------------------------- panel b -------------------------------
    add_rect(slide, XB, YT, WA, HT)
    add_badge(slide, XB + 0.13, YT + 0.095, "b")
    add_text(slide, XB + 0.39, YT + 0.075, 1.65, 0.22, "Light–heavy pairing", size=10.4, color=INK, bold=True)
    add_text(slide, XB + WA - 2.12, YT + 0.09, 2.00, 0.18, "2,561 candidates", size=6.9, color=TEAL_DEEP, bold=True, align=PP_ALIGN.RIGHT)
    bh = add_pic(
        slide, ASSETS / "pairing-eic.png", XB + 0.12, YT + 0.37, 3.38,
        descr="Real selected-pair EIC overlay for P01092 daidzin: mock-light, label-heavy, QC-light, QC-heavy and blank-light traces over native retention time; light apex 310.615 s at 105.2M, heavy apex 311.045 s at 31.2M.",
    )
    add_text(
        slide, XB + 0.12, YT + 0.37 + bh + 0.055, 3.38, 0.32,
        [
            ("P01092 daidzin · real mock-light, label-heavy, QC & blank EIC traces. ", {}),
            ("461.1105 → 482.1810 m/z", {"bold": True, "color": INK_SOFT}),
            ("; label p ", {}),
            ("0.9647", {"bold": True, "color": INK_SOFT}),
            ("; 21 ¹³C; 2,561 candidates.", {}),
        ],
        size=6.15, color=MUTED, line=1.12,
    )

    # ------------------------------- panel c (tall) ------------------------
    add_rect(slide, XC, YT, WC, HC)
    add_badge(slide, XC + 0.13, YT + 0.095, "c")
    add_text(slide, XC + 0.39, YT + 0.075, 2.1, 0.22, "Feature network", size=10.4, color=INK, bold=True)
    add_text(slide, XC + WC - 2.68, YT + 0.09, 2.56, 0.18, "13,903 nodes  ·  2,105 clusters", size=6.9, color=TEAL_DEEP, bold=True, align=PP_ALIGN.RIGHT)

    gh = add_pic(
        slide, ASSETS / "network-graph.png", XC + 0.12, YT + 0.37, 3.40,
        descr="Focused real feature network CL0007: 8 cluster nodes plus one ISF context node, 12 drawn edges. Node fill is annotation level; edge colour is isotope, adduct or ISF; highlighted selected node CP26086 and adduct relation E02666.",
    )
    msh = add_pic(
        slide, ASSETS / "network-ms1.png", XC + 0.12, YT + 0.37 + gh + 0.06, 3.40,
        descr="Real A/B MS1 overlay for relation E02666: mock MS1 spectrum at scan 2632, A M415T312_NEG and B M461T312_3_NEG, with dashed m/z markers at 415.1049 and 461.1105 and the adduct arrow [M-H]- -> [M+FA-H]-.",
    )
    add_text(
        slide, XC + 0.12, YT + 0.37 + gh + 0.06 + msh + 0.05, 5.01, 0.36,
        [
            ("Focused CL0007: 8 cluster nodes + 1 ISF context. Node fill = annotation level; edge = isotope / adduct / ISF. A/B MS1 relation ", {}),
            ("E02666", {"bold": True, "color": INK_SOFT}),
            (" from mock scan 2632 (RT 312.27 s), top 500 peaks within ±300 m/z.", {}),
        ],
        size=6.15, color=MUTED, line=1.12,
    )

    # ---- panel c side rail: legend + focus + relation + EIC apex ----------
    RX, RW = 11.48, 1.40
    add_text(slide, RX, 1.71, RW, 0.15, "CL0007", size=7.8, color=INK, bold=True, font=MONO)
    add_text(slide, RX, 1.855, RW, 0.14, "8 nodes + 1 context", size=5.9, color=MUTED)
    add_text(slide, RX, 1.965, RW, 0.14, "11 intra · 4 incident", size=5.9, color=MUTED)
    add_line(slide, RX, 2.12, RX + RW, 2.12, color=LINE, width=0.55)

    add_text(slide, RX, 2.19, RW, 0.13, "NODE FILL", size=5.2, color=MUTED, bold=True, spc=60)
    for i, (col, label) in enumerate([(TEAL, "MS2-level"), (ORANGE, "MS1 C-conflict"), (SLATE, "Unannotated")]):
        yy = 2.345 + i * 0.135
        add_dot(slide, RX + 0.005, yy + 0.025, 0.075, color=col)
        add_text(slide, RX + 0.105, yy, RW - 0.105, 0.14, label, size=6.0, color=INK_SOFT)

    add_text(slide, RX, 2.80, RW, 0.13, "EDGE", size=5.2, color=MUTED, bold=True, spc=60)
    for i, (col, label) in enumerate([(TEAL, "Isotope"), (ORANGE, "Adduct"), (VIOLET, "ISF · context")]):
        yy = 2.95 + i * 0.135
        add_line(slide, RX + 0.005, yy + 0.075, RX + 0.095, yy + 0.075, color=col, width=1.5)
        add_text(slide, RX + 0.105, yy, RW - 0.105, 0.14, label, size=6.0, color=INK_SOFT)
    add_line(slide, RX, 3.40, RX + RW, 3.40, color=LINE, width=0.55)

    add_text(slide, RX, 3.47, RW, 0.13, "FOCUS NODE", size=5.2, color=MUTED, bold=True, spc=60)
    add_text(slide, RX, 3.62, RW, 0.16, "CP26086", size=7.0, color=INK, bold=True, font=MONO)
    add_text(slide, RX, 3.79, RW, 0.14, "daidzin · MS2-level", size=6.0, color=INK_SOFT, bold=True)
    add_text(slide, RX, 3.92, RW, 0.14, "461.1105 m/z · RT 311.92 s", size=5.8, color=MUTED)
    add_text(slide, RX, 4.04, RW, 0.14, "formula C21H20O9 · degree 4", size=5.8, color=MUTED)
    add_line(slide, RX, 4.25, RX + RW, 4.25, color=LINE, width=0.55)

    add_text(slide, RX, 4.32, RW, 0.13, "SELECTED RELATION", size=5.2, color=MUTED, bold=True, spc=60)
    add_text(slide, RX, 4.47, RW, 0.15, "E02666 · core adduct", size=6.4, color=INK, bold=True)
    add_text(slide, RX, 4.62, RW, 0.14, "M415T312_NEG →", size=5.9, color=INK_SOFT, font=MONO)
    add_text(slide, RX, 4.74, RW, 0.14, "M461T312_3_NEG", size=5.9, color=INK_SOFT, font=MONO)
    add_text(slide, RX, 4.90, RW, 0.16, "[M-H]⁻ → [M+FA-H]⁻", size=6.3, color=TEAL_DEEP, bold=True)
    add_text(slide, RX, 5.07, RW, 0.14, "Δm/z +46.0057 · 0.43 ppm", size=5.9, color=MUTED, font=MONO)
    add_text(slide, RX, 5.20, RW, 0.14, "mock scan 2632 · RT 312.27 s", size=5.7, color=MUTED)

    # EIC apex mini-card in the rail
    add_rect(slide, RX - 0.02, 5.52, RW + 0.04, 0.93, fill="F2F8F5", line="D7E8E2", radius=0.09, line_width=0.6)
    add_text(slide, RX + 0.07, 5.61, RW - 0.12, 0.12, "MOCK EIC · selected", size=5.1, color=MUTED, bold=True, spc=40)
    add_text(slide, RX + 0.07, 5.75, RW - 0.12, 0.20, "310.62 s", size=6.8, color=TEAL_DEEP, bold=True, font=MONO)
    add_text(slide, RX + 0.07, 5.95, RW - 0.12, 0.13, "apex · 105.2M · 72 scans", size=5.6, color=INK_SOFT)
    add_text(slide, RX + 0.07, 6.08, RW - 0.12, 0.13, "1.30 s before feature RT", size=5.6, color=MUTED)
    add_text(slide, RX + 0.07, 6.21, RW - 0.12, 0.13, "9 real MS1 spectra available", size=5.4, color=MUTED)

    # ------------------------------- panel d -------------------------------
    add_rect(slide, XA, YB, WA, HB)
    add_badge(slide, XA + 0.13, YB + 0.095, "d")
    add_text(slide, XA + 0.39, YB + 0.075, 1.95, 0.22, "Metabolite annotation", size=10.4, color=INK, bold=True)
    add_text(slide, XA + WA - 2.12, YB + 0.09, 2.00, 0.18, "522 accepted · 64 MS2-level", size=6.7, color=TEAL_DEEP, bold=True, align=PP_ALIGN.RIGHT)
    # The mirror chart is slightly narrower than the panel's chart area so its
    # three-line evidence caption stays comfortably inside the card.
    dh = add_pic(
        slide, ASSETS / "annotation-mirror.png", XA + 0.20, YB + 0.39, 3.22,
        descr="MS2 mirror for CP26086 daidzin: real observed MS2 (28 peaks, mock, scan 2628, CE 40) above the axis and the 12-peak PlantCyc-gma library mirror below; 9 of 12 library peaks match at +/-10 ppm.",
    )
    add_text(
        slide, XA + 0.12, YB + 0.39 + dh + 0.055, 3.38, 0.34,
        [
            ("CP26086 daidzin MS2 mirror: real observed MS2 (mock, scan 2628, RT 311.904 s, CE 40, 28 peaks) vs the 12-peak library spectrum; ", {}),
            ("9/12 match at ±10 ppm", {"bold": True, "color": INK_SOFT}),
            (". Score 0.769; mass error 3.45 ppm — putative.", {}),
        ],
        size=6.1, color=MUTED, line=1.12,
    )

    # ------------------------------- panel e -------------------------------
    add_rect(slide, XB, YB, WA, HB)
    add_badge(slide, XB + 0.13, YB + 0.095, "e")
    add_text(slide, XB + 0.39, YB + 0.075, 1.95, 0.22, "Functional annotation", size=10.4, color=INK, bold=True)
    add_text(slide, XB + WA - 2.12, YB + 0.09, 2.00, 0.18, "132 mapped · 1 significant", size=6.9, color=TEAL_DEEP, bold=True, align=PP_ALIGN.RIGHT)
    eh = add_pic(
        slide, ASSETS / "pathway-bubble.png", XB + 0.12, YB + 0.39, 3.38,
        descr="KEGG-gmx pathway enrichment bubble chart: top 16 of 106 tested pathways, x rich factor, bubble size hits, colour BH FDR; phenylpropanoid biosynthesis is the only significant pathway (10 hits, FDR 0.00529).",
    )
    add_text(
        slide, XB + 0.12, YB + 0.39 + eh + 0.055, 3.38, 0.55,
        [
            ("Derived KEGG-gmx ORA: 132 mapped accepted annotations (85 KEGG IDs), 106 tested pathways, background 1,308. ", {}),
            ("Phenylpropanoid biosynthesis", {"bold": True, "color": INK_SOFT}),
            (" is the only pathway below BH FDR 0.05 (10/36 hits, FDR 0.00529). ClassyFire not run.", {}),
        ],
        size=6.1, color=MUTED, line=1.12,
    )

    # ------------------------------- footer --------------------------------
    add_line(slide, 0.28, 7.205, 13.05, 7.205, color=LINE_STRONG, width=0.6)
    add_text(
        slide, 0.28, 7.245, 11.35, 0.16,
        "Real legacy 4-run negative-mode export (BK_05 · QC_01 · C12 leaf · C13 leaf) · stored evidence, not recomputed in the browser · annotations putative (no standards / no FDR) · ClassyFire not run.",
        size=6.15, color=MUTED, line=1.0,
    )
    add_text(slide, 11.85, 7.245, 1.20, 0.16, "02 / 02", size=6.6, color=INK_SOFT, bold=True, align=PP_ALIGN.RIGHT)

    add_notes(
        slide,
        "Slide 2 — Figure 1: the real evidence chain. Read a -> b -> c -> d -> e. "
        "a: real xcms CentWave RT x m/z feature landscape (34,551 features; 44 x 36 bins; baseline retained; 473 features in all 4 runs). "
        "b: selected P01092 daidzin EIC overlay from real mzML traces (mock-light, label-heavy, QC-light, QC-heavy, blank-light); light 461.1105 -> heavy 482.1810 m/z, label p 0.9647, 21 13C; 2,561 uniform candidates / 522 annotated. "
        "c: focused real network CL0007 (8 nodes + 1 ISF context, 13,903 nodes / 2,105 clusters in the export); node fill = annotation status; edges isotope/adduct/ISF. Right rail: selected node CP26086 daidzin, relation E02666 [M-H]- -> [M+FA-H]- (delta m/z +46.0057, 0.43 ppm), and A/B MS1 overlay from real mock scan 2632 (RT 312.27 s, top 500 peaks, +/-300 m/z). The mock EIC apex for CP26086 is 310.62 s / 105.2M, 1.30 s before the feature RT. "
        "d: CP26086 daidzin MS2 mirror: 28 real observed peaks vs 12 library peaks; 9/12 match at +/-10 ppm; library score 0.769; mass error 3.45 ppm; putative (no standards/FDR). "
        "e: derived KEGG-gmx ORA from 132 mapped accepted annotations / 85 KEGG IDs across 106 tested pathways (background 1,308); only phenylpropanoid biosynthesis clears BH FDR 0.05 (10/36, FDR 0.00529). ClassyFire not run. "
        "Caveat: 4-run subset; ISNEG is in the full 29-run manifest but not in this legacy export; values are stored, not recomputed in the browser.",
    )
    return slide


def main():
    prs = Presentation()
    prs.slide_width = Inches(SLIDE_W)
    prs.slide_height = Inches(SLIDE_H)
    build_slide_1(prs)
    build_slide_2(prs)
    prs.core_properties.title = "IsoMetAtlas — Homepage & evidence chain"
    prs.core_properties.subject = "Two-slide overview: real reference homepage and five-panel results figure"
    prs.core_properties.author = "IsoMetAtlas"
    prs.core_properties.comments = "Real legacy 4-run negative-mode evidence export; stored results, not recomputed in the browser."
    prs.save(OUT)
    print("wrote", OUT)
    print("slides", len(prs.slides), "size", prs.slide_width, prs.slide_height)


if __name__ == "__main__":
    main()
