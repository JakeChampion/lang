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

// A read of an outer literal that holds a generic call has the i64 of a wide
// literal in the call (#22271).
func TestDirectReadOfACallInACompositeIsWide(t *testing.T) {
	const decls = "struct Box[T] { v: T } function ident[T](a: T): T { return a; } "
	for _, src := range []string{
		"(ident((5000000000, 1)), 1).0.0 + 1",
		"[ident([5000000000])][0][0] + 1",
		"Box { v: ident((5000000000, 1)) }.v.0 + 1",
		"ident(Box { v: (5000000000, 1) }).v.0 + 1",
	} {
		err := checkSource(t, decls+"function main(): i32 { let r = "+src+"; let w: i32 = r; return 0; }")
		if err == nil || !strings.Contains(err.Error(), "expected i32, got i64") {
			t.Errorf("%s: want an error that the sum is an i64, got: %v", src, err)
		}
	}
	for _, src := range []string{
		"(ident((2, 1)), 1).0.0 == 5000000000",
		"ident(Box { v: (2, 1) }).v.0 == 5000000000",
		"ident(((2, 1), 1)).0.0 == 5000000000",
	} {
		if err := checkSource(t, decls+"function main(): i32 { let r = "+src+"; return 0; }"); err != nil {
			t.Errorf("%s: rejected, want accepted: %v", src, err)
		}
	}
}
