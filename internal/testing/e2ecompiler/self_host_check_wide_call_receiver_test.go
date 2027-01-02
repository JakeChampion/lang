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
