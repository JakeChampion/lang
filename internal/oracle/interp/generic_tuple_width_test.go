package interp

import "testing"

// A wide literal in a tuple argument of a generic call makes that part of the
// type argument i64 (#20742).
func TestGenericCallKeepsAWideTuplePart(t *testing.T) {
	src := "function first[T](xs: T[]): T { return xs[0]; }\n" +
		"function main(): i32 { let e = first([(5000000000, 6), (7, 8)]); print(e.0 + e.1); return 0; }\n"
	if _, out := evalProgramCapture(t, src); out != "5000000006\n" {
		t.Fatalf("want 5000000006, got %q", out)
	}
}
