package parser

import (
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/syntax/diag"
)

// A missing comma between match arms is one error, and the parser keeps the
// arms and the statements after the match.
func TestMissingCommaBetweenMatchArms(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"expression", "function main(): void {\n  let y = match (1) {\n    1 => \"one\"\n    _ => \"other\",\n  };\n  print(y);\n}\n", "4:5"},
		{"statement", "function main(): void {\n  match (1) {\n    1 => { print(\"one\"); }\n    _ => { print(\"other\"); }\n  }\n  print(\"after\");\n}\n", "4:5"},
		{"variant", "enum E { A(i32), B }\nfunction main(): i32 {\n  let e: E = A(3);\n  let y = match (e) {\n    A(n) => n\n    B => 0\n  };\n  return y;\n}\n", "6:5"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			prog, err := Parse(tc.src)
			errs, ok := err.(diag.Errors)
			if !ok || len(errs) != 1 {
				t.Fatalf("errors = %v, want one", err)
			}
			pe, ok := errs[0].(*Error)
			if !ok || !strings.HasPrefix(pe.Msg, `expected ","`) || pe.Pos.String() != tc.want {
				t.Fatalf("error = %v, want expected \",\" at %s", errs[0], tc.want)
			}
			main := prog.Funcs[len(prog.Funcs)-1]
			if len(main.Body.Stmts) < 2 {
				t.Fatalf("main keeps %d statements, want the match and the statement after it", len(main.Body.Stmts))
			}
		})
	}
}
