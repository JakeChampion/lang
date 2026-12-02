package e2ecompiler

import (
	"os"
	"path/filepath"
	"testing"
)

// A local without a written type takes the result type of a generic call.
// The interpreter keeps that type for each closed list of type arguments
// that the module writes. The same written `T` inside a generic body binds
// to a different type in each frame, and a const type argument is never kept.
const interpGenericRetProg = `
struct Pair[A, B] { a: A, b: B }
struct Box[T] { v: T }
struct Buf[const N: i32] { bytes: u8[] }
function (b: Buf[N]) cap(): i32 { return N; }

function (p: Pair[A, B]) swap(): Pair[B, A] { return Pair[B, A] { a: p.b, b: p.a }; }

function wrap[T](x: T): Pair[T, i32] { return Pair[T, i32] { a: x, b: 1 }; }

function id[T](x: T): T { return x; }

function sized[const N: i32](): Buf[N] { return Buf { bytes: [] }; }

function inner[T](x: T): i32 {
  let w = wrap[T](x);
  let s = w.swap();
  return s.a;
}

function twice[T](x: T): T[] {
  let y = id[T](x);
  let out: T[] = [y, y];
  return out;
}

function main(): i32 {
  let w = wrap[i32](5);
  print(w.swap().b);
  let bx = wrap[Box[i32]](Box[i32] { v: 9 });
  print(bx.a.v + bx.b);
  print(inner[u8](7 as u8) + inner[string]("s"));
  let small = twice[u8](200 as u8);
  let words = twice[string]("ab");
  print(small[0] + small[1]);
  print(words[0] + words[1]);
  let b = sized[6]();
  let c = sized[8]();
  print(b.cap() + c.cap());
  let u = id[u8](250 as u8);
  let v = u + (10 as u8);
  print(v);
  return 0;
}
`

const interpGenericRetWant = "5\n10\n2\n144\nabab\n14\n4\n"

func TestSelfHostInterpGenericRet(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(interpGenericRetProg), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := runX86_64Bin(cli.runner, cli.bin, "-interp", src, cli.stdlib).CombinedOutput()
	if err != nil {
		t.Fatalf("interp: %v\n%s", err, out)
	}
	if string(out) != interpGenericRetWant {
		t.Fatalf("interp output:\n%s\nwant:\n%s", out, interpGenericRetWant)
	}
	native, err := runX86_64Bin(cli.runner, cli.x86Binary(t, src)).Output()
	if err != nil {
		t.Fatalf("x86-64: %v", err)
	}
	if string(native) != interpGenericRetWant {
		t.Fatalf("x86-64 output:\n%s\nwant:\n%s", native, interpGenericRetWant)
	}
}

// A local takes the result type of a generic method. The interpreter keeps
// that type for each method name and receiver type, so the second turn of the
// loop reads it. Two receivers with a method of the same name each keep
// their own result, and a u8 result must wrap.
const interpGenericMethodRetProg = `
struct Pair[A, B] { a: A, b: B }
struct Box[T] { v: T }

function (p: Pair[A, B]) swap(): Pair[B, A] { return Pair[B, A] { a: p.b, b: p.a }; }

function (p: Pair[A, B]) first(): A { return p.a; }

function (b: Box[T]) first(): T { return b.v; }

function main(): i32 {
  for i in 0..3 {
    let p = Pair[i32, u8] { a: 1000 + i, b: (250 + i) as u8 };
    let q = p.swap();
    let x = q.first();
    print(x + (10 as u8));
    let r = q.swap();
    let z = r.first();
    print(z + 10);
    let bx = Box[u8] { v: (254 + i) as u8 };
    let w = bx.first();
    print(w + (1 as u8));
    let bi = Box[i64] { v: 254 + i as i64 };
    let wi = bi.first();
    print(wi + 1);
  }
  return 0;
}
`

const interpGenericMethodRetWant = "4\n1010\n255\n255\n5\n1011\n0\n256\n6\n1012\n1\n257\n"

func TestSelfHostInterpGenericMethodRet(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(interpGenericMethodRetProg), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := runX86_64Bin(cli.runner, cli.bin, "-interp", src, cli.stdlib).CombinedOutput()
	if err != nil {
		t.Fatalf("interp: %v\n%s", err, out)
	}
	if string(out) != interpGenericMethodRetWant {
		t.Fatalf("interp output:\n%s\nwant:\n%s", out, interpGenericMethodRetWant)
	}
	native, err := runX86_64Bin(cli.runner, cli.x86Binary(t, src)).Output()
	if err != nil {
		t.Fatalf("x86-64: %v", err)
	}
	if string(native) != interpGenericMethodRetWant {
		t.Fatalf("x86-64 output:\n%s\nwant:\n%s", native, interpGenericMethodRetWant)
	}
}

// A generic body reads fields of generic structs and calls a method on a
// generic receiver on each turn of a loop. The interpreter keeps each field
// type and each parsed spelling of the frame for the whole run, so the second
// instantiation and the later turns read them. The kept spellings name the
// type parameter, so a u8 result must still wrap.
const interpGenericFieldProg = `
struct Pair[A, B] { a: A, b: B }
struct Box[T] { v: T, xs: T[] }

function (p: Pair[A, B]) swap(): Pair[B, A] { return Pair[B, A] { a: p.b, b: p.a }; }

function (b: Box[T]) get(): T { return b.v; }

function pick[T](p: Pair[T, Box[T]]): T {
  let q = p.swap();
  let xs = q.a.xs;
  let v = q.swap().b.get();
  let e = xs[1];
  return e;
}

function main(): i32 {
  for i in 0..3 {
    let bu = Box[u8] { v: (250 + i) as u8, xs: [(251 + i) as u8, (253 + i) as u8] };
    let x = pick[u8](Pair[u8, Box[u8]] { a: 1 as u8, b: bu });
    print(x + (3 as u8));
    let bi = Box[i64] { v: 250 + i as i64, xs: [251 + i as i64, 253 + i as i64] };
    let y = pick[i64](Pair[i64, Box[i64]] { a: 1 as i64, b: bi });
    print(y + 3);
  }
  return 0;
}
`

const interpGenericFieldWant = "0\n256\n1\n257\n2\n258\n"

func TestSelfHostInterpGenericFieldTypes(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(interpGenericFieldProg), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := runX86_64Bin(cli.runner, cli.bin, "-interp", src, cli.stdlib).CombinedOutput()
	if err != nil {
		t.Fatalf("interp: %v\n%s", err, out)
	}
	if string(out) != interpGenericFieldWant {
		t.Fatalf("interp output:\n%s\nwant:\n%s", out, interpGenericFieldWant)
	}
	native, err := runX86_64Bin(cli.runner, cli.x86Binary(t, src)).Output()
	if err != nil {
		t.Fatalf("x86-64: %v", err)
	}
	if string(native) != interpGenericFieldWant {
		t.Fatalf("x86-64 output:\n%s\nwant:\n%s", native, interpGenericFieldWant)
	}
}
