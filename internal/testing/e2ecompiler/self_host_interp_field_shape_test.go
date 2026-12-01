package e2ecompiler

import (
	"os"
	"path/filepath"
	"testing"
)

// A struct literal finds its declaration, and a variant its enum, through the
// index of the type declarations of the module. A field value takes the shape
// of the declared type of the field, which the interpreter reads from the
// table of parsed types. Two enums here have a variant with the same name.
const interpFieldShapeProg = `struct Row { pair: (u8, i64), tags: string[], small: u8, wide: i64, part: [i32] }

struct Box[T] { items: T[], both: (T, i32) }

struct Grid[const N: i32] { cells: i32[], side: i32 }

enum Tree { Leaf(i32), Node(i32, i32), Empty }

enum Text { Leaf(string), Blank }

enum Shape { Dot, Rect { w: i32, h: i64 } }

function total(xs: [i32]): i32 {
  let s = 0;
  for x in xs {
    s += x;
  }
  return s;
}

function weight(t: Tree): i32 {
  match (t) {
    Tree.Leaf(n) => {
      return n;
    },
    Tree.Node(a, b) => {
      return a + b;
    },
    Tree.Empty => {
      return 0;
    }
  }
}

function label(t: Text): string {
  match (t) {
    Text.Leaf(s) => {
      return s;
    },
    Text.Blank => {
      return "blank";
    }
  }
}

function area(s: Shape): i64 {
  match (s) {
    Shape.Dot => {
      return 0;
    },
    Shape.Rect { w, h } => {
      return (w as i64) * h;
    }
  }
}

function half(n: i32): Option[i32] {
  if (n % 2 == 0) {
    return Some(n / 2);
  }
  return None;
}

function checked(n: i32): Result[i32, string] {
  if (n < 0) {
    return Err("negative");
  }
  return Ok(n + 1);
}

function main(): i32 {
  let xs: i32[] = [1, 2, 3, 4];
  let sum: i64 = 0;
  for i in 0..3 {
    let r = Row { pair: (250 + i, 2), tags: [], small: 255, wide: 7, part: xs[0:4] };
    let grown = Row { ...r, tags: r.tags.append("t"), pair: (1, 40) };
    sum += (r.pair.0 as i64) + r.pair.1 + ((r.small + 1) as i64) + r.wide + (total(r.part) as i64);
    sum += (grown.pair.0 as i64) + grown.pair.1 + (grown.tags.len() as i64);
  }
  print("fields " + sum.to_string());
  let b = Box { items: [], both: ("s", 3) };
  let names: string[] = b.items.append(b.both.0);
  print("generic " + names.len().to_string() + " " + names[0] + " " + b.both.1.to_string());
  let g: Grid[3] = Grid { cells: [], side: 3 };
  print("constant " + g.cells.len().to_string() + " " + g.side.to_string());
  print("variants " + weight(Tree.Leaf(5)).to_string() + " " + weight(Tree.Node(2, 4)).to_string() + " " + weight(Tree.Empty).to_string());
  print("owners " + label(Text.Leaf("leaf")) + " " + label(Text.Blank));
  print("record " + area(Shape.Rect { w: 3, h: 5 }).to_string() + " " + area(Shape.Dot).to_string());
  let halves = 0;
  for i in 0..6 {
    if let Some(h) = half(i) {
      halves += h;
    }
    match (checked(i - 1)) {
      Ok(v) => {
        halves += v;
      },
      Err(_) => {
        halves += 100;
      }
    }
  }
  print("builtin " + halves.to_string());
  return 0;
}
`

const interpFieldShapeWant = `fields 936
generic 1 s 3
constant 0 3
variants 5 6 0
owners leaf blank
record 15 0
builtin 118
`

func TestSelfHostInterpFieldShape(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(interpFieldShapeProg), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := runX86_64Bin(cli.runner, cli.bin, "-interp", src, cli.stdlib).CombinedOutput()
	if err != nil {
		t.Fatalf("interp: %v\n%s", err, out)
	}
	if string(out) != interpFieldShapeWant {
		t.Fatalf("interp output:\n%s\nwant:\n%s", out, interpFieldShapeWant)
	}
	native, err := runX86_64Bin(cli.runner, cli.x86Binary(t, src)).Output()
	if err != nil {
		t.Fatalf("x86-64: %v", err)
	}
	if string(native) != interpFieldShapeWant {
		t.Fatalf("x86-64 output:\n%s\nwant:\n%s", native, interpFieldShapeWant)
	}
}
