package checker

import (
	"strings"
	"testing"
)

// A read of a composite literal takes the type of the other operand of ==
// (#22262).
func TestComparedLiteralReadTakesTheOtherOperand(t *testing.T) {
	const locals = "let f: f32 = 0.1; let n: u8 = 5; "
	for _, src := range []string{
		"let r = [[0.1]][0] == [f];",
		"let r = [f] != [[0.1]][0];",
		"let r = [(0.1, 1)][0] == (f, 1);",
		"let r = [[5]][0] == [n];",
	} {
		if err := checkModuleSource(t, "import \"core/cmp\"; function main(): i32 { "+locals+src+" return 0; }"); err != nil {
			t.Errorf("%s: rejected, want accepted: %v", src, err)
		}
	}
	const wide = "let r = [[300]][0] == [n];"
	err := checkModuleSource(t, "import \"core/cmp\"; function main(): i32 { "+locals+wide+" return 0; }")
	if err == nil || !strings.Contains(err.Error(), "literal 300 does not fit in u8") {
		t.Errorf("%s: want an error that the literal does not fit in u8, got: %v", wide, err)
	}
}
