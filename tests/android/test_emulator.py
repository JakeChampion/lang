"""Tests of tests/android/emulator.py, with a fake adb on PATH."""
import ast
import os
import struct
import sys
import tempfile
import unittest
from collections import Counter
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import emulator  # noqa: E402

FAKE_ADB = """#!/bin/sh
case "$*" in
  "logcat -d"*) cat "$FAKE_LOGCAT" ;;
  "exec-out screencap") cat "$FAKE_SCREEN" ;;
  "root") cat "$FAKE_ROOT"; exit "${FAKE_ROOT_EXIT:-0}" ;;
  # The old adbd answers the first calls, then adbd is down for one call.
  "shell id -u")
    echo x >> "$FAKE_CALLS"
    case "$(wc -l < "$FAKE_CALLS" | tr -d ' ')" in
      1|2) echo 2000 ;;
      3) exit 1 ;;
      *) echo 0 ;;
    esac ;;
esac
"""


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


class EmulatorTest(unittest.TestCase):
    def setUp(self):
        self.dir = tempfile.TemporaryDirectory()
        d = Path(self.dir.name)
        (d / "adb").write_text(FAKE_ADB)
        (d / "adb").chmod(0o755)
        self.logcat = d / "logcat.txt"
        self.screen = d / "screen.raw"
        self.env = dict(os.environ)
        os.environ["PATH"] = str(d) + os.pathsep + os.environ["PATH"]
        os.environ["FAKE_LOGCAT"] = str(self.logcat)
        os.environ["FAKE_SCREEN"] = str(self.screen)
        self.root = d / "root.txt"
        self.calls = d / "calls.txt"
        os.environ["FAKE_ROOT"] = str(self.root)
        os.environ["FAKE_CALLS"] = str(self.calls)
        emulator.failures.clear()

    def tearDown(self):
        os.environ.clear()
        os.environ.update(self.env)
        self.dir.cleanup()

    def test_read_until(self):
        frames = iter([0, 0, 7, 9])
        self.assertEqual(emulator.read_until(lambda: next(frames), lambda n: n > 0), 7)
        self.assertEqual(emulator.read_until(lambda: 0, lambda n: n > 0, timeout=0), 0)

    def test_wait_for(self):
        self.logcat.write_text("I/fern ( 12): paper: drawn 1080x2400\n")
        m = emulator.wait_for(r"paper: drawn (\d+)x(\d+)", timeout=1)
        self.assertEqual(m.groups(), ("1080", "2400"))
        self.assertIsNone(emulator.wait_for(r"paper: layer 1", timeout=0.6))

    def test_root_waits_for_the_new_adbd(self):
        self.root.write_text("restarting adbd as root\n")
        self.assertTrue(emulator.root(timeout=5))
        self.assertEqual(len(self.calls.read_text().splitlines()), 4)

    def test_root_waits_after_an_error_of_adb_root(self):
        self.root.write_text("error: closed\n")
        os.environ["FAKE_ROOT_EXIT"] = "1"
        self.assertTrue(emulator.root(timeout=5))
        self.assertEqual(len(self.calls.read_text().splitlines()), 4)

    def test_root_refused(self):
        self.root.write_text("adbd cannot run as root in production builds\n")
        self.assertFalse(emulator.root(timeout=5))
        self.assertFalse(self.calls.exists())

    def test_button_of(self):
        # A frame of 40 by 20 with a button of 20 by 10 at (10, 5), a line
        # of text in the button, and a mark of the same color in a corner.
        fill, page = b"\x67\x50\xa4\xff", b"\xfe\xf7\xff\xff"
        frame = [fill if 10 <= x < 30 and 5 <= y < 15 and not (y == 9 and x % 2) else page for y in range(20) for x in range(40)]
        frame[0] = frame[1] = fill
        x, y = emulator.button_of(40, b"".join(frame), (0x67, 0x50, 0xA4), 100)
        self.assertTrue(18 <= x <= 21 and 8 <= y <= 11, (x, y))
        self.assertIsNone(emulator.button_of(40, page * 800, (0x67, 0x50, 0xA4), 100))

    def test_crashes(self):
        log = "I/fern ( 1): ok\nF/libc ( 1): Fatal signal 11 (SIGSEGV)\nE/AndroidRuntime ( 1): FATAL EXCEPTION: main\n"
        self.assertEqual(len(emulator.crashes(log)), 2)

    def test_crashes_of_another_process(self):
        # The fatal exception of an app of the system image, between the
        # lines of an app of Fern. Its stack names an error that CRASH has.
        system = [
            "E/AndroidRuntime( 1092): FATAL EXCEPTION: main",
            "E/AndroidRuntime( 1092): Process: com.android.permissioncontroller, PID: 1092",
            "E/AndroidRuntime( 1092): java.lang.UnsatisfiedLinkError: no library",
            "E/AndroidRuntime( 1092): \tat android.os.Looper.loop(Looper.java:338)",
        ]
        ours = [
            "E/AndroidRuntime( 7774): FATAL EXCEPTION: main",
            "E/AndroidRuntime( 7774): Process: dev.fern.fluid:paper, PID: 7774",
            "E/AndroidRuntime( 7774): java.lang.UnsatisfiedLinkError: no library",
        ]
        after = "F/libc    ( 7774): Fatal signal 6 (SIGABRT)"
        self.assertEqual(emulator.crashes("\n".join(["W/fern    ( 7774): [INFO] ok"] + system + [after])), [after])
        self.assertEqual(emulator.crashes("\n".join(system + ours)), [ours[0], ours[2]])
        # A fatal exception that names no process stays a crash, and so
        # does one whose next line is of another process.
        self.assertEqual(emulator.crashes(system[0]), [system[0]])
        self.assertEqual(emulator.crashes("\n".join([system[0], ours[1]])), [system[0]])

    def test_crashes_of_another_process_with_a_time_on_each_line(self):
        system = [
            "12-21 10:00:01.250 E/AndroidRuntime( 1092): FATAL EXCEPTION: main",
            "12-21 10:00:01.250 E/AndroidRuntime( 1092): Process: com.android.permissioncontroller, PID: 1092",
            "12-21 10:00:01.251 E/AndroidRuntime( 1092): java.lang.UnsatisfiedLinkError: no library",
        ]
        ours = "12-21 10:00:01.300 F/libc    ( 7774): Fatal signal 6 (SIGABRT)"
        self.assertEqual(emulator.crashes("\n".join(system + [ours])), [ours])

    def test_crashes_with_a_pattern_of_the_check(self):
        system = [
            "E/AndroidRuntime( 1092): FATAL EXCEPTION: main",
            "E/AndroidRuntime( 1092): Process: com.android.permissioncontroller, PID: 1092",
            "E/AndroidRuntime( 1092): java.lang.IllegalStateException: no window",
        ]
        ours = "I/fern    ( 7774): focustest: java.lang.SecurityException: no focus"
        refused = "E/AndroidRuntime( 7774): java.lang.AbstractMethodError: abstract method"
        log = "\n".join(system + [ours, refused])
        # With no pattern, the line of the app is no crash.
        self.assertEqual(emulator.crashes(log), [refused])
        # The pattern takes the line of the app, and not the line of the
        # other process.
        self.assertEqual(emulator.crashes(log, emulator.EXCEPTION), [ours, refused])

    def test_screen_and_count(self):
        # A frame of 2 by 2 pixels after a header of 16 bytes: three paper
        # pixels and one black pixel.
        paper = bytes([255, 244, 230, 255])
        self.screen.write_bytes(struct.pack("<IIII", 2, 2, 1, 0) + paper * 3 + bytes([0, 0, 0, 255]))
        width, height, pixels = emulator.screen(self.dir.name, "s")
        self.assertEqual((width, height), (2, 2))
        self.assertEqual(emulator.count(pixels, (255, 244, 230)), 3)
        self.assertEqual(emulator.count(pixels, (255, 244, 230), step=2), 2)

    def test_fail_and_finish(self):
        emulator.finish()
        emulator.fail("the home screen did not draw")
        with self.assertRaises(SystemExit):
            emulator.finish()


class MediaIdTest(unittest.TestCase):
    def test_one_row(self):
        self.assertEqual(emulator.media_id("Row: 0 _id=57\n"), "57")

    def test_no_row_and_two_rows(self):
        self.assertIsNone(emulator.media_id("No result found.\n"))
        self.assertIsNone(emulator.media_id("Row: 0 _id=57\nRow: 1 _id=58\n"))


class TouchedPackageTest(unittest.TestCase):
    BAR = "      0: name='a1 StatusBar', id=1, displayId=0, inputConfig=NOT_FOCUSABLE, alpha=1.00\n"
    PICKER = "      1: name='b2 com.android.documentsui/com.android.documentsui.picker.PickActivity', id=2, displayId=0, inputConfig=%s, alpha=1.00\n"
    APP = "      2: name='c3 dev.fern.gb/dev.fern.gb.MainActivity', id=3, displayId=0, inputConfig=0x0, alpha=1.00\n"

    def test_a_window_above_the_app_gets_the_touch(self):
        self.assertEqual(emulator.touched_package(self.BAR + self.PICKER % "0x0" + self.APP), "com.android.documentsui")

    def test_a_window_that_does_not_show_gets_no_touch(self):
        self.assertEqual(emulator.touched_package(self.BAR + self.PICKER % "NOT_VISIBLE | NOT_FOCUSABLE" + self.APP), "dev.fern.gb")
        self.assertEqual(emulator.touched_package(self.BAR + self.APP), "dev.fern.gb")

    def test_no_activity(self):
        self.assertEqual(emulator.touched_package(self.BAR), "")


class NoDeviceTest(unittest.TestCase):
    def test_the_nodes_with_a_name_have_the_middle_of_their_bounds(self):
        found = emulator.buttons(PREVIEW)
        self.assertEqual(found, [("Fluid", 220, 140), ("Navigate up", 70, 150), ("Set wallpaper", 870, 2260)])

    def test_a_dump_that_is_not_xml_has_no_nodes(self):
        self.assertEqual(emulator.buttons("ERROR: could not get idle state."), [])

    def test_the_check_taps_the_button_of_the_preview(self):
        self.assertEqual(emulator.picker_button(emulator.buttons(PREVIEW)), ("Set wallpaper", 870, 2260))

    def test_the_check_sets_the_home_screen_and_the_lock_screen(self):
        self.assertEqual(emulator.picker_button(emulator.buttons(DIALOG)), ("Home screen and lock screen", 540, 1300))

    def test_the_check_taps_the_button_of_the_installer(self):
        def tree(*rows):
            return "<hierarchy>" + "".join(f'<node package="{p}" text="{t}" bounds="{b}" />' for p, t, b in rows) + "</hierarchy>"
        ours, system = "dev.fern.files", "com.google.android.packageinstaller"
        ask = tree((ours, "Install", "[10,10][90,50]"), (system, "Cancel", "[100,900][300,1000]"), (system, "INSTALL", "[400,900][600,1000]"))
        self.assertEqual(emulator.installer_point(ask, ours), (500, 950))
        self.assertEqual(emulator.installer_point(tree((system, " Update ", "[0,0][200,100]")), ours), (100, 50))
        done = tree((ours, "Install", "[10,10][90,50]"), (system, "Done", "[0,0][200,100]"), (system, "Install", "[0,0][0,0]"))
        self.assertIsNone(emulator.installer_point(done, ours))
        self.assertIsNone(emulator.installer_point("not a tree", ours))

    def test_a_screen_with_no_button_gives_no_tap(self):
        self.assertIsNone(emulator.picker_button([("Fluid", 1, 1), ("Settings", 2, 2)]))


    def test_the_loop_ends_after_the_last_destroy_of_the_service(self):
        service = r"fluid: paper service destroyed"
        loop = r"fluid: destroyed"
        self.assertTrue(emulator.ended_after("fluid: paper service destroyed\nfluid: paper destroyed 0\nfluid: destroyed\n", service, loop))
        self.assertFalse(emulator.ended_after("fluid: destroyed\nfluid: paper service destroyed\nfluid: paper destroyed 0\n", service, loop))
        self.assertFalse(emulator.ended_after("fluid: destroyed\n", service, loop))
        self.assertFalse(emulator.ended_after("fluid: paper service destroyed\nfluid: destroyed\nfluid: paper service destroyed\n", service, loop))


def assigned_names(tree):
    """Each name that an assignment at the top level of the module sets."""
    for node in tree.body:
        if isinstance(node, ast.Assign):
            for target in node.targets:
                for name in ast.walk(target):
                    if isinstance(name, ast.Name) and isinstance(name.ctx, ast.Store):
                        yield name.id


class CheckScripts(unittest.TestCase):
    def test_a_check_gives_each_constant_one_value(self):
        root = Path(__file__).resolve().parents[2]
        scripts = [p for top in ("examples", "tests/android") for p in sorted((root / top).rglob("*emulator_check.py"))]
        self.assertGreater(len(scripts), 20)
        for script in scripts:
            with self.subTest(script=str(script.relative_to(root))):
                names = Counter(assigned_names(ast.parse(script.read_text())))
                self.assertEqual([name for name, times in names.items() if times > 1], [])


if __name__ == "__main__":
    unittest.main()
