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
