package checker

import (
	"strings"
	"testing"
)

// A diagnostic for a call of an associated function names that function as
// the program spells it, not its mangled name (#20566).
func TestAssociatedCallDiagnosticsNameTheFunction(t *testing.T) {
	const head = "trait Make { function make(s: string): Self; }\nstruct U { id: i32 }\nimpl Make for U { function make(s: string): Self { return U { id: s.len() }; } }\n"
	for _, tc := range []struct{ name, body, want string }{
		{"argument", `let r = U.make(5);`, `argument 1 to "make": expected string, got i32`},
		{"arity", `let r = U.make("a", 2);`, `associated function "make" takes 1 argument but was given 2`},
		{"own parameter", `let s: str = "a"; let r = g(s);`, `argument 1 to "g": expected string, got str`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := head + "function g(own s: string): i32 { return s.len(); }\nfunction main(): i32 { " + tc.body + " return 0; }\n"
			err := checkModuleSource(t, src)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got: %v\n%s", tc.want, err, src)
			}
		})
	}
	src := head + "function main(): i32 { let s: str = \"{}\"; let r = U.make(s); return r.id; }\n"
	if err := checkModuleSource(t, src); err != nil {
		t.Fatalf("a str lends to a borrowed string parameter: %v\n%s", err, src)
	}
}
