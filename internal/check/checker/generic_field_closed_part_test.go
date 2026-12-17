package checker

import (
	"strings"
	"testing"
)

// A literal in a part of a generic field or payload that names no type
// parameter takes the type of that part (#20565).
func TestLiteralInAClosedPartOfAGenericField(t *testing.T) {
	const head = "import \"core/map\";\nstruct P[T] { p: (T, u8) }\nstruct M[T] { m: Map[T, u8] }\nenum E[T] { V((T, u8)) }\n"
	for _, tc := range []struct{ name, body string }{
		{"tuple field", `let p = P { p: (230, 1) };`},
		{"tuple field with a typed part", `let p = P { p: (230u16, 1) };`},
		{"tuple field with a later use", `let p = P { p: (230, 1) }; let (a, b) = p.p; let c: u8 = a;`},
		{"map field", `let m = M { m: Map { 7: 255 } };`},
		{"tuple payload", `let e = E.V((230, 1));`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := head + "function main(): i32 { " + tc.body + " return 0; }\n"
			if err := checkModuleSource(t, src); err != nil {
				t.Fatalf("want a clean check, got: %v\n%s", err, src)
			}
		})
	}
	for _, tc := range []struct{ name, body, want string }{
		{"literal past the part", `let p = P { p: (230, 300) };`, "literal 300 does not fit in u8"},
		{"negative literal", `let p = P { p: (230, -1) };`, "literal -1 does not fit in u8"},
		{"typed part", `let x: i32 = 1; let p = P { p: (230, x) };`, `field "p": expected (i32, u8), got (i32, i32)`},
		{"float part", `let p = P { p: (230, 1.5) };`, `field "p": expected (i32, u8), got (i32, f64)`},
		{"payload literal past the part", `let e = E.V((1, 256));`, "literal 256 does not fit in u8"},
		{"typed payload part", `let x: i64 = 1; let e = E.V((1, x));`, "variant V payload 0 type (i32, i64), expected (i32, u8)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := head + "function main(): i32 { " + tc.body + " return 0; }\n"
			err := checkModuleSource(t, src)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got: %v\n%s", tc.want, err, src)
			}
		})
	}
}
