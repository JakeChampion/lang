"""Tests of the parts of wallpaper_check.py that need no device."""
import sys
import unittest
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent))
import wallpaper_check  # noqa: E402

class WallpaperCheckTest(unittest.TestCase):
    def test_one_flat_colour_is_one_colour_on_each_pixel(self):
        flat = bytes([10, 20, 30, 255]) * 64
        mixed = flat[:128] + bytes([200, 20, 30, 255]) * 32
        self.assertEqual(wallpaper_check.colours(flat, 1), (1, 1.0))
        self.assertEqual(wallpaper_check.colours(mixed, 1), (2, 0.5))

    def test_two_frames_differ_by_the_part_of_their_pixels_that_changed(self):
        first = bytes([10, 20, 30, 255]) * 8
        near = bytes([14, 20, 30, 255]) * 8
        moved = bytes([10, 20, 30, 255]) * 6 + bytes([90, 20, 30, 255]) * 2
        self.assertEqual(wallpaper_check.differ(first, near, 1), 0.0)
        self.assertEqual(wallpaper_check.differ(first, moved, 1), 0.25)
        self.assertEqual(wallpaper_check.differ(first, first[:16], 1), 1.0)

    def test_the_place_of_a_row_is_the_one_of_the_last_window(self):
        log = ("I/fern: fluid: settings row palette 540,620\nI/fern: fluid: settings row drift 540,840\n"
               "I/fern: fluid: settings row palette 540,700\nI/fern: fluid: settings row drift 540,920\n")
        self.assertEqual(wallpaper_check.row_place(log, "drift"), (540, 920))
        self.assertEqual(wallpaper_check.row_place(log, "palette"), (540, 700))
        self.assertIsNone(wallpaper_check.row_place(log, "thrift"))

    def test_the_settings_of_a_loop_are_the_ones_of_its_last_start(self):
        log = "fluid: prefs palette cycle drift true thrift true\nfluid: drift false\nfluid: prefs palette ocean drift false thrift true\n"
        self.assertEqual(wallpaper_check.last_prefs(log), ("ocean", False, True))
        self.assertIsNone(wallpaper_check.last_prefs("fluid: paper created 0 preview true\n"))

    def test_the_palette_is_the_one_of_the_last_change_or_start(self):
        self.assertEqual(wallpaper_check.palette_now(""), "cycle")
        self.assertEqual(wallpaper_check.palette_now("fluid: prefs palette forest drift true thrift true\n"), "forest")
        self.assertEqual(wallpaper_check.palette_now("fluid: prefs palette forest drift true thrift true\nfluid: palette ocean\n"), "ocean")
        self.assertEqual(wallpaper_check.palette_now("fluid: palette ocean\nfluid: prefs palette ember drift true thrift true\n"), "ember")

    def test_a_click_on_the_tile_goes_through_each_palette(self):
        seen = ["cycle"]
        for _ in range(5):
            seen.append(wallpaper_check.next_palette(seen[-1]))
        self.assertEqual(seen, ["cycle", "ember", "forest", "ocean", "violet", "cycle"])

    def test_red_pixels_are_warm_and_blue_pixels_are_not(self):
        red = bytes([200, 40, 10, 255]) * 8
        blue = bytes([10, 40, 200, 255]) * 8
        self.assertEqual(wallpaper_check.warmth(red, 1), 190.0)
        self.assertEqual(wallpaper_check.warmth(blue, 1), -190.0)
        self.assertEqual(wallpaper_check.warmth(red + blue, 1), 0.0)
        self.assertEqual(wallpaper_check.warmth(b"", 1), 0.0)

    def test_the_check_asks_for_the_battery_saver_until_the_system_has_it(self):
        calls = []

        def adb(*args, check=True):
            calls.append(" ".join(args))
            asked = calls.count("shell cmd power set-mode 1")
            return ("1\n" if asked >= 3 else "0\n") if args[1] == "settings" else ""

        with mock.patch.object(wallpaper_check, "adb", adb), mock.patch.object(wallpaper_check.time, "sleep"):
            self.assertTrue(wallpaper_check.saver_on())
        self.assertEqual(calls[0], "shell cmd battery unplug")
        self.assertEqual(calls.count("shell cmd power set-mode 1"), 3)
        self.assertEqual(calls[-1], "shell settings get global low_power")

    def test_a_system_that_refuses_the_battery_saver_gives_false(self):
        def adb(*args, check=True):
            return "0\n" if args[1] == "settings" else ""

        with mock.patch.object(wallpaper_check, "adb", adb), mock.patch.object(wallpaper_check.time, "sleep"):
            self.assertFalse(wallpaper_check.saver_on(timeout=0.05))


if __name__ == "__main__":
    unittest.main()
