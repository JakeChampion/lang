"""Tests of the parts of wallpaper_check.py that need no device."""
import sys
import unittest
from pathlib import Path
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent))
import wallpaper_check  # noqa: E402

PREVIEW = """<?xml version='1.0' encoding='UTF-8' standalone='yes' ?>
<hierarchy rotation="0">
  <node text="" content-desc="" bounds="[0,0][1080,2400]">
    <node text="Fluid" content-desc="" bounds="[40,100][400,180]" />
    <node text="" content-desc="Navigate up" bounds="[0,80][140,220]" />
    <node text="Set wallpaper" content-desc="" bounds="[700,2200][1040,2320]" />
    <node text="Hidden" content-desc="" bounds="[10,10][10,10]" />
  </node>
</hierarchy>"""

DIALOG = """<hierarchy rotation="0">
  <node text="Set wallpaper on" content-desc="" bounds="[100,900][980,1000]" />
  <node text="Home screen" content-desc="" bounds="[100,1000][980,1120]" />
  <node text="Lock screen" content-desc="" bounds="[100,1120][980,1240]" />
  <node text="Home screen and lock screen" content-desc="" bounds="[100,1240][980,1360]" />
</hierarchy>"""


class WallpaperCheckTest(unittest.TestCase):
    def test_the_nodes_with_a_name_have_the_middle_of_their_bounds(self):
        found = wallpaper_check.buttons(PREVIEW)
        self.assertEqual(found, [("Fluid", 220, 140), ("Navigate up", 70, 150), ("Set wallpaper", 870, 2260)])

    def test_a_dump_that_is_not_xml_has_no_nodes(self):
        self.assertEqual(wallpaper_check.buttons("ERROR: could not get idle state."), [])

    def test_the_check_taps_the_button_of_the_preview(self):
        self.assertEqual(wallpaper_check.choose(wallpaper_check.buttons(PREVIEW)), ("Set wallpaper", 870, 2260))

    def test_the_check_sets_the_home_screen_and_the_lock_screen(self):
        self.assertEqual(wallpaper_check.choose(wallpaper_check.buttons(DIALOG)), ("Home screen and lock screen", 540, 1300))

    def test_a_screen_with_no_button_gives_no_tap(self):
        self.assertIsNone(wallpaper_check.choose([("Fluid", 1, 1), ("Settings", 2, 2)]))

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
