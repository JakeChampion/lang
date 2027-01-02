package e2ecompiler

import "testing"

const literalCallPartBefore = "struct Box[T] {\n  v: T,\n}\nfunction idt[T](v: T): T { return v; }\nfunction mk[T](v: T): Box[T] { return Box { v: v }; }\nfunction gr[T](b: Box[T], c: T): T { return b.v; }\nfunction gb[T](b: Box[T], c: T): Box[T] { return b; }\nfunction gg[T](b: Box[T], c: T): () { }\nfunction main(): i32 {\n  "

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
		"let f = gr(mk(2), 2.5); let g: bool = f;",
		"let f = gb(mk(2), 2.5); let g: bool = f;",
		"let f = gr(idt(mk(2)), 2.5); let g: bool = f;",
		"let f: u8 = gr(mk(2), 2.5);",
		"let f: u8 = gr(idt(mk(2)), 2.5);",
		// Integers only take the destination, or stay i32.
		"let f: f32 = gr(idt(mk(2)), 3);",
		"let f: u8 = gr(idt(mk(2)), 3);",
		"let f: u8 = gr(idt(mk(300)), 3);",
		"let f = gr(idt(mk(2)), 3); let g: bool = f;",
		"let f = idt(mk(2)); let g: bool = f;",
		// A typed argument binds the type parameter.
		"let u: u8 = 3; let f = gr(idt(mk(250)), u); let g: bool = f;",
		"let y: f32 = 1.5; let f = gr(idt(mk(2)), y); let g: bool = f;",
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

function gg[T](b: Box[T], c: T): () { }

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

const callPartPrelude = "struct Bx[T] { v: T }\nfunction id[T](x: T): T { return x; }\nfunction mb[T](a: T): Bx[T] { return Bx { v: a }; }\nfunction same[T](a: T, b: T): T { return a; }\nfunction run(on: bool, n: u8): () {\n  "

// A part of a generic call that only literals bind is as its literal: it takes
// the number type of the operand, the element or the argument beside it (#22776).
func TestSelfHostCheckLiteralCallPartBesideANumberAgreesWithGo(t *testing.T) {
	linesAgreeWithGo(t, callPartPrelude, "\n}\nfunction main(): i32 { run(true, 3); return 0; }\n", []string{
		"let f: f64 = 1.5; let n = f + mb(2).v;",
		"let f: f64 = 1.5; let g = f; g += mb(2).v;",
		"let f: f64 = 1.5; let n = mb(2).v == f;",
		"let f = 1.5; let n = f + mb(2).v;",
		"let n = same(mb(2).v, 1.5);",
		"let f: f64 = 1.5; let n = f + Bx { v: 7 % 4 }.v;",
		"let k = 2; let n: f64 = id(mb(k).v);",
		"let k = 2; let n: Bx[f64] = Bx { v: mb(k).v };",
		"let k = 2; let n = (mb(k).v, 1); let m: u8 = n.0;",
		"let f: f64 = 1.5; let n = f + id([2])[0] + id([3])[0];",
		"let f: f64 = 1.5; let n = f + id((2, 1)).0 + id((3, 1)).0;",
		"let f: f64 = 1.5; let n = f + (if on { mb(2).v } else { 1 }) + (if on { mb(3).v } else { 1 });",
		"let f: f64 = 1.5; let n = f + (if on { id(2) } else { 1 }) + (if on { id(3) } else { 1 });",
		"let f: f64 = 1.5; let n = f + (if on { 2 } else { 1 }) + (if on { 3 } else { 1 });",
		"let f: f64 = 1.5; let n = f + [2][0] + [3][0];",
		"let f: f64 = 1.5; let n = f + id([2])[0] + 3;",
		"let f: f64 = 1.5; let n = f + 3 + id([2])[0];",
		"let f: f64 = 1.5; let n = f + mb([2]).v[0] + mb([3]).v[0];",
		"let f = 1.5; let n = f + id(2); let z: f32 = f;",
		"let f = 1.5; let n = f + id(2); let z: f32 = n;",
		"let f = 1.5; let n = f + [2][0]; let z: f32 = f;",
		"let f = 1.5; let n = f + id([2])[0]; let z: f32 = f;",
		"let f = 1.5; let n = f < id(2); let z: f32 = f;",
		"let f = 1.5; let n = f + mb(2.5).v; let z: f32 = n;",
		"let f: f64 = 1.5; let n = f + (if on { id(2) } else { 1 });",
		"let f: f64 = 1.5; let n = (if on { id(2) } else { 1 }) * f + 2;",
		"let f: f64 = 1.5; let n = f < (if on { id(2) } else { 1 });",
		"let q: u8 = 3; let w: u8 = q + (if on { id(2) } else { 1 });",
		"let q: u8 = 3; let w = q + (if on { id(300) } else { 1 });",
		"let f = 1.5; let n = f + (if on { id(2) } else { 1 });",
		"let f: f64 = 1.5; let n = f + (if on { id(2.5) } else { 1 });",
		"let q: u8 = 3; let w = q + (if on { id(2.5) } else { 1 });",
		"let q: u8 = 3; let w = q + id([2])[0] + 3;",
		"let q: u8 = 3; let w = q + id([300])[0] + 3;",
		"let q: u8 = 3; let w = q + mb(2).v + mb(300).v;",
		"let k = 2; let f: f64 = 1.5; let w = f + mb(k).v + 3;",
		"let k = 2; let f: f64 = 1.5; let w = f + (if on { id(k) } else { 1 });",
		"let f: f64 = 1.5; let w = f + (if on { id(7 % 4) } else { 1 });",
		"let f: f64 = 1.5; let w = f + match n { 3 => id(2), _ => 1 };",
		"let q: u8 = 3; let w = mb(2).v + q + mb(300).v;",
		"let q: u8 = 3; let w = q + mb(2).v + 300;",
		"let q: u8 = 3; let w = q + id(2) + id(300);",
		"let q: u8 = 3; let w = q + (mb(2).v + mb(300).v);",
		"let w: u8 = mb(2).v + mb(300).v;",
		"let q: i64 = 3; let w = q + mb(2).v + mb(5000000000).v;",
		"let w = mb(2).v + mb(5000000000).v;",
		"let q: u8 = 3; let w = q + id(300);",
		"let q: u8 = 3; let w = q + mb(300).v;",
		"let q: u8 = 3; let w = q + 2 + id(300);",
		"let q: u8 = 3; let w = q + 2 + 300;",
		"let q: u8 = 3; let w = q + id(2) + 300;",
		"let q: u8 = 3; let w = (q + 1) + id(300);",
		"let q: u8 = 3; let w = (q + q) + id(300);",
		"let q: u8 = 3; let w = (q + q) + mb(300).v;",
		"let q: u8 = 3; let w = id(300) + (q + id(2));",
		"let q: u8 = 3; let w = q + id(2) + id(300) + q;",
		"let q: u8 = 3; let w = q + id(2) < id(300);",
		"let q: u8 = 3; let w: u8 = q + id(2) + id(300);",
		"let q: u8 = 3; let w = q + id(300) + id(2);",
		"let q: u8 = 3; let w = q + id(2) + id(4); let z: u8 = w;",
		"let q: u8 = 3; let w: u8 = q + id(2) + id(4);",
		"let q: u8 = 3; let w: u8 = q + id(2) + id(4) + id(5);",
		"let q: i64 = 3; let w: i64 = q + id(2) + id(5000000000);",
		"let q: u8 = 3; let w: bool = q + id(2);",
		"let q: u8 = 3; let w = (q + mb(2).v) + 300;",
		"let q: u8 = 3; let w = (q + mb(2).v) + id(300);",
		"let q: u8 = 3; let w = (q + id(2)) + mb(300).v;",
		"let q: u8 = 3; let w = (q + 2) + mb(300).v;",
		"let q: u8 = 3; let w = (q + [2][0]) + [300][0];",
		"let q: u8 = 3; let w = (q + [2][0]) + mb(300).v;",
		"let q: u8 = 3; let w: u8 = q + mb(2).v + mb(300).v;",
		"let q: u8 = 3; let w = q + id(2) + mb(3).v; let z: u8 = w;",
		"let q: u8 = 3; let k = 4; let w = q + id(2) + k; let z: u8 = k;",
		"let q: u8 = 3; let k = 4; let w = k + (q + id(2)); let z: u8 = w;",
		"let q: i32 = 3; let k = 4; let w = q + id(2) + k; let z: u8 = k;",
		"let q: u8 = 3; let k = 4; let w = q + id(k) + id(k);",
		"let q: u8 = 3; let w = q + (if on { id(7 % 4) } else { 1 }); let z: u8 = w;",
		"let q: u8 = 3; let w = (q as i32 - 48) + 300;",
		"let q: u8 = 3; let b = 5; let w = (q as i32 - 48) * b; let z: i32 = b;",
		"let q: u8 = 3; let b = 5; let w = q as i32 + b; let z: u8 = b;",
		"let q: u8 = 3; let w = ~q + id(2) + id(300);",
		"let q: u8 = 3; let w = (q + id(2)) as i32 + id(300);",
		"let q: u8 = 3; let w = (1 << q) + id(300);",
		"let q: u8 = 3; let w = (id(1) << q) + id(300);",
		"let f = 1.5; let n = f < id(2);",
		"let f = 1.5; let n = id(2) < f;",
		"let f = 1.5; let n = id(2) == f;",
		"let f = 1.5; let n = mb(2).v == f;",
		"let f = 1.5; let n = f < mb(2).v;",
		"let f = 1.5; let n = f == 2;",
		"let f = 1.5; let n = f == [2][0];",
		"let n = 1.5 == id(2);",
		"let n = 1.5 == mb(2).v;",
		"let n = 1.5 == 2;",
		"let f: f64 = 1.5; let n = f == mb(2).v;",
		"let f = 1.5; let k = 2; let n = f == id(k);",
		"let f = 1.5; let k = 2; let n = f == k;",
		"let f = 1.5; print(f + id(2));",
		"let f = 1.5; print(f + mb(2).v);",
		"let f = 1.5; print(f < id(2)); let z: f32 = f;",
		"let f = 1.5; let n = f + mb(2.5).v; let z: f32 = f;",
		"let f = 1.5; let n = f < id(7 % 4);",
		"let f = 1.5; let n = f < id(2) + id(3);",
		"let q = 3; let n = q < id(2); let z: u8 = q;",
		"let q = 3; let n = q < id(300); let z: u8 = q;",
		"let k = 2; let n = (1, mb(k).v); let m: u8 = n.1;",
		"let k = 2; let n = (mb(k).v, 1);",
		"let k = 2; let n = (\"a\", mb(k).v); let m: u8 = n.1;",
		"let k = 2; let n = (id([k])[0], 1); let m: u8 = n.0;",
		"let k = 2; let n = (-mb(k).v, 1); let m: u8 = n.0;",
		"let k = 2; let n = Bx { v: mb(k).v }; let m: u8 = n.v;",
		"let k = 2; let n = Some(mb(k).v); let m: Option[u8] = n;",
		"let k = 2; let n = [mb(k).v, 1]; let m: u8[] = n;",
		"let k = 2; let n = (mb(k), 1); let m: u8 = n.0.v;",
		"let k = 2; let n = mb(mb(k).v); let m: u8 = n.v;",
		"let k = 2; let n = mb(k).v; let m: u8 = n; let z: i32 = k;",
		"let k = 2; let n = (mb(k).v, 1.5); let m: u8 = n.0;",
		"let k = 2; let n = (mb(k).v, 1); let m: f64 = n.0;",
		"let f = 1.5; let n = f < mb(2).v; let z: f32 = f;",
		"let f = 1.5; let n = f < id([2])[0];",
		"let f = 1.5; let n = f == id([2])[0];",
		"let f = 1.5; let n = f < mb((2, 1)).v.0;",
		"let f = 1.5; let n = f + mb(2).v; let z: f32 = f;",
		"let f = 1.5; let n = f == mb(2).v; let z: f32 = f;",
		"let t = [3]; let s: u64 = 1; let j = s + t.append(5000000000)[1];",
		"let t = [3]; let s: u64 = 1; let j = s + t.append(7)[1];",
		"let t = [3, 5000000000]; let s: u64 = 1; let j = s + t[1];",
		"let t = [3]; let s: u64 = 1; let j = t.append(5000000000)[1] + s;",
		"let f: f64 = 1.5; let n = f + [7 % 4][0];",
	})
}
