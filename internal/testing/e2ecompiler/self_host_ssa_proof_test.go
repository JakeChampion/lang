package e2ecompiler

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
	"github.com/jakechampion/lang/internal/testing/tv"
)

// One conformance case of this number gives its programs to the prover. The
// changes of the semantic passes are fewer, and have quick proofs.
const (
	ssaProofStride = 48
	semProofStride = 12
)

// ssaProofPrograms have the changes that few conformance cases give.
var ssaProofPrograms = []string{
	"examples/pigz/pigz.fern",
	"conformance/cases/f32_fma/main.fern",
	"conformance/cases/int_checked_shl/main.fern",
	"conformance/cases/lanes_f64x2_ops/main.fern",
	"conformance/cases/regex_basic/main.fern",
	"conformance/cases/string_methods/main.fern",
}

// ssaProofSource has the changes that no conformance case gives.
const ssaProofSource = `import "std/process";
@noinline function f(x: u32, a: i32[]): u32 {
  let t: u32 = (x >> 7u32) | (x << 25u32);
  let s = 0;
  for i in 0..a.len() { s = s + a[i] * 8 + 0; }
  t ^ (s as u32)
}
@noinline function g(x: u32): f64 { (x & 255u32) as f64 }
@noinline function wide(a: u64, b: u64): u64 { (b * 977u64) ^ __mulhi_u64(b, 977u64) ^ a }
@noinline function choose(x: u64, y: u64, c: u64): u64 {
  let m = 0u64 - (c & 1u64);
  x ^ ((x ^ y) & m)
}
@noinline function carry(a: u64, b: u64, c: u64, d: u64): u64 {
  let l = a + c;
  let k = ((a & c) | ((a | c) & (0xffffffffffffffffu64 ^ l))) >> 63u64;
  (b + d + k) ^ l
}
@noinline function both(a: i32, b: i32): bool { a > 3 && b > 4 }
function blank(c: i32): bool { c == 32 || c == 9 || c == 10 || c == 13 || c == 12 }
@noinline function trimmed(xs: i32[]): i32 {
  let n = xs.len();
  while n > 0 && blank(xs[n - 1]) { n = n - 1; }
  n
}
@noinline function row(own g: i32[], w: i32, n: i32): i32 {
  let hits = 0;
  for i in 1..n {
    let r = i * w;
    for j in 0..w {
      if g[r - w + j] >= g[r + j - 1] { if i * w <= r { hits = hits + 1; } else { print("no"); } g = g.with(i * w + j, i); } else { g = g.with(i * w + j, j); }
    }
  }
  g[w] + hits
}
struct P { a: i32, b: i32[] }
@noinline function field(p: P, k: i32): i32 {
  let n = p.a;
  if k > 1 { print("k"); if p.a == n { return 3; } print("z"); }
  if p.b.len() != p.b.len() { return 8; }
  n
}
@noinline function flags(x: i32): bool { let a = x >= 0; let b = x < 10; a && b }
@noinline function twice(x: f64): f64 { x * 2.0 }
@noinline function twice_or(x: f64, y: f64): f64 { if x < y { y * 2.0 } else { x } }
@noinline function lanes_twice(v: f32x4): f32x4 { v * __f32x4_splat(2f32) }
@noinline function first(v: f32x4): f32x4 { let a = __f32x4_zip_lo(v, v); __f32x4_zip_lo(a, a) }
@noinline function even(v: f32x4): f32x4 {
  __f32x4_zip_lo(__f32x4_splat(0f32), __f32x4_zip_lo(__f32x4_zip_lo(v, v), __f32x4_zip_hi(v, v)))
}
@noinline function odd(v: f32x4): f32x4 {
  __f32x4_zip_lo(__f32x4_zip_hi(__f32x4_zip_lo(v, v), __f32x4_zip_hi(v, v)), __f32x4_splat(0f32))
}
function main(): i32 {
  let n = process.arguments().len();
  let v = __f32x4_splat(n as f32);
  let m = n as u64;
  let t = wide(m, m) ^ choose(m, 3u64, m) ^ carry(m, m, m, m);
  (f(n as u32, [1, 2, n]) & 127u32) as i32 + g(n as u32) as i32 + (t & 1u64) as i32 + trimmed([n, 32, 9])
    + row([n, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12], n + 3, 4) + field(P { a: n, b: [n] }, n) + if flags(n) { 1 } else { 0 } + if both(n, n) { 1 } else { 0 }
    + (__f32x4_lane(lanes_twice(first(v)), 1) + __f32x4_lane(even(v), 1) + __f32x4_lane(odd(v), 0)) as i32 + twice_or(twice(n as f64), 3.0) as i32
}
`

// ssaProofLimit is the largest graph, in instructions, that the test proves.
const ssaProofLimit = 2500

// Z3 proves that each validated pass of the machine SSA keeps what a function
// does, and the prover refuses a fault in the graph after the pass.
func TestSelfHostSSAPassesProved(t *testing.T) {
	provePasses(t, tv.SSAProvedPasses, ssaProofStride, append([]string{writeProofSource(t, ssaProofSource)}, ssaProofPrograms...), e2eharness.SSAChanges)
}

// semProofSource has the changes that few conformance cases give.
const semProofSource = `import "std/process";
struct P { a: i32, b: i32, rest: i32[] }
@noinline function shown(p: P): i32 { p.a + p.rest.len() }
@noinline function twice(p: P, xs: i32[], i: i32): i32 {
  let a = p.a + xs[i];
  if i > 2 { print("more"); return a * (p.a + xs[i]); }
  let q = P { ...p, a: a };
  if a > 3 { return shown(q); }
  p.b + xs[i]
}
@noinline function total(xs: i32[], p: P): i32 {
  let s = 0;
  for x in xs { if x > p.a { s = s + x * p.b; } else { s = s - p.b; } }
  s
}
function main(): i32 {
  let n = process.arguments().len();
  let p = P { a: n, b: 2, rest: [n, 4] };
  twice(p, [n, 5, 6, 7], n) + total([n, 2, 3], p)
}
`

// Z3 proves the same of each validated semantic pass.
func TestSelfHostSemPassesProved(t *testing.T) {
	provePasses(t, tv.SemProvedPasses, semProofStride, append([]string{writeProofSource(t, semProofSource)}, ssaProofPrograms...), e2eharness.SemChanges)
}

func writeProofSource(t *testing.T, source string) string {
	file := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(file, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	return file
}

// provePasses proves the changes of `passes` to a sample of the conformance
// cases and to `programs`.
func provePasses(t *testing.T, passes []string, stride int, programs []string, changesOf func(*testing.T, string, []string) []tv.SSAChange) {
	tv.Z3(t)
	cli := buildSelfHostCLI(t)
	cases, err := filepath.Glob(e2eharness.RepoPath("conformance/cases/*/expected.stdout"))
	if err != nil || len(cases) < 1000 {
		t.Fatalf("%d conformance cases, %v", len(cases), err)
	}
	var files []string
	for i := 0; i < len(cases); i += stride {
		files = append(files, filepath.Join(filepath.Dir(cases[i]), "main.fern"))
	}
	for _, p := range programs {
		if !filepath.IsAbs(p) {
			p = e2eharness.RepoPath(p)
		}
		files = append(files, p)
	}
	var changes []tv.SSAChange
	for _, c := range changesOf(t, cli.bin, files) {
		if c.Size() <= ssaProofLimit {
			changes = append(changes, c)
		}
	}
	proved := e2eharness.ProveSSAChanges(t, changes)
	for _, p := range passes {
		if proved[p] == 0 {
			t.Errorf("no change of %s is proved, so the test shows nothing of it", p)
		}
	}
	if !t.Failed() {
		refuseSSAFaults(t, passes, changes)
	}
}

// ssaFaults is the count of the faults in the graphs of one pass.
const ssaFaults = 4

// ssaFaultLimit is the largest graph, in instructions, that gets a fault.
const ssaFaultLimit = 500

func refuseSSAFaults(t *testing.T, passes []string, changes []tv.SSAChange) {
	start := time.Now()
	// A refusal in a large function is slow.
	changes = slices.DeleteFunc(slices.Clone(changes), func(c tv.SSAChange) bool { return c.Size() > ssaFaultLimit })
	slices.SortStableFunc(changes, func(x, y tv.SSAChange) int { return x.Size() - y.Size() })
	var planted []tv.SSAChange
	var what []string
	count := map[string]int{}
	for n := range ssaFaults {
		for _, c := range changes {
			if count[c.Pass] >= ssaFaults {
				continue
			}
			if bad, fault, ok := c.WithFault(3*n + count[c.Pass]); ok {
				planted = append(planted, bad)
				what = append(what, fault)
				count[c.Pass]++
			}
		}
	}
	outcomes, err := tv.ProveSSAAll(tv.Z3(t), planted)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d faults in %v", len(planted), time.Since(start).Round(time.Second))
	refused := map[string]int{}
	for i, o := range outcomes {
		if o.Outside != "" {
			count[planted[i].Pass]--
		} else if o.Proved {
			t.Logf("no effect: pass %s, function %s, %s", planted[i].Pass, planted[i].Before.Name, what[i])
		} else {
			refused[planted[i].Pass]++
		}
	}
	for _, p := range passes {
		if refused[p] == 0 || 2*refused[p] < count[p] {
			t.Errorf("%s: the prover refused %d of %d faults", p, refused[p], count[p])
		}
	}
}
