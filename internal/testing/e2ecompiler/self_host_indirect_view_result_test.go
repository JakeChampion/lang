package e2ecompiler

import (
	"os"
	"path/filepath"
	"testing"
)

// Each view comes from a call that names no callee. The temporary that the
// view reads must live until the last read of the view.
const indirectViewResultSrc = `struct A { xs: string[] }

struct Holder { get: (A) => [string] }

struct Pair { head: [string], n: i32 }

trait Items {
  function (s: Self) items(): [string];
}

impl Items for A {
  function (s: Self) items(): [string] {
    return s.xs[0:1];
  }
}

function mka(n: i32): A {
  return A { xs: ["long string value on heap number " + n.to_string(), "b"] };
}

function items(a: A): [string] {
  return a.xs[0:1];
}

function first(a: A): Option[[string]] {
  if (a.xs.len() == 0) {
    return None;
  }
  return Some(a.xs[0:1]);
}

function pair(a: A): Pair {
  return Pair { head: a.xs[0:1], n: a.xs.len() };
}

function junk(n: i32): string[] {
  return ["zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz" + n.to_string(), "q"];
}

function through(f: (A) => [string], n: i32): string {
  let v = f(mka(n));
  let j = junk(n);
  return v[0] + j.len().to_string();
}

function hit(got: string, n: i32): i32 {
  if (got == "long string value on heap number " + n.to_string()) {
    return 1;
  }
  return 0;
}

function as_dyn(n: i32): dyn Items {
  return mka(n);
}

function main(): i32 {
  let f: (A) => [string] = items;
  let v = f(mka(1));
  let j1 = junk(1);
  let hits = hit(v[0], 1);

  hits += hit(through(items, 2), 22);

  let h = Holder { get: items };
  let w = h.get(mka(3));
  let j3 = junk(3);
  hits += hit(w[0], 3);

  let d = as_dyn(4).items();
  let j4 = junk(4);
  hits += hit(d[0], 4);

  let g: (A) => Option[[string]] = first;
  let o = g(mka(5));
  let j5 = junk(5);
  if let Some(s) = o {
    hits += hit(s[0], 5);
  }

  let p: (A) => Pair = pair;
  let q = p(mka(6));
  let j6 = junk(6);
  hits += hit(q.head[0], 6);

  let k = (a: A): [string] => a.xs[0:1];
  let x = k(mka(7));
  let j7 = junk(7);
  hits += hit(x[0], 7);
  return hits * 100 + j1.len() + j3.len() + j4.len() + j5.len() + j6.len() + j7.len();
}
`

func TestSelfHostIndirectCallViewResultKeepsItsSource(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "indirect_view_result.fern")
	if err := os.WriteFile(src, []byte(indirectViewResultSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := cli.x86Binary(t, src, "FERN_SANITIZE=1", "FERN_LEAKCHECK=1")
	stderr, exit := runWithStdin(t, cli.runner, bin, nil)
	if exit != 712%256 {
		t.Fatalf("exit=%d, want %d (stderr %q)", exit, 712%256, stderr)
	}
	assertBalancedCensus(t, stderr)
}
