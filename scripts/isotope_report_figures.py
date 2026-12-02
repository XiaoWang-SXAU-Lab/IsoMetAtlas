#!/usr/bin/env python3
"""Build mirror-spectrum figures for the isotope/MS2 report.

This is a static-report helper: it reads the Rust mirror result CSV, calls
`imat-engine ms2-spectrum` for the selected scans, and writes PNG figures plus
per-panel peak tables.
"""

from __future__ import annotations

import csv
import os
import platform
import subprocess
import sys
from pathlib import Path

import matplotlib

matplotlib.use("Agg")
import matplotlib.pyplot as plt
from matplotlib.lines import Line2D

from isotope_report_lib import CARBON13, PEAK_TOL_PPM, SPECS, SPEC_POLARITY, match_peaks, top_peaks

ROOT = Path(__file__).resolve().parents[1]


def build_arch() -> str:
    machine = platform.machine().lower()
    if machine in {"x86_64", "amd64"}:
        return "amd64"
    if machine in {"aarch64", "arm64"}:
        return "arm64"
    return machine


def default_build_root() -> Path:
    override = os.environ.get("ISOMETATLAS_BUILD_ROOT")
    if override:
        return Path(override)
    arch = build_arch()
    if sys.platform.startswith("win"):
        return Path(os.environ.get("LOCALAPPDATA", str(Path.home()))) / "IsoMetAtlas-build" / f"windows-{arch}"
    if sys.platform == "darwin":
        return Path.home() / "Library" / "Caches" / "IsoMetAtlas-build" / f"macos-{arch}"
    return Path(os.environ.get("XDG_CACHE_HOME", str(Path.home() / ".cache"))) / "IsoMetAtlas-build" / f"linux-{arch}"


BUILD_ROOT = default_build_root()
BIN = BUILD_ROOT / "bin" / ("imat-engine.exe" if sys.platform.startswith("win") else "imat-engine")
MIRROR_ROOT = Path(os.environ.get("ISOMETATLAS_MIRROR_ROOT", str(ROOT / "work" / "full-c18")))
MIRROR_SUFFIX = os.environ.get("ISOMETATLAS_MIRROR_SUFFIX", "-004")
MZML_ROOT = Path(os.environ.get("ISOMETATLAS_MZML_ROOT", str(MIRROR_ROOT / "mzml")))
FIG_DIR = ROOT / "docs" / "isotope-report" / "figs"
DATA_DIR = ROOT / "docs" / "isotope-report" / "figdata"

BLUE = "#257de0"
ORANGE = "#f47230"
INK = "#191919"
MUTED = "#666666"
GRID = "#e6e6e6"



def load_rows(polarity: str) -> list[dict[str, str]]:
    path = MIRROR_ROOT / f"ms2-mirror-{polarity}{MIRROR_SUFFIX}" / "light-heavy-pairs-with-ms2.csv"
    with path.open(newline="", encoding="utf-8") as fh:
        return list(csv.DictReader(fh))


def find_row(polarity: str, light: int, heavy: int) -> dict[str, str]:
    for row in load_rows(polarity):
        if (
            int(row["light_feature_index"]) == light
            and int(row["heavy_feature_index"]) == heavy
        ):
            return row
    raise SystemExit(f"pair not found: {polarity} {light}->{heavy}")


def spectrum(polarity: str, sample: str, scan: int, top: int = 120) -> list[tuple[float, float]]:
    path = MZML_ROOT / polarity / f"{sample}.mzML"
    if not path.exists():
        raise SystemExit(f"mzML not found: {path}")
    proc = subprocess.run(
        [
            str(BIN),
            "ms2-spectrum",
            "--mzml",
            str(path),
            "--scan",
            str(scan),
            "--top",
            str(top),
        ],
        check=True,
        capture_output=True,
        text=True,
    )
    peaks: list[tuple[float, float]] = []
    for line in proc.stdout.splitlines():
        if not line.strip():
            continue
        mz, intensity = line.split("\t")
        peaks.append((float(mz), float(intensity)))
    return peaks



def plot_panel(
    ax: plt.Axes,
    light: list[tuple[float, float]],
    heavy: list[tuple[float, float]],
    shift: float,
    title: str,
    subtitle: str,
    heavy_label: str = "C13 heavy (shifted back)",
) -> tuple[int, int]:
    light = top_peaks(light)
    heavy = top_peaks(heavy)
    light_hit, heavy_hit = match_peaks(light, heavy, shift)
    light_max = max((i for _, i in light), default=1.0)
    heavy_max = max((i for _, i in heavy), default=1.0)

    for idx, (mz, intensity) in enumerate(light):
        matched = idx in light_hit
        ax.vlines(
            mz,
            0,
            intensity / light_max * 100.0,
            color=BLUE,
            lw=1.8 if matched else 0.8,
            alpha=1.0 if matched else 0.25,
        )
    for idx, (mz, intensity) in enumerate(heavy):
        matched = idx in heavy_hit
        ax.vlines(
            mz - shift,
            0,
            -intensity / heavy_max * 100.0,
            color=ORANGE,
            lw=1.8 if matched else 0.8,
            alpha=1.0 if matched else 0.25,
        )

    ax.axhline(0, color=MUTED, lw=0.8)
    ax.set_title(title, loc="left", fontsize=11, color=INK, pad=28)
    ax.text(
        0.0,
        1.012,
        subtitle,
        transform=ax.transAxes,
        ha="left",
        va="bottom",
        fontsize=8.5,
        color=MUTED,
    )
    ax.text(
        0.99,
        0.02,
        f"matched peaks {len(light_hit)}/{len(light)}",
        transform=ax.transAxes,
        ha="right",
        va="bottom",
        fontsize=8.5,
        color=MUTED,
    )
    ax.set_xlabel("m/z", fontsize=9, color=INK)
    ax.set_ylabel("Relative intensity (%)", fontsize=9, color=INK)
    ax.set_ylim(-108, 115)
    ax.set_yticks([-100, -50, 0, 50, 100])
    ax.set_yticklabels(["100", "50", "0", "50", "100"])
    ax.tick_params(colors=MUTED, labelsize=8, length=3)
    ax.grid(axis="x", color=GRID, lw=0.6)
    ax.set_axisbelow(True)
    for spine in ("top", "right"):
        ax.spines[spine].set_visible(False)
    for spine in ("left", "bottom"):
        ax.spines[spine].set_color(GRID)

    handles = [
        Line2D([0], [0], color=BLUE, lw=2, label="C12 light"),
        Line2D([0], [0], color=ORANGE, lw=2, label=heavy_label),
    ]
    ax.legend(
        handles=handles,
        loc="upper right",
        frameon=False,
        fontsize=8,
        ncol=2,
        bbox_to_anchor=(1.0, 1.0),
    )
    return len(light_hit), len(light)


def save_peaks(
    slug: str,
    light: list[tuple[float, float]],
    heavy: list[tuple[float, float]],
    shift: float,
) -> None:
    DATA_DIR.mkdir(parents=True, exist_ok=True)
    light = top_peaks(light)
    heavy = top_peaks(heavy)
    light_hit, heavy_hit = match_peaks(light, heavy, shift)
    path = DATA_DIR / f"{slug}.csv"
    with path.open("w", newline="", encoding="utf-8") as fh:
        writer = csv.writer(fh)
        writer.writerow(["series", "mz_original", "mz_plotted", "intensity", "matched"])
        for idx, (mz, intensity) in enumerate(light):
            writer.writerow(["C12_light", f"{mz:.6f}", f"{mz:.6f}", f"{intensity:.3f}", idx in light_hit])
        for idx, (mz, intensity) in enumerate(heavy):
            writer.writerow(
                ["C13_heavy", f"{mz:.6f}", f"{mz - shift:.6f}", f"{intensity:.3f}", idx in heavy_hit]
            )


def main() -> int:
    FIG_DIR.mkdir(parents=True, exist_ok=True)
    DATA_DIR.mkdir(parents=True, exist_ok=True)
    plt.rcParams.update(
        {
            "font.family": "DejaVu Sans",
            "font.size": 9,
            "axes.facecolor": "#ffffff",
            "figure.facecolor": "#ffffff",
        }
    )

    rows = {slug: find_row(pol, light, heavy) for slug, pol, light, heavy in SPECS}

    # Supported negative and positive single panels.
    for slug in ("supported_neg", "supported_pos"):
        pol = SPEC_POLARITY[slug]
        row = rows[slug]
        light = spectrum(pol, row["ms2_light_sample"], int(row["ms2_light_scan"]))
        heavy = spectrum(pol, row["ms2_heavy_sample"], int(row["ms2_heavy_scan"]))
        shift = float(row["n_13c"]) * CARBON13 / float(row["ms2_best_shift_charge"])
        fig, ax = plt.subplots(figsize=(9, 5.2), dpi=200)
        plot_panel(
            ax,
            light,
            heavy,
            shift,
            f"Supported pair · {pol} · light #{row['light_feature_index']} → heavy #{row['heavy_feature_index']}",
            f"n₁₃C = {row['n_13c']} · shifted cosine {float(row['ms2_best_cosine']):.3f} · "
            f"unshifted {float(row['ms2_best_unshifted_cosine']):.3f} · "
            f"support {row['ms2_support_sample_pairs']}/{row['ms2_sample_pairs']} sample pairs",
        )
        fig.tight_layout()
        fig.savefig(FIG_DIR / f"{slug}.png", bbox_inches="tight")
        plt.close(fig)
        save_peaks(slug, light, heavy, shift)

    # Ambiguous pair: same light feature, two supported heavy candidates.
    fig, axes = plt.subplots(1, 2, figsize=(15, 5.2), dpi=200, sharey=True)
    for ax, slug in zip(axes, ("ambiguous_neg_a", "ambiguous_neg_b")):
        pol = SPEC_POLARITY[slug]
        row = rows[slug]
        light = spectrum(pol, row["ms2_light_sample"], int(row["ms2_light_scan"]))
        heavy = spectrum(pol, row["ms2_heavy_sample"], int(row["ms2_heavy_scan"]))
        shift = float(row["n_13c"]) * CARBON13 / float(row["ms2_best_shift_charge"])
        plot_panel(
            ax,
            light,
            heavy,
            shift,
            f"light #{row['light_feature_index']} → heavy #{row['heavy_feature_index']}",
            f"n₁₃C = {row['n_13c']} · shifted cosine {float(row['ms2_best_cosine']):.3f} · "
            f"support {row['ms2_support_sample_pairs']}/{row['ms2_sample_pairs']}",
        )
        save_peaks(slug, light, heavy, shift)
    fig.suptitle(
        "Ambiguous pair: two different heavy candidates both pass the MS2 mirror test",
        x=0.01,
        ha="left",
        fontsize=13,
        color=INK,
    )
    fig.tight_layout(rect=(0, 0, 1, 0.94))
    fig.savefig(FIG_DIR / "ambiguous_neg.png", bbox_inches="tight")
    plt.close(fig)

    # Rejected pair: unshifted spectra match, shifted spectra do not.
    rejected_slug = "rejected_natural_pos"
    rejected_polarity = SPEC_POLARITY[rejected_slug]
    row = rows[rejected_slug]
    light = spectrum(rejected_polarity, row["ms2_light_sample"], int(row["ms2_light_scan"]))
    heavy = spectrum(rejected_polarity, row["ms2_heavy_sample"], int(row["ms2_heavy_scan"]))
    shift = float(row["n_13c"]) * CARBON13 / float(row["ms2_best_shift_charge"])
    fig, axes = plt.subplots(1, 2, figsize=(15, 5.2), dpi=200, sharey=True)
    plot_panel(
        axes[0],
        light,
        heavy,
        shift,
        "Shifted by the proposed label difference",
        f"shifted cosine {float(row['ms2_best_cosine']):.3f} · matched fraction {float(row['ms2_best_matched_fraction']):.3f}",
    )
    plot_panel(
        axes[1],
        light,
        heavy,
        0.0,
        "Unshifted control",
        f"unshifted cosine {float(row['ms2_best_unshifted_cosine']):.3f}",
        heavy_label="C13 heavy (unshifted)",
    )
    save_peaks("rejected_natural_pos_shifted", light, heavy, shift)
    save_peaks("rejected_natural_pos_unshifted", light, heavy, 0.0)
    fig.suptitle(
        "Rejected: the spectra match without a shift (natural-isotope / coeluting signal)",
        x=0.01,
        ha="left",
        fontsize=13,
        color=INK,
    )
    fig.tight_layout(rect=(0, 0, 1, 0.94))
    fig.savefig(FIG_DIR / "rejected_natural_pos.png", bbox_inches="tight")
    plt.close(fig)

    print("Wrote", FIG_DIR)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
