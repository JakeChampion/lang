package checker

import (
	"strings"
	"testing"
)

func TestImplMemberWithTheOtherReceiverForm(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{`struct P { x: i32 }
trait Show { function show(p: Self): i32; }
impl Show for P { function (self: P) show(): i32 { return 1; } }
function main(): i32 { return 0; }`, `P.show is a method, but trait Show declares "show" as an associated function`},
		{`struct P { x: i32 }
trait Show { function (self: Self) show(): i32; }
impl Show for P { function show(p: P): i32 { return 1; } }
function main(): i32 { return 0; }`, `P.show is an associated function, but trait Show declares "show" as a method`},
		{`struct P { x: i32 }
trait Show { function (self: Self) show(): i32; }
impl Show for P { }
function main(): i32 { return 0; }`, `P does not implement Show: missing method "show"`},
	} {
		err := checkSource(t, tc.src)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("want %q, got %v", tc.want, err)
		}
	}
}
