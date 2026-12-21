"""Tests of the parts of wallpaper_check.py that need no device."""
import sys
import unittest
from pathlib import Path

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

    def test_the_loop_ends_after_the_last_destroy_of_the_service(self):
        service = r"fluid: paper service destroyed"
        loop = r"fluid: destroyed"
        self.assertTrue(wallpaper_check.ended_after("fluid: paper service destroyed\nfluid: paper destroyed 0\nfluid: destroyed\n", service, loop))
        self.assertFalse(wallpaper_check.ended_after("fluid: destroyed\nfluid: paper service destroyed\nfluid: paper destroyed 0\n", service, loop))
        self.assertFalse(wallpaper_check.ended_after("fluid: destroyed\n", service, loop))
        self.assertFalse(wallpaper_check.ended_after("fluid: paper service destroyed\nfluid: destroyed\nfluid: paper service destroyed\n", service, loop))

    def test_red_pixels_are_warm_and_blue_pixels_are_not(self):
        red = bytes([200, 40, 10, 255]) * 8
        blue = bytes([10, 40, 200, 255]) * 8
        self.assertEqual(wallpaper_check.warmth(red, 1), 190.0)
        self.assertEqual(wallpaper_check.warmth(blue, 1), -190.0)
        self.assertEqual(wallpaper_check.warmth(red + blue, 1), 0.0)
        self.assertEqual(wallpaper_check.warmth(b"", 1), 0.0)


if __name__ == "__main__":
    unittest.main()
