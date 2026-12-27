package e2ecompiler

import "testing"

const floatArgOpenCallBefore = "function idt[T](v: T): T { return v; }\nfunction pr[T](x: T, y: T): T { return x; }\nfunction main(): i32 {\n  "

const floatArgOpenCallAfter = "\n  return 0;\n}\n"

// An argument that is a generic call of an integer literal takes the float
// that another argument gives the type parameter, in each place where the
// call can be (#21304).
func TestSelfHostCheckFloatArgOpenCallAgreesWithGo(t *testing.T) {
	linesAgreeWithGo(t, floatArgOpenCallBefore, floatArgOpenCallAfter, []string{
		"pr(idt(2), idt(2.5));",
		"pr(idt(2.5), idt(2));",
		"print(pr(idt(2), idt(2.5)) / 4.0);",
		"print(pr(idt(2.5), idt(2)) / 4.0);",
		"print(pr(idt(2), 2.5) / 4.0);",
		"print(pr(2, idt(2.5)) / 4.0);",
		"print(pr(idt(idt(2)), 2.5) / 4.0);",
		"print(pr(-idt(2), 2.5) / 4.0);",
		"print(pr(pr(idt(2), 3), 2.5) / 4.0);",
		// Arithmetic over the calls and integer literals takes the float too.
		"print(pr(idt(2) + 1, 2.5) / 4.0);",
		"print(pr(1 + idt(2), idt(2.5)) / 4.0);",
		"print(pr(2.5, idt(2) * idt(3)) / 4.0);",
		"print(pr(-(idt(2) + 1), 2.5) / 4.0);",
		"pr(idt(2) + 1, 2.5);",
		"let z: f32 = pr(idt(2) + 1, 2.5);",
		"let g: boolean = pr(idt(2) + 1, 3);",
		"print(pr(idt(2) + 1, true));",
		// A local with no type takes the float from the same arithmetic.
		"let q = pr(idt(2) + 1, 2.5); print(q / 4.0);",
		"let q = pr(idt(2) + idt(1), 2.5); print(q / 4.0);",
		"let q = pr(2.5, idt(2) + 1); print(q / 4.0);",
		"let q = pr(idt(idt(2) + 1), idt(2.5)); print(q / 4.0);",
		"let q = pr(1 - idt(2) * 3, idt(2.5)); print(q / 4.0);",
		"let q = pr(idt(2.5) + idt(1.5), idt(2) + 1); print(q / 4.0);",
		"let q = pr(idt(2) + 1, 3); let z: u8 = q; print(z);",
		"let q = pr(idt(2) + 1, 2.5); let g: boolean = q;",
		// An operator refuses a float operand beside an integer operand.
		"let q = pr(idt(2.5) + 1, 2.5); print(q / 4.0);",
		"let q = pr(idt(2) + 1.0, 2.5); print(q / 4.0);",
		"let q = pr(idt(2), idt(2.5)); print(q / 4.0);",
		"let q = pr(idt(2), idt(2.5)); let g: boolean = q;",
		// A destination gives the width.
		"let z: f32 = pr(idt(2), idt(2.5));",
		"let z: f32 = pr(idt(2), 2.5);",
		"let z: u8 = pr(idt(2), idt(2.5));",
		// A typed float gives its width.
		"let g: boolean = pr(idt(2), 2.5f32);",
		"let y: f32 = 1.5; let g: boolean = pr(idt(2), idt(y));",
		// Integers only stay i32, and a boolean refuses a float.
		"let g: boolean = pr(idt(2), idt(3));",
		"print(pr(idt(true), idt(2.5)));",
	})
}

func TestSelfHostFloatArgOpenCallRuns(t *testing.T) {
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

function pr[T](x: T, y: T): T {
  return x;
}

function half(x: f64): f64 {
  return x / 2.0;
}

function main(): i32 {
  pr(idt(2), idt(2.5));
  pr(mk(2), mk(2.5));
  pr(mk(2.5), mk(2));
  if (pr(idt(3), idt(2.5)) / 4.0 != 0.75 || pr(idt(2.5), idt(3)) / 4.0 != 0.625) {
    return 1;
  }
  if (pr(idt(3), 2.5) / 4.0 != 0.75 || pr(-idt(3), 2.5) / 4.0 != -0.75 || pr(idt(idt(3)), 2.5) / 4.0 != 0.75) {
    return 2;
  }
  if (pr(mk(3), mk(2.5)).v / 4.0 != 0.75 || pr(mk(2.5), mk(3)).v / 4.0 != 0.625) {
    return 3;
  }
  if (pr(idt(mk(3)), mk(2.5)).v / 4.0 != 0.75 || idt(pr(mk(3), mk(2.5))).v / 4.0 != 0.75) {
    return 4;
  }
  if (half(pr(mk(3), mk(2.5)).v) != 1.5 || gr(mk(3), idt(2.5)) / 4.0 != 0.75) {
    return 5;
  }
  let z: f32 = pr(idt(3), idt(2.5));
  let b: Box[f32] = pr(mk(3), mk(2.5));
  if (z / 4.0f32 != 0.75f32 || b.v / 4.0f32 != 0.75f32) {
    return 6;
  }
  if (pr(idt(7), idt(2)) / 2 != 3) {
    return 7;
  }
  if (pr(idt(2) + 1, 2.5) / 4.0 != 0.75 || pr(2.5, idt(2) * idt(3)) / 4.0 != 0.625 || pr(-(idt(2) + 1), idt(2.5)) / 4.0 != -0.75) {
    return 8;
  }
  if (gr(mk(3), idt(2.5) + 1.0) / 4.0 != 0.75 || pr(idt(2) + 1, 3) / 2 != 1) {
    return 9;
  }
  let q = pr(idt(2) + 1, 2.5);
  let r = pr(1 - idt(2) * 3, idt(2.5));
  let t = pr(idt(idt(2) + 1), idt(2.5));
  if (q / 4.0 != 0.75 || r / 4.0 != -1.25 || t / 4.0 != 0.75) {
    return 10;
  }
  let m = pr(mk(idt(2) + 1), mk(2.5));
  if (m.v / 4.0 != 0.75f32 || pr(mk(-idt(2)), mk(2.5)).v / 4.0 != -0.5 || gr(mk(idt(2) + 1), 2.5) / 4.0 != 0.75) {
    return 12;
  }
  if (pr([idt(2) + 1], [2.5])[0] / 4.0 != 0.75 || pr(Box { v: idt(2) + 1 }, Box { v: 2.5 }).v / 4.0 != 0.75) {
    return 13;
  }
  let narrow: f32 = mk(3).v;
  let element: f32 = mk([2.5]).v[0];
  let part: Box[f32] = m;
  if (narrow / 4.0f32 != 0.75f32 || element != 2.5f32 || part.v / 4.0f32 != 0.75f32) {
    return 14;
  }
  let u = pr(idt(2) + 1, 3);
  let w: u8 = u;
  if (w != 3u8) {
    return 11;
  }
  return 0;
}
`)
}

const floatJoinedPartsBefore = "struct Box[T] { v: T }\nfunction idt[T](v: T): T { return v; }\nfunction mk[T](v: T): Box[T] { return Box { v: v }; }\nfunction gr[T](b: Box[T], c: T): T { return b.v; }\nfunction pr[T](x: T, y: T): T { return x; }\nfunction shb(x: Box[f64]): f64 { return x.v; }\nfunction main(): i32 {\n  "

// A float literal makes an integer literal part of another argument a float,
// where the call has no destination and is not the value of a `let` (#21304).
func TestSelfHostCheckFloatJoinedCallPartsAgreeWithGo(t *testing.T) {
	linesAgreeWithGo(t, floatJoinedPartsBefore, floatArgOpenCallAfter, []string{
		"print(pr([idt(2) + 1], [2.5])[0]);",
		"print(pr([-idt(2)], [2.5])[0]);",
		"print(pr([1, 2.5], [idt(2) + 1])[1]);",
		"print(pr([[idt(2) + 1]], [[2.5]])[0][0]);",
		"let u: u8 = 1; print(pr([idt(2) + 1], [u])[0]);",
		"print(pr(Box { v: idt(2) + 1 }, Box { v: 2.5 }).v);",
		"print(pr((idt(2) + 1, 1), (2.5, 1)).0);",
		"let z: f32 = pr(mk(2), mk(2.5)).v;",
		"let x: f32 = mk(2).v;",
		"let x: f32 = idt(mk(2)).v;",
		"let x: f64 = 1.0 + mk(2).v;",
		"let x: u8 = mk([2]).v[0];",
		"let x: f32 = mk([2.5]).v[0];",
		"let q = [idt(2) + 1]; let z: u8[] = q;",
		"let q = pr([idt(2) + 1], [2.5]); let z: f32[] = q;",
		"let q = pr(idt(2) + 1, 2.5); let z: f32 = q;",
		"let q = pr(mk(idt(2) + 1), mk(2.5)); let z: Box[f32] = q;",
		"let q = pr(Box { v: idt(2) + 1 }, Box { v: 2.5 }); let z: Box[f32] = q;",
		"let q = pr((mk(2), 1), (mk(2.5), 1)); let z: (Box[f32], i32) = q;",
		"let q = pr(idt(2) + 1.0, idt(2)); print(q / 4.0);",
		"let b = idt(mk(2)); let f = gr(b, 2.5);",
		"print(pr(mk(2), mk(2.5)).v);",
		"print(pr([2], [2.5])[0]);",
		"print(pr(Box { v: 2 }, Box { v: 2.5 }).v);",
		"gr(mk(2), 2.5);",
		"print(gr(mk(2), 2.5));",
		"print(pr(idt(mk(2)), mk(2.5)).v);",
		"print(pr((2, 1), (2.5, 1)).0);",
		"let q = pr(mk(2), mk(2.5)); print(q.v);",
		// Arithmetic over an open call in a part takes the float too.
		"print(pr(mk(idt(2) + 1), mk(2.5)).v / 4.0);",
		"print(pr(mk(-idt(2)), mk(2.5)).v / 4.0);",
		"print(gr(mk(idt(2) + 1), 2.5) / 4.0);",
		"print(shb(mk(idt(2) + 1)) / 4.0);",
		"let b: Box[f32] = mk(idt(2) + 1); print(b.v);",
		"let q = pr(mk(idt(2) + 1), mk(2.5)); print(q.v / 4.0);",
		"let q = gr(mk(idt(2) + 1), 2.5); print(q / 4.0);",
		"let q = mk(idt(2) + 1); let z: Box[u8] = q; print(z.v);",
		"let q = mk(idt(2) + 1); let z: Box[f32] = q; print(z.v);",
		"print(shb(mk(idt(2.5) + 1)) / 4.0);",
		// A part that is no literal keeps its type.
		"print(pr(mk(true), mk(2.5)).v);",
		"let n = 2; print(pr(mk(n), mk(2.5)).v);",
	})
}
