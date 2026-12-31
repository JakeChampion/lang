package e2ecompiler

import "testing"

// A field of a generic struct literal reads a part of a composite literal
// that holds an integer literal local. Beside a float field, the float gives
// the type parameter, and the read has the E043 (#20856).
func TestSelfHostCheckLocalPartFieldAgreesWithGo(t *testing.T) {
	before := "struct Two[T] { a: T, b: T }\nstruct Box[T] { v: T }\n" +
		"function main(): i32 {\n  let x = 1;\n  let y: i64 = 2;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let t = Two { a: [x][0], b: 2.5 };",
		"let t = Two { a: (x, 1).0, b: 2.5 };",
		"let t = Two { a: [x, 2][0], b: 2.5 };",
		"let t = Two { a: [2, x][0], b: 2.5 };",
		"let t = Two { a: 2.5, b: [x, 2][0] };",
		"let t = Two { a: [(x, 1)][0].0, b: 2.5 };",
		"let t = Two { a: Box { v: x }.v, b: 2.5 };",
		"let t = Two { a: [x][0], b: [2.5][0] };",
		"let t = Two { a: 2.5, b: [x][0] };",
		// A typed part gives the read its type.
		"let t = Two { a: [x, y][0], b: 2.5 };",
		// An integer field settles the local.
		"let t = Two { a: [x][0], b: 2 as u8 };",
		"let t = Two { a: (x, 1).0, b: 2 as u8 };",
		"let t = Two { a: [x][0], b: 2 }; let q: Two[u8] = t;",
	})
}
