package parser

import (
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/syntax/ast"
)

func TestLocalConst(t *testing.T) {
	prog, err := Parse("function main(): i32 { const k: i32 = 3; let v = k; return v; }")
	if err != nil {
		t.Fatal(err)
	}
	for i, isConst := range []bool{true, false} {
		v, ok := prog.Funcs[0].Body.Stmts[i].(*ast.Var)
		if !ok || v.Const != isConst {
			t.Errorf("statement %d: got %#v, want a Var with Const %v", i, prog.Funcs[0].Body.Stmts[i], isConst)
		}
	}
	for _, src := range []string{"const (a, b) = (1, 2);", "const Some(x) = Some(1);", "const P { x } = p;", "const k;", "const k = 1 else { return 2; };"} {
		_, err := Parse("function main(): i32 { " + src + " return 0; }")
		if err == nil || !strings.Contains(err.Error(), "expected") {
			t.Errorf("%s: got %v, want a syntax error", src, err)
		}
	}
}
