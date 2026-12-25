package e2ecompiler

import "testing"

// A field of the result of a generic call is a float when an argument gives
// the type parameter a float. The integer literals of the other arguments
// become floats too (#20905).
func TestSelfHostCheckCallResultFieldAgreesWithGo(t *testing.T) {
	before := "struct Box[T] {\n  v: T,\n}\n" +
		"function mk[T](v: T): Box[T] {\n  return Box { v: v };\n}\n" +
		"function hr[T](a: T, c: T): T {\n  return a;\n}\n" +
		"function pr[T](a: T, c: T): (T, T) {\n  return (a, c);\n}\n" +
		"function main(): i32 {\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let q = hr(Box { v: 2 }, Box { v: 2.5 }).v;",
		"let q = hr(Box { v: 2 }, Box { v: 2.5 }).v; let g: boolean = q;",
		"let q = hr(Box { v: 2 }, Box { v: 2.5 }).v; let w: f32 = q;",
		"let q = hr((2, 1), (2.5, 1)).0; let g: boolean = q;",
		"let q = pr(Box { v: 2 }, Box { v: 2.5 }).0.v; let g: boolean = q;",
		"let q = hr(mk(2), mk(2.5)).v; let g: boolean = q;",
		"let q = hr([2], [2.5])[0]; let g: boolean = q;",
		// Integer arguments only keep the integer.
		"let q = hr(Box { v: 2 }, Box { v: 3 }).v; let g: boolean = q;",
	})
}
