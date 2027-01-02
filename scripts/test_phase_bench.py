import importlib.machinery
import importlib.util
import os
import stat
import subprocess
import tempfile
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
loader = importlib.machinery.SourceFileLoader("phase_bench", os.path.join(HERE, "phase-bench"))
bench = importlib.util.module_from_spec(importlib.util.spec_from_loader("phase_bench", loader))
loader.exec_module(bench)

COMPILER = """#!/bin/sh
case "$*" in *-phase-report*)
  echo 'phase wall_ms cpu_ms peak_rss_mb heap_mb' >&2
  for p in load check prepare plan emit link write; do echo "$p 1.5 1 2.0 0.1" >&2; done
  echo 'total 10.5 7 2.5 0.7' >&2;;
esac
"""

# The count at the end of each phase. `extra` is in the count of `prepare`.
VALGRIND = """#!/bin/sh
case "$FERN_DEBUG_LAST_PHASE" in
  load) n=1000;; check) n=3000;; prepare) n=$((3500 + {extra}));; plan) n=$((7500 + {extra}));;
  emit) n=$((95000 + {extra}));; link) n=$((99000 + {extra}));; write) n=$((100000 + {extra}));;
esac
[ -z "$HOST_VARIABLE" ] || n=1
printf '==1== I refs:        %d,%03d\\n' $((n / 1000)) $((n % 1000)) >&2
"""


class PhaseBench(unittest.TestCase):
    def script(self, path, text):
        with open(path, "w") as out:
            out.write(text)
        os.chmod(path, stat.S_IRWXU)

    def report(self, work, name, extra):
        self.script(os.path.join(work, "compiler"), COMPILER)
        self.script(os.path.join(work, "valgrind"), VALGRIND.format(extra=extra))
        out = os.path.join(work, name)
        env = dict(os.environ, PATH=work + os.pathsep + os.environ["PATH"], HOST_VARIABLE="1")
        cmd = [os.path.join(HERE, "phase-bench"), "--compiler", os.path.join(work, "compiler"), "--cost", out, "--times", out + ".us", "hello"]
        subprocess.run(cmd, check=True, env=env)
        return out

    def test_the_rows_of_a_report(self):
        with tempfile.TemporaryDirectory() as work:
            out = self.report(work, "report", 0)
            with open(out) as f:
                rows = {k.split("/")[1]: int(v) for k, v in (line.split() for line in f)}
            self.assertEqual(rows, {
                "hello.ir": 100000, "hello.load.ir": 1000, "hello.check.ir": 2000, "hello.prepare.ir": 500, "hello.plan.ir": 4000,
                "hello.emit.ir": 87500, "hello.link.ir": 4000, "hello.write.ir": 1000, "hello.heap_kb": 717,
            })
            with open(out + ".us") as f:
                times = {k.split("/")[1]: int(v) for k, v in (line.split() for line in f)}
            self.assertEqual(len(times), len(bench.PHASES) + 2)
            self.assertEqual(times["hello.load.us"], 1500)
            self.assertEqual(times["hello.peak_kb"], 2560)

    def test_added_work_in_one_phase_fails_the_gate_and_names_the_phase(self):
        with tempfile.TemporaryDirectory() as work:
            base, slow = self.report(work, "base", 0), self.report(work, "slow", 5000)
            gate = [os.path.join(HERE, "ci-check-perf"), base]
            env = dict(os.environ, FERN_CI_PERF_GATE_STRICT="1")
            env.pop("GITHUB_STEP_SUMMARY", None)
            self.assertEqual(subprocess.run(gate + [base], capture_output=True, env=env).returncode, 0)
            done = subprocess.run(gate + [slow], capture_output=True, text=True, env=env)
            self.assertNotEqual(done.returncode, 0)
            slower = [line.split()[1].split("/")[1] for line in (done.stdout + done.stderr).splitlines() if line.startswith("SLOWER")]
            self.assertEqual(slower, ["hello.ir", "hello.prepare.ir"])

    def test_the_sources_of_the_workloads_exist(self):
        with tempfile.TemporaryDirectory() as work:
            paths = bench.sources(work, 3)
            self.assertEqual(set(paths), set(bench.WORKLOADS))
            for path in paths.values():
                self.assertTrue(os.path.isfile(path), path)


if __name__ == "__main__":
    unittest.main()
