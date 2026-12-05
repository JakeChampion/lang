"""Exercise the provenance check against the published nearest-fusion comparison."""

import json
import sys
import unittest
from pathlib import Path

BENCHMARKS = Path(__file__).resolve().parents[1] / "benchmarks"
sys.path.insert(0, str(BENCHMARKS))
from measure_nearest_fusion import PIPELINE, check_baseline


class BaselineTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        result = json.loads((BENCHMARKS / "results/nearest-fusion-m4.json").read_text())
        cls.original = result["baseline_build"]["sha256"]
        cls.inputs = result["sha256"]

    def test_recorded_comparison(self):
        check_baseline(self.original, self.inputs)

    def test_missing_fingerprint(self):
        for name in self.original:
            with self.subTest(name=name), self.assertRaisesRegex(SystemExit, "missing="):
                check_baseline({k: v for k, v in self.original.items() if k != name}, self.inputs)

    def test_changed_inputs_and_invalid_pipeline(self):
        for name, value in [("binary", "0" * 64), ("compiler", "0" * 64),
                            ("extra", "0" * 64), (PIPELINE, ""),
                            (PIPELINE, self.inputs[PIPELINE])]:
            with self.subTest(name=name, value=value), self.assertRaises(SystemExit):
                check_baseline({**self.original, name: value}, self.inputs)


if __name__ == "__main__":
    unittest.main()
