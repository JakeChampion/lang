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
