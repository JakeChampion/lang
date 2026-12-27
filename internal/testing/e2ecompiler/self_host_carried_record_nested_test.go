package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var leakCheckAllocs = regexp.MustCompile(`allocs=(\d+)`)

// A loop in a loop carries a record from an owned parameter, and each turn
// updates one array of the record. When the reads of the fields are split
// from the record, the phis of the two loops read only one another. The sweep
// drops them, so the array has one holder and the function does not copy it.
// The update after the loops then uses the box of the parameter again. Thus a
// call makes no allocation: the count for 1000 calls is the growth of the two
// arrays and the values of main.
func TestSelfHostCarriedRecordNestedLoops(t *testing.T) {
	cli := buildSelfHostCLI(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(src, []byte(carriedRecordNestedMain), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOfFile(t, src, target, nil, "FERN_LEAKCHECK=1", "FERN_STRICT_IR=1")
			if code != 0 {
				t.Errorf("exit %d, want 0 (1: a wrong value)\n%s", code, stderr)
			}
			if !strings.Contains(stderr, "live_bytes=0") {
				t.Errorf("%q, want every block freed", stderr)
			}
			m := leakCheckAllocs.FindStringSubmatch(stderr)
			if m == nil {
				t.Fatalf("%q has no count of allocations", stderr)
			}
			if n, _ := strconv.Atoi(m[1]); n > 100 {
				t.Errorf("%d allocations for 1000 calls, want none for each call", n)
			}
		})
	}
}

const carriedRecordNestedMain = `struct P { out: u64[], heads: i32[], names: string[], parts: u64[], cuts: i32[] }

function put(own p: P, w: u64): P {
  return P { ...p, out: p.out.append(w) };
}

// Each entry of cuts starts a range of parts. The ranges go to out last to
// first, after one word that then gets the count of the words.
@noinline
function emit(own p: P): P {
  let head = p.out.len();
  p = put(p, 0u64);
  let k = p.cuts.len() - 1;
  while (k >= 0) {
    let last = if (k + 1 < p.cuts.len()) { p.cuts[k + 1] } else { p.parts.len() };
    let i = p.cuts[k];
    while (i < last) {
      let w = p.parts[i];
      p = put(p, w);
      i = i + 1;
    }
    k = k - 1;
  }
  let n = (p.out.len() - head) as u64;
  return P { ...p, out: p.out.with(head, n), heads: p.heads.append(head) };
}

function main(): i32 {
  let p = P { out: [], heads: [], names: ["a"], parts: [1u64, 2u64, 3u64], cuts: [0, 1] };
  for i in 0..1000 {
    p = emit(p);
  }
  if (p.out.len() != 4000 || p.heads.len() != 1000 || p.out[3996] != 4u64 || p.out[3997] != 2u64 || p.out[3999] != 1u64) {
    return 1;
  }
  return 0;
}
`
