package e2ecompiler

import "testing"

// A wide literal in a generic call gives its type to the array that the call
// returns or is an element of, before a method of that array binds. A call
// with a written type argument is a typed element, not a literal (#22379).
func TestSelfHostCheckWideCallReceiverAgreesWithGo(t *testing.T) {
	before := "import \"std/array\";\nimport \"std/option\";\nfunction ident[T](x: T): T { x }\n" +
		"function main(): i32 {\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let n: i32 = ident([5000000000]).len();",
		"let n: i32 = ident(Some([5000000000])).unwrap_or([1]).len();",
		"let n = ident([5000000000]).append(1); let q: i64[] = n;",
		"let n = ident([5000000000]).append(1); let q: i32[] = n;",
		"let n = ident([5000000000]).with(0, 1); let q: i64[] = n;",
		"let n = ident([5000000000]).truncate(1); let q: i64[] = n;",
		"let n = ident([5000000000, 1]).swap(0, 1); let q: i64[] = n;",
		"let n: i32 = ident([5000000000]).append(1).append(2).len();",
		"let n: i64 = ident([5000000000]).append(1)[1];",
		"let n: i64[] = ident([5000000000]).append(1).reverse();",
		"let n: i32 = ident([5000000000])[0:1].len();",
		"let n = ident([5000000000])[0:1]; let q: i64 = n[0];",
		"let n = ident([5000000000])[0:1][0]; let q: i64 = n;",
		"let n: i32 = ident([[5000000000]]).len();",
		"let n: i32 = [ident(5000000000)].len();",
		"let n: i32 = [1, ident(5000000000)].len();",
		"let n: i32 = [ident(1), ident(5000000000)].len();",
		"let n: i32 = ident([1, ident(5000000000)]).len();",
		"let n = [1, ident(5000000000)]; let q: i64[] = n;",
		"let n: i64 = [1, ident(5000000000)][0];",
		"let n: u64[] = [1, ident(5000000000)];",
		"let n = [1, ident[i64](5)]; let q: i64[] = n;",
		"let n = [1, ident[u8](5)]; let q: u8[] = n;",
		"let n = [1, 300, ident[u8](5)];",
		"let n = [1, ident[f64](5.5)]; let q: f64[] = n;",
		"let n = [1.5, ident[i32](5)];",
		"let n: i32 = [1, ident[i64](5)].len();",
	})
}

// An append or a with call on a generic call of literals leaves the literals
// open. The stored value, a later call or the destination gives their type. A
// float in an array of open calls gives each call a float (#22379).
func TestSelfHostCheckStepOnOpenCallAgreesWithGo(t *testing.T) {
	before := "import \"std/array\";\nfunction ident[T](x: T): T { x }\n" +
		"function main(): i32 {\n  let b: i64 = 3;\n  let a: i32[] = [1];\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let n = ident([1]).append(5000000000); let q: i64[] = n;",
		"let n = ident([1]).append(5000000000); let q: i32[] = n;",
		"let n = ident([1]).with(0, 5000000000); let q: i64[] = n;",
		"let n = ident([1]).append(2).append(5000000000); let q: i64[] = n;",
		"let n: i32 = ident([1]).append(2).append(5000000000).len();",
		"let n = ident([1]).append(ident(5000000000)); let q: i64[] = n;",
		"let n = ident([1]).append(b); let q: i64[] = n;",
		"let n: i64[] = ident([1]).append(5000000000).reverse();",
		"let n: i64 = ident([1]).append(5000000000)[0];",
		"let n = ident([(1, 2)]).append((5000000000, 3)); let q: i64 = n[0].0;",
		"let n = ident([[1]])[0].append(5000000000); let q: i64[] = n;",
		"let n = ident(([1], 2)).0.append(5000000000); let q: i64[] = n;",
		"let n: u8[] = ident([1]).append(2);",
		"let n: u8[] = ident([1]).append(2).reverse();",
		"let n: u8[] = ident([1]).append(300);",
		"let n: u8[] = ident([300]).append(2).reverse();",
		"let n: f64[] = ident([1]).append(2);",
		"let n: f64[] = ident([1]).append(2).append(3);",
		"let n: f64[] = ident([1]).append(2).reverse();",
		"let n: f32[] = ident([1]).with(0, 2);",
		"let n = ident([1]).append(2.5);",
		"let n = ident(a).append(5000000000);",
		"let n: i64[] = ident(a).append(2);",
		"let n: f64[] = ident(a).append(2);",
		"let n = ident[i32[]]([1]).append(5000000000);",
		"let n: u64 = ident([5000000000]).append(1)[0];",
		"let n: u8 = ident([5]).append(1)[0];",
		"let n: u8 = ident([5]).append(1).append(2)[0];",
		"let n: u8 = ident([5]).append(1).with(0, 2)[0];",
		"let n: u8 = ident([5]).append(300)[0];",
		"let n: u64 = ident([5000000000]).append(1).append(2)[0];",
		"let n: u64 = ident([5000000000]).append(1).append(2).append(3)[2];",
		"let n: u64[] = ident([5000000000]).append(1).append(2);",
		"let n: u8[] = ident([5000000000]).append(1).append(2);",
		"let n: u64 = ident([5]).append(5000000000)[1];",
		"let n: f64 = ident([5]).append(1)[0];",
		"let n: u64 = ident([(5, 1)]).append((2, 3))[0].0;",
		"let n: i64 = ident([5]).append(1)[0] + b;",
		"let n: u8 = ident(a).append(1)[0];",
		"let n = [1, ident(5000000000)].append(2); let q: i64[] = n;",
		"let n: u64[] = [1, ident(5000000000)].append(2);",
		"let n: i32 = [1, ident(5000000000)][0:1].len();",
		"let n: i32 = [1.5, ident(5000000000)].len();",
		"let n: i32 = [ident(5000000000), 1.5].len();",
		"let n: i32 = [1.5, ident(5000000000)][0:1].len();",
		"let n: i32 = [(1.5, 1), (ident(5000000000), 2)].len();",
		"let n: i32 = [(1, 1.5), (ident(5000000000), 2.5)].len();",
	})
}

// truncate and swap give an array of the elements of the receiver, so they
// pass a type to open literals as a declared generic method does (#22379).
func TestSelfHostCheckTruncateAndSwapPassATypeAgreesWithGo(t *testing.T) {
	before := "import \"std/array\";\nfunction ident[T](x: T): T { x }\n" +
		"function main(): i32 {\n  let b: i64 = 3;\n  let a: i32[] = [1];\n  let x = [1, 2];\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let n: u8[] = [1].truncate(1);",
		"let n: u8[] = [1, 2].swap(0, 1);",
		"let n: f64[] = [1, 2].swap(0, 1);",
		"let n: u8[] = [300].truncate(1);",
		"let n: u8 = [1, 2].truncate(1)[0];",
		"let n: u8[] = [1, 2].truncate(1).append(3);",
		"let n: u8[] = [1, 2].append(3).truncate(1);",
		"let n: u8[] = ident([1]).truncate(1);",
		"let n = [1, 2].truncate(1).append(5000000000); let q: i64[] = n;",
		"let n = [1, 2].swap(0, 1).append(5000000000); let q: i64[] = n;",
		"let n = ident([1, 2]).swap(0, 1).append(5000000000); let q: i64[] = n;",
		"let n = [1].truncate(1).append(b); let q: i64[] = n;",
		"let n: u8[] = x.truncate(1);",
		"let n: i64[] = x.swap(0, 1);",
		"let n = x.truncate(1).append(5000000000); let q: i64[] = n;",
		"let n: u8[] = a.truncate(1);",
		"let n = a.swap(0, 0).append(5000000000);",
		"let n = a.truncate(5000000000);",
		"let n = a.truncate(-5000000000);",
		"let n = a.swap(0, 5000000000);",
		"let n = a.swap(5000000000, 0);",
		"let n = a.with(5000000000, 0);",
		"let n = a.with(5000000000, 6000000000);",
		"let n = a.truncate(b);",
		"let n = a.truncate(ident(5000000000));",
		"let n = a.truncate(if b > 2 { 5000000000 } else { 1 });",
		"let n = a.truncate(a.len() - 1);",
		"let n = a.truncate();",
		"let n = a.swap(0);",
		"let n = a.swap(0, \"b\");",
		"let n = a[0:1].truncate(1);",
	})
}

// A float literal does not change a written type argument, so the E038 names
// the written type (#22379).
func TestSelfHostCheckFloatAtAWrittenTypeArgumentAgreesWithGo(t *testing.T) {
	before := "function ident[T](x: T): T { x }\nfunction pick[T, U](x: T, y: T, z: U): T { x }\n" +
		"function main(): i32 {\n  let f: f64 = 1.5;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let n = ident[i32](1.5);",
		"let n = ident[i64](1.5);",
		"let n = ident[i32](f);",
		"let n = ident[i32[]]([1.5]);",
		"let n = ident[(i32, i32)]((1, 1.5));",
		"let n = pick[i32, i32](1, 1.5, 2);",
		"let n = pick[i32, f64](1, 2, 1.5);",
		"let n = ident[f64](5);",
	})
}

// An element of a slice of open literals takes its type from the destination,
// as an element of the array does (#22379).
func TestSelfHostCheckElementOfALiteralSliceAgreesWithGo(t *testing.T) {
	before := "import \"std/array\";\nfunction ident[T](x: T): T { x }\n" +
		"function main(): i32 {\n  let b: u8 = 2;\n  let a: i32[] = [1, 2];\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let n: u8 = [5][0:1][0];",
		"let n: u64 = [5000000000][0:1][0];",
		"let n: u8 = [5, 300][0:1][0];",
		"let n: u8 = [5, 6, 7][1:][1:][0];",
		"let n: f64 = [5, 6][1:][0];",
		"let n: u8 = [5, 6][a[0]:][0];",
		"let n: u8 = [(5, 6)][0:1][0].1;",
		"let n: u8 = [[5, 6]][0:1][0][1];",
		"let n: u8 = [[5, 6]][0][1:][0];",
		"let n: u8 = ident([5])[0:1][0];",
		"let n: u8 = ident([300])[0:1][0];",
		"let n: u64 = ident([5000000000])[0:1][0];",
		"let n: u8 = ident([5, 6]).append(7)[1:][0];",
		"let n: u8 = [5, 6].append(7)[1:][0];",
		"let n: u8 = b + [5, 6][1:][0];",
		"let n = [5, 5000000000][1:][0]; let q: i64 = n;",
		"let n: u8 = a[1:][0];",
		"let n: [u8] = [5, 6][1:];",
	})
}

// A local or a loop variable takes its type from its first use when its value
// comes from a slice of open literals (#23056).
func TestSelfHostCheckLocalOfALiteralSliceAgreesWithGo(t *testing.T) {
	before := "import \"std/array\";\nfunction main(): i32 {\n  let a: i32[] = [1, 2];\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"for q in [5, 6][1:] { let w: u8 = q; }",
		"for q in [5, 6][a[0]:] { let w: u8 = q; }",
		"for q in [1.5, 2.5][1:] { let w: f32 = q; }",
		"for (x, y) in [(1, 2), (3, 4)][1:] { let w: u8 = x; }",
		"for q in [[5, 6]][0][1:] { let w: u8 = q; }",
		"for q in [5, 6][1:] { let w: i64 = a[1:][0]; }",
		"let xs = [5, 6][1:]; let n: u8 = xs[0];",
		"let xs = [5, 6][0:2][1:]; let n: u8 = xs[0];",
		"let xs = [1.5, 2.5][1:]; let n: f32 = xs[0];",
		"let xs = [(5, \"a\")][0:1]; let n: u8 = xs[0].0;",
		"let xs = [[5, 6][1:]]; let n: u8 = xs[0][0];",
		"let xs = ([5, 6][1:], 1); let n: u8 = xs.0[0];",
		"let xs = [5, 6].append(7)[1:]; let n: u8 = xs[0];",
		"let xs = [5, 5000000000][1:]; let n: i64 = xs[0];",
		"let xs = [5, 6][1:]; let n: string = xs[0];",
	})
}
