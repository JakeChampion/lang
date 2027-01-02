import importlib.util
from pathlib import Path
import unittest


spec = importlib.util.spec_from_file_location("dim_emulator_check", Path(__file__).with_name("emulator_check.py"))
check = importlib.util.module_from_spec(spec)
spec.loader.exec_module(check)


def shade(accent, words=((32, 85), (113, 170), (199, 264))):
    """The notification shade of 320 by 640 pixels, with `words` in the
    accent colour in one row."""
    width, height = 320, 640
    px = bytearray(bytes((129, 131, 128, 255)) * (width * height))
    for left, right in words:
        for y in range(388, 398):
            for x in range(left, right):
                px[(y * width + x) * 4:(y * width + x) * 4 + 3] = bytes(accent)
    return width, height, bytes(px)


class NoteButtonsTests(unittest.TestCase):
    def test_the_accent_has_the_hue_of_the_wallpaper(self):
        for accent in ((24, 64, 44), (62, 48, 98), (98, 50, 40)):
            with self.subTest(accent=accent):
                self.assertEqual([x for x, _ in check.note_buttons(shade(accent))], [58, 141, 231])

    def test_grey_words_are_not_buttons(self):
        self.assertEqual(check.note_buttons(shade((40, 42, 41))), [])

    def test_two_words_are_not_the_row(self):
        self.assertEqual(check.note_buttons(shade((24, 64, 44), ((32, 85), (113, 170)))), [])


class StartTimeTests(unittest.TestCase):
    def test_the_start_is_30_seconds_away_or_more(self):
        for now, want in (("02:25:00\n", 146), ("02:25:30\n", 146), ("02:25:31\n", 147), ("02:25:59\n", 147), ("23:59:10\n", 0), ("23:58:45\n", 0)):
            with self.subTest(now=now):
                self.assertEqual(check.start_time(now), want)


if __name__ == "__main__":
    unittest.main()
