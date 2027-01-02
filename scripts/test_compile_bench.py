"""Cover scripts/compile-bench: the programs, a build, and the tables."""
import importlib.machinery
import importlib.util
import os
import shutil
import tempfile
import unittest
from pathlib import Path

import compile_bench_programs as programs

HERE = os.path.dirname(os.path.abspath(__file__))
loader = importlib.machinery.SourceFileLoader("compile_bench", os.path.join(HERE, "compile-bench"))
loader.cachename = None
bench = importlib.util.module_from_spec(importlib.util.spec_from_loader("compile_bench", loader))
loader.exec_module(bench)


def shell(text):
    """The builds of a tool that makes a script which prints `text`."""
    make = bench.one(lambda _files, out, _jobs, _cache: [
        "sh", "-c", f"printf '#!/bin/sh\\necho {text}\\n' > {out} && chmod +x {out}"])
    return {mode: make for mode in bench.BUILDS}


class Programs(unittest.TestCase):
    def test_each_language_has_the_same_lines(self):
        for number in (0, 1, 77):
            sizes = {len(programs.unit(lang, number)) for lang in programs.LANGUAGES.values()}
            self.assertEqual(len(sizes), 1, number)
        for lines in (1000, 20000):
            for name, lang in programs.LANGUAGES.items():
                [text] = programs.program(lang, lines, 1)
                self.assertAlmostEqual(text.count("\n") / lines, 1, delta=0.1, msg=name)

    def test_no_form_keeps_a_part(self):
        for name, lang in programs.LANGUAGES.items():
            for text in programs.program(lang, 1000, 1):
                self.assertNotIn("$", text, name)

    def test_the_parts_have_each_unit_one_time(self):
        for lang in (programs.C, programs.RUST):
            whole = programs.program(lang, 5000, 1)[0]
            parts = "".join(programs.program(lang, 5000, 1, 4))
            define = programs.fill(lang.struct, "Record41")
            self.assertEqual((whole.count(define), parts.count(define)), (1, 1))


class Builds(unittest.TestCase):
    def test_gcc_gives_one_result_for_each_number_of_files(self):
        if shutil.which("gcc") is None:
            self.skipTest("no gcc")
        gcc = next(t for t in bench.compilers() if t[0] == "GCC")
        jobs = min(2, len(os.sched_getaffinity(0)))
        one = bench.build(gcc, bench.PLAIN, 500, 1, 3)
        two = bench.build(gcc, bench.PLAIN, 500, jobs, 3)
        self.assertEqual(one[2][0], 0)
        self.assertEqual(one[2], two[2])
        self.assertNotEqual(one[2], bench.build(gcc, bench.PLAIN, 500, 1, 4)[2])

    def test_a_different_result_stops_the_run(self):
        tools = [("Fern", programs.FERN, [], shell("1")), ("C", programs.C, [], shell("2"))]
        with self.assertRaises(SystemExit) as stop:
            bench.measure(tools, [100], [1], 1)
        self.assertIn("C with no optimization gives (0, '2')", str(stop.exception))

    def test_a_compile_error_stops_the_run(self):
        with tempfile.TemporaryDirectory() as tmp, self.assertRaises(SystemExit) as stop:
            bench.run_together([["sh", "-c", "echo wrong; exit 3"]], [min(os.sched_getaffinity(0))], tmp)
        self.assertIn("exit 3", str(stop.exception))
        self.assertIn("wrong", str(stop.exception))


class Report(unittest.TestCase):
    def test_the_least_time_and_the_largest_peak(self):
        tools = [("Fern", None, None, None), ("C", None, None, None)]
        rows = {(1000, 1, mode, name): [(2500.0, 2048), (80.0 if name == "C" else 1500.0, 1024)]
                for mode in bench.BUILDS for name in ("Fern", "C")}
        text = bench.report(tools, [1000], [1], 2, rows, {"Fern": "f1", "C": "c1"}, ["Zig"])
        self.assertIn("| check | 1,000 | 1.50 | 0.080 |", text)
        self.assertIn("| check | 1,000 | 2 | 2 |", text)
        self.assertIn("Not measured: Zig.", text)


if __name__ == "__main__":
    unittest.main()
