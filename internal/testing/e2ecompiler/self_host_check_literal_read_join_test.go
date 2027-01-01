package e2ecompiler

import "testing"

// A read of a composite literal takes the type of a typed element beside it,
// or of the other operand of a comparison (#22262). A literal that the type
// does not hold is then an E047.
func TestSelfHostCheckLiteralReadJoinAgreesWithGo(t *testing.T) {
	before := "import \"core/cmp\";\nstruct Box[T] {\n  v: T,\n}\n" +
		"function main(): i32 {\n  let n: u8 = 5;\n  let x: f32 = 0.5;\n  let i: i32 = 5;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let a = [[[3]][0], [n]]; let b: u8[][] = a;",
		"let a = [[n], [[3]][0]]; let b: u8[][] = a;",
		"let a = [[n], [[300]][0]];",
		"let a = [[[300]][0], [n]];",
		"let a = [n, [3][0]]; let b: u8[] = a;",
		"let a = [n, [300][0]];",
		"let a = [n, (300, 1).0];",
		"let a = [x, [2.5, 1][1]]; let b: f32[] = a;",
		"let a = [[2][0], x]; let b: f32[] = a;",
		"let a = [[2.5][0], i];",
		"let a = [i, [5000000000][0]];",
		"let r = [[300]][0] == [n];",
		"let r = [n] == [[300]][0];",
		"let r = [(300, 1)][0] == (n, 1);",
		"let r = ([300], 1).0 == [n];",
		"let r = [[5000000000]][0] == [i];",
		"let r = [[2.5]][0] == [i];",
		"let r = [[2.5]][0] == [x];",
	})
}

// A read of a generic call that only literals bind takes the type of the
// branch beside it. A literal that the type does not hold is then an E047.
func TestSelfHostCheckGenericCallReadBranchAgreesWithGo(t *testing.T) {
	before := "function id[T](a: T): T { a }\nfunction pick[T](a: T, b: T): T { a }\n" +
		"function main(): i32 {\n  let n: u8 = 5;\n  let i: i32 = 5;\n  let on = n > 2;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let t: f64 = if on { id([2, 3])[0] } else { 2.5 };",
		"let t = if on { id([2, 3])[0] } else { 2.5 }; let u: f64 = t;",
		"let t = if on { 2.5 } else { id((2, 3)).0 }; let u: f64 = t;",
		"let t = if on { id([2, 3])[0] + 1 } else { 2.5 }; let u: f64 = t;",
		"let t = if on { id(5) + 1 } else { 2.5 }; let u: f64 = t;",
		"let t = id(if on { id([2, 3])[0] } else { 2.5 }); let u: f64 = t;",
		"let t = pick(if on { id([2, 3])[0] } else { 1 }, 2.5); let u: f64 = t;",
		"let t = if on { id(3) / id([2])[0] } else { 2.5 }; let u: bool = t / 4.0 == 0.375;",
		"let t = if on { id([3])[0] / [2, 3][0] } else { 2.5 }; let u: bool = t / 4.0 == 0.375;",
		"let t = if on { [3, 3][0] / 2 } else { 2.5 }; let u: bool = t / 4.0 == 0.375;",
		"let t = pick(-id([2, 3])[0], 2.5); let u: f64 = t;",
		"let t = pick(pick(id([2, 3])[0], 1), 2.5); let u: f64 = t;",
		"let t = id(3) + id([3000000000])[0]; let u: i64 = t;",
		"let t = id(3) + id([2])[0]; let u: u8 = t;",
		"let t = if on { n } else { id([200])[0] }; let u: u8 = t;",
		"let t = if on { n } else { id([300])[0] };",
		"let t = if on { id((300, 1)).0 } else { n };",
		"let t = if on { id([i, 3])[0] } else { 2.5 };",
		"let t = if on { id([2, 3])[0] } else { \"a\" };",
	})
}
