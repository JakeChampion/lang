"""Cover scripts/compare-bench: the kernels, the table, and a wrong result."""
import contextlib
import importlib.machinery
import importlib.util
import io
import os
import tempfile
import unittest
from pathlib import Path

HERE = os.path.dirname(os.path.abspath(__file__))
loader = importlib.machinery.SourceFileLoader("compare_bench", os.path.join(HERE, "compare-bench"))
loader.cachename = None
bench = importlib.util.module_from_spec(importlib.util.spec_from_loader("compare_bench", loader))
loader.exec_module(bench)


def shell(text):
    """A build that makes a script which prints `text`."""
    def make(_source, out):
        return ["sh", "-c", f"printf '#!/bin/sh\\necho {text}\\n' > {out} && chmod +x {out}"]
    return make


class CompareBenchTest(unittest.TestCase):
    def test_each_kernel_has_each_language(self):
        stems = {}
        for path in bench.KERNELS.iterdir():
            stems.setdefault(path.stem, set()).add(path.suffix)
        self.assertIn(bench.ALLOCATION, stems)
        for stem, suffixes in stems.items():
            self.assertEqual(suffixes, {".fern", ".c", ".rs", ".go"}, stem)

    def test_report_gives_the_ratio_and_the_absent_tools(self):
        tools = [("Fern", "fern", [], None), ("C", "c", [], None)]
        times = {("calls", "Fern"): [30.0, 20.0, 90.0], ("calls", "C"): [10.0, 10.0, 10.0],
                 ("trees", "Fern"): [10.0], ("trees", "C"): [30.0]}
        text = bench.report(["calls", "trees"], tools, {"Fern": "f1", "C": "c1"}, ["Go"], times, 3)
        self.assertIn("| calls | 20 | 10 |", text)
        self.assertIn("| Code | 2.00 |", text)
        self.assertIn("| All | 0.82 |", text)
        self.assertIn("Not measured: Go.", text)

    def test_a_different_result_stops_the_run(self):
        tools = [("Fern", "fern", [], shell("1")), ("C", "c", [], shell("2"))]
        with tempfile.TemporaryDirectory() as tmp, contextlib.redirect_stderr(io.StringIO()):
            with self.assertRaises(SystemExit) as stop:
                bench.measure(["calls"], tools, 1, Path(tmp))
        self.assertIn("calls: C gives (0, '2')", str(stop.exception))


if __name__ == "__main__":
    unittest.main()
