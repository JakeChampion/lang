package e2ecompiler

import "testing"

// An argument can lend an owned array to a view. An element of an array
// literal is stored, so it cannot, also when the first element is a view.
func TestSelfHostCheckOwnedElementAtAViewAgreesWithGo(t *testing.T) {
	before := "function main(): i32 {\n  let d: u8[] = [1u8, 2u8];\n  let w: i64[] = [1, 2];\n  "
	linesAgreeWithGo(t, before, "\n  return 0;\n}\n", []string{
		"let a: [u8][] = [d[:1], d];",
		"let a: [u8][] = [d, d[:1]];",
		"let a: [u8][] = [d];",
		"let a: [u8][] = [d[:1], [3u8]];",
		"let a: [i64][] = [w[:1], [3]];",
		"let a: [u8][][] = [[d[:1], d]];",
		"let a: [u8][][] = [[d[:1]], [d]];",
		"let a: [u8][] = [d[:1], d[1:]];",
		"let a = [d[:1], d];",
	})
}
