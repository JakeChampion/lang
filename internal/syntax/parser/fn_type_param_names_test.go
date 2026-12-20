package parser

import (
	"slices"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/syntax/ast"
)

// A parameter of a function type can have a name, after its `own` marker.
// The names are not part of the type. A tuple type takes no names (#20504).
func TestFunctionTypeParameterNames(t *testing.T) {
	prog, err := Parse("function f(g: (x: i64, own y: string) => i64, h: ((n: i64) => (m: i64) => i64)): void { }\n")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	g, ok := prog.Funcs[0].Params[0].Type.(*ast.FuncType)
	if !ok || len(g.Params) != 2 || g.String() != "(i64, own string) => i64" {
		t.Errorf("g = %v, want (i64, own string) => i64", prog.Funcs[0].Params[0].Type)
	}
	h, ok := prog.Funcs[0].Params[1].Type.(*ast.FuncType)
	if !ok || h.String() != "(i64) => (i64) => i64" {
		t.Errorf("h = %v, want (i64) => (i64) => i64", prog.Funcs[0].Params[1].Type)
	}
	if !slices.Equal(g.ParamNames, []string{"x", "y"}) {
		t.Errorf("g.ParamNames = %q, want x and y", g.ParamNames)
	}
	prog, err = Parse("function f(g: (i64, n: i64) => i64, h: (i64) => i64, k: (m: i64) => i64): void { }\n")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	some, none, other := prog.Funcs[0].Params[0].Type.(*ast.FuncType), prog.Funcs[0].Params[1].Type.(*ast.FuncType), prog.Funcs[0].Params[2].Type.(*ast.FuncType)
	if !slices.Equal(some.ParamNames, []string{"", "n"}) || none.ParamNames != nil {
		t.Errorf("ParamNames = %q and %q, want an empty name then n, and nil", some.ParamNames, none.ParamNames)
	}
	if !ast.Equal(none, other) {
		t.Errorf("%v and %v are not equal: the names must not be part of the type", none, other)
	}
	_, err = Parse("function main(): void { let t: (x: i64, y: i64) = (1, 2); }\n")
	if err == nil || !strings.Contains(err.Error(), `expected ")", got ":"`) {
		t.Errorf("a tuple type with names: got %v, want the P001 at the \":\"", err)
	}
}
