package e2ecompiler

import "testing"

// A value block that is a field of a generic struct literal has no
// destination. A branch that is a generic call of a literal joins the other
// branches, as in the value of a local (#20896).
func TestSelfHostCheckFieldBlockOpenCallAgreesWithGo(t *testing.T) {
	before := "struct Box[T] {\n  v: T,\n}\n" +
		"struct W[T] {\n  b: Box[T],\n}\n" +
		"struct V[T] {\n  b: T,\n}\n" +
		"struct P[T] {\n  a: T,\n  b: T,\n}\n" +
		"function idt[T](v: T): T {\n  return v;\n}\n" +
		"function main(): i32 {\n  let c = true;\n  let u: u8 = 1;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let t = W { b: if (c) { idt(Box { v: 2 }) } else { Box { v: 2.5 } } };",
		"let t = W { b: if (c) { idt(Box { v: 2 }) } else { Box { v: 2.5 } } }; let g: boolean = t;",
		"let t = V { b: if (c) { idt(Box { v: 2 }) } else { Box { v: 2.5 } } }; let g: boolean = t;",
		"let t = W { b: match (u) { 0 => idt(Box { v: 2 }), _ => Box { v: 2.5 } } };",
		"let t = W { b: if (c) { Box { v: 2 } } else { idt(Box { v: 2.5 }) } }; let g: boolean = t;",
		"let t = W { b: if (c) { idt(Box { v: 2.5 }) } else { Box { v: 2 } } };",
		"let t = W { b: if (c) { idt(Box { v: 2 }) } else { Box { v: 3 } } }; let g: boolean = t;",
		// A destination, a scalar and literal branches do not change.
		"let t: W[f64] = W { b: if (c) { idt(Box { v: 2 }) } else { Box { v: 2.5 } } };",
		"let t = V { b: if (c) { idt(2) } else { 2.5 } }; let g: boolean = t;",
		"let t = P { a: if (c) { idt(2) } else { 2.5 }, b: 1.5 };",
		"let t = W { b: if (c) { Box { v: 2 } } else { Box { v: 2.5 } } };",
		// The same block in other places.
		"let t = if (c) { idt(Box { v: 2 }) } else { Box { v: 2.5 } }; let g: boolean = t;",
		"let t = [if (c) { idt(Box { v: 2 }) } else { Box { v: 2.5 } }];",
		"let t = Some(if (c) { idt(Box { v: 2 }) } else { Box { v: 2.5 } });",
	})
}
