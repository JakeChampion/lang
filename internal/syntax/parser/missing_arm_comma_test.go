package parser

import (
	"errors"
	"testing"

	"github.com/jakechampion/lang/internal/syntax/ast"
	"github.com/jakechampion/lang/internal/syntax/diag"
)

// A missing "," between two match arms is one P001 that names the ",". The
// arms after it and the rest of the function still parse (#20390).
func TestMissingCommaBetweenMatchArms(t *testing.T) {
	src := `function main(): void {
  let x = 1;
  let y = match (x) {
    1 => "one"
    _ => "other",
  };
  match (x) {
    1 => print(1)
    _ => print(2),
  }
  print(y);
}
`
	prog, err := Parse(src)
	var batch diag.Errors
	if !errors.As(err, &batch) || len(batch) != 2 {
		t.Fatalf("got %v, want two parse errors", err)
	}
	for i, at := range [][2]int{{5, 5}, {9, 5}} {
		var pe *Error
		if !errors.As(batch[i], &pe) || pe.ErrCode != "P001" || pe.Msg != `expected "," between match arms, got "_"` || pe.Pos.Line != at[0] || pe.Pos.Col != at[1] {
			t.Errorf("error %d: %v, want the missing \",\" at %d:%d", i, batch[i], at[0], at[1])
		}
	}
	if len(prog.Funcs) != 1 || len(prog.Funcs[0].Body.Stmts) != 4 {
		t.Fatalf("want the four statements of main, got %+v", prog.Funcs)
	}
	if m, ok := prog.Funcs[0].Body.Stmts[2].(*ast.Match); !ok || len(m.Arms) != 2 {
		t.Errorf("want the statement match with its two arms, got %#v", prog.Funcs[0].Body.Stmts[2])
	}
}
