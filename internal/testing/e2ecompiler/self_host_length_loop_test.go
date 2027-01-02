package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const lengthLoopProgram = `
import "std/process";

struct Sizes { rows: i32, inner: Inner }
struct Inner { cols: i32 }
@noinline function by_field(s: Sizes): i32[][] {
  let out: i32[][] = [];
  while (out.len() < s.inner.cols) { out = out.append([]); }
  return out;
}
@noinline function by_sum(s: Sizes, k: i32): i32[] {
  let out: i32[] = [];
  while (out.len() < s.rows * 2 + k) { out = out.append(k); }
  return out;
}
@noinline function filled(n: i32, v: i32): i32[] {
  let out: i32[] = [];
  while (out.len() < n) { out = out.append(v); }
  return out;
}
@noinline function minus(n: i32): i32[] {
  let out: i32[] = [];
  while (out.len() < n) { out = out.append(-1); }
  return out;
}
@noinline function lists(n: i32): i32[][] {
  let out: i32[][] = [];
  while (out.len() < n) { out = out.append([]); }
  return out;
}
@noinline function texts(n: i32, s: string): string[] {
  let out: string[] = [];
  while (out.len() < n) { out = out.append(s); }
  return out;
}
@noinline function at_most(n: i32): i32[] {
  let out: i32[] = [];
  while (out.len() <= n) { out = out.append(5); }
  return out;
}
@noinline function counts(n: i32): i32[] {
  let out: i32[] = [];
  while (out.len() < n) { out = out.append(out.len() * 2); }
  return out;
}
@noinline function starts_full(n: i32): i32[] {
  let out: i32[] = [7];
  while (out.len() < n) { out = out.append(8); }
  return out;
}
@noinline function twice(n: i32): i32[] {
  let out: i32[] = [];
  while (out.len() < n) { out = out.append(1).append(2); }
  return out;
}
@noinline function some_trips(n: i32): i32[] {
  let out: i32[] = [];
  let i = 0;
  while (out.len() < n) {
    if (i % 2 == 0) { out = out.append(i); }
    i += 1;
  }
  return out;
}
function main(): i32 {
  let n = process.arguments().len() as i32 + 2999;
  let before = __heap_alloc_count();
  let a = minus(n);
  print(__heap_alloc_count() - before);
  if (a.len() != 3000 || a[0] != -1 || a[2999] != -1) { return 1; }
  let b = filled(n, n);
  if (b.len() != 3000 || b[17] != 3000) { return 2; }
  let c = lists(n);
  c = c.with(3, c[3].append(4));
  if (c.len() != 3000 || c[3].len() != 1 || c[4].len() != 0) { return 3; }
  let t = texts(n, "x" + n.to_string());
  if (t.len() != 3000 || t[2999] != "x3000") { return 4; }
  if (at_most(n).len() != 3001 || at_most(-1).len() != 0 || minus(0).len() != 0 || minus(-5).len() != 0) { return 5; }
  let k = counts(n);
  if (k.len() != 3000 || k[0] != 0 || k[2999] != 5998) { return 6; }
  let f = starts_full(n);
  if (f.len() != 3000 || f[0] != 7 || f[1] != 8 || starts_full(0).len() != 1) { return 7; }
  if (twice(5).len() != 6 || twice(6).len() != 6 || twice(6)[5] != 2) { return 8; }
  let s = some_trips(10);
  if (s.len() != 10 || s[9] != 18) { return 9; }
  let sz = Sizes { rows: n, inner: Inner { cols: n + 1 } };
  let bf = by_field(sz);
  let bs = by_sum(sz, 3);
  if (bf.len() != 3001 || bf[3000].len() != 0 || bs.len() != 6003 || bs[6002] != 3) { return 10; }
  print("length loop controls passed");
  return 0;
}
`

func TestSelfHostLengthLoop(t *testing.T) {
	for _, target := range []string{e2eharness.TargetX86_64Linux, e2eharness.TargetArm64Linux, e2eharness.TargetWasm32Wasi} {
		t.Run(target, func(t *testing.T) {
			for _, disabled := range []string{"0", "1"} {
				t.Run("disabled="+disabled, func(t *testing.T) {
					bin := e2eharness.CompileSelfHostSource(t, target, lengthLoopProgram, []string{"FERN_SANITIZE=1", "FERN_LEAKCHECK=1", "FERN_STRICT_IR=1", "FERN_NO_ARRAY_FUSION=" + disabled})
					out, err := runScaleTarget(t, target, bin).CombinedOutput()
					if err != nil {
						t.Fatalf("length loop: %v\n%s", err, out)
					}
					if disabled == "0" && !strings.HasPrefix(string(out), "1\n") {
						t.Fatalf("a length-driven fill needs one allocation:\n%s", out)
					}
					if !strings.Contains(string(out), "length loop controls passed") {
						t.Fatalf("missing control marker:\n%s", out)
					}
					assertBalancedCensus(t, string(out))
				})
			}
		})
	}
}

func TestSelfHostLengthLoopReport(t *testing.T) {
	c := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(lengthLoopProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := runX86_64Bin(c.runner, c.bin, "-array-report", src, c.stdlib).CombinedOutput()
	if err != nil {
		t.Fatalf("report: %v\n%s", err, out)
	}
	report := string(out)
	for fn, reason := range map[string]string{"filled": "scalar-filled", "counts": "reserved", "minus": "scalar-filled", "lists": "reference-filled", "texts": "reference-filled", "by_field": "reference-filled", "by_sum": "scalar-filled"} {
		if !strings.Contains(reportSection(report, fn+": counted append capacity"), "reason="+reason+" ") {
			t.Errorf("%s is not %s:\n%s", fn, reason, report)
		}
	}
	for _, fn := range []string{"twice", "some_trips"} {
		if !strings.Contains(reportSection(report, fn+": counted append capacity"), "reason=shape-unsupported") {
			t.Errorf("%s must keep its appends:\n%s", fn, report)
		}
	}
}
