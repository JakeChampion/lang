"""Tests of the parts of emulator_check.py that need no device."""
import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import emulator_check  # noqa: E402


class WallpaperCheckTest(unittest.TestCase):
    def test_the_painted_part_counts_the_colour_of_the_app_at_each_red(self):
        first_page = bytes([0, 60, 120, 255]) * 6
        last_page = bytes([255, 60, 120, 255]) * 2
        icon = bytes([255, 255, 255, 255]) * 8
        self.assertEqual(emulator_check.painted(first_page + last_page + icon, 60, 1), 0.5)
        self.assertEqual(emulator_check.painted(first_page + last_page + icon, 100, 1), 0.0)
        self.assertEqual(emulator_check.painted(b"", 60, 1), 0.0)

    def test_a_pixel_that_a_scrim_changed_a_little_counts(self):
        dimmed = bytes([0, 55, 113, 255]) * 4
        dark = bytes([0, 40, 80, 255]) * 4
        self.assertEqual(emulator_check.painted(dimmed + dark, 60, 1), 0.5)

    def test_a_touch_changes_the_green_part(self):
        touched = bytes([0, 100, 120, 255]) * 4
        self.assertEqual(emulator_check.painted(touched, 100, 1), 1.0)
        self.assertEqual(emulator_check.painted(touched, 60, 1), 0.0)


if __name__ == "__main__":
    unittest.main()
