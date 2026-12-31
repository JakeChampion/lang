package checker

import (
	"strings"
	"testing"
)

const comparedCompositeHead = `function one(): Option[i64] { return Some(5); }
function tup(): (i32, i64) { return (0, 5); }
function pair(): Option[(i32, i64)] { return Some((0, 5)); }
`

// A literal in a tuple or an enum value on one side of == takes the type of
// the other side, as the self-host checker gives it. The program does not
// import core/cmp, so the check stops later at the Eq requirement.
func TestCompositeLiteralComparesAtTheOtherSideType(t *testing.T) {
	for _, cmp := range []string{"one() == Some(5)", "Some(5) != one()", "tup() == (0, 5)", "pair() == Some((0, 5))", "Some((0, 5)) != pair()"} {
		t.Run(cmp, func(t *testing.T) {
			msg := checkSrc(t, comparedCompositeHead+"function main(): i32 { let same: bool = "+cmp+"; return 0; }\n")
			if strings.Contains(msg, "must have the same type") {
				t.Fatalf("check: %s", msg)
			}
		})
	}
	for cmp, want := range map[string]string{
		"pair() == Some((0, 5.5))":        "cannot compare Option[(i32, i64)] with Option[(i32, f64)]",
		"one() == Some(\"x\")":            "cannot compare Option[i64] with Option[string]",
		"tup() == (5000000000, 5)":        "does not fit in i32",
		"Some((5000000000, 1)) == pair()": "does not fit in i32",
	} {
		t.Run(cmp, func(t *testing.T) {
			msg := checkSrc(t, comparedCompositeHead+"function main(): i32 { let same: bool = "+cmp+"; return 0; }\n")
			if !strings.Contains(msg, want) {
				t.Errorf("got %q, want %q", msg, want)
			}
		})
	}
}
