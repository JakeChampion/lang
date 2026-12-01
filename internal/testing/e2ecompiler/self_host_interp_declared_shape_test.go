package e2ecompiler

import (
	"os"
	"path/filepath"
	"testing"
)

// A value takes the shape of its declared type when the type is a tuple, a
// view, an array or a generic type. The interpreter reads the parsed type of
// a signature or a let from the table of the module. A type that names a
// type parameter or a const parameter goes through the frame.
const interpDeclaredShapeProg = `struct Ring[const N: i32, T] { items: T[], head: i32 }

function ring_of[const N: i32, T](x: T): Ring[N, T] {
  let items: T[] = [];
  while (items.len() < N) {
    items = items.append(x);
  }
  let made: Ring[N, T] = Ring { items: items, head: 0 };
  return made;
}

function capacity[const N: i32, T](r: Ring[N, T]): i32 {
  let same: Ring[N, T] = r;
  return N + same.head;
}

function pair(i: i32): (u8, i64) {
  return (i as u8, i as i64 * 2);
}

function window(xs: [i32], from: i32): [i32] {
  return xs[from:from + 2];
}

function first[T](a: T, b: i32): T {
  let p: (T, i32) = (a, b);
  return p.0;
}

function total(xs: [i32]): i32 {
  let s = 0;
  for x in xs {
    s += x;
  }
  return s;
}

function main(): i32 {
  let xs: i32[] = [1, 2, 3, 4];
  let sum: i64 = 0;
  for i in 0..3 {
    let p: (u8, i64) = pair(250 + i);
    let w: [i32] = window(xs, i);
    sum += (p.0 as i64) + p.1 + (total(w) as i64);
  }
  print("loop " + sum.to_string());
  let lit: (u8, i64) = (255, 7);
  print("literal " + ((lit.0 + 1) as i32).to_string() + " " + lit.1.to_string());
  let whole: [i32] = xs;
  print("array as view " + total(whole).to_string());
  let rows: (i32, string)[] = [];
  rows = rows.append((2, "b"));
  print("empty " + rows.len().to_string() + " " + rows[0].1);
  print("generic " + first("s", 1) + " " + (first(200 as u8, 1) as i32).to_string());
  let four: Ring[4, string] = ring_of("a");
  print("written " + four.items.len().to_string());
  print("constant " + capacity(four).to_string());
  return 0;
}
`

const interpDeclaredShapeWant = `loop 2274
literal 0 7
array as view 10
empty 1 b
generic s 200
written 4
constant 4
`

func TestSelfHostInterpDeclaredShape(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(interpDeclaredShapeProg), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := runX86_64Bin(cli.runner, cli.bin, "-interp", src, cli.stdlib).CombinedOutput()
	if err != nil {
		t.Fatalf("interp: %v\n%s", err, out)
	}
	if string(out) != interpDeclaredShapeWant {
		t.Fatalf("interp output:\n%s\nwant:\n%s", out, interpDeclaredShapeWant)
	}
	native, err := runX86_64Bin(cli.runner, cli.x86Binary(t, src)).Output()
	if err != nil {
		t.Fatalf("x86-64: %v", err)
	}
	if string(native) != interpDeclaredShapeWant {
		t.Fatalf("x86-64 output:\n%s\nwant:\n%s", native, interpDeclaredShapeWant)
	}
}
