package e2ecompiler

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
	"github.com/jakechampion/lang/internal/testing/tv"
)

// One conformance case of this number gives its programs to the prover.
const ssaProofStride = 48

// ssaProofPrograms have the changes that few conformance cases give.
var ssaProofPrograms = []string{
	"examples/pigz/pigz.fern",
	"conformance/cases/string_methods/main.fern",
}

// ssaProofSource has a rotate and a conversion of an unsigned number to a float.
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
function main(): i32 {
  let n = process.arguments().len();
  let m = n as u64;
  let t = wide(m, m) ^ choose(m, 3u64, m) ^ carry(m, m, m, m);
  (f(n as u32, [1, 2, n]) & 127u32) as i32 + (if both(n, n) { 1 } else { 0 }) + g(n as u32) as i32 + (t & 1u64) as i32
}
`

// ssaProofLimit is the largest graph, in instructions, that the test proves.
const ssaProofLimit = 2500

// Z3 proves that each local pass of the machine SSA keeps what a function
// does, and the prover refuses a fault in the graph after the pass.
func TestSelfHostLocalSSAPassesProved(t *testing.T) {
	tv.Z3(t)
	cli := buildSelfHostCLI(t)
	cases, err := filepath.Glob(e2eharness.RepoPath("conformance/cases/*/expected.stdout"))
	if err != nil || len(cases) < 1000 {
		t.Fatalf("%d conformance cases, %v", len(cases), err)
	}
	var files []string
	for i := 0; i < len(cases); i += ssaProofStride {
		files = append(files, filepath.Join(filepath.Dir(cases[i]), "main.fern"))
	}
	for _, p := range ssaProofPrograms {
		files = append(files, e2eharness.RepoPath(p))
	}
	small := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(small, []byte(ssaProofSource), 0o644); err != nil {
		t.Fatal(err)
	}
	files = append(files, small)
	var changes []tv.SSAChange
	for _, c := range e2eharness.SSAChanges(t, cli.bin, files) {
		if c.Size() <= ssaProofLimit {
			changes = append(changes, c)
		}
	}
	proved := e2eharness.ProveSSAChanges(t, changes)
	for _, p := range tv.SSALocalPasses {
		if proved[p] == 0 {
			t.Errorf("no change of %s is proved, so the test shows nothing of it", p)
		}
	}
	if !t.Failed() {
		refuseSSAFaults(t, changes)
	}
}

// ssaFaults is the count of the faults in the graphs of one pass.
const ssaFaults = 4

func refuseSSAFaults(t *testing.T, changes []tv.SSAChange) {
	start := time.Now()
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
	for _, p := range tv.SSALocalPasses {
		if refused[p] == 0 || 2*refused[p] < count[p] {
			t.Errorf("%s: the prover refused %d of %d faults", p, refused[p], count[p])
		}
	}
}
