package parser

import (
	"testing"

	"github.com/jakechampion/lang/internal/syntax/ast"
)

func TestValuelessBranchTail(t *testing.T) {
	lastOf := func(t *testing.T, lambda string) ast.Stmt {
		t.Helper()
		prog, err := Parse(`function main(): i32 { let f = ` + lambda + `; return 0; }`)
		if err != nil {
			t.Fatalf("parse %s: %v", lambda, err)
		}
		var l *ast.Lambda
		ast.WalkProgram(prog, func(n ast.Node) bool {
			if x, ok := n.(*ast.Lambda); ok && l == nil {
				l = x
			}
			return true
		})
		if l == nil || len(l.Body.Stmts) == 0 {
			t.Fatalf("want a lambda with a body, got %#v", l)
		}
		return l.Body.Stmts[len(l.Body.Stmts)-1]
	}
	returned := func(t *testing.T, s ast.Stmt) ast.Expr {
		t.Helper()
		r, ok := s.(*ast.Return)
		if !ok {
			t.Fatalf("want the construct returned as the body's value, got %T", s)
		}
		return r.Value
	}

	t.Run("a match whose arms run statements", func(t *testing.T) {
		s := lastOf(t, `(n: i32): () => { match (n) { 0 => { print("a"); }, _ => { print("b"); } } }`)
		if _, ok := s.(*ast.Match); !ok {
			t.Errorf("want a match statement, got %T", s)
		}
	})

	t.Run("void match arms can end with branch statements", func(t *testing.T) {
		s := lastOf(t, `(n:i32):() => { match(n) {0=>{if(n==0){print("zero");}},_=>{print("other");}} }`)
		if _, ok := s.(*ast.Match); !ok {
			t.Fatalf("want a statement match, got %T", s)
		}
	})

	t.Run("a match with a statement arm and a returning arm", func(t *testing.T) {
		s := lastOf(t, `(n: i32): () => { match (n) { 0 => { print("a"); }, _ => { return; } } }`)
		if _, ok := s.(*ast.Match); !ok {
			t.Errorf("want a match statement, got %T", s)
		}
	})

	t.Run("an if-else whose branches run statements", func(t *testing.T) {
		s := lastOf(t, `(n: i32): () => { if (n > 0) { print("a"); } else { print("b"); } }`)
		if _, ok := s.(*ast.If); !ok {
			t.Errorf("want an if statement, got %T", s)
		}
	})

	t.Run("a match whose arms give values stays the value", func(t *testing.T) {
		if _, ok := returned(t, lastOf(t, `(n: i32): i32 => { match (n) { 0 => { 1 }, _ => { 2 } } }`)).(*ast.MatchExpr); !ok {
			t.Error("want a returned match expression")
		}
	})

	t.Run("a match with bare arms stays the value", func(t *testing.T) {
		if _, ok := returned(t, lastOf(t, `(n: i32): i32 => { match (n) { 0 => 1, _ => { print("b"); } } }`)).(*ast.MatchExpr); !ok {
			t.Error("want a returned match expression")
		}
	})

	t.Run("an arm with a value and an arm without stays the value", func(t *testing.T) {
		if _, ok := returned(t, lastOf(t, `(n: i32): i32 => { match (n) { 0 => { 1 }, _ => { print("b"); } } }`)).(*ast.MatchExpr); !ok {
			t.Error("want a returned match expression, so the checker reports E061")
		}
	})

	t.Run("an if-else whose branches give values stays the value", func(t *testing.T) {
		if _, ok := returned(t, lastOf(t, `(n: i32): i32 => { if (n > 0) { 1 } else { 2 } }`)).(*ast.IfExpr); !ok {
			t.Error("want a returned if expression")
		}
	})

	t.Run("a lambda in a guard does not count as an arm", func(t *testing.T) {
		s := lastOf(t, `(n: i32): () => { match (n) { k when ((x: i32): bool => x > 0)(k) => { print("a"); }, _ => { print("b"); } } }`)
		if _, ok := s.(*ast.Match); !ok {
			t.Errorf("want a match statement, got %T", s)
		}
	})
}

func TestValueBranchHoldsAssertAndTodo(t *testing.T) {
	prog, err := Parse(`function main(): i32 { if true { assert(true); todo; todo("later"); 1 } else { todo(); } }`)
	if err != nil {
		t.Fatal(err)
	}
	var blocks []*ast.BlockExpr
	ast.WalkProgram(prog, func(n ast.Node) bool {
		if b, ok := n.(*ast.BlockExpr); ok {
			blocks = append(blocks, b)
		}
		return true
	})
	if len(blocks) != 2 {
		t.Fatalf("want two value blocks, got %d", len(blocks))
	}
	if n := len(blocks[0].Stmts); n != 3 || blocks[0].Tail == nil {
		t.Errorf("the first block has %d statements and the tail %v, want 3 and a value", n, blocks[0].Tail)
	}
	if n := len(blocks[1].Stmts); n != 1 || blocks[1].Tail != nil {
		t.Errorf("the second block has %d statements and the tail %v, want 1 and no value", n, blocks[1].Tail)
	}
	if n := len(prog.TodoSites); n != 3 {
		t.Errorf("want 3 todo sites, got %d", n)
	}
}

// An if-else or a match with no value in a branch is never an operand, so the
// next token does not join it to the line that follows.
func TestValuelessBranchIsNeverAnOperand(t *testing.T) {
	branches := map[string]string{
		"if":    `if n > 1 { b = 2; } else { b = 3; }`,
		"chain": `if n > 1 { b = 2; } else if n > 0 { b = 3; } else { b = 4; }`,
		"match": `match n { 0 => { b = 2; }, _ => { b = 3; } }`,
	}
	for name, branch := range branches {
		for _, tail := range []string{"(b + n) * 2", "-b", "[b, n][0]", "b"} {
			for _, body := range []string{branch + "\n" + tail, "let r = { " + branch + "\n" + tail + " };\nr"} {
				t.Run(name+"/"+tail, func(t *testing.T) {
					prog, err := Parse("function f(n: i32): i32 {\nlet b = 0;\n" + body + "\n}")
					if err != nil {
						t.Fatal(err)
					}
					statements := 0
					ast.WalkProgram(prog, func(n ast.Node) bool {
						switch n.(type) {
						case *ast.If, *ast.Match:
							statements++
						case *ast.IfExpr, *ast.MatchExpr:
							t.Errorf("the branch is an expression in\n%s", body)
						}
						return true
					})
					if statements == 0 {
						t.Errorf("no branch statement in\n%s", body)
					}
				})
			}
		}
	}
	prog, err := Parse("function f(n: i32): i32 {\nif n > 1 { 1 } else { 2 } - 3\n}")
	if err != nil {
		t.Fatal(err)
	}
	if r, ok := prog.Funcs[0].Body.Stmts[0].(*ast.Return); !ok {
		t.Errorf("a branch that gives a value is an operand, got %T", prog.Funcs[0].Body.Stmts[0])
	} else if _, ok := r.Value.(*ast.Binary); !ok {
		t.Errorf("want a subtraction, got %T", r.Value)
	}
}
