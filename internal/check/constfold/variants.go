package constfold

import "github.com/jakechampion/lang/internal/syntax/ast"

// builtinUnitVariants holds the variants with no payload of the enums that
// the checker declares itself.
var builtinUnitVariants = map[string]string{
	"None":                  "Option",
	"Interrupted":           "IoError",
	"Unsupported":           "IoError",
	"StreamTooLarge":        "StreamFault",
	"StreamFramingTooLarge": "StreamFault",
	"StreamTimeout":         "StreamFault",
	"StreamMalformed":       "StreamFault",
	"StreamCutShort":        "StreamFault",
	"StreamCancelled":       "StreamFault",
}

// unitVariants resolves the variants with no payload that the initializer of a
// const names. A const that the module can read takes a bare name first.
type unitVariants struct {
	consts  map[string]bool
	entry   string
	inEntry map[string]bool
	owners  map[string][]*ast.EnumDecl
	structs map[string]*ast.StructDecl
}

func newUnitVariants(prog *ast.Program) *unitVariants {
	u := &unitVariants{consts: map[string]bool{}, entry: prog.EntryModule, inEntry: map[string]bool{}, owners: map[string][]*ast.EnumDecl{}, structs: map[string]*ast.StructDecl{}}
	for _, cd := range prog.Consts {
		if prog.EntryModule != "" && cd.SourceModule == prog.EntryModule {
			u.inEntry[cd.Name] = true
		} else {
			u.consts[cd.Name] = true
		}
	}
	for _, ed := range prog.Enums {
		for _, v := range ed.Variants {
			if len(v.Payloads) == 0 {
				u.owners[v.Name] = append(u.owners[v.Name], ed)
			}
		}
	}
	for name, enum := range builtinUnitVariants {
		u.owners[name] = append(u.owners[name], &ast.EnumDecl{Name: enum})
	}
	for _, sd := range prog.Structs {
		u.structs[sd.Name] = sd
	}
	return u
}

// readsConst reports whether a bare name in module is a const. A const of the
// entry module has no prefix, so its name can be the name of a variant in
// another module, which cannot read that const.
func (u *unitVariants) readsConst(name, module string) bool {
	return u.consts[name] || module == u.entry && u.inEntry[name]
}

// name gives each variant in the initializer the name of its enum, so no
// binding in the scope of a read can capture it.
func (u *unitVariants) name(slot *ast.Expr, want ast.Type, module string) {
	switch n := (*slot).(type) {
	case *ast.Ident:
		if n.EnumName == "" && !u.readsConst(n.Name, module) {
			n.EnumName = u.owner(n.Name, want, module)
		}
	case *ast.FieldAccess:
		if id, ok := n.Target.(*ast.Ident); ok {
			for _, ed := range u.owners[n.Field] {
				if ed.Name == id.Name {
					*slot = &ast.Ident{P: n.P, Name: n.Field, EnumName: ed.Name}
				}
			}
		}
	case *ast.Unary:
		u.name(&n.Operand, want, module)
	case *ast.Binary:
		u.name(&n.Left, nil, module)
		u.name(&n.Right, nil, module)
	case *ast.ArrayLit:
		at, _ := want.(ast.ArrayType)
		for i := range n.Elems {
			u.name(&n.Elems[i], at.Elem, module)
		}
	case *ast.TupleLit:
		tt, _ := want.(ast.TupleType)
		for i := range n.Elems {
			var elem ast.Type
			if i < len(tt.Elems) {
				elem = tt.Elems[i]
			}
			u.name(&n.Elems[i], elem, module)
		}
	case *ast.StructLit:
		for i := range n.Fields {
			u.name(&n.Fields[i].Value, u.fieldType(n.TypeName, n.Fields[i].Name), module)
		}
	}
}

// owner is the enum that a bare variant belongs to: the enum that the position
// expects, then the one enum of the module, then the one enum of the program.
// It is "" when more than one enum is left, which the checker reports.
func (u *unitVariants) owner(name string, want ast.Type, module string) string {
	owners := u.owners[name]
	expected := ""
	switch t := want.(type) {
	case ast.StructType:
		expected = t.Name
	case ast.EnumType:
		expected = t.Name
	}
	var own []*ast.EnumDecl
	for _, ed := range owners {
		if ed.Name == expected {
			return ed.Name
		}
		if ed.SourceModule == module && ed.P != (ast.Position{}) {
			own = append(own, ed)
		}
	}
	if len(own) == 1 {
		return own[0].Name
	}
	if len(owners) == 1 {
		return owners[0].Name
	}
	return ""
}

func (u *unitVariants) fieldType(owner, field string) ast.Type {
	if sd := u.structs[owner]; sd != nil {
		for _, f := range sd.Fields {
			if f.Name == field {
				return f.Type
			}
		}
	}
	return nil
}
