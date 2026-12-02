"""Pure peak-matching helpers shared by the isotope report figure script."""

from __future__ import annotations

CARBON13 = 1.00335483507
PEAK_TOL_PPM = 20.0

# (slug, polarity, light feature index, heavy feature index)
SPECS = [
    ("supported_neg", "neg", 22617, 4453),
    ("supported_pos", "pos", 8487, 10643),
    ("ambiguous_neg_a", "neg", 4024, 3194),
    ("ambiguous_neg_b", "neg", 4024, 14800),
    ("rejected_natural_pos", "pos", 16674, 19695),
]
SPEC_POLARITY = {slug: polarity for slug, polarity, _light, _heavy in SPECS}


def top_peaks(peaks: list[tuple[float, float]], n: int = 70) -> list[tuple[float, float]]:
    """Keep the n most intense peaks, then sort by m/z."""
    return sorted(sorted(peaks, key=lambda p: p[1], reverse=True)[:n])


def match_peaks(
    light: list[tuple[float, float]],
    heavy: list[tuple[float, float]],
    shift: float,
    peak_tol_ppm: float = PEAK_TOL_PPM,
) -> tuple[set[int], set[int]]:
    """One-to-one light/heavy peak matching after shifting the heavy peaks.

    The tolerance is centered on the shifted heavy target, matching the Rust
    ``cosine`` implementation: ``(light_mz + shift) * ppm * 1e-6``.
    """
    heavy_shifted = [(mz - shift, intensity) for mz, intensity in heavy]
    light_hit: set[int] = set()
    heavy_hit: set[int] = set()
    used: set[int] = set()
    for li, (lmz, _) in enumerate(light):
        target = lmz + shift
        tol = target * peak_tol_ppm * 1e-6
        candidates = [
            hi
            for hi, (hmz, _) in enumerate(heavy_shifted)
            if hi not in used and abs(hmz - lmz) <= tol
        ]
        if not candidates:
            continue
        hi = max(candidates, key=lambda idx: heavy_shifted[idx][1])
        used.add(hi)
        light_hit.add(li)
        heavy_hit.add(hi)
    return light_hit, heavy_hit
