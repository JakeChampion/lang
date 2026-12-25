package e2ecompiler

import "testing"

// A struct literal takes a tuple type and a function type as a written type
// argument, as the Go parser does.
func TestSelfHostStructLiteralTypeArgAgreesWithGo(t *testing.T) {
	before := "struct Box[T] {\n  v: T,\n}\n" +
		"struct Two[A, B] {\n  a: A,\n  b: B,\n}\n" +
		"function main(): i32 {\n  let xs = [1, 2, 3];\n  let i = 0;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let q = Box[(f64, i32)] { v: (2, 1) };",
		"let q = Box[(f64, i32)] { v: (2, 1) }; let g: boolean = q;",
		"let q = Box[(f64, i32)[]] { v: [(2, 1)] }; let g: boolean = q;",
		"let q = Box[((f64, i32), u8)] { v: ((2, 1), 3) }; let g: boolean = q;",
		"let q = Box[(f64, i32)] { v: (2, true) };",
		"let q = Box[(i32) => i32] { v: (x: i32) => x + 1 }; let n: boolean = q.v(2);",
		"let q = Box[(i32) => i32] { v: (x: string) => 1 };",
		"let q = Box[((i32) => i32)[]] { v: [(x: i32) => x + 1] }; let n: boolean = q.v.len();",
		"let q = Two[(i32, i32), (u8) => u8] { a: (1, 2), b: (x: u8) => x }; let g: boolean = q.a;",
		// An index in parentheses is not a type argument.
		"if (xs[(i + 1)] > 1) { print(\"a\"); }",
		"match xs[(i, 1).0] { 1 => { print(\"a\"); }, _ => { print(\"b\"); } }",
	})
}

func TestSelfHostStructLiteralTypeArgRuns(t *testing.T) {
	selfHostExitsZeroOnEveryTarget(t, "struct Box[T] {\n  v: T,\n}\n"+
		"function main(): i32 {\n"+
		"  let q = Box[(f64, i32)] { v: (2, 1) };\n"+
		"  let f = Box[(i32) => i32] { v: (x: i32) => x + 1 };\n"+
		"  let g = f.v;\n"+
		"  if (q.v.0 != 2.0 || q.v.1 != 1 || g(2) != 3) {\n    return 1;\n  }\n"+
		"  return 0;\n}\n")
}
