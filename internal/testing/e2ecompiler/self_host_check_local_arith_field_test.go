package e2ecompiler

import "testing"

// A field of a generic struct literal is arithmetic on an integer literal
// local, beside a float field. A later use settles the float, and the E043
// of the integer field names the settled width (#20833).
func TestSelfHostCheckLocalArithFieldAgreesWithGo(t *testing.T) {
	before := "struct Two[T] { a: T, b: T }\nfunction main(): i32 {\n  let x = 1;\n  let z = 2.5;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let t = Two { a: x, b: 2.5 }; let f: f32 = t.b;",
		"let t = Two { a: x + 1, b: 2.5 }; let f: f32 = t.b;",
		"let t = Two { a: -x, b: 2.5 }; let f: f32 = t.b;",
		"let t = Two { a: x + 1, b: 2.5 };",
		"let t = Two { a: x + 1, b: 2 }; let f: u8 = t.b;",
		"let t = Two { a: x + 1, b: 2 }; let f: u8 = t.b; let g: i64 = x;",
		"let t = Two { a: x + 1, b: x }; let f: u8 = t.b;",
		"let t = Two { a: z + 1, b: 2 }; let f: f32 = t.b;",
	})
}
