package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const referenceFillProgram = `
import "std/process";

struct Rec { a: i32, s: string, xs: i32[] }
function blank(): Rec {
  return Rec { a: 0, s: "", xs: [] };
}
@noinline function statics(n: i32): Rec[] {
  let out: Rec[] = [];
  let none = blank();
  for _ in 0..n { out = out.append(none); }
  return out;
}
@noinline function shared(n: i32, r: Rec): Rec[] {
  let out: Rec[] = [];
  for _ in 0..n { out = out.append(r); }
  return out;
}
@noinline function local(n: i32, k: i32): Rec[] {
  let out: Rec[] = [];
  let made = Rec { a: k, s: "local", xs: [k, k + 1] };
  for _ in 0..n { out = out.append(made); }
  return out;
}
@noinline function empties(n: i32): i32[][] {
  let out: i32[][] = [];
  for _ in 0..n { out = out.append([]); }
  return out;
}
@noinline function texts(n: i32): string[] {
  let out: string[] = [];
  for _ in 0..n { out = out.append("ab"); }
  return out;
}
@noinline function options(n: i32, r: Rec): (Option[Rec][], Option[Rec][]) {
  let some: Option[Rec][] = [];
  let held = Some(r);
  for _ in 0..n { some = some.append(held); }
  let none: Option[Rec][] = [];
  for _ in 0..n { none = none.append(None); }
  return (some, none);
}
@noinline function pairs(n: i32, s: string): (i32, string)[] {
  let out: (i32, string)[] = [];
  let p = (n, s);
  for _ in 0..n { out = out.append(p); }
  return out;
}
function rec_fill(n: i32, r: Rec): Rec[] {
  let out: Rec[] = [];
  for _ in 0..n { out = out.append(r); }
  return out;
}
function text_fill(n: i32): string[] {
  let out: string[] = [];
  for _ in 0..n { out = out.append(""); }
  return out;
}
@noinline function inlined_pair(n: i32, r: Rec): i32 {
  let a = rec_fill(n, r);
  let b = text_fill(n);
  return a.len() + b.len() + a[n - 1].a + b[n - 1].len();
}
@noinline function per_element(n: i32): Rec[] {
  let out: Rec[] = [];
  for i in 0..n { out = out.append(Rec { a: i, s: "", xs: [] }); }
  return out;
}
@noinline function read_inside(n: i32): string[] {
  let out: string[] = [];
  for _ in 0..n { out = out.append(if (out.len() > 2) { "far" } else { "near" }); }
  return out;
}
function main(): i32 {
  let k = process.arguments().len() as i32 + 40;
  let r = Rec { a: k, s: "heap" + if (k > 3) { "y" } else { "z" }, xs: [k] };
  let before = __heap_alloc_count();
  let b = shared(3000, r);
  print(__heap_alloc_count() - before);
  let empty_before = __heap_alloc_count();
  if (shared(0, r).len() != 0 || shared(-4, r).len() != 0 || texts(0).len() != 0) { return 1; }
  if (__heap_alloc_count() != empty_before) { return 2; }
  let a = statics(3001);
  let c = local(3002, k);
  let d = empties(3003);
  let e = texts(3004);
  if (a.len() != 3001 || b.len() != 3000 || c.len() != 3002 || d.len() != 3003 || e.len() != 3004) { return 3; }
  for i in 0..3000 {
    if (a[i].a != 0 || a[i].s != "" || a[i].xs.len() != 0) { return 4; }
    if (b[i].a != k || b[i].s != "heapy" || b[i].xs[0] != k) { return 5; }
    if (c[i].a != k || c[i].s != "local" || c[i].xs[1] != k + 1) { return 6; }
    if (d[i].len() != 0 || e[i] != "ab") { return 7; }
  }
  d = d.with(5, d[5].append(9));
  if (d[5].len() != 1 || d[4].len() != 0 || d[6].len() != 0) { return 8; }
  let changed = b.with(7, Rec { ...b[7], a: 1 });
  if (changed[7].a != 1 || b[7].a != k || changed[8].a != k || r.a != k) { return 9; }
  let (some, none) = options(50, r);
  for i in 0..50 {
    match (some[i]) { Some(x) => { if (x.s != "heapy") { return 10; } }, None => { return 10; } }
    if let Some(_) = none[i] { return 11; }
  }
  let p = pairs(30, r.s);
  for x in p { if (x.0 != 30 || x.1 != "heapy") { return 12; } }
  if (inlined_pair(20, r) != 20 + 20 + k) { return 13; }
  let q = per_element(30);
  let t = read_inside(5);
  if (q[29].a != 29 || t[2] != "near" || t[3] != "far") { return 14; }
  print("reference fill controls passed");
  return 0;
}
`

func TestSelfHostReferenceFill(t *testing.T) {
	for _, target := range []string{e2eharness.TargetX86_64Linux, e2eharness.TargetArm64Linux, e2eharness.TargetWasm32Wasi} {
		t.Run(target, func(t *testing.T) {
			for _, disabled := range []string{"0", "1"} {
				t.Run("disabled="+disabled, func(t *testing.T) {
					bin := e2eharness.CompileSelfHostSource(t, target, referenceFillProgram, []string{"FERN_SANITIZE=1", "FERN_LEAKCHECK=1", "FERN_STRICT_IR=1", "FERN_NO_ARRAY_FUSION=" + disabled})
					out, err := runScaleTarget(t, target, bin).CombinedOutput()
					if err != nil {
						t.Fatalf("reference fill: %v\n%s", err, out)
					}
					if disabled == "0" && !strings.HasPrefix(string(out), "1\n") {
						t.Fatalf("a reference fill needs one allocation:\n%s", out)
					}
					if !strings.Contains(string(out), "reference fill controls passed") {
						t.Fatalf("missing control marker:\n%s", out)
					}
					assertBalancedCensus(t, string(out))
				})
			}
		})
	}
}

func TestSelfHostReferenceFillReport(t *testing.T) {
	c := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(referenceFillProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := runX86_64Bin(c.runner, c.bin, "-array-report", src, c.stdlib).CombinedOutput()
	if err != nil {
		t.Fatalf("report: %v\n%s", err, out)
	}
	report := string(out)
	for _, fn := range []string{"statics", "shared", "local", "empties", "texts", "options", "pairs", "rec_fill", "text_fill"} {
		section := reportSection(report, fn+": counted append capacity")
		if !strings.Contains(section, "reason=reference-filled storage=filled") {
			t.Errorf("%s is not reference-filled:\n%s", fn, report)
		}
	}
	for _, fn := range []string{"per_element", "read_inside"} {
		if strings.Contains(reportSection(report, fn+": counted append capacity"), "reference-filled") {
			t.Errorf("%s must not be reference-filled:\n%s", fn, report)
		}
	}
}
