package e2ecompiler

import "testing"

const literalCallPartBefore = "struct Box[T] {\n  v: T,\n}\nfunction idt[T](v: T): T { return v; }\nfunction mk[T](v: T): Box[T] { return Box { v: v }; }\nfunction gr[T](b: Box[T], c: T): T { return b.v; }\nfunction gb[T](b: Box[T], c: T): Box[T] { return b; }\nfunction gg[T](b: Box[T], c: T): void { }\nfunction main(): i32 {\n  "

const literalCallPartAfter = "\n  return 0;\n}\n"

// A float literal argument binds the type parameter of a generic call. An
// argument that is a generic call of an integer literal in a part takes
// that float, also through a call that gives its argument back (#21294).
func TestSelfHostCheckLiteralCallPartBesideAFloatAgreesWithGo(t *testing.T) {
	linesAgreeWithGo(t, literalCallPartBefore, literalCallPartAfter, []string{
		"print(gr(mk(2), 2.5) / 4.0);",
		"let f = gr(mk(2), 2.5); let w: f32 = f;",
		"let f = gb(mk(2), 2.5); print(f.v / 4.0);",
		"gg(idt(mk(2)), 2.5);",
		"gg(idt(idt(mk(2))), 2.5);",
		"gg(idt(mk(2)), 2.5f32);",
		"print(gr(idt(mk(2)), 2.5));",
		"print(gb(idt(mk(2)), 2.5).v / 4.0);",
		"let f = gr(idt(mk(2)), 2.5); let w: f32 = f;",
		"let f: f32 = gr(mk(2), 2.5);",
		"let f: f32 = gr(idt(mk(2)), 2.5);",
		"let f: f32 = gb(mk(2), 2.5).v;",
		"let a = [idt(mk(2)), mk(2.5)]; print(a[0].v / 4.0);",
		// The result is a float, and an integer destination refuses it.
		"let f = gr(mk(2), 2.5); let g: boolean = f;",
		"let f = gb(mk(2), 2.5); let g: boolean = f;",
		"let f = gr(idt(mk(2)), 2.5); let g: boolean = f;",
		"let f: u8 = gr(mk(2), 2.5);",
		"let f: u8 = gr(idt(mk(2)), 2.5);",
		// Integers only take the destination, or stay i32.
		"let f: f32 = gr(idt(mk(2)), 3);",
		"let f: u8 = gr(idt(mk(2)), 3);",
		"let f: u8 = gr(idt(mk(300)), 3);",
		"let f = gr(idt(mk(2)), 3); let g: boolean = f;",
		"let f = idt(mk(2)); let g: boolean = f;",
		// A typed argument binds the type parameter.
		"let u: u8 = 3; let f = gr(idt(mk(250)), u); let g: boolean = f;",
		"let y: f32 = 1.5; let f = gr(idt(mk(2)), y); let g: boolean = f;",
	})
}

func TestSelfHostLiteralCallPartBesideAFloatRuns(t *testing.T) {
	selfHostExitsZeroOnEveryTarget(t, `struct Box[T] {
  v: T,
}

function idt[T](v: T): T {
  return v;
}

function mk[T](v: T): Box[T] {
  return Box { v: v };
}

function gr[T](b: Box[T], c: T): T {
  return b.v;
}

function gb[T](b: Box[T], c: T): Box[T] {
  return b;
}

function gg[T](b: Box[T], c: T): void { }

function main(): i32 {
  if (gr(mk(2), 2.5) / 4.0 != 0.5) {
    return 1;
  }
  let f = gr(mk(2), 2.5);
  let w: f32 = f;
  if (w != 2.0f32) {
    return 2;
  }
  let b = gb(mk(2), 2.5);
  if (b.v / 4.0 != 0.5) {
    return 3;
  }
  gg(idt(mk(2)), 2.5);
  gg(idt(idt(mk(2))), 2.5f32);
  gr(mk(2), 2.5);
  if (gr(idt(mk(2)), 2.5) != 2.0) {
    return 4;
  }
  if (gb(idt(mk(2)), 2.5).v / 4.0 != 0.5) {
    return 5;
  }
  let d: f32 = gr(idt(mk(2)), 2.5);
  if (d != 2.0f32) {
    return 6;
  }
  let e: f32 = gb(mk(2), 2.5).v;
  if (e != 2.0f32) {
    return 7;
  }
  let h: f32 = gr(idt(mk(2)), 3);
  if (h != 2.0f32) {
    return 8;
  }
  let k: u8 = gr(idt(mk(250)), 3);
  if (k != 250) {
    return 9;
  }
  let a = [idt(mk(2)), mk(2.5)];
  if (a[0].v / 4.0 != 0.5) {
    return 10;
  }
  let u: u8 = 3;
  let m = gr(idt(mk(250)), u);
  if (m != 250) {
    return 11;
  }
  return 0;
}
`)
}
