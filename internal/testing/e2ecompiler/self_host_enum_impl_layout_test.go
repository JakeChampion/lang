package e2ecompiler

import (
	"strings"
	"testing"
)

// Each variant of the enum carries one struct, and the struct is in the box
// of the enum. A trait implementation does not change that layout while no
// `dyn` type of the program names the trait (#21002). Thus each program
// makes as many blocks as the program that has no implementation.
func TestSelfHostEnumWithImplKeepsItsLayout(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			blocks := func(name, source string) int64 {
				stderr, code := cli.exitOf(t, source, target, "FERN_LEAKCHECK=1", "FERN_STRICT_IR=1")
				if code != 0 {
					t.Fatalf("%s: exit %d, want 0\n%s", name, code, stderr)
				}
				return allocsFromLeakcheck(t, name, stderr)
			}
			derive := "@derive(cmp.Eq)\n"
			derived := strings.NewReplacer("enum E", derive+"enum E", "struct B", derive+"struct B", "struct L", derive+"struct L").Replace(enumImplLayoutTree)
			plain := blocks("plain", enumImplLayoutTree+enumImplLayoutPlainMain)
			for _, tc := range []struct{ name, source string }{
				{"derive", "import \"core/cmp\";\n\n" + derived + enumImplLayoutPlainMain},
				{"impl", enumImplLayoutTree + enumImplLayoutImplMain},
				{"dyn of a different trait", enumImplLayoutTree + enumImplLayoutOtherDynMain},
			} {
				if got := blocks(tc.name, tc.source); got != plain {
					t.Errorf("%s: %d blocks, want the %d of the program with no implementation", tc.name, got, plain)
				}
			}
		})
	}
}

const enumImplLayoutTree = `enum E { Bin(B), Leaf(L) }

struct B { op: string, left: E, right: E, line: i32 }

struct L { name: string, line: i32 }

function build(d: i32, s: string): E {
  if (d == 0) {
    return Leaf(L { name: s, line: d });
  }
  return Bin(B { op: s, left: build(d - 1, s), right: build(d - 1, s), line: d });
}

function count(e: E): i32 {
  return match (e) {
    Bin(b) => count(b.left) + count(b.right) + b.line,
    Leaf(l) => l.line + l.name.len(),
  };
}
`

const enumImplLayoutPlainMain = `
import "std/process";

function main(): i32 {
  let t = build(6 + process.arguments().len(), "x");
  return if (count(t) > 0) { 0 } else { 1 };
}
`

const enumImplLayoutImplMain = `
import "std/process";

trait Sized { function (s: Self) size(): i32; }

impl Sized for E {
  function (e: Self) size(): i32 { return count(e); }
}

function size_of[T: Sized](x: T): i32 { return x.size(); }

function main(): i32 {
  let t = build(6 + process.arguments().len(), "x");
  return if (size_of(t) > 0 && t.size() == count(t)) { 0 } else { 1 };
}
`

const enumImplLayoutOtherDynMain = `
import "std/process";

trait Sized { function (s: Self) size(): i32; }

trait Named { function (s: Self) name(): i32; }

impl Sized for E {
  function (e: Self) size(): i32 { return count(e); }
}

struct Unit { n: i32 }

impl Named for Unit {
  function (u: Self) name(): i32 { return u.n; }
}

@noinline function named(d: dyn Named): i32 { return d.name(); }

function main(): i32 {
  let t = build(6 + process.arguments().len(), "x");
  return if (t.size() > 0 && named(Unit { n: 0 }) == 0) { 0 } else { 1 };
}
`

// The enum has a `drop`, and one payload stays in use after the enum value.
// The enum keeps a box of its own, thus its `drop` runs one time.
func TestSelfHostDropOfEnumWhosePayloadOutlivesIt(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOf(t, enumDropPayloadMain, target, "FERN_LEAKCHECK=1", "FERN_STRICT_IR=1")
			if code != 0 {
				t.Errorf("exit %d, want 0\n%s", code, stderr)
			}
			if n := strings.Count(stderr, "drop rect r1m1"); n != 1 {
				t.Errorf("the drop ran %d times, want 1\n%s", n, stderr)
			}
			if !strings.Contains(stderr, "live_bytes=0") {
				t.Errorf("%q, want every block freed", stderr)
			}
		})
	}
}

const enumDropPayloadMain = `import "core/mem";

struct Sq { name: string }

struct Rc { name: string, more: string }

enum Fig { Square(Sq), Rect(Rc) }

impl mem.Drop for Fig {
  function (f: Self) drop(): () {
    match (f) {
      Square(s) => eprint("drop square " + s.name + "\n"),
      Rect(r) => eprint("drop rect " + r.name + r.more + "\n"),
    }
  }
}

@noinline function make(n: string, k: i32): Fig {
  if (k == 0) {
    return Square(Sq { name: "s" + n });
  }
  return Rect(Rc { name: "r" + n, more: "m" + n });
}

@noinline function payload(f: Fig): Rc {
  return match (f) {
    Square(s) => Rc { name: s.name, more: "" },
    Rect(r) => r,
  };
}

@noinline function kept(n: string): Rc[] {
  let f = make(n, 1);
  return [payload(f), payload(f)];
}

function main(): i32 {
  let rs = kept("1");
  return if (rs[0].name == "r1" && rs[1].more == "m1") { 0 } else { 1 };
}
`
