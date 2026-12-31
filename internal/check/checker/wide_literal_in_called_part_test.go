package checker

import (
	"strings"
	"testing"
)

// A literal that i32 does not hold gives i64 to its part of a composite local
// through a generic call that returns its argument (#22252).
func TestWideLiteralThroughACallInACompositeLocal(t *testing.T) {
	const decls = "struct Box[T] { v: T } function ident[T](a: T): T { return a; } "
	for _, src := range []string{
		"let a = (ident((5000000000, 1)), 1); let r = a.0.0 + 1; let w: i32 = r;",
		"let a = [ident((5000000000, 1))]; let r = a[0].0 + 1; let w: i32 = r;",
		"let a = (ident([5000000000]), 1); let r = a.0[0] + 1; let w: i32 = r;",
		"let a = Box { v: ident((5000000000, 1)) }; let r = a.v.0 + 1; let w: i32 = r;",
		"let a = (ident(ident((5000000000, 1))), 1); let r = a.0.0 + 1; let w: i32 = r;",
	} {
		err := checkSource(t, decls+"function main(): i32 { "+src+" return 0; }")
		if err == nil || !strings.Contains(err.Error(), "expected i32, got i64") {
			t.Errorf("%s: want an error that r is an i64, got: %v", src, err)
		}
	}
}
