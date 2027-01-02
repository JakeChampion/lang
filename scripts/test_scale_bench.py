import importlib.machinery
import importlib.util
import os
import stat
import tempfile
import unittest
import unittest.mock

HERE = os.path.dirname(os.path.abspath(__file__))
loader = importlib.machinery.SourceFileLoader("scale_bench", os.path.join(HERE, "scale-bench"))
scale = importlib.util.module_from_spec(importlib.util.spec_from_loader("scale_bench", loader))
loader.exec_module(scale)


class ScaleBench(unittest.TestCase):
    def test_each_dimension_grows_with_its_size(self):
        for name, (make, n) in scale.DIMENSIONS.items():
            with self.subTest(name):
                growth = len(make(2 * n)) / len(make(n))
                self.assertGreater(growth, 1.4)
                self.assertLess(growth, 2.5)

    def test_a_ratio_over_the_limit_fails_unless_it_has_an_issue(self):
        self.assertEqual(scale.verdict("functions", scale.LIMIT), "ok")
        self.assertEqual(scale.verdict("functions", scale.LIMIT + 0.01), "FAIL")
        with unittest.mock.patch.dict(scale.KNOWN, {"functions": "#1"}):
            self.assertIn("#1", scale.verdict("functions", 3.0))

    def test_an_entry_that_no_target_needs_is_unused(self):
        known = {"a": "#1", "b": "#2", "c": "#3"}
        self.assertEqual(scale.unused(known, {"a": [2.0, 3.0], "b": [2.0, 2.1]}), ["b"])

    def test_known_names_dimensions(self):
        self.assertLessEqual(set(scale.KNOWN), set(scale.DIMENSIONS))

    def bench(self, work, script):
        compiler = os.path.join(work, "compiler")
        with open(compiler, "w") as out:
            out.write("#!/bin/sh\n" + script)
        os.chmod(compiler, stat.S_IRWXU)
        return scale.Bench(compiler, work)

    def test_a_compile_over_the_time_limit_stops(self):
        limit = scale.SECONDS
        scale.SECONDS = 0.2
        try:
            with tempfile.TemporaryDirectory() as work:
                with self.assertRaisesRegex(scale.Failed, "stopped at"):
                    self.bench(work, "exec sleep 20\n").limited("comments", 1, "x86-64-linux")
        finally:
            scale.SECONDS = limit

    def test_a_compile_that_fails_gives_its_message(self):
        with tempfile.TemporaryDirectory() as work:
            with self.assertRaisesRegex(scale.Failed, "exit 70: no memory"):
                self.bench(work, "echo no memory >&2; exit 70\n").limited("comments", 1, "x86-64-linux")


if __name__ == "__main__":
    unittest.main()
