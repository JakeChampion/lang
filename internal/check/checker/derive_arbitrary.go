package checker

import "github.com/jakechampion/lang/internal/syntax/ast"

const arbitrarySource = "__s"

func hasStdProp(prog *ast.Program) bool {
	for _, fn := range prog.Funcs {
		if fn.Name == "prop__draw" {
			return true
		}
	}
	return false
}

func arbitraryPart(t ast.Type) ast.Expr {
	return &ast.Call{Callee: &ast.Ident{Name: "prop__draw"}, Args: []ast.Expr{&ast.Ident{Name: arbitrarySource}},
		TypeArgs: []ast.Type{t}, TypeArgsWritten: true}
}

func synthArbitrary(name string, recv ast.Type, stmts []ast.Stmt) *ast.FuncDecl {
	return &ast.FuncDecl{
		Name:       "arbitrary",
		AssocType:  name,
		Params:     []ast.Param{{Name: arbitrarySource, Type: ast.StructType{Name: "prop__Source"}}},
		ReturnType: recv,
		Body:       &ast.Block{Stmts: stmts},
	}
}

func synthStructArbitrary(sd *ast.StructDecl, recv ast.StructType) *ast.FuncDecl {
	fields := make([]ast.FieldInit, len(sd.Fields))
	for i, f := range sd.Fields {
		fields[i] = ast.FieldInit{Name: f.Name, Value: arbitraryPart(f.Type)}
	}
	lit := &ast.StructLit{TypeName: recv.Name, Fields: fields, TypeArgs: recv.Args}
	return synthArbitrary(recv.Name, recv, []ast.Stmt{&ast.Return{Value: lit}})
}

func synthEnumArbitrary(ed *ast.EnumDecl, recv ast.EnumType) *ast.FuncDecl {
	number := func(n int) ast.Expr { return &ast.NumberLit{Value: int64(n)} }
	stmts := []ast.Stmt{&ast.Var{Name: "__k", Type: ast.NumberType{}, WasAnnotated: true, Init: &ast.Call{
		Callee: &ast.FieldAccess{Target: &ast.Ident{Name: arbitrarySource}, Field: "variant"},
		Args:   []ast.Expr{number(len(ed.Variants)), number(simplestVariant(ed))},
	}}}
	for i, v := range ed.Variants {
		var value ast.Expr = &ast.Ident{Name: v.Name}
		if len(v.Payloads) > 0 {
			args := make([]ast.Expr, len(v.Payloads))
			for k, t := range v.Payloads {
				args[k] = arbitraryPart(t)
			}
			value = &ast.Call{Callee: value, Args: args}
		}
		// The name of the value gives the variant its type arguments.
		made := []ast.Stmt{
			&ast.Var{Name: "__v", Type: recv, Init: value, WasAnnotated: true},
			&ast.Return{Value: &ast.Ident{Name: "__v"}},
		}
		if i+1 == len(ed.Variants) {
			stmts = append(stmts, made...)
			break
		}
		stmts = append(stmts, &ast.If{
			Cond: &ast.Binary{Op: "==", Left: &ast.Ident{Name: "__k"}, Right: number(i)},
			Then: &ast.Block{Stmts: made},
		})
	}
	return synthArbitrary(recv.Name, recv, stmts)
}

// simplestVariant is the variant with no payload, or the first one that does
// not hold the enum.
func simplestVariant(ed *ast.EnumDecl) int {
	flat := -1
	for i, v := range ed.Variants {
		if len(v.Payloads) == 0 {
			return i
		}
		holds := false
		for _, t := range v.Payloads {
			holds = holds || namesType(t, ed.Name)
		}
		if flat < 0 && !holds {
			flat = i
		}
	}
	return max(flat, 0)
}

func namesType(t ast.Type, name string) bool {
	var parts []ast.Type
	switch x := t.(type) {
	case ast.StructType:
		if x.Name == name {
			return true
		}
		parts = x.Args
	case ast.EnumType:
		if x.Name == name {
			return true
		}
		parts = x.Args
	case ast.ArrayType:
		parts = []ast.Type{x.Elem}
	case ast.TupleType:
		parts = x.Elems
	}
	for _, p := range parts {
		if namesType(p, name) {
			return true
		}
	}
	return false
}
