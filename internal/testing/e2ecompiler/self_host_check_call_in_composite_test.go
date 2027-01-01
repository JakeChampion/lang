package e2ecompiler

import "testing"

// A generic call of a composite literal keeps its number literals open when it
// is a part of an outer literal (#22252).
func TestSelfHostCheckGenericCallInCompositeAgreesWithGo(t *testing.T) {
	before := "import \"std/option\";\nstruct Box[T] {\n  v: T,\n}\n" +
		"function ident[T](a: T): T {\n  return a;\n}\n" +
		"function two[T](a: T, b: T): T {\n  return a;\n}\n" +
		"function main(): i32 {\n  let q: i32 = 4;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let a = (ident((2, 1)), 1); let r: i64 = a.0.0;",
		"let a = (1, ident((2, 1))); let r = a.1.1 + 5000000000;",
		"let a = [ident((2, 1))]; let r = a[0].1 + 5000000000;",
		"let a = (two((2, 1), (3, 4)), 1); let r = a.0.0 + 5000000000;",
		"let a = ((ident((2, 1)), 1), 1); let r = a.0.0.0 + 5000000000;",
		"let a = (ident((2, 1)), 1); let r: (u8, i32) = a.0;",
		"let a = Box { v: ident([2]) }; let r: Box[u8[]] = a;",
		"let a = Some(ident([2])); let r: Option[u8[]] = a;",
		"let a = (ident((300, 1)), 1); let r: u8 = a.0.0;",
		"let a = (ident((5000000000, 1)), 1); let r: i32 = a.0.0;",
		"let a = (ident((q, 1)), 1); let r = a.0.0 + 5000000000;",
		"let a = (ident((q, 1)), 1); let r = a.0.1 + 5000000000;",
		"let t = (3, 1); let a = (ident(t), 1); let r = t.0 + 5000000000;",
	})
}

// A read of an outer literal reaches the generic call in it, so the use of the
// read gives the call its type (#22271).
func TestSelfHostCheckDirectReadOfGenericCallAgreesWithGo(t *testing.T) {
	before := "import \"std/option\";\nstruct Box[T] {\n  v: T,\n}\n" +
		"function ident[T](a: T): T {\n  return a;\n}\n" +
		"function two[T](a: T, b: T): T {\n  return a;\n}\n" +
		"function main(): i32 {\n  let xs: i32[] = [1, 2];\n  let q: i64 = 5;\n  let u: u8 = 5;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let r = (ident((2, 1)), 1).0.0 + 5000000000;",
		"let r = [ident((2, 1)), (3, 4)][1].1 + 5000000000;",
		"let r = Box { v: ident((2, 1)) }.v.0 + 5000000000;",
		"let r = (ident((2, 1)), 1).0.0 == 5000000000;",
		"let r = 5000000000 == (ident((2, 1)), 1).0.0;",
		"let r = [ident(2)][0] == 5000000000;",
		"let r = (ident((5000000000, 1)), 1).0.0 + 1; let w: i32 = r;",
		"let r = ident(Box { v: (5000000000, 1) }).v.0 + 1; let w: i32 = r;",
		"let r = (ident((2, 1)), 1).0.0 + q;",
		"let r = (ident((300, 1)), 1).0.0 + u;",
		"let r = (ident((2.5, 1)), 1).0.0 + 1;",
		"let r = (xs.len(), 1).0 + 5000000000;",
		"let r = ([xs.len(), 4], 1).0[1] + 5000000000;",
		"let r = two((ident((2, 1)), 1).0, (5000000000, 1)).0;",
		"let r = (ident((2, 1)), 1).0; let w = r.0 + 5000000000;",
	})
}

// A number that a part of a generic call gives stays open in a composite
// local (#22275).
func TestSelfHostCheckCallPartInCompositeLocalAgreesWithGo(t *testing.T) {
	before := "import \"std/option\";\nstruct Box[T] {\n  v: T,\n}\n" +
		"function ident[T](a: T): T {\n  return a;\n}\n" +
		"function main(): i32 {\n  let q: i64 = 7;\n  let u: u8 = 7;\n  let x = 7;\n  let f: f32 = 0.5;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let a = (ident((2, 1)).0, 3); let r = a.0 + 5000000000;",
		"let a = [ident((2, 1)).0, 3]; let r = a[0] + 5000000000;",
		"let a = (ident([2, 1])[0], \"s\"); let r = a.0 + 5000000000;",
		"let a = Some(ident((2, 1)).0); let r = a.unwrap_or(1) + 5000000000;",
		"let a = Some([2, 1][0]); let r = a.unwrap_or(1) + 5000000000;",
		"let a = ([ident(2)][0], 3); let r = a.0 + 5000000000;",
		"let a = (ident((2, 1)).0 + 1, 3); let r = a.0 + 5000000000;",
		"let a = Box { v: ident((2, 1)).0 }; let r = a.v + 5000000000;",
		"let a = Box { v: (ident((2, 1)).0, 1) }; let r = a.v.0 + 5000000000;",
		"let a = Box { v: ([2, 1][0], 1) }; let r = a.v.0 + 5000000000;",
		"let a = (ident((x, 1)).0, 3); let r = a.0 + 5000000000;",
		"let a = (ident((q, 1)).0, 3); let r: i32 = a.0;",
		"let a = (ident((300, 1)).0, 3); let r: u8 = a.0;",
		"let a = (ident((2, 1)).0, 3); let r: i32 = a.0; let w: i64 = a.0;",
		"let a = [ident((2, 1)).0, 4.5]; let r = a[0] + f;",
		"let a = Box { v: ident((2.5, 1)).0 }; let r = a.v + f;",
	})
}

// A wide literal in the receiver of a method call gives its width to the
// method before the call reads its type arguments.
func TestSelfHostCheckWideReceiverAgreesWithGo(t *testing.T) {
	before := "import \"std/option\";\n" +
		"function ident[T](a: T): T {\n  return a;\n}\n" +
		"function last[T](a: T, b: T): T {\n  return b;\n}\n" +
		"function main(): i32 {\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"print(Some(Some(5000000000)).unwrap_or(None).unwrap_or(2));",
		"print(ident(Some(Some(5000000000))).unwrap_or(None).unwrap_or(2));",
		"print(last(None, Some(5000000000)).unwrap_or(2));",
		"print(ident(Some([5000000000])).unwrap_or([1])[0] + 1);",
	})
}

// A read of an array or a tuple literal does not give the type of a literal to
// an open local beside it. A typed value gives its type.
func TestSelfHostCheckReadOfAnOpenLocalInALiteralAgreesWithGo(t *testing.T) {
	before := "function mk[U](xs: i32[], ys: U[]): U { ys[0] }\nfunction main(): i32 {\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let o = mk([1], []); let n = [o, 1][0];",
		"let o = mk([1], []); let n = (o, 1).0;",
		"let o = mk([1], []); let n = [(o, 1)][0].0;",
		"let o = mk([1], []); let n = [[o], [1]][0][0];",
		"let o = mk([1], []); let n: i64 = [o, 1][0];",
		"let o = mk([1], []); let n = [o, 1][0] + 5000000000;",
		"let o = mk([1], []); let w: i64 = 2; let n = [o, w][0];",
	})
}

// The type that a use gives to the result of a method sets the width of the
// wide literals in the receiver.
func TestSelfHostCheckWideReceiverTakesTheTypeOfItsUse(t *testing.T) {
	before := "import \"std/option\";\n" +
		"struct Box[T] {\n  v: T[]\n}\n" +
		"function (b: Box[T]) first(): T {\n  return b.v[0];\n}\n" +
		"function (b: Box[T]) all(): T[] {\n  return b.v;\n}\n" +
		"function ident[T](a: T): T {\n  return a;\n}\n" +
		"function tu(x: u64): i32 {\n  return 1;\n}\n" +
		"function main(): i32 {\n  let u: u64 = 3;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let x: u64 = Some(Some(5000000000)).unwrap_or(None).unwrap_or(2);",
		"let x: u64 = ident(Some([5000000000])).unwrap_or([1])[0] + 1;",
		"let x: u64 = ident(ident(Box { v: [5000000000] })).first();",
		"let x: u64[] = ident(Box { v: [5000000000] }).all();",
		"let x: (u64, i32) = (ident(Box { v: [5000000000] }).first(), 1);",
		"let x = tu(ident(Box { v: [5000000000] }).first());",
		"u = ident(Box { v: [5000000000] }).first();",
		"let x: string = ident(Box { v: [5000000000] }).first();",
		"let x = ident(Some((5000000000, 1))).unwrap_or((1, 1)).0 + 1; let y: i64 = x;",
		"let x = Some([5000000000]).unwrap_or([1])[0] + 1; let y: i64 = x;",
		"let x = ident([Some(5000000000)])[0].unwrap_or(1) + 1; let y: i64 = x;",
	})
}

// The number that a method, a function or a read takes from a literal has the
// type of the value beside it.
func TestSelfHostCheckMethodOfALiteralTakesTheTypeBesideItAgreesWithGo(t *testing.T) {
	before := "import \"std/option\";\n" +
		"struct Box[T] {\n  v: T[]\n}\n" +
		"enum Held[T] {\n  Many(T[]),\n  Nothing,\n}\n" +
		"function (b: Box[T]) first(): T {\n  return b.v[0];\n}\n" +
		"function first_of[T](b: Box[T]): T {\n  return b.v[0];\n}\n" +
		"function (h: Held[T]) first(or: T): T {\n  return match h {\n    Many(xs) => xs[0],\n    Nothing => or,\n  };\n}\n" +
		"function ident[T](a: T): T {\n  return a;\n}\n" +
		"function second[T](a: T, b: T): T {\n  return b;\n}\n" +
		"function main(): i32 {\n  let u: u64 = 3;\n  let s: u8 = 3;\n  let f: f64 = 0.5;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let x = Box { v: [5000000000] }.first() + u;",
		"let x = u + first_of(Box { v: [18000000000000000000] });",
		"let x = u == ident(Box { v: [5000000000] }).first();",
		"let x = second(ident(ident(Box { v: [5000000000] })).first(), u);",
		"let x = Many([5000000000]).first(1) + u;",
		"let x = Some(Some(5000000000)).unwrap_or(None).unwrap_or(2) + u;",
		"let x: u64 = ident(Box { v: [5000000000] }).first() + 1;",
		"let x = (5000000000, 1).0 + u;",
		"let x = u - ([5, 1][0] + 1);",
		"let x = Box { v: [300] }.first() + s;",
		"let x = s + (300, 1).0;",
		"let x = Box { v: [s] }.first() + u;",
		"let x = Box { v: [5] }.first() + f;",
		"let x = Box { v: [\"a\"] }.first() + u;",
		"let x = ident([Some(5000000000)])[0].unwrap_or(1) + u;",
		"let x: Option[u64] = ident([Some(5000000000)])[0];",
	})
}
