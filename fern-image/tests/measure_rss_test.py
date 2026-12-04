"""Check that incomplete worker data cannot become an RSS observation."""

import importlib.util
import unittest
from pathlib import Path


source = Path(__file__).resolve().parents[1] / "benchmarks/measure_rss.py"
spec = importlib.util.spec_from_file_location("measure_rss", source)
collector = importlib.util.module_from_spec(spec)
spec.loader.exec_module(collector)


class ProbeObservation(unittest.TestCase):
    output = ("mode=unique count=8 checksum=136 allocations=9 fresh_bytes=8192 "
              "before_rss=1024 live_rss=3072 live_hwm=4096 after_rss=2048 "
              "after_hwm=4096 virtual_bytes=8192")
    census = "leakcheck: allocs=24 frees=24 live_bytes=0\n"

    def test_complete_observation(self):
        row = collector.observation(self.output, self.census, "unique", 8)
        self.assertEqual(row["after_rss"], 2048)
        self.assertEqual(row["process_allocations"], 24)

    def test_invalid_observations(self):
        for output, census in [
            ("mode=unique count=8 checksum=136", self.census),
            (self.output + " live_rss=0", self.census),
            (self.output.replace("live_hwm=4096", "live_hwm=1024"), self.census),
            (self.output.replace("fresh_bytes=8192", "fresh_bytes=-1"), self.census),
            (self.output, "leakcheck: allocs=0 frees=0 live_bytes=0"),
        ]:
            with self.subTest(output=output, census=census), self.assertRaises(ValueError):
                collector.observation(output, census, "unique", 8)
