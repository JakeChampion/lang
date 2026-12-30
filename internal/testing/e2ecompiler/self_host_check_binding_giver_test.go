package e2ecompiler

import "testing"

// A generic call with a destination has a float literal at an integer of the
// destination. The destination gives the binding of the type parameter only
// when no argument gives it. A typed argument gives it. A literal argument
// next to an array argument whose elements do not join gives it (#20843).
func TestSelfHostCheckBindingGiverAgreesWithGo(t *testing.T) {
	before := "function idg2[T](xs: T[], y: T): T { return y; }\n" +
		"function pr[T](x: T, y: T): T { return y; }\n" +
		"function pr2[T, U](x: T, y: T, z: U): U { return z; }\n" +
		"function first[T](xs: T[]): T { return xs[0]; }\n" +
		"function mk[T](x: T, y: T): T[] { return [x, y]; }\n" +
		"function id[T](x: T): T { return x; }\n" +
		"struct Box[T] { v: T }\n" +
		"function bx[T](x: T, y: T): Box[T] { return Box { v: y }; }\n" +
		"function main(): i32 {\n  let q: u16 = 3;\n  let b8: u8 = 3;\n  let r: f32 = 1.5;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		// An array whose elements do not join binds nothing.
		"let f: u8 = idg2([1.5, true], 2 as u16);",
		"let f: u8 = idg2([true, 1.5], 2 as u16);",
		"let f: u8 = first([1.5, true]);",
		"let f: u8 = idg2([1.5, true], 2);",
		"let f: u8 = idg2([1.5, true], 2.5);",
		"let f: u8 = idg2([1.5, true], 2 as u8);",
		"let f: u8 = idg2([true, 1.5], 2.5);",
		"let f: u8 = idg2([true, 1], 2.5);",
		"let f: u8 = idg2([true, 1], 2 as u16);",
		"let f: u16 = idg2([2.5, true], q);",
		// A typed argument gives the binding.
		"let f: u8 = idg2([1.5], 2 as u16);",
		"let f: u8 = idg2([1.5, 2], 2 as u16);",
		"let f: u8 = pr(2.5, 2 as u16);",
		"let f: u8 = pr(q, (2.5, 1).0);",
		"let f: u8 = pr(q, if (q > 1) { 2.5 } else { 1.5 });",
		"let f: u8 = pr(q, [2][0]);",
		"let f: u8 = pr(2 as u16, 2.5);",
		"let f: u8 = pr(2.5, q);",
		"let f: u8 = pr(q, 2.5);",
		"let f: u8[] = mk(2.5, q);",
		"let f: u8 = pr(id(q), 2.5);",
		"let f: u8 = pr2(q, 2.5, 2.5);",
		"let f: u8 = pr(2.5, \"s\");",
		"let f: u8 = pr(\"s\", 2.5);",
		"let f: u8 = idg2([q], 2.5);",
		"let f: u8 = idg2([2.5], q);",
		"let f: u8 = pr(2.5, 2u8);",
		"let f: u8 = pr(2.5, 1 as u8);",
		"let f: u8 = pr(1 as u8, 2.5);",
		"let f: Option[u8] = pr(Some(2.5), Some(1 as u16));",
		"let f: Box[u8] = bx(2.5, b8);",
		"let f: u8 = first([b8, 2.5]);",
		"let f: u8 = idg2([2.5, 1.5], b8);",
		// The destination gives the binding.
		"let f: u8 = pr(2.5, 2.5);",
		"let f: u8 = pr(2.5, 2);",
		"let f: u8 = idg2([1], 2.5);",
		"let f: u8 = idg2([1.5], 2.5);",
		"let f: u8 = first([1.5]);",
		"let f: u8[] = mk(2.5, 1);",
		"let f: u8 = pr(2.5, 1 + 1);",
		"let f: (u8, u8) = pr((2.5, 1), (1, 2 as u8));",
		"let f: (u8, u8) = pr((2.5, 1), (1, 2));",
		"let f: Option[u8] = pr(Some(2.5), None);",
		"let f: Box[u8] = bx(2.5, 1);",
		// No diagnostic.
		"let f: u8 = pr(b8, 2);",
		"let f: u8 = pr(2, b8);",
		"let f: f32 = pr(r, 2.5);",
		"let f: f32 = pr(2.5, r);",
		"let f: f32 = pr(r, 2);",
		"let f: f64 = pr(2, 2.5);",
	})
}
