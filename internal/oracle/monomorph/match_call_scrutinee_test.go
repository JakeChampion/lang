package monomorph_test

import (
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/check/checker"
	"github.com/jakechampion/lang/internal/oracle/monomorph"
	"github.com/jakechampion/lang/internal/syntax/parser"
)

// A payload name of a generic call scrutinee settles the literals of the
// call at its first typed use, as a name of a local of the call does (#20622).
func TestPayloadNameOfAGenericCallScrutineeFollowsItsUse(t *testing.T) {
	const decls = "function mx[T](xs: T[]): Option[T] { return Some(xs[0]); }\n" +
		"function fst[T](xs: T[]): T { return xs[0]; }\n"
	for _, tc := range []struct{ name, body, want string }{
		{"literal local", "let a = [5, 3]; match (mx(a)) { Some(m) => { return m; }, None => { return 0; } }", ""},
		{"array literal", "match (mx([5, 3])) { Some(m) => { return m; }, None => { return 0; } }", ""},
		{"typed sibling", "let a = [5, 3]; let t = fst(a); match (mx(a)) { Some(m) => { return t + m; }, None => { return 0; } }", ""},
		{"if let", "let a = [5, 3]; if let Some(m) = mx(a) { return m; } return 0;", ""},
		{"typed let in the arm", "let a = [5, 3]; match (mx(a)) { Some(m) => { let u: usize = m; return u; }, None => { return 0; } }", ""},
		{"wide literal", "match (mx([300, 3])) { Some(m) => { let u: u8 = m; return 1; }, None => { return 0; } }", "literal 300 does not fit in u8"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog, err := parser.Parse(decls + "function main(): usize { " + tc.body + " }\n")
			if err != nil {
				t.Fatal(err)
			}
			info, err := checker.Check(prog)
			if err == nil {
				err = monomorph.Run(prog, info)
			}
			if tc.want == "" {
				if err != nil {
					t.Fatalf("want accepted, got %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
		})
	}
}
