import json
import runpy
import unittest
from pathlib import Path

BENCH = Path(__file__).resolve().parents[1] / "benchmarks"
sample = runpy.run_path(str(BENCH / "measure_row_cache.py"))["sample"]


class RowCacheSampleTest(unittest.TestCase):
    def test_published_samples_and_counter_errors(self):
        rows = json.loads((BENCH / "results/row-cache-m4.json").read_text())["samples"]
        for row in rows:
            total = row["process_allocations"]
            census = f"leakcheck: allocs={total} frees={total} live_bytes=0"
            counters = {k: v for k, v in row.items() if k not in ("repeat", "exit_code", "process_allocations")}
            fields = [f"{k}={v}" for k, v in counters.items()]

            def read(items):
                return sample(" ".join(items), census, row["cache_bytes"], row["count"])

            self.assertEqual(read(fields), {**counters, "process_allocations": total})
            for bad in [fields[:-1], fields + [fields[0]], fields + ["repeat=0"]]:
                with self.assertRaises(ValueError):
                    read(bad)
            for key, value in [("allocations", total + 1), ("bump_delta", row["bump_delta"] + 1),
                               ("hits", -1), ("peak_cache_bytes", row["cache_bytes"] + 1)]:
                with self.subTest(key=key), self.assertRaises(ValueError):
                    read([f"{k}={value if k == key else v}" for k, v in counters.items()])


if __name__ == "__main__":
    unittest.main()
