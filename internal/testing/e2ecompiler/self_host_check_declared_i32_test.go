package e2ecompiler

import "testing"

// A generic call keeps the i32 of a declared local beside an open local
// (#22222). A literal that i32 does not hold is then an E047.
func TestSelfHostCheckDeclaredI32BesideOpenLocalAgreesWithGo(t *testing.T) {
	before := "import \"std/option\";\nstruct Box[T] {\n  v: T,\n}\n" +
		"function ident[T](a: T): T {\n  return a;\n}\n" +
		"function two[T](a: T, b: T): T {\n  return a;\n}\n" +
		"function main(): i32 {\n  let q: i32 = 4;\n  let w: i64 = 4;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let t = 3; let r = two(t, q) + 5000000000;",
		"let t = 3; let r = two(q, t) + 5000000000;",
		"let t = 3; let r = 5000000000 + two(t, q + 1);",
		"let t = 3; let r = two(t, q) == 5000000000;",
		"let t = 3; let r = ident(two(t, q)) + 5000000000;",
		"let t = 3; let r = two(t, \"abc\".len()) + 5000000000;",
		"let t = (3, 1); let r = two(t, (q, 1)).0 + 5000000000;",
		"let t = (3, 1); let r = two((q, 1), t).0 + 5000000000;",
		"let t = (3, 1); let u = two(t, (q, 1)); let r = u.0 + 5000000000;",
		"let r = two((3, 1), (q, 1)).0 + 5000000000;",
		"let t = [3]; let r = two(t, [q])[0] + 5000000000;",
		"let t = [3]; let r = 5000000000 + two(t, [q])[0];",
		"let t = [3]; let r = two(t, [q])[0] == 5000000000;",
		"let t = [3]; let u = [q]; let r = two(t, u)[0] + 5000000000;",
		"let t = [3]; let r = two((t, 1), ([q], 2)).0[0] + 5000000000;",
		"let t = Some(3); let r = two(t, Some(q)).unwrap_or(1) + 5000000000;",
		"let t = Box { v: 3 }; let r = two(t, Box { v: q }).v + 5000000000;",
		// The other part stays open, and an i64 part takes the literal.
		"let t = (3, 1); let r = two(t, (q, 1)).1 + 5000000000;",
		"let t = (3, 1); let r = two(t, (w, 1)).0 + 5000000000;",
		"let t = 3; let r = two(t, w) + 5000000000;",
	})
}
