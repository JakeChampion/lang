import importlib.util
from pathlib import Path
import re
import unittest


spec = importlib.util.spec_from_file_location(
    "fluid_emulator_check",
    Path(__file__).resolve().parents[1] / "examples/android/fluid/emulator_check.py",
)
fluid = importlib.util.module_from_spec(spec)
spec.loader.exec_module(fluid)


def line(events, places, soonest, latest):
    text = f"fluid: touch {events} events, {places} places, read {soonest} to {latest} us after their time, 1 frames with an old place, 1 fingers at most"
    return re.search(fluid.TOUCH, text)


class TouchFaultTest(unittest.TestCase):
    def test_a_slow_device_reads_a_place_late(self):
        self.assertIsNone(fluid.touch_fault(line(28, 28, 617, 523744), 8000000))

    def test_a_place_is_not_older_than_the_first_touch(self):
        fault = fluid.touch_fault(line(28, 28, 617, 8000001), 8000000)
        self.assertEqual(fault, "the app read a place 617 to 8000001 us after its time, and the first touch was 8000000 us before the line")
        self.assertIsNone(fluid.touch_fault(line(28, 28, 617, 8000000), 8000000))

    def test_a_place_is_not_read_before_its_time(self):
        self.assertIn("-1 to 900 us", fluid.touch_fault(line(28, 28, -1, 900), 8000000))

    def test_too_few_events_or_places(self):
        self.assertEqual(fluid.touch_fault(line(9, 9, 617, 900), 8000000), "the app read 9 touch events with 9 places")
        self.assertEqual(fluid.touch_fault(line(28, 27, 617, 900), 8000000), "the app read 28 touch events with 27 places")


if __name__ == "__main__":
    unittest.main()
