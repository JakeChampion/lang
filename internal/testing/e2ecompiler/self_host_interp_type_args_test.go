package e2ecompiler

import (
	"os"
	"path/filepath"
	"testing"
)

// A struct literal with written type arguments, a method on a generic
// receiver, a field of a generic struct and a call with written type
// arguments read their parsed type from the table of the module. The
// literal in swap has type arguments that are the type parameters of the
// method, and the types of q, t and v are spellings that no declaration
// writes. Two generic receivers declare left, so a method result picks the
// declaration whose receiver matches. A method call on the result of
// wrap[u8] and a match on the result of boxed[u8] read the substituted result
// type from the table. nest gives a result deeper than its receiver, so the
// derivation at load must stop, and n5 is five steps from a written spelling.
// n7 nests deeper than each written spelling, so its type comes from the walk
// of the locals at load.
const interpTypeArgsProg = `struct Pair[A, B] { first: A, second: B }
enum Boxed[T] { Full { v: T }, Empty }

function boxed[T](x: T): Boxed[T] {
  return Boxed.Full { v: x };
}

function (p: Pair[A, B]) swap(): Pair[B, A] {
  return Pair[B, A] { first: p.second, second: p.first };
}

function (p: Pair[A, B]) left(): A {
  return p.first;
}

struct Box[T] { item: T }

function (b: Box[T]) left(): T {
  return b.item;
}

function (b: Box[T]) nest(): Box[Box[T]] {
  return Box[Box[T]] { item: b };
}

function pick[T](a: T, b: T): T {
  return a;
}

function wrap[T](x: T): Pair[T, T[]] {
  return Pair[T, T[]] { first: x, second: [x, x] };
}

function deep[T](x: T): Pair[Pair[T, i64], T[][]] {
  return Pair[Pair[T, i64], T[][]] { first: Pair[T, i64] { first: x, second: 1i64 }, second: [[x]] };
}

function (p: Pair[A, B]) twice(): Pair[A, B][] {
  return [p, p];
}

function main(): i32 {
  let sum = 0i64;
  for i in 0..5 {
    let p = Pair[i32, i64] { first: i, second: 2i64 };
    let q = p.swap();
    sum += q.first + p.second + pick[i64](q.first, 9i64);
    sum += (p.left() + q.second + pick[i32](1, 2)) as i64;
    let w = wrap[u8](200u8);
    sum += (w.first + w.second[1]) as i64 + w.second.len() as i64;
    let nested = Pair[Pair[i32, i64], string] { first: p, second: "n" };
    sum += nested.first.second + nested.second.len() as i64;
  }
  print("sum " + sum.to_string());
  let u = wrap[u8](250u8);
  print("wrap " + (u.first + u.second[0]).to_string());
  let d = deep[u8](240u8);
  print("deep " + (d.first.first + d.second[0][0]).to_string());
  let ps = Pair[u8, u8] { first: 130u8, second: 140u8 }.twice();
  print("twice " + (ps[1].first + ps[0].second).to_string());
  let s = Pair[i64, u8] { first: 5i64, second: 200u8 };
  let t = s.swap();
  let v = t.swap().swap();
  print("chain " + (t.left() + v.left() + v.swap().second).to_string());
  let bx = Box[u8] { item: 250u8 };
  let pr = Pair[u8, i64] { first: 251u8, second: 0i64 };
  let sw = pr.swap();
  print("methods " + (bx.left() + 10u8).to_string() + " " + (pr.left() + 10u8).to_string() + " " + (sw.swap().left() + 10u8).to_string());
  print("left " + (wrap[u8](200u8).left() + 100u8).to_string());
  let n1 = Box[u8] { item: 250u8 }.nest();
  let n2 = n1.nest();
  let n3 = n2.nest();
  let n4 = n3.nest();
  let n5 = n4.nest();
  let deepest: Box[Box[Box[Box[Box[i64]]]]] = Box[i64] { item: 7i64 }.nest().nest().nest().nest();
  let n6 = n5.nest();
  let n7 = n6.nest();
  print("nest " + (n5.item.item.item.item.item.left() + 10u8).to_string() + " " + deepest.item.item.item.item.left().to_string() + " " + (n7.item.item.item.item.item.item.item.left() + 20u8).to_string());
  match (boxed[u8](210u8)) {
    Boxed.Full { v } => { print("boxed " + (v + 50u8).to_string()); },
    Boxed.Empty => {}
  }
  return 0;
}
`

func TestSelfHostInterpTypeArgs(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(interpTypeArgsProg), 0o644); err != nil {
		t.Fatal(err)
	}
	native, err := runX86_64Bin(cli.runner, cli.x86Binary(t, src)).Output()
	if err != nil {
		t.Fatalf("x86-64: %v", err)
	}
	const want = "sum 800\nwrap 244\ndeep 224\ntwice 14\nchain 88\nmethods 4 5 5\nleft 44\nnest 4 7 14\nboxed 4\n"
	if string(native) != want {
		t.Fatalf("x86-64 output:\n%s\nwant:\n%s", native, want)
	}
	out, err := runX86_64Bin(cli.runner, cli.bin, "-interp", src, cli.stdlib).CombinedOutput()
	if err != nil {
		t.Fatalf("interp: %v\n%s", err, out)
	}
	if string(out) != want {
		t.Fatalf("interp output:\n%s\nwant:\n%s", out, want)
	}
}
