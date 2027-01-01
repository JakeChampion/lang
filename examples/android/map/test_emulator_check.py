import importlib.util
from pathlib import Path
import unittest


spec = importlib.util.spec_from_file_location("map_emulator_check", Path(__file__).with_name("emulator_check.py"))
check = importlib.util.module_from_spec(spec)
spec.loader.exec_module(check)

NODES = [("Search for a place, Natural Earth", 160, 296), ("Search", 140, 42), ("Map files", 268, 42)]


class MiddleTests(unittest.TestCase):
    def test_the_full_name_comes_before_the_start_of_a_name(self):
        self.assertEqual(check.middle(NODES, "Search"), (140, 42))

    def test_the_start_of_a_name_finds_the_node(self):
        self.assertEqual(check.middle(NODES, "Map"), (268, 42))

    def test_no_node(self):
        self.assertIsNone(check.middle(NODES, "Close"))


class SaysTests(unittest.TestCase):
    def test_a_text_over_the_map_is_a_part_of_its_name(self):
        nodes = [("250 m, Turn left onto E9, 1 min, 950 m, Steps, End, Fern Town", 160, 296), ("Steps", 182, 510)]
        self.assertTrue(check.says(nodes, "Turn left onto E9"))
        self.assertFalse(check.says(nodes, "Turn left onto E"))


if __name__ == "__main__":
    unittest.main()
