package checker

import (
	"strings"
	"testing"
)

// A settled part of an argument decides the same part of a type parameter
// that an open composite bound first.
func TestDeclaredI32DecidesAnOpenCompositePart(t *testing.T) {
	const decls = "function two[A](p: A, q: A): A { return p; } "
	const locals = "let q: i32 = 4; let t = (3, 1); let xs = [3]; "
	rejected := []string{
		"let r = two(t, (q, 1)).0 + 5000000000;",
		"let r = two((3, 1), (q, 1)).0 + 5000000000;",
		"let r = two(xs, [q])[0] + 5000000000;",
	}
	for _, src := range rejected {
		err := checkSource(t, decls+"function main(): i32 { "+locals+src+" return 0; }")
		if err == nil || !strings.Contains(err.Error(), "literal 5000000000 does not fit in i32") {
			t.Errorf("%s: want an error that the literal does not fit in i32, got: %v", src, err)
		}
	}
	accepted := "let r = two(t, (q, 1)).1 + 5000000000;"
	if err := checkSource(t, decls+"function main(): i32 { "+locals+accepted+" return 0; }"); err != nil {
		t.Errorf("%s: rejected, want accepted: %v", accepted, err)
	}
}
