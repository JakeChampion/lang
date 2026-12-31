package e2ecompiler

import "testing"

// TestSelfHostCheckSmallIntRunAgreesWithGo has array literals with a run of
// small integer literals beside an element that changes the join, or that
// does not fit it.
func TestSelfHostCheckSmallIntRunAgreesWithGo(t *testing.T) {
	before := "function id[T](v: T): T { return v; }\n" +
		"function main(): i32 {\n  let x = 1;\n  let y: i64 = 2;\n  let f: f32 = 1.5;\n  let w: u8 = 3;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let a = [1, 2, 3, 4, 5]; let q: u8[] = a;",
		"let a = [1, 2, 3, 4, 2.5]; let q: f32[] = a;",
		"let a = [2.5, 1, 2, 3, 4]; let q: i32[] = a;",
		"let a = [1, 2, 3, 4, y]; let q: i32[] = a;",
		"let a = [w, 1, 2, 3, 300];",
		"let a = [1, 2, 3, 300, 4, 5, w];",
		"let a = [1, 2, 3, 3000000000, 4, 5]; let q: i32[] = a;",
		"let a = [1, 2, 3, 4, f, 5, 6, 7];",
		"let a = [1, 2, 3, id(2.5), 4, 5, 6];",
		"let a = [1, 2, 3, id(4), 5, 6, y];",
		"let a = [1, 2, 3, x, 4, 5, 6]; let q: u8[] = a;",
		"let a = [1, 2, 3, 4u8, 5, 6, 7];",
		"let a = [1, 2, 3, 4u8, 5, 6, 7i64];",
		"let a = [1, 2, 3, -1, 4, 5, 6]; let q: u8[] = a;",
		"let a: u8[] = [1, 2, 3, 4, 256, 5, 6];",
		"let a: f64[] = [1, 2, 3, 4, 5, 6, y];",
		"let a = [[1, 2, 3, 4], [5, 6, 7, 2.5]]; let q: f32[][] = a;",
		"let a = [[1, 2, 3, 4], [5, 6, 7, y]]; let q: i32[][] = a;",
		"let a: u8[] = [1, 2, 300, 4];",
		"let a: char[] = [1, 2, 3];",
		"let a: f32[] = [1, 2, 3, 2.5];",
		"let a: i64[] = [1, 2, 3000000000, 4];",
		"let a: u8[][] = [[1, 2], [3, 256]];",
		"let a: string[] = [1, 2, 3];",
		"let a: Option[i32][] = [1, 2, 3];",
		"let a: (i32, u8)[] = [(1, 2), (3, 300)];",
	})
}
