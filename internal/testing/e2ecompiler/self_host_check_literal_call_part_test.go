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

// A literal over i32 in such a call takes a 64-bit or a float type from the
// operand beside it, and is an i64 without one. A stored call part shares the
// width of the local, and does not widen it (#22776).
func TestSelfHostCheckWideLiteralCallPartAgreesWithGo(t *testing.T) {
	linesAgreeWithGo(t, callPartPrelude, "\n}\nfunction main(): i32 { run(true, 3); return 0; }\n", []string{
		"let t = [3]; let j: u64 = t.append(5000000000)[1];",
		"let s: u64 = 1; let j = s + [3].append(5000000000)[1];",
		"let t = [3]; let s: u64 = 1; let j = s + t.append(5000000000)[1]; let z: i64 = t[0];",
		"let t = [3]; let s: u64 = 1; let j = s + t.append(5000000000)[1]; let z: u64 = t[0];",
		"let t = [3]; let s: u64 = 1; let j = s < t.append(5000000000)[1];",
		"let s: u64 = 1; let j = s + mb(5000000000).v;",
		"let k = 5000000000; let s: u64 = 1; let j = s + k;",
		"let k = 5000000000; let s: u64 = 1; let j = s + mb(k).v;",
		"let s: u64 = 1; let j = s + id(5000000000);",
		"let s: u64 = 1; let j = s + id([5000000000])[0];",
		"let s: u64 = 1; let j = s + mb((5000000000, 1)).v.0;",
		"let j: u64 = mb(5000000000).v;",
		"let s: u64 = 1; let j = s < mb(5000000000).v;",
		"let s: u8 = 1; let j = s + mb(5000000000).v;",
		"let s: u64 = 1; let j = s + 2 + mb(5000000000).v;",
		"let j = mb(5000000000).v; let z: u64 = j;",
		"let j = mb(5000000000).v; let z: i32 = j;",
		"let j = mb(5000000000).v + 1; let z: bool = j;",
		"let j = 1 + mb(5000000000).v; let z: bool = j;",
		"let k = 2; let j = k + mb(5000000000).v; let z: bool = j;",
		"let s: i32 = 2; let j = s + mb(5000000000).v; let z: bool = j;",
		"let s: u64 = 2; let j = mb(5000000000).v + s; let z: bool = j;",
		"let s: i64 = 2; let j = mb(5000000000).v + s; let z: bool = j;",
		"let s: f64 = 2.5; let j = mb(5000000000).v + s; let z: bool = j;",
		"print(mb(5000000000).v);",
		"let j = mb(5000000000).v == mb(1).v;",
		"let s: u8 = 2; let j = s + id(5000000000);",
		"let s: f64 = 2.5; let j = s + mb(5000000000).v;",
		"let s: f64 = 2.5; let j = mb(5000000000).v + s;",
		"let s: f64 = 2.5; let j = s + id(5000000000);",
		"let s: f64 = 2.5; let j = s + 5000000000;",
		"let s: f64 = 2.5; let j = s < mb(5000000000).v;",
		"let s = 2.5; let j = s + mb(5000000000).v;",
		"let s: f64 = mb(5000000000).v;",
		"let s: f64 = 2.5; let j = same(s, mb(5000000000).v);",
		"let s: f64 = 2.5; let j = [s, mb(5000000000).v];",
		"let s: f64 = 2.5; let j = s + mb(5000000000 % 7).v;",
		"let s: f64 = 2.5; let k = 5000000000; let j = s + mb(k).v;",
		"let s: f64 = 2.5; let k = 5000000000; let j = s + k;",
		"let s: f64 = 2.5; let j = s + mb((5000000000, 1)).v.0;",
		"let s: f32 = 2.5; let j = mb(5000000000).v * s; let z: bool = j;",
		"let s: f64 = 2.5; let j = s + 1 + mb(5000000000).v;",
		"let s = 2.5; let j = s + mb(5000000000).v; let z: f32 = s;",
		"let s = 2.5; let j = mb(5000000000).v < s;",
		"let s = 2.5; let j = s + id(5000000000);",
		"let s = 2.5; let j = s + 5000000000;",
		"let j = 2.5 + mb(5000000000).v;",
		"let j = 2.5 + id(5000000000);",
		"let j = 2.5 + mb(5).v;",
		"let s = 2.5; print(s + mb(5000000000).v);",
		"let s = 2.5; let j = mb(5000000000).v + s;",
		"let s = 2.5; let j = s + mb((5000000000, 1)).v.0;",
		"let s = 2.5; let j = s + id([5000000000])[0];",
		"let s = 2.5; let j = s + mb(5).v;",
		"let s: u64 = 1; let j = mb(5000000000).v; let k = s + j;",
		"let j = mb(5000000000).v + mb(1).v; let z: u64 = j;",
		"let j = mb(5000000000).v + mb(1).v; let z: u8 = j;",
		"let j = mb(5000000000).v + mb(1).v; let z: bool = j;",
		"let q = 1; let j = mb(5000000000).v + q; let z: i32 = q;",
		"let q = 1; let j = mb(5000000000).v + q; let z: u64 = q;",
		"let j = (mb(5000000000).v, 1); let z: u64 = j.0;",
		"let j = [mb(5000000000).v, 1]; let z: u64[] = j;",
		"let j = [mb(5000000000).v, 1]; let z: i32[] = j;",
		"let x = 1; x = mb(5000000000).v;",
		"let x = 1; x += mb(5000000000).v;",
		"let x = 1; x = mb(5).v; let z: u8 = x;",
		"let x = 1; x = mb(5).v; let z: i64 = x;",
		"let x = 1; x = mb(5000000000).v; let z: i64 = x;",
		"let x = 1; x = id(5000000000); let z: i64 = x;",
		"let x = 1; x = id(5000000000); let z: u64 = x;",
		"let x = 1; x = 5000000000; let z: i64 = x;",
		"let x = 1; let z: u64 = x; x = mb(5000000000).v;",
		"let x = 1; let z: u8 = x; x = mb(300).v;",
		"let x = 1; x = mb(300).v; let z: u8 = x;",
		"let x = 1; x = id([5000000000])[0];",
		"let x = 1; x = mb(2.5).v;",
		"let x = 1.5; x = mb(2).v;",
		"let x = 1.5; x = mb(5000000000).v;",
		"let x = 1; let n = mb(5000000000); x = n.v;",
		"let x = 1; x = [5000000000][0];",
		"let x = 1; x = mb(1).v + mb(5000000000).v;",
		"let x = 1; x = id(300); let z: u8 = x;",
		"let x = 1; x = 300; let z: u8 = x;",
		"let x = 1; let z: u8 = x; x = id(300);",
		"let x = 1; x = mb(1).v + id(2); let z: u8 = x;",
		"let x = 1.5; x = id(2);",
		"let x = 1.5; x = 2;",
		"let x = 1.5; x = [2][0];",
		"let x = 1.5; x = mb(2).v; let z: f32 = x;",
		"let x = 1.5; x = id([2])[0];",
		"let x: f64 = 1.5; x = mb(2).v;",
		"let x: f64 = 1.5; x = id(2);",
		"let x = 1; x = id(2); let z: u8 = x;",
		"let x = 1; x = mb(2).v; let z: u8 = x;",
		"let x = 1; x = id(1) + id(2); let z: u8 = x;",
		"let x = 1; x = mb(1).v + mb(2).v; let z: u8 = x;",
		"let x = 1; x = mb(1).v + 2; let z: u8 = x;",
		"let x = 1; x = id(1) + 2; let z: u8 = x;",
		"let n = mb(1).v + id(2); let z: u8 = n;",
		"let x = 1; x = mb(1).v + mb(300).v; let z: u8 = x;",
		"let n = mb(1).v + mb(300).v; let z: u8 = n;",
		"let x = 1.5; x = mb(5000000000).v; let z: f32 = x;",
		"let x = 1.5; x = id(5000000000);",
		"let x = 1.5; x = 5000000000;",
		"let x = 1.5; x = mb(7 % 4).v;",
		"let x = 1.5; let k = 2; x = mb(k).v;",
		"let x = 1; let k = 2; x = mb(k).v; let z: u8 = k;",
		"let x = 1; x = -mb(3).v; let z: i8 = x;",
	})
}

// An integer literal local beside a float stays an integer, and so does a call
// beside that local. The report is at the argument or the value that does not
// fit (#22776).
func TestSelfHostCheckLiteralCallBesideALocalAgreesWithGo(t *testing.T) {
	linesAgreeWithGo(t, "import \"std/option\";\n"+callPartPrelude, "\n}\nfunction main(): i32 { run(true, 3); return 0; }\n", []string{
		"let x = 1; let k = 2; x = id(k); let z: u8 = x; let y: i64 = k;",
		"let x = 1; let k = 2; x = k; let z: u8 = x; let y: i64 = k;",
		"let k = 2; let x = mb(k).v; let z: u8 = x; let y: i64 = k;",
		"let k = 2; let x = id(k); let z: u8 = x; let y: i64 = k;",
		"let x = 1; let k = 2; x = mb(k).v; let z: u8 = x; let y: bool = k;",
		"let x = 1; let k = 2; x = id(k); let z: u8 = x; let y: bool = k;",
		"let x = 1; let k = 2; x = mb(k).v; let y: i64 = k;",
		"let x = 1; let k = 2; x = mb(k).v; let y: i64 = k; let z: u8 = x;",
		"let u: u64 = 1; let x = id([Some(5000000000)])[0].unwrap_or(1) + u;",
		"let u: u64 = 1; let x = id([Some(5000000000)])[0].unwrap_or(1); let z: u64 = x;",
		"let u: u64 = 1; let x = id([Some(5000000000)])[0].unwrap_or(1) + 1;",
		"let u: u64 = 1; print(id([Some(5000000000)])[0].unwrap_or(1) + u);",
		"let u: u64 = 1; let x = id([Some(5)])[0].unwrap_or(1) + u;",
		"let u: u64 = 1; let x = mb(Some(5000000000)).v.unwrap_or(1) + u;",
		"let k = 2; let z: u8 = k; let y: i64 = k;",
		"let k = 2; let x = k; let z: u8 = x; let y: i64 = k;",
		"let x = 1; let k = 2; x = k; let y: i64 = k; let z: u8 = x;",
		"let x = 1; let k = 2; x = k; let z: u8 = x; let y: u8 = k;",
		"let x = 1; let k = 2; x = k; let z: i64 = x; let y: u8 = k;",
		"let x = 1; let k = 2; x = k; let z: u8 = x; let y: u16 = k;",
		"let x = 1; let k = 2; x = k + 1; let z: u8 = x; let y: i64 = k;",
		"let x = 1; let k = 2; let w = [x, k]; let z: u8 = x; let y: i64 = k;",
		"let f = 1.5; print(f + id(2)); let z: f32 = f;",
		"let f = 1.5; let n = id(2) + f; let z: f32 = f;",
		"let f = 1.5; let n = f + 2; let z: f32 = f;",
		"let f = 1.5; print(f + mb(2).v); let z: f32 = f;",
		"let f = 1.5; f = f + id(2); let z: f32 = f;",
		"let f = 1.5; f += id(2); let z: f32 = f;",
		"let f = 1.5; let n = f + id(id(2)); let z: f32 = f;",
		"let f = 1.5; let n = f + -id(2); let z: f32 = f;",
		"let f = 1.5; let n = f + same(1, 2); let z: f32 = f;",
		"let f = 1.5; let n = f * (id(2) + 1); let z: f32 = f;",
		"let f = 1.5; let n = f + id(5000000000); let z: f32 = f;",
		"let k = 2; let f = 1.5; let n = f + id(k); let z: f32 = f;",
		"let f = 1.5; print(f + 2); let z: f32 = f;",
		"let f = 1.5; print(f + (id(2) + 1)); let z: f32 = f;",
		"let f = 1.5; print(f + (mb(2).v + 1)); let z: f32 = f;",
		"let f = 1.5; let n = f + (mb(2).v + 1); let z: f32 = f;",
		"let f = 1.5; let n = f + (2 + 1); let z: f32 = f;",
		"let f = 1.5; let n = f + (if on { 2 } else { id(3) }); let z: f32 = f;",
		"let f: f64 = 1.5; let n = f + (id(2) + 1);",
		"let f: f32 = 1.5; print(f + (id(2) + 1));",
		"let f: f64 = 1.5; let k: i32 = 2; let n = same(f, k);",
		"let f: f64 = 1.5; let k: i32 = 2; let n = same(k, f);",
		"let f: f64 = 1.5; let k = 2; let n = same(f, k);",
		"let f: f64 = 1.5; let k = 2; let n = same(k, f);",
		"let f: f64 = 1.5; let k = 2; let n = same(f, id(k));",
		"let f: f64 = 1.5; let k = 2; let n = same(id(k), f);",
		"let f: f64 = 1.5; let k = 2; let n = same(mb(k).v, f);",
		"let k = 2; let n = same(1.5, k);",
		"let k = 2; let n = same(k, 1.5);",
		"let k = 2; let n = same(1.5, id(k));",
		"let k: i32 = 2; let n = same(1.5, k);",
		"let k: i32 = 2; let n = same(1.5, mb(k).v);",
		"let f: f64 = 1.5; let n = same(7 % 4, f);",
		"let f: f64 = 1.5; let n = same(f, 7 % 4);",
		"let f: f64 = 1.5; let n = same(id(7 % 4), f);",
		"let f: f64 = 1.5; let n = same(f, mb(7 % 4).v);",
		"let k = 2; let n: f32 = k + 1;",
		"let k = 2; let n: f32 = id(k) + 1;",
		"let k: i32 = 2; let n: f32 = k + 1;",
		"let k: i32 = 2; let n: f32 = mb(k).v + 1;",
		"let k = 2; let n: f32 = 1 + mb(k).v;",
		"let k = 2; let n: f32 = mb(k).v;",
		"let k = 2; let n: f32 = mb(k).v + mb(1).v;",
		"let k = 2; let f: f64 = same(1.5, k);",
		"let k = 2; let j = 3; let n = same(k, j); let z: u8 = n;",
		"let k = 2; let g = 1.5; let n = same(g, k);",
		"let k = 2; let g = 1.5; let n = same(k, g);",
		"let f: f64 = 1.5; let k = 2; let n = same([f], [k]);",
		"let k = 2; let n = same([1.5], [k]);",
		"let k = 2; let n = same((1.5, 1), (k, 1));",
		"let f: f64 = 1.5; let k = 2; let n = same(mb(f), mb(k));",
		"let k = 2; let n: f32 = id(k) + id(1);",
		"let k = 2; let n: f32 = id(1) + id(k);",
		"let k = 2; let n: f32 = mb(1).v + mb(k).v;",
		"let k = 2; let n: f32 = mb(k).v + id(1);",
		"let k = 2; let n: f32 = id(k) + mb(1).v;",
		"let k = 2; let n: f32 = k + id(1);",
		"let k = 2; let n: f32 = k + mb(1).v;",
		"let k: i32 = 2; let n: f32 = k + id(1);",
		"let k: i32 = 2; let n: f32 = k + mb(1).v;",
		"let k: i32 = 2; let n: f32 = mb(k).v + mb(1).v;",
		"let k = 2; let n = same(1.5, mb(k).v);",
		"let k = 2; let n = same(2.5, id([k])[0]);",
		"let k = 2; let n: f32 = k + (id(1) + 1);",
		"let k = 2; let n: f32 = -k + id(1);",
		"let k = 2; let n: f64 = k * id(1);",
		"let k = 2; let p: f64 = 1.5; let n = p + (k + id(1));",
		"let k = 2; let n: f32 = id(1) + id(2);",
		"let k = 2; let n: Bx[f32] = Bx { v: k + id(1) };",
		"let k = (2, 1); let n: f32 = k.0 + id(1);",
		"let k = 2; let n: f32 = k + id(1.5);",
		"let k = 2; let n: f32 = 1.5 + k;",
		"let k = 2; let n: f32 = k + id(1) + 2.5;",
		"let k = 2; let n: f32 = if on { k + id(1) } else { 2.5 };",
		"let k = 2; let w = k + id(1); let n: f32 = w;",
		"let f: f64 = 1.5; let n = same(mb(7 % 4).v, f);",
		"let f: f64 = 1.5; let n = same(mb(mb(7 % 4)).v.v, f);",
		"let f: f64 = 1.5; let n = same(id([7 % 4])[0], f);",
		"let f: f64 = 1.5; let n = same(mb(7).v, f);",
		"let f: f64 = 1.5; let n = same(mb((7 % 4, 1)).v.0, f);",
		"let f: f64 = 1.5; let n = same(-mb(7 % 4).v, f);",
		"let f: f64 = 1.5; let n = same(-id(7 % 4), f);",
		"let n = same(mb(7 % 4).v, 1.5);",
		"let n = same(1.5, mb(7 % 4).v);",
		"let n = same(id(7 % 4), 1.5);",
		"let f: u8 = 1; let n = same(mb(7 % 4).v, f);",
		"let s = \"a\"; let n = same(mb(7 % 4).v, s);",
		"let s = \"a\"; let n = same(id(7 % 4), s);",
		"let s = \"a\"; let n = same(mb(7).v, s);",
		"let s = \"a\"; let n = same(id(7), s);",
	})
}

// The destination or the operand beside a generic call gives it its type
// arguments. A tuple literal in an array takes the element type of the
// destination. A later use types an enum that an argument leaves open.
func TestSelfHostCheckGivenGenericCallAgreesWithGo(t *testing.T) {
	linesAgreeWithGo(t, "import \"std/option\";\n"+callPartPrelude, "\n}\nfunction main(): i32 { run(true, 3); return 0; }\n", []string{
		"let t: f64 = id(7 % 2);",
		"let t: f64[] = [id(7 % 2)];",
		"let t: f64[] = [7 % 2, 2.5];",
		"let t: f64[] = [7 % 2];",
		"let t: f64[] = [2.5, id(7 % 2)];",
		"let t: f64[] = [id(7 % 2), id(2.5)];",
		"let t: f64[] = [id(n), 2.5];",
		"let t: f32[] = [id(2), 2.5];",
		"let q: u8 = Some(3.5).unwrap_or_else(() => 1);",
		"let q: u8 = Some(3.5).unwrap_or_else(() => 2.5);",
		"let q: u8 = Some(3.5).unwrap_or(n);",
		"let q: u8 = Some(3.5).unwrap_or(2.5);",
		"let q: u8 = Some(3).unwrap_or(4.5);",
		"let q: u8 = Some(3).unwrap_or_else(() => 4);",
		"let q: f64 = Some(3).unwrap_or_else(() => 4.5);",
		"let q = Some(3).unwrap_or_else(() => 4.5);",
		"let a = id(Some(None)); let b: Option[Option[u8]] = a;",
		"let a = Some(None); let b: Option[Option[u8]] = a;",
		"let a = id([None]); let b: Option[u8][] = a;",
		"let a = id((None, 1)); let b: (Option[u8], i32) = a;",
		"let a = mb(None); let b: Bx[Option[u8]] = a;",
		"let a = id(mb(None)); let b: Bx[Option[u8]] = a;",
		"let x: i64 = 5; let k: u8 = 2; let r = (k, 2) == (x, x);",
		"let x: i64 = 5; let k: u8 = 2; let r = id(k) == x;",
		"let x: i64 = 5; let k: u8 = 2; let r = id((k, 2)) == (x, x);",
		"let x: i64 = 5; let k: u8 = 2; let r = id((k, k)) == (x, x);",
		"let x: i64 = 5; let k: u8 = 2; let r = (x, x) == id((k, 2));",
		"let x: i64 = 5; let k: u8 = 2; let r = id([k]) == [x];",
		"let x: i64 = 5; let k: u8 = 2; let r = [k] == [x];",
		"let x: i64 = 5; let k: u8 = 2; let r = id([2]) == [x];",
		"let x: i64 = 5; let r = id((2, 2)) == (x, x);",
		"let a: (u16, u16)[] = [(n, n)];",
		"let a: (u16, u16)[] = [(n, n), (id(5), 1)];",
		"let a: (u16, u16)[] = [(id(5), 1), (n, n)];",
		"let a: (u16, u16)[] = [(5, 1), (n, n)];",
		"let a: (u16, u16)[] = [(id(n), 1), (n, n)];",
		"let a: (u16, u16) = (id(n), n);",
		"let a: u16[] = [id(5), n];",
		"let a: u16[][] = [[id(5), 1], [n, n]];",
		"let k: u16 = 2; let a: (u16, u16)[] = [(n, n), (k, k)];",
		"let k: u16 = 2; let a: (u16, u16)[] = [(k, k), (n, n)];",
		"let k: u16 = 2; let a: u16[][] = [[k, k], [n, n]];",
		"let k: u16 = 2; let a: (u16, u16)[] = [(k, 1), (n, n)];",
		"let k: u16 = 2; let a: (u16, u16)[] = [(1, k), (n, n)];",
		"let k: u16 = 2; let a: Option[u16][] = [Some(k), Some(n)];",
		"let k: u16 = 2; let a = [(k, k), (n, n)];",
		"let a: Bx[u16][] = [id(mb(5)), mb(n)];",
		"let a: Option[u16][] = [Some(id(5)), Some(n)];",
		"let a: Option[u16][] = [id(Some(5)), Some(n)];",
		"let a: (u16, u16)[] = [id((5, 1)), (n, n)];",
		"let a: (u16, u16)[] = [(id(n), id(n)), (n, n)];",
		"let a: (u16, u16)[] = [(id(5), id(5)), (1, 2)];",
		"let k: u16 = 2; let p = (n, n); let a: (u16, u16)[] = [p];",
		"let k: u16 = 2; let p = (n, n); let a: (u16, u16)[] = [p, (k, k)];",
		"let k: u16 = 2; let p = (n, n); let a: (u16, u16)[] = [(k, k), p];",
		"let k: u16 = 2; let p = (n, n); let a: (u16, u16) = p;",
		"let k: u16 = 2; let a: (u16, u16)[] = [(k, k), (n, \"a\")];",
		"let k: u16 = 2; let a: (u16, u16)[] = [(k, k), (n, n), (300000, 1)];",
		"let k: i32 = 2; let a: (u16, u16)[] = [(n, n), (k, k)];",
		"let k: u16 = 2; let a: ((u16, u16), i32)[] = [((n, n), 1), ((k, k), 2)];",
		"let k: u16 = 2; let a: (Option[u16], i32)[] = [(Some(n), 1), (Some(k), 2)];",
		"let k: u16 = 2; let a: (u16[], i32)[] = [([n], 1), ([k], 2)];",
		"let k: f32 = 2.0; let a: (f64, i32)[] = [(k, 1), (2.5, 2)];",
		"let a = (None, 1); let b: (Option[u8], i32) = a;",
		"let a = id((None, 1)); let b: (Option[u8], u8) = a;",
		"let a = id((1, None)); let b: (i32, Option[u8]) = a;",
		"let a = id(([None], 1)); let b: (Option[u8][], i32) = a;",
		"let a = id(Some((None, 1))); let b: Option[(Option[u8], i32)] = a;",
		"let a = id((None, \"a\")); let b: (Option[u8], string) = a;",
		"let a = id((None, None)); let b: (Option[u8], Option[string]) = a;",
		"let a: (Option[u8], i32) = id((None, 1));",
		"let x: i64 = 5; let k: u8 = 2; let r = mb(k) == mb(x);",
		"let x: i64 = 5; let k: u8 = 2; let r = id(mb(k)) == mb(x);",
		"let x: i64 = 5; let k: u8 = 2; let r = Some(k) == Some(x);",
		"let x: i64 = 5; let k: u8 = 2; let r = id(Some(k)) == Some(x);",
		"let x: i64 = 5; let k: u8 = 2; let r = id(Some(k)) == id(Some(x));",
		"let x: i64 = 5; let k: u8 = 2; let p = (x, x); let r = id((k, 2)) == p;",
		"let x: i64 = 5; let k: u8 = 2; let p = (k, k); let r = id((x, x)) == p;",
		"let x: i64 = 5; let k: u8 = 2; let p = (k, k); let r = id(p) == (x, x);",
		"let x: i64 = 5; let k: u8 = 2; let r = id((k, 2)) != (x, x);",
		"let x: i64 = 5; let k: u8 = 2; let r = id((k, 2)) < (x, x);",
		"let x: i64 = 5; let k: u8 = 2; let r = (k, 2) < (x, x);",
		"let x: i64 = 5; let k: u8 = 2; let r = same((k, 2), (k, k)) == (x, x);",
		"let x: f64 = 5.0; let k: u8 = 2; let r = id((k, 2)) == (x, x);",
		"let x: i8 = 5; let k: u8 = 2; let r = id((k, 2)) == (x, x);",
	})
}
