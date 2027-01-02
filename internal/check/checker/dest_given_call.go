package checker

import "github.com/jakechampion/lang/internal/syntax/ast"

// givenCall is a generic call with the type arguments that its destination
// gives, and the type of each argument at them.
type givenCall struct {
	call     *ast.Call
	typeArgs []ast.Type
	params   []ast.Type
}

// takeDest gives the value e of type have the type want of its destination,
// when a generic call in e takes the type arguments of the destination. It
// reports whether e took the type.
func (c *checker) takeDest(e ast.Expr, have, want ast.Type) bool {
	given, ok := c.valueTakes(e, have, want, nil)
	if !ok || len(given) == 0 {
		return false
	}
	if c.givenCalls == nil {
		c.givenCalls = map[*ast.Call]bool{}
	}
	for _, g := range given {
		g.call.TypeArgs = g.typeArgs
		c.givenCalls[g.call] = true
	}
	for _, g := range given {
		for i, p := range g.params {
			c.settleNumeric(g.call.Args[i], p)
		}
	}
	return true
}

// destGivenCalls adds to given the call and each generic call in its arguments
// that takes the type arguments of the destination want. The receiver of a
// method keeps its type.
func (c *checker) destGivenCalls(call *ast.Call, want ast.Type, given []givenCall) ([]givenCall, bool) {
	_, fn, declared := c.genericCallProjection(call)
	if fn == nil || call.TypeArgsWritten || len(call.Args) != len(fn.Params) || containsParamType(want) {
		return nil, false
	}
	have := map[string]ast.Type{}
	for i, tp := range fn.TypeParams {
		have[tp] = call.TypeArgs[i]
	}
	result := c.resolveProj(substituteType(declared, have))
	if result == nil || c.assignable(want, result) && !c.fillsBarePart(want, result) {
		return nil, false
	}
	dest := map[string]ast.Type{}
	if !c.unifyType(declared, want, dest) {
		return nil, false
	}
	g := givenCall{call: call}
	at := map[string]ast.Type{}
	for _, tp := range fn.TypeParams {
		at[tp] = have[tp]
		if d := dest[tp]; d != nil && !(call.Method != nil && typeMentionsParam(fn.Params[0].Type, tp)) {
			at[tp] = d
		}
		g.typeArgs = append(g.typeArgs, at[tp])
	}
	if !c.assignable(want, c.resolveProj(substituteType(declared, at))) {
		return nil, false
	}
	for i, p := range fn.Params {
		to := c.resolveProj(substituteType(p.Type, at))
		var ok bool
		if given, ok = c.valueTakes(call.Args[i], c.resolveProj(substituteType(p.Type, have)), to, given); !ok {
			return nil, false
		}
		g.params = append(g.params, to)
	}
	return append(given, g), true
}

// valueTakes reports whether the value e of type have can have the type want.
// A composite literal can when each of its parts can. given is the result of
// destGivenCalls for the generic calls in e.
func (c *checker) valueTakes(e ast.Expr, have, want ast.Type, given []givenCall) ([]givenCall, bool) {
	if t := c.numericTypes[e]; t != nil {
		have = t
	}
	if have == nil || want == nil {
		return nil, false
	}
	parts := func(es []ast.Expr, haves, wants func(int) ast.Type) ([]givenCall, bool) {
		for i, part := range es {
			var ok bool
			if given, ok = c.valueTakes(part, haves(i), wants(i), given); !ok {
				return nil, false
			}
		}
		return given, true
	}
	same := func(t ast.Type) func(int) ast.Type { return func(int) ast.Type { return t } }
	switch x := e.(type) {
	case *ast.Ident:
		wt, isEnum := want.(ast.EnumType)
		if unit, ok := c.info.EnumConstructions[x]; ok {
			return given, isEnum && c.settleEnumConstruction(&unit, wt)
		}
	case *ast.ArrayLit:
		ht, hok := have.(ast.ArrayType)
		wt, wok := want.(ast.ArrayType)
		if hok && wok {
			return parts(x.Elems, same(ht.Elem), same(wt.Elem))
		}
	case *ast.TupleLit:
		ht, hok := have.(ast.TupleType)
		wt, wok := want.(ast.TupleType)
		if hok && wok && len(ht.Elems) == len(x.Elems) && len(wt.Elems) == len(x.Elems) {
			return parts(x.Elems, func(i int) ast.Type { return ht.Elems[i] }, func(i int) ast.Type { return wt.Elems[i] })
		}
	case *ast.StructLit:
		ht, hok := have.(ast.StructType)
		wt, wok := want.(ast.StructType)
		if !hok || !wok || ht.Name != wt.Name || x.TypeArgsWritten || x.Base != nil || len(ht.Args) == 0 {
			break
		}
		hf, wf := c.instanceFieldTypes(x, ht), c.instanceFieldTypes(x, wt)
		values := make([]ast.Expr, len(x.Fields))
		for i, f := range x.Fields {
			values[i] = f.Value
		}
		return parts(values, func(i int) ast.Type { return hf[x.Fields[i].Name] }, func(i int) ast.Type { return wf[x.Fields[i].Name] })
	case *ast.Call:
		if built, ok := c.info.EnumConstructions[x]; ok {
			at := built
			wt, isEnum := want.(ast.EnumType)
			if x.TypeArgsWritten {
				break
			}
			if !isEnum || !c.settleEnumConstruction(&at, wt) || len(at.Payloads) != len(x.Args) {
				return nil, false
			}
			return parts(x.Args, func(i int) ast.Type { return built.Payloads[i] }, func(i int) ast.Type { return at.Payloads[i] })
		}
		if out, ok := c.destGivenCalls(x, want, given); ok {
			return out, true
		}
	case *ast.IfExpr:
		return parts([]ast.Expr{x.Then, x.Else}, same(have), same(want))
	case *ast.MatchExpr:
		var bodies []ast.Expr
		for _, arm := range x.Arms {
			if arm != nil {
				bodies = append(bodies, arm.Body)
			}
		}
		return parts(bodies, same(have), same(want))
	case *ast.BlockExpr:
		if x.Tail != nil {
			return c.valueTakes(x.Tail, have, want, given)
		}
	}
	if c.floatLitTree(e) {
		return given, isFloat(want)
	}
	return given, c.assignable(want, have) || (isInteger(want) || isFloat(want) && !c.intOnlyLitRead(e)) && c.intLiteralTree(e)
}

// elemsTake reports whether each of the values, of the types haves, can have
// the type want. A typed part of a tuple literal can widen to it.
func (c *checker) elemsTake(values []ast.Expr, haves []ast.Type, want ast.Type) bool {
	for i, e := range values {
		if haves[i] == nil {
			return false
		}
		if _, ok := c.valueTakes(e, haves[i], want, nil); !ok && !ast.Equal(destElemType(haves[i], want, []ast.Expr{e}), want) {
			return false
		}
	}
	return true
}

// typedArgRefuses reports whether argument i is a composite literal for a bare
// type parameter, and a later typed argument gives that type parameter a type
// that is not its type in hints.
func (c *checker) typedArgRefuses(args []ast.Expr, params []ast.Type, i int, hints map[string]ast.Type, s *scope) bool {
	tp, bare := params[i].(ast.ParamType)
	want := hints[tp.Name]
	if !bare || !isCompositeType(want) || containsParamType(want) {
		return false
	}
	switch args[i].(type) {
	case *ast.ArrayLit, *ast.TupleLit, *ast.StructLit:
	default:
		return false
	}
	for j := i + 1; j < len(args) && j < len(params); j++ {
		given := map[string]ast.Type{}
		c.unifyTypedArg(params[j], args[j], given, s)
		if t := given[tp.Name]; t != nil && !containsParamType(t) && !holdsPolymorphicNumeric(t) && !c.assignable(want, t) {
			return true
		}
	}
	return false
}

// unifyTypedArg binds in sub the type parameters of param that e gives with
// the type of a local or with the written parameter types of a lambda.
func (c *checker) unifyTypedArg(param ast.Type, e ast.Expr, sub map[string]ast.Type, s *scope) {
	switch x := e.(type) {
	case *ast.Ident:
		if t, ok := s.lookup(x.Name); ok && !c.openLocal(c.lookupLitDecl(x.Name, s)) {
			c.unifyType(param, t, sub)
		}
	case *ast.ArrayLit:
		if at, ok := param.(ast.ArrayType); ok {
			for _, el := range x.Elems {
				c.unifyTypedArg(at.Elem, el, sub, s)
			}
		}
	case *ast.Lambda:
		ft, ok := param.(*ast.FuncType)
		if !ok {
			return
		}
		for i, p := range x.Params {
			if i < len(ft.Params) && p.Type != nil {
				c.unifyType(ft.Params[i], p.Type, sub)
			}
		}
	}
}

// openLocal reports whether a later use can still give the local decl a part
// of its type.
func (c *checker) openLocal(decl *ast.Var) bool {
	return c.litLocalOf[decl] != nil || c.litCompositeOf[decl] != nil || c.litNestedOf[decl] != nil || c.openEnumLocals[decl] != nil
}
