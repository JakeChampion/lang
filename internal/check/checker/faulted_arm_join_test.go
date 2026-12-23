package checker

import (
	"strings"
	"testing"
)

// An arm of a value `if` or `match` that has no type because of an error
// does not settle the join. A use of the local of the join then adds no
// diagnostic (#20840).
func TestAFaultedArmDoesNotSettleTheJoin(t *testing.T) {
	for _, c := range []struct{ src, want string }{
		{`function f(o: Option[i32]): i32 { let m = match o { Some(v) => nope, None => 0 }; let n: string = m; return 0; }`, `cannot find "nope"`},
		{`function f(o: Option[i32]): i32 { let m = match o { Some(v) => 0, None => nope }; let n: string = m; return 0; }`, `cannot find "nope"`},
		{`function f(c: boolean): i32 { let p = if (c) { nope } else { 1 }; let q: string = p; return 0; }`, `cannot find "nope"`},
		{`function f(c: boolean): i32 { let p = if (c) { "s" } else { nope }; let q: i32 = p; return 0; }`, `cannot find "nope"`},
		{`function f(c: boolean, y: i32): i32 { let p = if (c) { nope } else { y }; let q: string = p; return 0; }`, `cannot find "nope"`},
		{`function f(c: boolean): i32 { let p = if (c) { if (c) { nope } else { 2 } } else { 1 }; let q: string = p; return 0; }`, `cannot find "nope"`},
	} {
		err := checkSource(t, c.src+` function main(): i32 { return 0; }`)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want %q, got: %v", c.src, c.want, err)
			continue
		}
		if strings.Contains(err.Error(), "variable") {
			t.Errorf("%s: the use of the join must add no E003, got: %v", c.src, err)
		}
	}
	// Arms with no error still join, and a use of the join has its E003.
	err := checkSource(t, `function f(c: boolean): i32 { let p = if (c) { 2 } else { 1 }; let q: string = p; return 0; } function main(): i32 { return 0; }`)
	if err == nil || !strings.Contains(err.Error(), `variable "q": expected string, got i32`) {
		t.Errorf("a join of two typed arms must keep its E003, got: %v", err)
	}
}
