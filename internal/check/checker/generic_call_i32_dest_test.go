package checker

import (
	"strings"
	"testing"
)

// An i32 destination settles the open integer parts of a composite that a
// generic call returns. A literal that i32 does not hold is then an E047.
func TestI32DestinationSettlesACompositeOfAGenericCall(t *testing.T) {
	const decls = "function id[A](p: A): A { return p; } "
	rejected := []string{
		`let a: (i32, i32) = id((5000000000, 1));`,
		`let a: i32[] = id([5000000000]);`,
		`let a: Option[i32] = id(Some(5000000000));`,
		`let a: (i32, i32) = id(id((5000000000, 1)));`,
		`let a: (i32, i32)[] = id([(5000000000, 1)]);`,
	}
	for _, src := range rejected {
		err := checkSource(t, decls+"function main(): i32 { "+src+" return 0; }")
		if err == nil || !strings.Contains(err.Error(), "literal 5000000000 does not fit in i32") {
			t.Errorf("%s: want an error that the literal does not fit in i32, got: %v", src, err)
		}
	}
	accepted := []string{
		`let a: (i32, i32) = id((5, 1));`,
		`let a: (i64, i32) = id((5000000000, 1));`,
		`let t = (5, 1); let a: (i32, i32) = id(t); let b: (i32, i32) = id(t);`,
	}
	for _, src := range accepted {
		if err := checkSource(t, decls+"function main(): i32 { "+src+" return 0; }"); err != nil {
			t.Errorf("%s: rejected, want accepted: %v", src, err)
		}
	}
}
