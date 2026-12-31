package parser

import (
	"strconv"
	"strings"

	"github.com/jakechampion/lang/internal/syntax/ast"
	"github.com/jakechampion/lang/internal/syntax/lexer"
)

// contractBodySuffix ends the name of the function that holds the body of a
// function with an ensures clause.
const contractBodySuffix = "$body"

// parseContract reads the requires and ensures clauses before a body. Each one
// is an `if` that ends the program when its condition is false. The message
// says which side of the call broke the contract.
func (p *parser) parseContract(owner string) ([]*ast.If, error) {
	var clauses []*ast.If
	for p.match(lexer.Ident, "requires") || p.match(lexer.Ident, "ensures") {
		kw := p.advance()
		start := p.i
		prev := p.noStructLit
		p.noStructLit = true
		cond, err := p.parseExpr()
		end := p.i
		var msg ast.Expr
		if err == nil {
			if _, ok := p.accept(lexer.Punct, ","); ok {
				msg, err = p.parseExpr()
			}
		}
		p.noStructLit = prev
		if err != nil {
			return nil, err
		}
		who := owner
		if kw.Text == "requires" {
			who = "the caller of " + owner
		}
		broken := "contract broken by " + who + ": " + kw.Text + " " + clauseText(p.tokens[start:end])
		var text ast.Expr = &ast.StringLit{P: kw.Pos, Value: broken}
		if msg != nil {
			text = &ast.Binary{P: kw.Pos, Op: "+", Left: &ast.StringLit{P: kw.Pos, Value: broken + ": "}, Right: msg}
		}
		clauses = append(clauses, &ast.If{
			P:        kw.Pos,
			Cond:     &ast.Unary{P: kw.Pos, Op: "!", Operand: cond},
			Then:     &ast.Block{P: kw.Pos, Stmts: abortStmts(kw.Pos, text, 1)},
			IsAssert: true,
			Clause:   kw.Text,
		})
	}
	return clauses, nil
}

// clauseText is the source text of tokens, with one space in each gap.
func clauseText(tokens []lexer.Token) string {
	var out strings.Builder
	gapAt := -1
	for _, t := range tokens {
		text := t.Text
		switch t.Kind {
		case lexer.String:
			text = strconv.Quote(text)
		case lexer.FString:
			text = `f"..."`
		}
		gap := gapAt >= 0 && t.Pos.Col != gapAt
		if gapAt < 0 {
			gap = text != ")" && text != "]" && text != "," && text != "."
		}
		if out.Len() > 0 && gap {
			out.WriteByte(' ')
		}
		out.WriteString(text)
		// A literal can have a source text of a different length.
		gapAt = -1
		if t.Kind == lexer.Ident || t.Kind == lexer.Keyword || t.Kind == lexer.Punct {
			gapAt = t.Pos.Col + len(text)
		}
	}
	return out.String()
}

// lowerContract puts the checks of the clauses of fn in its body. For an
// ensures clause it also gives the function that holds the written body: fn
// then checks the requires clauses, calls it and checks the ensures clauses.
func (p *parser) lowerContract(fn *ast.FuncDecl) *ast.FuncDecl {
	if len(fn.Clauses) == 0 || fn.Body == nil {
		return nil
	}
	written := fn.Body
	prelude := 0
	for prelude < len(written.Stmts) {
		if d, ok := written.Stmts[prelude].(*ast.Destructure); !ok || !d.Header {
			break
		}
		prelude++
	}
	fn.Written = written
	var requires, ensures []ast.Stmt
	for _, c := range fn.Clauses {
		if c.Clause == "requires" {
			requires = append(requires, c)
		} else {
			ensures = append(ensures, c)
		}
	}
	head, rest := written.Stmts[:prelude:prelude], written.Stmts[prelude:]
	stmts := append(head, requires...)
	if len(ensures) == 0 {
		fn.Body = &ast.Block{P: written.P, End: written.End, Stmts: append(stmts, rest...)}
		return nil
	}
	kind := ""
	switch {
	case fn.Async:
		kind = "an async function"
	case fn.Unsafe:
		kind = "an unsafe function"
	case fn.ImplTrait != "" && fn.Receiver == nil:
		kind = "an impl function with no receiver"
	}
	if kind != "" {
		p.errors = append(p.errors, p.errorfCode(fn.P, "P001", "%s cannot have an ensures clause: %s", kind, fn.Name))
		return nil
	}
	body := *fn
	body.Name += contractBodySuffix + fn.ImplTrait[strings.LastIndexByte(fn.ImplTrait, '.')+1:]
	body.Public, body.PackageScoped, body.ImplTrait, body.ImplWritten = false, false, "", nil
	body.Clauses, body.Written = nil, nil
	body.ContractBody = true
	body.Body = written
	if prelude > 0 {
		// The two functions share no statement node.
		again := make([]ast.Stmt, prelude)
		for i := range again {
			d := *head[i].(*ast.Destructure)
			again[i] = &d
		}
		body.Body = &ast.Block{P: written.P, End: written.End, Stmts: append(again, rest...)}
	}
	at := fn.P
	call := &ast.Call{P: at}
	for _, prm := range fn.Params {
		call.Args = append(call.Args, &ast.Ident{P: at, Name: prm.Name})
	}
	if fn.Receiver != nil {
		call.Callee = &ast.FieldAccess{P: at, Target: &ast.Ident{P: at, Name: fn.Receiver.Name}, Field: body.Name}
	} else {
		call.Callee = &ast.Ident{P: at, Name: body.Name}
		for _, tp := range fn.TypeParams {
			call.TypeArgs = append(call.TypeArgs, ast.StructType{Name: tp})
		}
	}
	if _, void := fn.ReturnType.(ast.VoidType); void {
		stmts = append(stmts, &ast.ExprStmt{P: at, Expr: call})
		stmts = append(stmts, ensures...)
	} else {
		stmts = append(stmts, &ast.Var{P: at, Name: "result", Init: call})
		stmts = append(stmts, ensures...)
		stmts = append(stmts, &ast.Return{P: at, Value: &ast.Ident{P: at, Name: "result"}})
	}
	fn.Body = &ast.Block{P: written.P, End: written.End, Stmts: stmts}
	fn.Fip, fn.Fbip, fn.FipAllowance = false, false, 0
	return &body
}
