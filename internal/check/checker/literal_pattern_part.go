package checker

import "github.com/jakechampion/lang/internal/syntax/ast"

// followLitScrutinee calls settle with the type of the scrutinee tag once
// each open literal local that tag reads is fixed. A literal in a part of a
// pattern then takes the width of the value that it matches. A local that
// gets the default width leaves the literal as it is.
func (c *checker) followLitScrutinee(tag ast.Expr, tagT ast.Type, s *scope, settle func(ast.Type)) {
	if !holdsPolymorphicNumeric(tagT) && !holdsUntypedFloat(tagT) {
		return
	}
	var decl *ast.Var
	if id, ok := tag.(*ast.Ident); ok {
		decl = s.lookupVarDecl(id.Name)
	}
	locals := c.scrutineeLitLocals(tag, nil)
	final := func() ast.Type {
		if decl != nil {
			return decl.Type
		}
		if _, scalar := tagT.(ast.FloatType); scalar {
			for _, ll := range locals {
				if ll.fixed {
					return ll.fwidth
				}
			}
		}
		return c.postSettleType(tag, tagT)
	}
	for _, ll := range locals {
		switch {
		case ll.fixed:
		case ll.float:
			ll.onFloatFix = append(ll.onFloatFix, func(ast.FloatType) { settle(final()) })
		default:
			ll.onFix = append(ll.onFix, func(ast.NumberType) {
				if !c.litDefaulting {
					settle(final())
				}
			})
		}
	}
}

// scrutineeLitLocals adds to acc each literal local that the scrutinee e reads.
func (c *checker) scrutineeLitLocals(e ast.Expr, acc []*litLocal) []*litLocal {
	if tup, ok := e.(*ast.TupleLit); ok {
		for _, el := range tup.Elems {
			acc = c.scrutineeLitLocals(el, acc)
		}
		return acc
	}
	id, _ := c.litPlacePath(e)
	if id == nil {
		acc, _ = c.litFloatTreeLocals(e, acc)
		return acc
	}
	for _, ll := range []*litLocal{c.litIdents[id], c.litFloatIdents[id]} {
		if ll != nil {
			acc = append(acc, ll)
		}
	}
	decl := c.litCompositeReads[id]
	for _, ll := range c.litCompositeOf[decl] {
		if ll != nil {
			acc = append(acc, ll)
		}
	}
	for _, ll := range c.litNestedOf[decl] {
		if ll != nil {
			acc = append(acc, ll)
		}
	}
	return acc
}

// settleLitPattern gives each literal in a part of the pattern of one arm the
// width that the scrutinee type t holds at its place. A float literal that is
// the whole pattern gets its width in the same way.
func (c *checker) settleLitPattern(lit, hi ast.Expr, elems []ast.TuplePatElem, variant string, bindings, fieldNames []string, payloads []*ast.TuplePatElem, t ast.Type) {
	switch {
	case lit != nil:
		c.settleFloatLiteral(lit, hi, t)
	case elems != nil:
		if tt, ok := t.(ast.TupleType); ok && len(tt.Elems) == len(elems) {
			for k := range elems {
				c.settleLitPatElem(&elems[k], tt.Elems[k])
			}
		}
	case len(payloads) > 0:
		c.settleLitPayloads(payloads, c.patternPartTypes(t, variant, bindings, fieldNames))
	}
}

func (c *checker) settleLitPatElem(el *ast.TuplePatElem, t ast.Type) {
	switch {
	case el.Nested != nil:
		if tt, ok := t.(ast.TupleType); ok && len(tt.Elems) == len(el.Nested) {
			for j := range el.Nested {
				c.settleLitPatElem(&el.Nested[j], tt.Elems[j])
			}
		}
	case el.VariantName != "":
		c.settleLitPayloads(el.VariantPayloads, c.patternPartTypes(t, el.VariantName, el.VariantBindings, el.VariantFieldNames))
	case el.Literal != nil:
		c.settleFloatLiteral(el.Literal, el.RangeHi, t)
		if nt, ok := t.(ast.NumberType); ok && !nt.Polymorphic {
			c.settleInt(el.Literal, nt)
			if el.RangeHi != nil {
				c.settleInt(el.RangeHi, nt)
				el.RangeUnsigned = !nt.IsSigned()
			}
		}
	}
}

func (c *checker) settleLitPayloads(payloads []*ast.TuplePatElem, types []ast.Type) {
	for k, p := range payloads {
		if p != nil && k < len(types) && types[k] != nil {
			c.settleLitPatElem(p, types[k])
		}
	}
}

func (c *checker) settleFloatLiteral(lit, hi ast.Expr, t ast.Type) {
	ft, ok := t.(ast.FloatType)
	if !ok || ft.Polymorphic {
		return
	}
	c.settleFloat(lit, ft)
	if hi != nil {
		c.settleFloat(hi, ft)
	}
}

// patternPartTypes is the type of each payload of the variant, or of each
// named field of the struct, that a pattern on a value of type t reads.
func (c *checker) patternPartTypes(t ast.Type, variant string, bindings, fieldNames []string) []ast.Type {
	switch x := t.(type) {
	case ast.EnumType:
		ed := c.info.Enums[x.Name]
		if ed == nil {
			return nil
		}
		sub := scrutineeSub(ed, x)
		for _, v := range ed.Variants {
			if v.Name == variant {
				out := make([]ast.Type, len(v.Payloads))
				for i, p := range v.Payloads {
					out[i] = substituteType(p, sub)
				}
				return out
			}
		}
	case ast.StructType:
		sd := c.info.Structs[x.Name]
		if sd == nil {
			return nil
		}
		sub := map[string]ast.Type{}
		if len(sd.TypeParams) == len(x.Args) {
			for i, tp := range sd.TypeParams {
				sub[tp] = x.Args[i]
			}
		}
		out := make([]ast.Type, len(bindings))
		for i, b := range bindings {
			field := b
			if i < len(fieldNames) && fieldNames[i] != "" {
				field = fieldNames[i]
			}
			for _, f := range sd.Fields {
				if f.Name == field {
					out[i] = substituteType(f.Type, sub)
				}
			}
		}
		return out
	}
	return nil
}
