package e2e

import (
	"strings"
	"testing"
)

const classifiedTakeSrc = `import "std/i32";
import "std/string";

enum Tree { Leaf, Node(Tree, i32, Tree) }
enum Expr { Val(i32), Add(Expr, Expr), Neg(Expr) }
struct Pair { left: i32[], right: i32[], n: i32 }
struct Wide { a: i32[], b: i32[], c: i32[], d: i32[], n: i32 }
struct Chains { head: i32[], prev: i32[], hashval: i32[], val: i32, head2: i32[], prev2: i32[], hashval2: i32[], val2: i32, same: i32[] }

@noinline
function ins(t: Tree, x: i32): Tree {
  match (t) {
    Node(l, k, r) => {
      if (x < k) {
        return Node(ins(l, x), k, r);
      }
      if (x > k) {
        return Node(l, k, ins(r, x));
      }
      return Node(l, x, r);
    },
    Leaf => {
      return Node(Leaf, x, Leaf);
    }
  }
}

function sum(t: Tree): i32 {
  match (t) {
    Node(l, k, r) => {
      return sum(l) + k + sum(r);
    },
    Leaf => {
      return 0;
    }
  }
}

@noinline
function combine(a: Expr, b: Expr): Expr {
  match (a) {
    Val(x) => {
      match (b) {
        Val(y) => {
          return Val(x + y);
        },
        _ => {}
      }
    },
    _ => {}
  }
  return Add(a, b);
}

@noinline
function fold(e: Expr): Expr {
  match (e) {
    Add(a, b) => {
      return combine(fold(a), fold(b));
    },
    Neg(a) => {
      return Neg(fold(a));
    },
    Val(_) => {
      return e;
    }
  }
}

function build(n: i32): Expr {
  if (n == 0) {
    return Val(1);
  }
  return Add(build(n - 1), Neg(build(n - 1)));
}

function value(e: Expr): i32 {
  match (e) {
    Val(x) => {
      return x;
    },
    Add(a, b) => {
      return value(a) + value(b);
    },
    Neg(a) => {
      return 0 - value(a);
    }
  }
}

@noinline
function cat(own a: i32[], own b: i32[]): i32[] {
  let out: i32[] = a;
  for x in b {
    out = out.append(x);
  }
  return out;
}

@noinline
function joined(own p: Pair): i32[] {
  let l: i32[] = p.left;
  let r: i32[] = p.right;
  return cat(l, r).append(p.n);
}

@noinline
function first(own w: Wide): i32[] {
  let a: i32[] = w.a;
  return a.append(w.n);
}

function total(xs: i32[]): i32 {
  let s: i32 = 0;
  for x in xs {
    s = s + x;
  }
  return s;
}

// Takes three fields, loops, then takes four more and rebuilds the box: the
// death drops the three fields that the first run took.
@noinline
function update(own h: Chains, data: u8[], pos: i32): Chains {
  let hpos: i32 = pos & 15;
  let val: i32 = (h.val << 2 ^ data[pos] as i32) & 63;
  let head: i32[] = h.head;
  let prev: i32[] = h.prev;
  let hashval: i32[] = h.hashval.with(hpos, val);
  let hv: i32 = head[val];
  prev = prev.with(hpos, if (hv != -1 && hashval[hv & 15] == val) { hv } else { hpos });
  head = head.with(val, hpos);
  let same: i32[] = h.same;
  let amount: i32 = 0;
  let before: i32 = same[pos - 1 & 15];
  if (before > 1) {
    amount = before - 1;
  }
  let first: u8 = data[pos];
  while (pos + amount + 1 < data.len() && first == data[pos + amount + 1]) {
    amount = amount + 1;
  }
  same = same.with(hpos, amount);
  let val2: i32 = amount & 63 ^ val;
  let head2: i32[] = h.head2;
  let prev2: i32[] = h.prev2;
  let hashval2: i32[] = h.hashval2.with(hpos, val2);
  let hv2: i32 = head2[val2];
  prev2 = prev2.with(hpos, if (hv2 != -1 && hashval2[hv2 & 15] == val2) { hv2 } else { hpos });
  head2 = head2.with(val2, hpos);
  return Chains { head: head, prev: prev, hashval: hashval, val: val, head2: head2, prev2: prev2, hashval2: hashval2, val2: val2, same: same };
}

function filled(n: i32, v: i32): i32[] {
  let out: i32[] = [];
  while (out.len() < n) {
    out = out.append(v);
  }
  return out;
}

function chains_total(h: Chains): i32 {
  let s: i32 = h.val * 7 + h.val2;
  for i in 0..16 {
    s = s + h.prev[i] + h.hashval[i] + h.prev2[i] + h.hashval2[i] + h.same[i];
  }
  for i in 0..64 {
    s = s + h.head[i] + h.head2[i];
  }
  return s;
}

function chains(): i32 {
  let data: u8[] = [];
  for i in 0..40 {
    data = data.append((97 + i / 3 % 5) as u8);
  }
  let h: Chains = Chains { head: filled(64, -1), prev: filled(16, 0), hashval: filled(16, -1), val: 0, head2: filled(64, -1), prev2: filled(16, 0), hashval2: filled(16, -1), val2: 0, same: filled(16, 0) };
  for i in 1..40 {
    h = update(h, data, i);
  }
  let kept: Chains = h;
  let shared: Chains = update(h, data, 5);
  if (chains_total(kept) != 1682 || chains_total(shared) != 1493) {
    return 1;
  }
  return 0;
}

function main(): i32 {
  let t: Tree = Leaf;
  let kept: Tree[] = [];
  let i: i32 = 0;
  while (i < 200) {
    t = ins(t, (i * 37) % 211);
    if (i % 5 == 0) {
      kept = kept.append(t);
    }
    i = i + 1;
  }
  let bad: i32 = 0;
  if (sum(t) != 21010 || sum(kept[1]) != 555 || kept.len() != 40) {
    bad = bad + 1;
  }
  let e: Expr = build(6);
  let shared: Expr = e;
  if (value(fold(e)) != value(shared) || value(fold(build(5))) != 0) {
    bad = bad + 2;
  }
  let p: Pair = Pair { left: [1, 2], right: [3], n: 4 };
  let q: Pair = p;
  if (total(joined(p)) != 10 || total(joined(Pair { left: [5], right: [6, 7], n: 8 })) != 26 || total(q.left) != 3) {
    bad = bad + 4;
  }
  let w: Wide = Wide { a: [1], b: [2], c: [3], d: [4], n: 5 };
  let w2: Wide = w;
  if (total(first(w)) != 6 || total(first(Wide { a: [10], b: [20], c: [30], d: [40], n: 50 })) != 60 || total(w2.d) != 4) {
    bad = bad + 8;
  }
  if (chains() != 0) {
    bad = bad + 16;
  }
  return bad;
}
`

func TestInterpClassifiedTakeValues(t *testing.T) {
	if got := runInterpExit(t, classifiedTakeSrc); got != 0 {
		t.Errorf("got %d, want 0", got)
	}
}

func checkClassifiedTake(t *testing.T, run censusRun) {
	t.Helper()
	stdout, stderr, exit := run(t, classifiedTakeSrc)
	if exit != 0 || stdout != "" && stdout != "0\n" {
		t.Fatalf("exit %d, stdout %q, want 0 (bits 1..16 name the shape that came back wrong); stderr: %s", exit, stdout, stderr)
	}
	if strings.Contains(stderr, "fern-sanitizer:") {
		t.Errorf("sanitizer report:\n%s", stderr)
	}
	allocs, frees, live := parseLeakCheckLine(t, stderr)
	if allocs == 0 || allocs != frees || live != 0 {
		t.Errorf("census: allocs=%d frees=%d live_bytes=%d, want balanced / 0", allocs, frees, live)
	}
}

func TestX86_64ClassifiedTakeSanitized(t *testing.T) {
	checkClassifiedTake(t, runSanitizeX86_64)
}

func TestArm64ClassifiedTakeSanitized(t *testing.T) {
	checkClassifiedTake(t, runSanitizeArm64)
}

func TestWASMClassifiedTakeSanitized(t *testing.T) {
	checkClassifiedTake(t, func(t *testing.T, src string) (string, string, int) {
		return runLeakCheckWasm(t, src, true)
	})
}
