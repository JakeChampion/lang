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
