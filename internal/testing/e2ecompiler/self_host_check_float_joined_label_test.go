package e2ecompiler

import "testing"

// The E038 of a refused argument names the type parameter with a float at
// each part that only literals give, where one of them is a float literal
// (#20839).
func TestSelfHostCheckFloatJoinedLabelAgreesWithGo(t *testing.T) {
	before := "function idg2[T](xs: T[], y: T): T { return y; }\n" +
		"function idg3[T](xs: T[], y: T, z: T): T { return y; }\n" +
		"function pr[T](x: T, y: T): T { return y; }\n" +
		"function main(): i32 {\n  let x: i32 = 1;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let a = idg2([(1, 2.5)], (2.5, 1 as u8));",
		"let a = idg2([(1, 2.5)], (2.5, true));",
		"let a = idg2([(1, 2)], (true, 2.5));",
		"let a = idg3([(1, 2)], (1, 2.5), (true, 1));",
		"let a = idg3([(1, 2)], (true, 1), (1, 2.5));",
		"let a = pr((1, 2), (true, 2.5));",
		"let a = pr(Some((1, 2)), Some((true, 2.5)));",
		"let a = idg2([(1, (2, 3))], (true, (2.5, 3)));",
		"let a = pr((1 + 1, 2), (2.5, true));",
		"let a = pr((-1, 2), (2.5, true));",
		"let a = pr([(1, 2)], [(2.5, true)]);",
		// A part that a typed value gives stays an integer.
		"let a = idg2([(x, 2.5)], (2.5, 1 as u8));",
		"let a = pr((1, 2), (2.5, 1 as u8));",
		"let a = pr((1, 2 as u8), (2.5, true));",
		"let a = idg2([1], true);",
		// A destination that binds no part gives the label its literal parts.
		"let a: (f32, boolean) = pr((1, 2), (2.5, true));",
		"let a: string = pr((1, 2), (2.5, true));",
	})
}
