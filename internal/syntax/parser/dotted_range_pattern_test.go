package parser

import (
	"testing"

	"github.com/jakechampion/lang/internal/syntax/ast"
)

// A dotted name is a bound of a range pattern, at the low end and at the high end.
func TestDottedNameIsARangeBound(t *testing.T) {
	prog, err := Parse(`function f(v: i32): i32 {
    match (v) { k.LOW..=k.HIGH => { return 1; }, 0..k.LOW => { return 2; }, _ => { return 3; } }
}`)
	if err != nil {
		t.Fatal(err)
	}
	m, ok := prog.Funcs[0].Body.Stmts[0].(*ast.Match)
	if !ok {
		t.Fatalf("statement is %T, want a match", prog.Funcs[0].Body.Stmts[0])
	}
	first, second := m.Arms[0], m.Arms[1]
	if path(first.Literal) != "k.LOW" || path(first.RangeHi) != "k.HIGH" || !first.RangeInclusive || first.VariantName != "" {
		t.Errorf("first arm: low %q, high %q, inclusive %v, variant %q", path(first.Literal), path(first.RangeHi), first.RangeInclusive, first.VariantName)
	}
	if path(second.RangeHi) != "k.LOW" || second.RangeInclusive {
		t.Errorf("second arm: high %q, inclusive %v", path(second.RangeHi), second.RangeInclusive)
	}
}

// A dotted name with no range after it stays the name of a variant.
func TestDottedNameAloneIsAVariantPattern(t *testing.T) {
	prog, err := Parse(`function f(v: i32): i32 {
    match (v) { k.ONE => { return 1; }, _ => { return 3; } }
}`)
	if err != nil {
		t.Fatal(err)
	}
	arm := prog.Funcs[0].Body.Stmts[0].(*ast.Match).Arms[0]
	if arm.Literal != nil || arm.VariantModule != "k" || arm.VariantName != "ONE" {
		t.Errorf("arm: literal %v, module %q, name %q", arm.Literal, arm.VariantModule, arm.VariantName)
	}
}

func path(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.FieldAccess:
		return path(x.Target) + "." + x.Field
	}
	return ""
}
