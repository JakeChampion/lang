package e2ecompiler

import "testing"

const cellTakeCallProg = `struct Ix { names: i32[], next: i32[] }
enum Tree { Leaf, Node(i32[], i32) }

@noinline function call(f: (i32) => i32): i32 { f(3) }
@noinline function grow(own ix: Ix, v: i32): Ix { Ix { names: ix.names.append(v), next: ix.next.append(v) } }
@noinline function push(own xs: i32[], v: i32): i32[] { xs.append(v) }
@noinline function pair(own p: (i32[], i32), v: i32): (i32[], i32) { let (xs, n) = p; (xs.append(v), n + v) }
@noinline function tree(own t: Tree, v: i32): Tree { match t { Leaf => Node([v], v), Node(xs, n) => Node(xs.append(v), n + v) } }
@noinline function seen_by(ix: Ix, f: (i32) => i32): Ix { let n = f(0); Ix { names: ix.names.append(n), next: ix.next } }

// The caller gives each field of an Index as an argument of its own.
struct Index { names: string[], head: i32[], next: i32[] }
function indexed(own ix: Index, name: string): Index {
  let t = 0;
  while t < ix.next.len() && ix.next[t] >= 0 { t += 1; }
  Index { names: ix.names.append(name), head: ix.head, next: ix.next.append(-1) }
}

struct Peek { f: (i32) => i32 }
@noinline function peeked(ix: Ix, p: Peek): Ix { let g = p.f; let n = g(0); Ix { names: ix.names.append(n), next: ix.next } }

function size(t: Tree): i32 { match t { Leaf => 0, Node(xs, n) => xs.len() * 1000 + n } }

function report(name: string, before: i32, result: i32): () {
  let copies = __arr_push_shared_count() - before;
  print(f"{name}: {result}, {copies} copies");
}

function main(): i32 {
  let r0 = __arr_push_shared_count();
  let rec = Ix { names: [], next: [] };
  for i in 0..20 { if call((x: i32): i32 => x + rec.names.len()) > 0 { rec = grow(rec, i); } }
  report("record", r0, rec.names.len() + rec.next[19]);

  let a0 = __arr_push_shared_count();
  let arr: i32[] = [];
  for i in 0..20 { if call((x: i32): i32 => x + arr.len()) > 0 { arr = push(arr, i); } }
  report("array", a0, arr.len() + arr[19]);

  let p0 = __arr_push_shared_count();
  let tup: (i32[], i32) = ([], 0);
  for i in 0..20 { if call((x: i32): i32 => x + tup.1) > 0 { tup = pair(tup, i); } }
  report("tuple", p0, tup.0.len() + tup.1);

  let t0 = __arr_push_shared_count();
  let node = Leaf;
  for i in 0..20 { if call((x: i32): i32 => x + size(node)) > 0 { node = tree(node, i); } }
  report("enum", t0, size(node));

  // The branch puts the read of the cell in an earlier block than the call.
  let b0 = __arr_push_shared_count();
  let far = Ix { names: [], next: [] };
  for i in 0..20 { if call((x: i32): i32 => x + far.names.len()) > 0 { far = grow(far, if i % 3 == 0 { i } else { 7 }); } }
  report("branch", b0, far.names.len() + far.next[18]);

  let f0 = __arr_push_shared_count();
  let ix = Index { names: [], head: [], next: [] };
  for i in 0..20 { if call((x: i32): i32 => x + ix.names.len()) > 0 { ix = indexed(ix, i.to_string()); } }
  report("fields", f0, ix.names.len());

  // The callee reads the cell, so the cell keeps its value during the call.
  let live = Ix { names: [], next: [] };
  for i in 0..4 { live = seen_by(live, (x: i32): i32 => x + live.names.len()); }
  print(f"{live.names[0]} {live.names[1]} {live.names[2]} {live.names[3]}");
  let held = Ix { names: [], next: [] };
  let peek = Peek { f: (x: i32): i32 => x + held.names.len() };
  for i in 0..4 { held = peeked(held, peek); }
  print(f"{held.names[0]} {held.names[1]} {held.names[2]} {held.names[3]}");

  // An argument reads the cell after the read of the call.
  let w = Ix { names: [7], next: [] };
  let count = (v: i32): i32 => w.names.len() * 10 + v;
  for i in 0..3 { w = grow(w, count(i)); }
  print(f"{w.names[0]} {w.names[1]} {w.names[2]} {w.names[3]}");
  0
}
`

// A call that owns a captured value takes it from its cell, so the callee grows
// it in place. A callee that can read the cell leaves the value there.
func TestSelfHostOwnCallTakesACapturedValue(t *testing.T) {
	checkCopyCounts(t, cellTakeCallProg, "record: 39, 0 copies\narray: 39, 0 copies\ntuple: 210, 0 copies\nenum: 20190, 0 copies\nbranch: 38, 0 copies\nfields: 20, 0 copies\n0 1 2 3\n0 1 2 3\n7 10 21 32\n")
}
