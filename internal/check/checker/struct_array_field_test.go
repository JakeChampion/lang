package checker

import (
	"strings"
	"testing"
)

const structArrayFieldDecls = `enum E[T] { V(T), N }
struct G[A] { cells: E[A][] }
struct O[A] { cells: Option[A][] }
struct R[A, B] { cells: Result[B, A][] }
struct Q[A] { cells: Option[A][], x: A }
struct W[A] { cells: [Option[A]] }
function op(): Option[i64] { return Some(4); }
`

// An array literal of generic enum values in a field gives the struct literal
// its type arguments (#22095).
func TestStructLiteralInfersFromAnArrayOfEnumValues(t *testing.T) {
	for _, body := range []string{
		`let o: E[u8] = V(1); let g = G { cells: [o] }; let w: G[u8] = g;`,
		`let o: Option[u8] = Some(1); let g = O { cells: [o] }; let w: O[u8] = g;`,
		`let o: Option[u8] = Some(1); let g = O { cells: [None, o, Some(3)] }; let w: O[u8] = g;`,
		`let o: Option[u8] = Some(1); let g = W { cells: [o] };`,
		`let o: Option[u8] = Some(1); let g = Q { cells: [o], x: 2 }; let w: Q[u8] = g;`,
		`let r: Result[u8, string] = Ok(1); let g = R { cells: [r] }; let w: R[string, u8] = g;`,
		`let g = O { cells: [op()] }; let w: O[i64] = g;`,
		`let g = O { cells: [Some("a"), None] }; let w: O[string] = g;`,
		`let g = O { cells: [None] }; let w: O[u8] = g;`,
	} {
		if err := checkSource(t, structArrayFieldDecls+`function main(): i32 { `+body+` return 0; }`); err != nil {
			t.Errorf("%s: %v", body, err)
		}
	}
	// The type parameter A of f is not the type parameter A of the struct.
	if err := checkSource(t, structArrayFieldDecls+`function f[A](a: A): i32 { let o: Option[i32] = Some(1); let g = O { cells: [o] }; let h: O[i32] = g; return 0; } function main(): i32 { return f("a"); }`); err != nil {
		t.Errorf("a type parameter with the same name: %v", err)
	}
}

func TestStructLiteralWithABadArrayOfEnumValues(t *testing.T) {
	for _, c := range []struct{ body, want string }{
		{`let o: Option[u8] = Some(1); let s: Option[string] = None; let g = O { cells: [o, s] };`, "array element: expected Option[u8], got Option[string]"},
		{`let o: Option[u8] = Some(1); let g = O { cells: [o, Some(300)] };`, "literal 300 does not fit in u8"},
		{`let o: Option[u8] = Some(1); let g = Q { cells: [o], x: "a" };`, `field "x": expected u8, got string`},
		{`let g = O { cells: [None] };`, "could not infer type parameter A for struct O"},
	} {
		err := checkSource(t, structArrayFieldDecls+`function main(): i32 { `+c.body+` return 0; }`)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", c.body, err, c.want)
		} else if n := strings.Count(err.Error(), "error["); n > 1 {
			t.Errorf("%s: got %d diagnostics, want 1: %v", c.body, n, err)
		}
	}
}
