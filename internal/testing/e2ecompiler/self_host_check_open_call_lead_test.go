package e2ecompiler

import "testing"

// An open call that leads an array argument beside a literal keeps its E040.
// A later use of the local does not give the call its type parameter
// (#20726).
func TestSelfHostCheckOpenCallLeadKeepsE040AgreesWithGo(t *testing.T) {
	before := "function mk0[U](): U {\n  return mk0();\n}\n" +
		"function mx[T](xs: T[]): T {\n  return xs[0];\n}\n" +
		"function two[T](a: T, b: T): T {\n  return b;\n}\n" +
		"function main(): i32 {\n  let u: u8 = 1;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let a = mx([mk0(), 1]);",
		"let a = mx([mk0(), 1]); let b: u8 = a;",
		"let a = mx([mk0(), 1]); let b: f64 = a;",
		"let a = mx([mk0(), 1.5]); let b: f64 = a;",
		"let a = mx([mk0(), 1]); let b: string = a;",
		"let a = mx([mk0(), 1]); let g: boolean = a;",
		"let a = mx([mk0(), 1]); let b = [a, u];",
		"let a = mx([mk0(), 1]); let b: u8 = a + 1;",
		"let a = mx([mk0(), mk0(), 1]); let b: u8 = a;",
		// The literal leads.
		"let a = mx([1, mk0()]); let b: u8 = a;",
		// A destination or a typed element gives the type parameter.
		"let a: u8 = mx([mk0(), 1]);",
		"let a = mx([mk0(), u]);",
		"let a: u8[] = [mk0(), 1];",
		// A bare literal argument does not change.
		"let a = two(mk0(), 1); let b: u8 = a;",
	})
}
