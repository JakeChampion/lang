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

// A read of an outer literal reaches the generic call in it, so the use of the
// read gives the call its type (#22271).
func TestSelfHostCheckDirectReadOfGenericCallAgreesWithGo(t *testing.T) {
	before := "import \"std/option\";\nstruct Box[T] {\n  v: T,\n}\n" +
		"function ident[T](a: T): T {\n  return a;\n}\n" +
		"function two[T](a: T, b: T): T {\n  return a;\n}\n" +
		"function main(): i32 {\n  let xs: i32[] = [1, 2];\n  let q: i64 = 5;\n  let u: u8 = 5;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let r = (ident((2, 1)), 1).0.0 + 5000000000;",
		"let r = [ident((2, 1)), (3, 4)][1].1 + 5000000000;",
		"let r = Box { v: ident((2, 1)) }.v.0 + 5000000000;",
		"let r = (ident((2, 1)), 1).0.0 == 5000000000;",
		"let r = 5000000000 == (ident((2, 1)), 1).0.0;",
		"let r = [ident(2)][0] == 5000000000;",
		"let r = (ident((5000000000, 1)), 1).0.0 + 1; let w: i32 = r;",
		"let r = ident(Box { v: (5000000000, 1) }).v.0 + 1; let w: i32 = r;",
		"let r = (ident((2, 1)), 1).0.0 + q;",
		"let r = (ident((300, 1)), 1).0.0 + u;",
		"let r = (ident((2.5, 1)), 1).0.0 + 1;",
		"let r = (xs.len(), 1).0 + 5000000000;",
		"let r = ([xs.len(), 4], 1).0[1] + 5000000000;",
		"let r = two((ident((2, 1)), 1).0, (5000000000, 1)).0;",
		"let r = (ident((2, 1)), 1).0; let w = r.0 + 5000000000;",
	})
}

// A read of an array or a tuple literal does not give the type of a literal to
// an open local beside it. A typed value gives its type.
func TestSelfHostCheckReadOfAnOpenLocalInALiteralAgreesWithGo(t *testing.T) {
	before := "function mk[U](xs: i32[], ys: U[]): U { ys[0] }\nfunction main(): i32 {\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let o = mk([1], []); let n = [o, 1][0];",
		"let o = mk([1], []); let n = (o, 1).0;",
		"let o = mk([1], []); let n = [(o, 1)][0].0;",
		"let o = mk([1], []); let n = [[o], [1]][0][0];",
		"let o = mk([1], []); let n: i64 = [o, 1][0];",
		"let o = mk([1], []); let n = [o, 1][0] + 5000000000;",
		"let o = mk([1], []); let w: i64 = 2; let n = [o, w][0];",
	})
}
