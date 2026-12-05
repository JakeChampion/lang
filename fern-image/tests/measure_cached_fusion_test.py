import json
import sys
import unittest
from pathlib import Path

BENCHMARKS = Path(__file__).resolve().parents[1] / "benchmarks"
sys.path.insert(0, str(BENCHMARKS))
from measure_cached_fusion import sample


class CachedFusionTest(unittest.TestCase):
    def test_published_workers_and_missing_evidence(self):
        for row in json.loads((BENCHMARKS / "results/cached-fusion-m4.json").read_text())["samples"]:
            fields = {k: v for k, v in row.items() if k not in {"process_allocations", "exit_code", "repeat"}}
            line = " ".join(f"{k}={v}" for k, v in fields.items())
            allocs = row["process_allocations"]
            args = (f"leakcheck: allocs={allocs} frees={allocs} live_bytes=0\n",
                    row["mode"], row["cache_bytes"], row["count"])
            self.assertEqual(sample(line, *args), {**fields, "process_allocations": allocs})
            for omitted in fields:
                with self.subTest(omitted=omitted), self.assertRaises(ValueError):
                    sample(" ".join(f"{k}={v}" for k, v in fields.items() if k != omitted), *args)
            for extra in [" repeat=3", " hits=0"]:
                with self.assertRaises(ValueError):
                    sample(line + extra, *args)


if __name__ == "__main__":
    unittest.main()
