"""Check the picture assertions of the remote desktop client check."""

import importlib.util
from pathlib import Path
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("remote_check", Path(__file__).with_name("emulator_check.py"))
check = importlib.util.module_from_spec(spec)
spec.loader.exec_module(check)

WIDTH = 270
HEIGHT = 600


def frame(bar=True, shade=True):
    """A screen of 270 by 600 with a status bar, and the 320 by 200 picture
    of the capture source at 270 by 168 in the middle. `bar` and `shade`
    tell which parts of the picture the screen has."""
    pixels = bytearray(WIDTH * HEIGHT * 4)
    top = (HEIGHT - 168) // 2
    for y in range(HEIGHT):
        for x in range(WIDTH):
            level = 0
            if y < 24 and x % 7 == 0:
                # The icons of the status bar: grey that does not rise.
                level = 200 - (y % 3) * 40
            elif top <= y < top + 168:
                row = (y - top) * 200 // 168
                level = row * 255 // 200 if shade else 90
                if bar and x * 320 // WIDTH == 75:
                    level = 255
            at = (y * WIDTH + x) * 4
            pixels[at:at + 4] = bytes((level, level, level, 255))
    return WIDTH, HEIGHT, bytes(pixels)


class PictureTest(unittest.TestCase):
    def read(self, **parts):
        with patch.object(check, "screen", return_value=frame(**parts)):
            return check.picture("out", "picture")

    def test_the_picture_of_the_source(self):
        width, height, bar, greys = self.read()
        self.assertEqual((width, height), (WIDTH, HEIGHT))
        self.assertGreaterEqual(bar, check.MIN_ROWS)
        self.assertGreaterEqual(greys, check.MIN_GREYS)

    def test_a_screen_with_no_bar(self):
        _, _, bar, _ = self.read(bar=False)
        self.assertLess(bar, check.MIN_ROWS)

    def test_a_screen_with_one_grey(self):
        _, _, _, greys = self.read(shade=False)
        self.assertLess(greys, check.MIN_GREYS)

    def test_the_input_of_the_host(self):
        good = "pointer 1 button 0 at 32700 32800\npointer 2 button 0 at 32700 32800\npointer 3 button 0 at 32700 32800\nkey 458756 down\nkey 458756 up\n"
        for log, want in ((good, 0), (good.replace("pointer 2", "pointer 4"), 1), (good.replace("2 button 0 at 32700", "2 button 0 at 100"), 1),
                          (good.replace("pointer 3", "pointer 4"), 1), (good.replace("key 458756 up", ""), 1), ("", 3)):
            with patch.object(check, "failures", []) as failures, patch.object(check, "fail", lambda message, failures=failures: failures.append(message)):
                check.check_input(log)
                self.assertEqual(len(failures), want, log)

    def test_the_trackpad_move_of_the_host(self):
        for log, want in (("pointer 1 button 0 at 40000 32767\npointer 1 button 0 at 61000 32767\n", 0), ("pointer 1 button 0 at 61000 32766\n", 1),
                          ("pointer 1 button 0 at 40000 32767\n", 1), ("pointer 2 button 0 at 61000 32767\n", 1), ("", 1)):
            with patch.object(check, "failures", []) as failures, patch.object(check, "fail", lambda message, failures=failures: failures.append(message)):
                check.check_trackpad(log)
                self.assertEqual(len(failures), want, log)

    def test_the_sessions_of_the_host(self):
        log = "listening 1\nkey 02\npaired 01\nended 1 3 pictures\nended 2 9 pictures\n"
        for (pairings, sessions), want in (((1, 2), 0), ((0, 2), 1), ((1, 1), 1), ((2, 3), 2)):
            with patch.object(check, "failures", []) as failures, patch.object(check, "fail", lambda message, failures=failures: failures.append(message)):
                check.check_sessions(log, pairings, sessions)
                self.assertEqual(len(failures), want, (pairings, sessions))

    def test_rising(self):
        self.assertEqual(check.rising([5, 6, 7, 3, 4, 9, 10, 11, 2]), 5)
        self.assertEqual(check.rising([]), 0)


if __name__ == "__main__":
    unittest.main()
