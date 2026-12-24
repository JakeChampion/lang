package e2ecompiler

import "testing"

// An empty array or an open call binds no type parameter. Beside an array
// literal of literals, a later use of the local gives the literals their
// type (#20726).
func TestSelfHostCheckEmptyBesideCompositeAgreesWithGo(t *testing.T) {
	before := "function empty[U](): U[] {\n  return [];\n}\n" +
		"function two[T](a: T, b: T): T {\n  return b;\n}\n" +
		"function three[T](a: T, b: T, c: T): T {\n  return b;\n}\n" +
		"function main(): i32 {\n  let u: u8 = 1;\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let a = two([], [300, 2]); let b: u16[] = a;",
		"let a = two([300, 2], []); let b: u16[] = a;",
		"let a = two(empty(), [300, 2]); let b: u16[] = a;",
		"let a = three([], [1], [300]); let b: u16[] = a; let g: boolean = a;",
		"let a = two([], [(1, 2.5)]); let b: (u8, f32)[] = a; let g: boolean = a;",
		"let a = two([], [Some(1)]); let b: Option[u8][] = a;",
		"let a = two([], [1.5]); let b: f32[] = a; let g: boolean = a;",
		"let a = two([], [[1]]); let b: u8[][] = a;",
		"let a = two([], [300, 2]); let b = [a, [u]]; let g: boolean = a;",
		// The literal does not fit.
		"let a = two([], [300, 2]); let b: u8[] = a;",
		"let a = two([], [300, 2]); let b = [a, [u]];",
		// No later use gives the default.
		"let a = two([], [300, 2]); let g: boolean = a;",
		// No argument has a type.
		"let a = two([], []); let b: u16[] = a;",
		"let a = two(empty(), empty()); let b: u16[] = a;",
	})
}
