import importlib.util
from pathlib import Path
import unittest
from unittest import mock


spec = importlib.util.spec_from_file_location("gb_emulator_check", Path(__file__).with_name("emulator_check.py"))
check = importlib.util.module_from_spec(spec)
spec.loader.exec_module(check)


def list_screen(width, height, rows):
    """The list on a black screen: the top and the part of the width that
    the text has, for each row of 41 pixels."""
    px = bytearray(bytes((0, 0, 0, 255)) * (width * height))
    left = 32
    for top, text in rows:
        for y in range(top, top + 41):
            for x in range(left, width - left):
                written = 14 <= y - top < 27 and left + 16 <= x < left + 16 + text
                px[(y * width + x) * 4:(y * width + x) * 4 + 3] = bytes((255, 255, 255) if written else check.SURFACE)
    return bytes(px)


class RowTests(unittest.TestCase):
    def test_a_long_name_does_not_hide_the_first_row(self):
        short = list_screen(320, 640, [(172, 60)])
        self.assertEqual(check.first_row(320, 640, short), 192)
        resume = list_screen(320, 640, [(172, 150), (220, 60)])
        self.assertEqual(check.first_row(320, 640, resume), 192)

    def test_no_row(self):
        self.assertIsNone(check.first_row(320, 640, list_screen(320, 640, [])))


class PickerTests(unittest.TestCase):
    def closed(self, answers):
        with mock.patch.object(check, "back") as back, mock.patch.object(check, "wait_for", side_effect=answers):
            return check.close_picker(), back.call_count

    def test_a_folder_needs_a_second_back_key(self):
        self.assertEqual(self.closed([True]), (True, 1))
        self.assertEqual(self.closed([None, True]), (True, 2))

    def test_a_picker_that_stays(self):
        self.assertEqual(self.closed([None, None, None]), (False, 3))


if __name__ == "__main__":
    unittest.main()
