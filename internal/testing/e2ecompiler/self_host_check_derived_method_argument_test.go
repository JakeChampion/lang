package e2ecompiler

import "testing"

// The receiver of a derived method and its argument have one type (#22342).
func TestSelfHostCheckDerivedMethodArgumentAgreesWithGo(t *testing.T) {
	before := "import \"core/cmp\";\n@derive(cmp.Eq)\nstruct Box[T] {\n  v: T,\n}\n" +
		"@derive(cmp.Eq)\nenum Maybe[T] {\n  Nothing,\n  Just(T),\n}\n" +
		"function main(): i32 {\n  let q: i64 = 7;\n  let u: u8 = 7;\n  let f: f32 = 0.5;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let a = Box { v: 2 }; let b = Box { v: 3 }; let r = a.eq(b); let w = a.v + 5000000000;",
		"let a = Box { v: 2 }; let b = Box { v: 3 }; let r = a.eq(b); let w = b.v + 5000000000;",
		"let a = Box { v: 2 }; let b = Box { v: 300 }; let r = a.eq(b); let w = a.v + u;",
		"let a = Box { v: 2 }; let r = a.eq(Box { v: q }); let w: i32 = a.v;",
		"let a = Box { v: 2 }; let r = a.eq(Box { v: 5000000000 });",
		"let a = Box { v: q }; let r = a.eq(Box { v: 2 });",
		"let a = Box { v: u }; let r = a.eq(Box { v: 300 });",
		"let a = Box { v: \"x\" }; let r = a.eq(Box { v: 2 });",
		"let a = Box { v: q }; let r = a.eq(Box { v: f });",
		"let r = Box { v: 2 }.eq(Box { v: q });",
		"let a = Just(2); let r = a.eq(Just(q)); let w: i32 = a.eq(Nothing);",
		"let a = Just(2); let b = Just(3); let r = a.eq(b);",
	})
}
