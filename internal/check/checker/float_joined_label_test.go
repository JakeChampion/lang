package checker

import (
	"strings"
	"testing"
)

// The E038 of a refused argument names the type parameter with a float at
// each part that only literals give, where one of them is a float literal
// (#20839).
func TestRefusedArgumentLabelJoinsLiteralParts(t *testing.T) {
	decls := `function idg2[T](xs: T[], y: T): T { return y; }
function idg3[T](xs: T[], y: T, z: T): T { return y; }
function pr[T](x: T, y: T): T { return y; }
`
	for _, c := range []struct{ src, want string }{
		{`let a = idg2([(1, 2.5)], (2.5, 1 as u8));`, `expected (f64, f64), got (f64, u8)`},
		{`let a = idg2([(1, 2)], (true, 2.5));`, `expected (i32, f64), got (boolean, f64)`},
		{`let a = idg3([(1, 2)], (1, 2.5), (true, 1));`, `expected (i32, f64), got (boolean, f64)`},
		{`let a = idg3([(1, 2)], (true, 1), (1, 2.5));`, `expected (i32, f64), got (boolean, f64)`},
		{`let a = pr(Some((1, 2)), Some((true, 2.5)));`, `expected Option[(i32, f64)], got Option[(boolean, f64)]`},
		{`let a = idg2([(1, (2, 3))], (true, (2.5, 3)));`, `expected (i32, (f64, i32)), got (boolean, (f64, i32))`},
		{`let a = pr((-1, 2), (2.5, true));`, `expected (f64, i32), got (f64, boolean)`},
		// A part that a typed value gives stays an integer.
		{`let x: i32 = 1; let a = idg2([(x, 2.5)], (2.5, 1 as u8));`, `expected (i32, f64), got (f64, u8)`},
		{`let a = pr((1, 2 as u8), (2.5, true));`, `expected (f64, u8), got (f64, boolean)`},
		// A destination gives the label its literal parts.
		{`let a: string = pr((1, 2), (2.5, true));`, `expected (i32, i32), got (f64, boolean)`},
	} {
		err := checkSource(t, decls+`function main(): i32 { `+c.src+` return 0; }`)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want %q, got: %v", c.src, c.want, err)
		}
	}
}
