package e2ecompiler

import "testing"

// Tuples in the fields of a struct literal, and in arrays at the same depth,
// join part by part. A read of calls of integer literals takes the type beside
// it (#22303).
func TestSelfHostCheckLiteralFieldsJoinAgreesWithGo(t *testing.T) {
	before := "struct Two[T] { a: T, b: T }\nfunction id[T](v: T): T { v }\n" +
		"function main(): i32 {\n  let c = true;\n  let x: f32 = 1.5;\n  let n = 1;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let t = Two { a: (5000000000, 1), b: (2.5, 1) };",
		"let t = Two { a: (2, 2.5), b: (2.5, 1) }; let z: Two[(f32, f64)] = t;",
		"let t = Two { a: (2, 2.5), b: (2.5, 1) }; let z: Two[(i32, f64)] = t;",
		"let t = Two { a: (n, 1), b: (2, 5000000000) }; let z: i32 = t.a.1;",
		"let t = Two { a: ((n, 1), 1), b: ((3, 2), 5000000000) };",
		"let t = Two { a: (2, 1), b: (true, 1) };",
		"let t = Two { a: [id(2), 3][0], b: 2.5 };",
		"let t = Two { a: (id(2), 3).0, b: 2.5 };",
		"let t = Two { a: id([2, 3])[0], b: 2.5 };",
		"let t = Two { a: 2.5, b: id([2, 3])[0] };",
		"let t = Two { a: [2.5, 3][0], b: 4 }; let f: f32 = t.b;",
		"let t = Two { a: [2.5, 3][0], b: 4 }; let f: i32 = t.b;",
		"let a = [if c { [1, 2][0] } else { 2.5 }, x];",
		"let a = [if c { 1 } else { 2.5 }, 1.5]; let f: f32 = a[0];",
		"let a = [[id(2), 3][0], 2.5]; let f: f32 = a[0];",
		"let a = [[(2, 2.5)], [(2.5, 1)]]; let f: f32 = a[0][0].0;",
		"let a = [[(2, 2.5)], [(true, 1)]];",
		"let a = [[[(2, 2.5)]], [[(2.5, 1)]]]; let f: i32 = a[0][0][0].0;",
		"let t = Two { a: [(2, 2.5)], b: [(2.5, 1)] }; let f: f32 = t.a[0].0;",
		"let a = [[id(2), 3][0], 5000000000]; let f: i32 = a[0];",
		"let a = [[id(2), 3][0], x]; let f: f32 = a[0];",
		"let a = [[(c, 2)], [(true, 5000000000)]]; let z: i64 = a[0][0].1;",
		"let a = [[(true, 5000000000)], [(c, 2)]]; let z: i32 = a[1][0].1;",
		"let a = [[(c, n), (c, 2)], [(true, 5000000000)]]; let z: i64 = a[0][1].1;",
		"let k: i32 = 7; let a = [[(c, 2), (c, k)], [(true, 5000000000)]];",
		"let a = [[(c, 2), (c, 6000000000)], [(true, 5)]];",
		"let a = [[((c, 2), 1)], [((true, 5000000000), 1)]];",
		"let a = [[(c, 2)], [(true, 2.5)]]; let z: f64 = a[0][0].1;",
		"let z: f64 = -[2, 3][0];",
		"let z: i64 = -[id(2), 3][0];",
	})
}
