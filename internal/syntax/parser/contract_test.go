package parser

import (
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/syntax/ast"
)

func TestParseContract(t *testing.T) {
	p, err := Parse(`function take(xs: i32[], n: i32): i32[]
  requires n >= 0, "n is negative"
  requires n <= xs.len()
  ensures result.len() == n
{
  return xs;
}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Funcs) != 2 {
		t.Fatalf("got %d functions, want the checks and the body", len(p.Funcs))
	}
	take, body := p.Funcs[0], p.Funcs[1]
	var kinds []string
	for _, c := range take.Clauses {
		kinds = append(kinds, c.Clause)
	}
	if got := strings.Join(kinds, " "); got != "requires requires ensures" {
		t.Errorf("clauses = %q", got)
	}
	if !body.ContractBody || body.Name != "take$body" || body.Body != take.Written {
		t.Errorf("the second function does not hold the written body: %+v", body)
	}
	if n := len(take.Body.Stmts); n != 5 {
		t.Errorf("take has %d statements, want two checks, the call, a check and a return", n)
	}
	eprint := take.Body.Stmts[3].(*ast.If).Then.(*ast.Block).Stmts[0].(*ast.ExprStmt).Expr.(*ast.Call)
	want := "contract broken by take: ensures result.len() == n"
	if got := eprint.Args[0].(*ast.StringLit).Value; got != want {
		t.Errorf("message = %q, want %q", got, want)
	}
}

func TestParseContractWithNoEnsuresKeepsOneFunction(t *testing.T) {
	p, err := Parse("function f(n: i32): i32\n  requires n > 0\n{\n  return n;\n}")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Funcs) != 1 || len(p.Funcs[0].Body.Stmts) != 2 {
		t.Fatalf("got %d functions", len(p.Funcs))
	}
}

func TestParseContractNeedsABody(t *testing.T) {
	for _, src := range []string{
		"function f(n: i32): i32\n  requires n > 0;",
		"trait T {\n  function (self: Self) f(): i32\n    requires true\n  ;\n}",
	} {
		if _, err := Parse(src); err == nil {
			t.Errorf("no error for %q", src)
		}
	}
}
