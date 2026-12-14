package checker

import "github.com/jakechampion/lang/internal/syntax/ast"

// followFloatScrutinee calls settle with the type of the scrutinee tag once
// each open float literal local that tag reads is fixed. A literal pattern
// then takes the width of the value that it matches.
func (c *checker) followFloatScrutinee(tag ast.Expr, tagT ast.Type, s *scope, settle func(ast.Type)) {
	if !holdsUntypedFloat(tagT) {
		return
	}
	var locals []*litLocal
	var decl *ast.Var
	if id, ok := tag.(*ast.Ident); ok {
		decl = s.lookupVarDecl(id.Name)
		if ll := c.litFloatIdents[id]; ll != nil {
			locals = append(locals, ll)
		}
		for _, ll := range c.litCompositeOf[decl] {
			if ll != nil && ll.float {
				locals = append(locals, ll)
			}
		}
		for _, ll := range c.litNestedOf[decl] {
			if ll != nil && ll.float {
				locals = append(locals, ll)
			}
		}
	} else {
		locals, _ = c.litFloatTreeLocals(tag, nil)
	}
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
		if !ll.fixed {
			ll.onFloatFix = append(ll.onFloatFix, func(ast.FloatType) { settle(final()) })
		}
	}
}

// settleFloatPattern gives each float literal in the pattern of one arm the width
// that the scrutinee type t holds at its place.
func (c *checker) settleFloatPattern(lit, hi ast.Expr, elems []ast.TuplePatElem, variant string, bindings, fieldNames []string, payloads []*ast.TuplePatElem, t ast.Type) {
	switch {
	case lit != nil:
		c.settleFloatLiteral(lit, hi, t)
	case elems != nil:
		if tt, ok := t.(ast.TupleType); ok && len(tt.Elems) == len(elems) {
			for k := range elems {
				c.settleFloatPatElem(&elems[k], tt.Elems[k])
			}
		}
	case len(payloads) > 0:
		c.settleFloatPayloads(payloads, c.patternPartTypes(t, variant, bindings, fieldNames))
	}
}

func (c *checker) settleFloatPatElem(el *ast.TuplePatElem, t ast.Type) {
	switch {
	case el.Nested != nil:
		if tt, ok := t.(ast.TupleType); ok && len(tt.Elems) == len(el.Nested) {
			for j := range el.Nested {
				c.settleFloatPatElem(&el.Nested[j], tt.Elems[j])
			}
		}
	case el.VariantName != "":
		c.settleFloatPayloads(el.VariantPayloads, c.patternPartTypes(t, el.VariantName, el.VariantBindings, el.VariantFieldNames))
	case el.Literal != nil:
		c.settleFloatLiteral(el.Literal, el.RangeHi, t)
	}
}

func (c *checker) settleFloatPayloads(payloads []*ast.TuplePatElem, types []ast.Type) {
	for k, p := range payloads {
		if p != nil && k < len(types) && types[k] != nil {
			c.settleFloatPatElem(p, types[k])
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
