package e2ecompiler

import "testing"

const structFloatCallFieldBefore = "struct Box[T] {\n  v: T,\n}\nstruct W[T] {\n  b: Box[T],\n  c: T,\n}\nfunction idt[T](v: T): T { return v; }\nfunction mk[T](v: T): Box[T] { return Box { v: v }; }\nfunction main(): i32 {\n  "

const structFloatCallFieldAfter = "\n  return 0;\n}\n"

// A field that is a generic call of a float literal binds the type parameter
// of a generic struct literal local. A field that is a generic call of an
// integer literal in a part takes that float (#20896).
func TestSelfHostCheckStructFloatCallFieldAgreesWithGo(t *testing.T) {
	linesAgreeWithGo(t, structFloatCallFieldBefore, structFloatCallFieldAfter, []string{
		"let t = W { b: mk(2), c: idt(2.5) };",
		"let t = W { b: mk(2), c: idt(2.5) }; print(t.b.v / 4.0);",
		"let t = W { c: idt(2.5), b: mk(2) }; print(t.b.v / 4.0);",
		"let t = W { b: mk(2), c: idt(idt(2.5)) }; print(t.b.v / 4.0);",
		"let t = W { b: idt(mk(2)), c: idt(2.5) }; print(t.b.v / 4.0);",
		"let t = W { b: Box { v: 2 }, c: idt(2.5) }; print(t.b.v / 4.0);",
		"let t = W { b: mk(2), c: -idt(2.5) }; print(t.b.v / 4.0);",
		"let t = W { b: mk(2), c: idt(2.5) + 1.0 }; print(t.b.v / 4.0);",
		"let t = W { b: mk(2), c: idt(2.5) + 1.0 }; let g: boolean = t.b.v;",
		"let t: W[f32] = W { b: mk(2), c: idt(2.5) };",
		// The part is a float, and an integer destination refuses it.
		"let t = W { b: mk(2), c: idt(2.5) }; let g: boolean = t.b.v;",
		"let t: W[u8] = W { b: mk(2), c: idt(2.5) };",
		// A typed float gives its width.
		"let t = W { b: mk(2), c: idt(2.5f32) }; let g: boolean = t.b.v;",
		"let y: f32 = 1.5; let t = W { b: mk(2), c: idt(y) }; let g: boolean = t.b.v;",
		// Integers only stay i32.
		"let t = W { b: mk(2), c: idt(3) }; let g: boolean = t.c;",
	})
}

func TestSelfHostStructFloatCallFieldRuns(t *testing.T) {
	selfHostExitsZeroOnEveryTarget(t, `struct Box[T] {
  v: T,
}

struct W[T] {
  b: Box[T],
  c: T,
}

function idt[T](v: T): T {
  return v;
}

function mk[T](v: T): Box[T] {
  return Box { v: v };
}

function main(): i32 {
  let t = W { b: mk(2), c: idt(2.5) };
  if (t.b.v / 4.0 != 0.5 || t.c != 2.5) {
    return 1;
  }
  let u = W { c: idt(idt(2.5)), b: idt(mk(3)) };
  if (u.b.v / 4.0 != 0.75 || u.c != 2.5) {
    return 2;
  }
  let w: W[f32] = W { b: mk(2), c: idt(2.5) };
  if (w.b.v != 2.0f32 || w.c != 2.5f32) {
    return 3;
  }
  let x = W { b: mk(2), c: idt(2.5f32) };
  if (x.b.v / 4.0f32 != 0.5f32) {
    return 4;
  }
  let y = W { b: mk(7), c: idt(3) };
  if (y.b.v / 2 != 3) {
    return 5;
  }
  return 0;
}
`)
}
