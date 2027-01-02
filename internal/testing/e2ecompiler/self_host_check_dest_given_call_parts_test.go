package e2ecompiler

import "testing"

// A destination gives a generic call its type arguments only when each part of
// the argument fits. The operand beside a call is not a destination.
func TestSelfHostCheckDestGivenCallPartsAgreesWithGo(t *testing.T) {
	before := "struct Box[T] { v: T }\n" +
		"trait Shape { function (self: Self) side(): i32; }\n" +
		"struct Lit { n: i32 }\nimpl Shape for Lit { function (self: Lit) side(): i32 { return self.n; } }\n" +
		"function id[T](x: T): T { return x; }\n" +
		"function back(g: Lit): dyn Shape[] { return id([g]); }\n" +
		"function main(): i32 {\n  let g = Lit { n: 1 };\n  let k: u8 = 2;\n  let x: i64 = 5;\n  let n = 4;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let w: dyn Shape[] = id([g]);",
		"let w: dyn Shape[] = []; w = id([g]);",
		"let w: Box[dyn Shape] = id(Box { v: g });",
		"let w: Option[dyn Shape] = id(Some(g));",
		"let w: Option[dyn Shape[]] = id(Some([g]));",
		"let w: Option[u8] = id(Some(x));",
		"let w: f64[] = id([n]);",
		"let w: u8 = Some(3.5).unwrap_or_else(() => n);",
		"let w: (u16, u16)[] = [(k, k), (id(5), 1)];",
		"let a = id(Some(None)); let b: Option[Option[u8]] = a;",
		"let r = id((k, 2)) == (x, x);",
		"let r = (x, x) == id((k, 2));",
		"let r = id((2, 2)) == (x, x);",
		"let r = id([k]) == [x];",
		"let r = id([2]) == [x];",
	})
}
