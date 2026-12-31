package checker

import (
	"strings"
	"testing"
)

// A literal that i32 does not hold gives i64 to its part of an open receiver
// local (#21763).
func TestWideLiteralArgumentDecidesAnOpenReceiver(t *testing.T) {
	const decls = "struct Box[T] { v: T } " +
		"function (self: Option[T]) or_value[T](d: T): T { return d; } "
	const locals = "let q: i32 = 4; let t = Some((3, 4)); let xs = Some([3]); let o = Some(Some(3)); let b = Some(Box { v: 3 }); "
	accepted := []string{
		"let r: i32 = t.or_value((5000000000, 2)).1;",
		"let r: i64 = t.or_value((5000000000, 2)).0;",
		"let r: i32 = t.or_value((5000000000, q)).1;",
		"let u = t.or_value((5000000000, 2)); let r: i64 = u.0;",
		"let u = t.or_value((5000000000, 2)); let w = t.or_value((1, 5000000000)); let r: i64 = u.0 + w.1;",
		"let u = xs.or_value([5000000000]); let r: i64 = u[0];",
		"let u = o.or_value(Some(5000000000)); let r: Option[i64] = u;",
		"let r: i64 = b.or_value(Box { v: 5000000000 }).v;",
	}
	for _, src := range accepted {
		if err := checkSource(t, decls+"function main(): i32 { "+locals+src+" return 0; }"); err != nil {
			t.Errorf("%s: rejected, want accepted: %v", src, err)
		}
	}
	rejected := "let p = Some((q, 3)); let r = p.or_value((5000000000, 1));"
	err := checkSource(t, decls+"function main(): i32 { "+locals+rejected+" return 0; }")
	if err == nil || !strings.Contains(err.Error(), "literal 5000000000 does not fit in i32") {
		t.Errorf("%s: want an error that the literal does not fit in i32, got: %v", rejected, err)
	}
}
