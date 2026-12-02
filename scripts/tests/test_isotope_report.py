import sys
import unittest
from pathlib import Path

SCRIPTS = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(SCRIPTS))

from isotope_report_lib import SPEC_POLARITY, match_peaks, top_peaks  # noqa: E402


class IsotopeReportPeakTests(unittest.TestCase):
    def test_shifted_tolerance_uses_target_mass(self):
        # Rust uses (light + shift) * ppm. At 20 ppm the target 120.0 has a
        # tolerance of 0.0024, so 120.0022 must match; using light*ppm (0.0020)
        # would incorrectly reject it.
        light = [(100.0, 1.0)]
        heavy = [(120.0022, 1.0)]
        light_hit, heavy_hit = match_peaks(light, heavy, 20.0, 20.0)
        self.assertEqual(light_hit, {0})
        self.assertEqual(heavy_hit, {0})

    def test_matching_is_one_to_one(self):
        light = [(100.0, 10.0), (100.0, 5.0)]
        heavy = [(100.0, 10.0)]
        light_hit, heavy_hit = match_peaks(light, heavy, 0.0, 20.0)
        self.assertEqual(len(light_hit), 1)
        self.assertEqual(heavy_hit, {0})

    def test_rejected_example_uses_positive_polarity(self):
        self.assertEqual(SPEC_POLARITY["rejected_natural_pos"], "pos")
        self.assertEqual(SPEC_POLARITY["supported_neg"], "neg")

    def test_top_peaks_keeps_intensity_then_sorts_mz(self):
        peaks = [(300.0, 1.0), (100.0, 10.0), (200.0, 5.0)]
        self.assertEqual(top_peaks(peaks, 2), [(100.0, 10.0), (200.0, 5.0)])


if __name__ == "__main__":
    unittest.main()
