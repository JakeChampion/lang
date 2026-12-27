import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import emulator_check  # noqa: E402


def screen_of(*names):
    """The tree of a screen with a line of text for each name."""
    nodes = "".join(f'<node text="{name}" bounds="[16,{20 * i}][240,{20 * i + 17}]" />' for i, name in enumerate(names))
    return f"<hierarchy>{nodes}</hierarchy>"


class AnswerTest(unittest.TestCase):
    def answer(self, *names):
        found = [name for name, _, _ in emulator_check.buttons(screen_of(*names)) if emulator_check.answers(name)]
        return found[0] if found else None

    def test_a_note_on_two_lines(self):
        self.assertEqual("No page found. Move the corners to", self.answer("Use page", "No page found. Move the corners to", "the page."))

    def test_a_note_on_one_line(self):
        note = "No page found. Move the corners to the page."
        self.assertEqual(note, self.answer("Use page", note))

    def test_a_page(self):
        self.assertEqual("Page 1 added", self.answer("Add page", "Page 1 added"))

    def test_no_answer(self):
        self.assertIsNone(self.answer("Move each corner of the green outline to a", "corner of the page.", "Use page"))


if __name__ == "__main__":
    unittest.main()
