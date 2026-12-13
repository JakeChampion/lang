package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A loop carries a record with counted fields from an owned parameter and
// writes one of its arrays. The loop carries the fields, not the box: the
// entry takes the box apart once, the array gets its one check before the
// loop, and the exit puts the fields back into the same box. So the inner
// loop tests no count, and a sole record makes no allocation. A shared record
// and a shared array are copied, not written. A loop that gives the record
// whole to a call keeps the box. So does a loop with many exits, because each
// exit would release each field of the split record.
func TestSelfHostCarriedCountedRecord(t *testing.T) {
	cli := buildSelfHostCLI(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(src, []byte(carriedCountedRecordMain), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOfFile(t, src, target, nil, "FERN_LEAKCHECK=1", "FERN_STRICT_IR=1")
			if code != 0 {
				t.Errorf("exit %d, want 0 (1: a wrong value, 2: a shared value was written, 3: a sole record made a box)\n%s", code, stderr)
			}
			if !strings.Contains(stderr, "live_bytes=0") {
				t.Errorf("%q, want every block freed", stderr)
			}
		})
	}
	asm, err := os.ReadFile(cli.emit(t, src, "x86-64-linux"))
	if err != nil {
		t.Fatal(err)
	}
	for _, fn := range []string{"fill", "edge"} {
		body := condBranchBody(t, string(asm), fn)
		loop, ok := innerLoopOf(body)
		if !ok {
			t.Errorf("%s has no inner loop with an element store:\n%s", fn, body)
			continue
		}
		if strings.Contains(loop, "_uq") {
			t.Errorf("the inner loop of %s tests a count:\n%s", fn, loop)
		}
	}
	if loop, ok := innerLoopOf(condBranchBody(t, string(asm), "seen")); !ok || !strings.Contains(loop, "_uq") {
		t.Errorf("the inner loop of seen gives the record to total, so it must keep the box and test its count:\n%s", loop)
	}
	if body := condBranchBody(t, string(asm), "guarded"); strings.Count(body, "call __fn___fern_box_dec") > 4 {
		t.Errorf("the loop of guarded has four exits, so it must keep the record whole and not release each field at each exit:\n%s", body)
	}
}

// carriedRecordStore is the element store of an inner loop: an i32 or a
// pointer at an index.
var carriedRecordStore = regexp.MustCompile(`mov[lq] %\w+, 8\(%r\w+,%r\w+,[48]\)`)

var backJump = regexp.MustCompile(`(?m)^\s+j\w+ (\.L\w+)$`)

// innerLoopOf gives the text from the head of the loop that holds the first
// element store to the jump back to that head.
func innerLoopOf(body string) (string, bool) {
	at := carriedRecordStore.FindStringIndex(body)
	if at == nil {
		return "", false
	}
	for _, m := range backJump.FindAllStringSubmatchIndex(body[at[1]:], -1) {
		label := body[at[1]+m[2] : at[1]+m[3]]
		head := strings.Index(body, label+":\n")
		if head >= 0 && head < at[0] {
			return body[head : at[1]+m[1]], true
		}
	}
	return "", false
}

const carriedCountedRecordMain = `import "std/bench";

struct Grid { a: i32[], b: i32[], c: i32[], d: i32[], e: i32[], n: i32 }
struct Pass { g: Grid, changed: boolean }
struct Names { all: string[], tag: string, count: i32 }

@noinline function fill(own g: Grid, from: i32, to: i32, add: i32): Grid {
  for k in from..to {
    g = Grid { ...g, a: g.a.with(k, k * 3 + add) };
  }
  return g;
}

@noinline function edge(own g: Grid, from: i32, to: i32): Pass {
  let changed = false;
  for k in from..to {
    let v = g.b[0] + k;
    if (g.a[k] != v) {
      changed = true;
      g = Grid { ...g, a: g.a.with(k, v) };
    }
  }
  return Pass { g: g, changed: changed };
}

@noinline function rename(own s: Names, n: i32): Names {
  for k in 0..n {
    s = Names { ...s, all: s.all.with(k, s.tag) };
  }
  return Names { ...s, count: s.count + n };
}

@noinline function total(g: Grid): i32 {
  return g.a[0] + g.n;
}

@noinline function seen(own g: Grid, n: i32): Grid {
  let t = 0;
  for k in 0..n {
    t += total(g);
    g = Grid { ...g, a: g.a.with(k, t) };
  }
  return g;
}

@noinline function guarded(own g: Grid, n: i32): i32 {
  for k in 0..n {
    if (g.b[0] == k) {
      return -1;
    }
    if (g.c[0] == k) {
      return -2;
    }
    if (g.d[0] == k) {
      return -3;
    }
    g = Grid { ...g, a: g.a.with(k, k + 1) };
  }
  return g.a[0] + g.a[n - 1];
}

function grid(n: i32): Grid {
  return Grid { a: __alloc_i32(n), b: [1], c: [2], d: [3], e: [4], n: 5 };
}

function main(): i32 {
  let g = fill(grid(8), 0, 8, 5);
  if (g.a[0] != 5 || g.a[7] != 26) {
    return 1;
  }
  let kept = g;
  let h = fill(g, 2, 4, 100);
  if (kept.a[2] != 11 || kept.a[3] != 14 || h.a[2] != 106 || h.a[3] != 109 || h.a[4] != 17) {
    return 2;
  }
  let shared = grid(4);
  let arr = shared.a;
  let i = fill(shared, 0, 4, 5);
  if (arr[1] != 0 || i.a[1] != 8) {
    return 2;
  }
  let a0 = bench.alloc_count();
  let p = grid(100);
  let flips = 0;
  for r in 0..1000 {
    let x = edge(p, r % 98, r % 98 + 2);
    p = x.g;
    if (x.changed) {
      flips += 1;
    }
  }
  let made = bench.alloc_count() - a0;
  if (flips != 98 || p.a[7] != 8 || p.a[98] != 99 || p.a[99] != 0) {
    return 1;
  }
  if (made > 7i64) {
    print("allocs " + made.to_string() + "\n");
    return 3;
  }
  let s = Names { all: ["x", "y", "z"], tag: "t", count: 0 };
  let old = s.all;
  let named = rename(s, 2);
  if (named.all[0] != "t" || named.all[2] != "z" || named.count != 2 || old[0] != "x") {
    return 2;
  }
  let w = seen(grid(3), 3);
  if (w.a[0] != 5 || w.a[1] != 15 || w.a[2] != 25) {
    return 1;
  }
  let b2 = Grid { ...grid(8), b: [100] };
  let c3 = Grid { ...grid(8), b: [100], c: [200] };
  let far = Grid { ...grid(8), b: [100], c: [200], d: [300] };
  if (guarded(grid(8), 8) != -1 || guarded(b2, 8) != -2 || guarded(c3, 8) != -3 || guarded(grid(8), 1) != 2 || guarded(far, 8) != 9) {
    return 1;
  }
  print("ok\n");
  return 0;
}
`
