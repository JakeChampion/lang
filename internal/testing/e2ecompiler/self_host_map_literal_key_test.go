package e2ecompiler

import "testing"

// The type of a map literal comes from its own entries and its place, not
// from the annotation of the binding that a call around it gives a value to.
func TestSelfHostMapLiteralKeyComesFromItsPlace(t *testing.T) {
	selfHostRunOnEveryTarget(t, `import "core/map";

function join(m: Map[string, i32], n: Map[i32, i32]): Map[string, i32] {
  return m.insert("n", n.len() + n.get_or(3, 0));
}

function named(n: Map[i32, string]): Map[string, string] {
  return Map { "first": n.get_or(1, "none") };
}

function size(m: Map[string, i32]): i32 {
  return m.len();
}

function key(): i32 {
  return 3;
}

function main(): i32 {
  let a: Map[string, i32] = join(Map { "x": 1 }, Map { 1: 2, 3: 4 });
  if (a.len() != 2 || a.get_or("n", 0) != 6) { return 1; }
  let b: Map[string, string] = named(Map { 1: "one", 2: "two" });
  if (b.get_or("first", "") != "one") { return 2; }
  let c: Map[i32, i32] = Map { 1: size(Map { "q": 1, "r": 2 }), key(): 5 };
  if (c.get_or(1, 0) != 2 || c.get_or(3, 0) != 5) { return 3; }
  let d = Map { key(): 7, key() + 1: 8 };
  if (d.get_or(4, 0) != 8) { return 4; }
  let e: Map[u64, i32] = Map { 1u64: 9 };
  if (e.get_or(1u64, 0) != 9) { return 5; }
  let ks: i32[] = Map { 7: 1 }.keys();
  if (ks[0] != 7) { return 6; }
  return 0;
}
`)
}
