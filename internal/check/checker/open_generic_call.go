package checker

import (
	"maps"
	"slices"

	"github.com/jakechampion/lang/internal/syntax/ast"
)

// An open generic call is the value of a `let` with no type, such as
// `let m = ordmap.new();`, whose call leaves type parameters unbound. The
// local is an open local, and its first use at a known type gives the call
// its type arguments (#14377).
type openCall struct {
	call *ast.Call
	fn   *ast.FuncDecl
	ft   *ast.FuncType
	sub  map[string]ast.Type
	held []heldArg
	// stores holds the open calls that assignments give the local. Each one
	// settles to the type of the local.
	stores []*openCall
	// chain holds the methods of a chain on the call, as in
	// `text("b").wide()`. A settled type is the type of the chain.
	chain []*ast.FuncType
}

// A heldArg is an open call in argument i of an open call. It settles when
// that call binds the type parameters of its parameter i.
type heldArg struct {
	i  int
	oc *openCall
}

// openGenericResult gives the result of call with each unbound type
// parameter left open: the bare enum of the unit variants that bound it in
// opened, or else unbound. It is false when every parameter is bound.
func (c *checker) openGenericResult(call *ast.Call, fn *ast.FuncDecl, ft *ast.FuncType, sub, opened map[string]ast.Type, held []heldArg) (ast.Type, bool) {
	// A call whose argument failed has no type, so its local reads as failed.
	if c.anyFailed(call.Args) {
		return nil, false
	}
	open := map[string]ast.Type{}
	for k, v := range sub {
		open[k] = v
	}
	missing := false
	for _, tp := range fn.TypeParams {
		if _, ok := sub[tp]; !ok {
			open[tp] = ast.UnboundType{OfCall: true}
			if bare, ok := opened[tp]; ok {
				open[tp] = bare
			}
			missing = true
		}
	}
	if !missing {
		return nil, false
	}
	result := substituteType(ft.Result, open)
	if containsParamType(result) {
		return nil, false
	}
	oc := &openCall{call: call, fn: fn, ft: ft, sub: sub, held: held}
	if _, joined := c.joinCalls[call]; joined {
		c.joinCalls[call] = oc
	} else if _, isArg := c.argCalls[call]; isArg {
		c.argCalls[call] = oc
	} else {
		c.pendingOpenCall = oc
	}
	return result, true
}

// mayStayOpen reports a call that can leave type parameters open: the value
// of a `let` with no type, a value of a join, or an argument that is held.
func (c *checker) mayStayOpen(call *ast.Call) bool {
	_, joined := c.joinCalls[call]
	_, held := c.argCalls[call]
	return c.openCallLet == call || joined || held
}

// unbindOpenVariantParams leaves unbound each type parameter that only unit
// variants of a generic enum bind, such as the T of `id(No)`, and gives the
// bare enum each one had. The variant names no type arguments, so only the
// expected type of the call, or a use of the local it initialises, can give
// them (#14410). An open local receiver binds nothing, so openRecv leaves
// the receiver out (#20475).
func (c *checker) unbindOpenVariantParams(call *ast.Call, ft *ast.FuncType, fn *ast.FuncDecl, sub map[string]ast.Type, written map[string]bool, openRecv bool) map[string]ast.Type {
	var opened map[string]ast.Type
	for _, tp := range fn.TypeParams {
		et, ok := sub[tp].(ast.EnumType)
		if !ok || len(et.Args) > 0 || written[tp] {
			continue
		}
		open := false
		for i, p := range ft.Params {
			if openRecv && i == 0 {
				continue
			}
			if pt, ok := p.(ast.ParamType); ok && pt.Name == tp && i < len(call.Args) {
				if !c.openVariant(call.Args[i]) {
					open = false
					break
				}
				open = true
			} else if typeMentionsParam(p, tp) {
				open = false
				break
			}
		}
		if open {
			if opened == nil {
				opened = map[string]ast.Type{}
			}
			opened[tp] = et
			delete(sub, tp)
		}
	}
	return opened
}

// unitVariantOfGenericEnum is openVariant for an identifier that is not
// checked yet. A local, a function or a constant of the same name comes first.
func (c *checker) unitVariantOfGenericEnum(id *ast.Ident, s *scope) bool {
	if id.EnumName != "" || id.Local {
		return c.openVariant(id)
	}
	if id.Builtin {
		return false
	}
	if _, ok := s.lookup(id.Name); ok {
		return false
	}
	for _, ent := range c.captureChain {
		if ent.scope == nil {
			continue
		}
		if _, ok := ent.scope.lookup(id.Name); ok {
			return false
		}
	}
	if _, ok := c.info.GenericFuncs[id.Name]; ok {
		return false
	}
	if _, ok := c.visibleFuncSig(id.Name); ok {
		return false
	}
	if _, ok := c.consts[id.Name]; ok {
		return false
	}
	vr, ok, _ := c.resolveVariant(id.Name, "")
	ed := c.info.Enums[vr.enumName]
	return ok && len(vr.payloads) == 0 && ed != nil && len(ed.TypeParams) > 0
}

// openVariant reports a unit variant of a generic enum, such as `No`.
func (c *checker) openVariant(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	if !ok || id.Local || id.EnumName == "" {
		return false
	}
	ed := c.info.Enums[id.EnumName]
	return ed != nil && len(ed.TypeParams) > 0
}

// checkOpenedArgs checks each unit variant argument that unbindOpenVariantParams
// left open at the type that the expected type of the call then gave its
// parameter, such as `string` for `let z: string = id(None);`.
func (c *checker) checkOpenedArgs(call *ast.Call, ft *ast.FuncType, fn *ast.FuncDecl, sub, opened map[string]ast.Type, recvIsArg0 bool) {
	for _, tp := range fn.TypeParams {
		bare, isOpened := opened[tp]
		want, bound := sub[tp]
		if !isOpened || !bound {
			continue
		}
		for i, p := range ft.Params {
			if pt, ok := p.(ast.ParamType); ok && pt.Name == tp && i < len(call.Args) && !c.argOK(&call.Args[i], want, bare, false) {
				c.errArgMismatch(call, i, recvIsArg0, want, bare)
			}
		}
	}
}

// unifyOutsideHints binds sub from the expected type of a held call, less
// each binding that names a type parameter out of scope. That name is the
// hint of the outer call, which can still bind it, so it binds nothing.
func (c *checker) unifyOutsideHints(pattern, expected ast.Type, sub map[string]ast.Type) {
	inScope := c.typeParamsInScope()
	got := map[string]ast.Type{}
	c.unifyType(pattern, expected, got)
	for tp, bound := range got {
		if _, done := sub[tp]; done {
			continue
		}
		if _, hint := paramTypeNotIn(bound, inScope); !hint {
			sub[tp] = bound
		}
	}
}

// errUninferredParams reports the type parameters of fn that sub leaves
// unbound. A bound with no impl for its type argument is the report in their
// place: the impl is what binds a parameter that the bound names.
func (c *checker) errUninferredParams(call *ast.Call, fn *ast.FuncDecl, sub map[string]ast.Type) {
	if c.anyFailed(call.Args) {
		return
	}
	unmet := false
	for _, tp := range fn.TypeParams {
		arg, ok := sub[tp]
		if !ok {
			continue
		}
		switch arg.(type) {
		case ast.ParamType, ast.DynTraitType:
			continue
		}
		for _, trait := range fn.Bounds[tp] {
			if !c.implements(arg, trait) {
				c.errUnimplementedBound(call.P, fn, tp, arg, trait)
				unmet = true
			}
		}
	}
	if unmet {
		return
	}
	display, spelling := callSiteName(fn)
	for _, tp := range fn.TypeParams {
		if _, ok := sub[tp]; !ok {
			c.errfCode(call.P, "E040", "could not infer type parameter %s for %s — supply it explicitly at the call site (e.g. %s[i32](...)) or annotate the binding", tp, display, spelling)
		}
	}
}

// beginOpenGenericCall ties the open call of decl's value to decl. The
// call is root, the root of the chain of methods chain.
func (c *checker) beginOpenGenericCall(decl *ast.Var, root *ast.Call, chain []*ast.FuncType) {
	oc := c.pendingOpenCall
	c.pendingOpenCall = nil
	if oc == nil || oc.call != root {
		return
	}
	oc.chain = chain
	if c.openEnumLocals[decl] == nil {
		oc.errUnbound(c)
		return
	}
	if c.openGenericCalls == nil {
		c.openGenericCalls = map[*ast.Var]*openCall{}
	}
	c.openGenericCalls[decl] = oc
}

// openCallTarget gives the open call local that the open target of a store
// names, or nil.
func (c *checker) openCallTarget(target ast.Expr, open bool, s *scope) *ast.Var {
	id, ok := target.(*ast.Ident)
	if !open || !ok {
		return nil
	}
	decl := s.lookupVarDecl(id.Name)
	if decl == nil || c.openGenericCalls[decl] == nil {
		return nil
	}
	return decl
}

// holdStoredOpenCall ties an open call that a store gives to the open call
// local decl to the open call of decl, as for the same call in a `let`. The
// call is root, the root of the chain of methods chain.
func (c *checker) holdStoredOpenCall(decl *ast.Var, root *ast.Call, chain []*ast.FuncType) {
	oc := c.pendingOpenCall
	c.pendingOpenCall = nil
	if oc == nil || oc.call != root {
		return
	}
	oc.chain = chain
	if own := c.openGenericCalls[decl]; own != nil {
		own.stores = append(own.stores, oc)
	} else if c.holdsOpenEnum(decl.Type) {
		oc.errUnbound(c)
	} else {
		oc.settle(c, decl.Type)
	}
}

// readsLitLocal reports a value that reads a local of untyped literals. Such
// a local does not give an open call local its type.
func (c *checker) readsLitLocal(e ast.Expr) bool {
	found := false
	ast.Walk(e, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.Lambda, *ast.FuncDecl:
			return false
		case *ast.Ident:
			if c.litIdents[x] != nil || c.litFloatIdents[x] != nil {
				found = true
			} else if decl := c.litCompositeReads[x]; decl != nil && (c.litCompositeOf[decl] != nil || c.litNestedOf[decl] != nil) {
				found = true
			}
		}
		return !found
	})
	return found
}

// settleOpenCall gives the open call of decl the type arguments that the
// settled type of decl implies.
func (c *checker) settleOpenCall(decl *ast.Var, filled ast.Type) {
	oc := c.openGenericCalls[decl]
	if oc == nil {
		return
	}
	delete(c.openGenericCalls, decl)
	oc.settle(c, filled)
}

// settle gives the open call the type arguments that the type filled of its
// result implies. It is false when filled leaves one open.
func (oc *openCall) settle(c *checker, filled ast.Type) bool {
	for _, st := range oc.stores {
		st.settle(c, filled)
	}
	filled = chainReceiver(oc.chain, filled)
	tpSet := make(map[string]bool, len(oc.fn.TypeParams))
	sub := make(map[string]ast.Type, len(oc.sub))
	for _, tp := range oc.fn.TypeParams {
		if _, ok := oc.sub[tp]; !ok {
			tpSet[tp] = true
		}
	}
	for k, v := range oc.sub {
		sub[k] = v
	}
	bindOpenParams(oc.ft.Result, filled, tpSet, sub)
	args := make([]ast.Type, len(oc.fn.TypeParams))
	for i, tp := range oc.fn.TypeParams {
		v, ok := sub[tp]
		if !ok {
			if len(oc.held) > 0 {
				oc.errUnbound(c)
			} else {
				c.errUninferredParams(oc.call, oc.fn, sub)
			}
			return false
		}
		args[i] = v
	}
	c.checkTypeArgBounds(oc.fn, args, sub, tpSet, oc.call.P)
	oc.call.TypeArgs = args
	if len(oc.chain) > 0 {
		// The methods of the chain took no type arguments from the open
		// receiver. The next check gives them.
		c.info.recheckOpenLocals = true
	}
	c.followLitArgs(oc.call, oc.fn, false, sub)
	for _, h := range oc.held {
		h.oc.settle(c, substituteType(oc.ft.Params[h.i], sub))
	}
	resolveCallHints(oc.call.Args, sub)
	resolveOuterParams(oc.call.Args, sub, c.typeParamsInScope())
	return true
}

// finishOpenGenericCalls ends a function body: an open call that no use gave
// its type arguments is the E040 it would have been at the call.
func (c *checker) finishOpenGenericCalls() {
	for _, oc := range c.openGenericCalls {
		oc.errUnbound(c)
	}
	c.openGenericCalls = nil
	c.typedJoinLocals = nil
}

// errUnbound reports the open call. An open call held in an argument has
// the report in its place: the innermost open call has the E040.
func (oc *openCall) errUnbound(c *checker) {
	for _, st := range oc.stores {
		st.errUnbound(c)
	}
	if len(oc.held) > 0 {
		for _, h := range oc.held {
			h.oc.errUnbound(c)
		}
		return
	}
	if c.holdsOpenCall(oc.call) {
		c.errInnermostOpenCall(oc.call, c.typeParamsInScope())
		return
	}
	c.errUninferredParams(oc.call, oc.fn, oc.sub)
}

// holdsOpenCall reports a generic call in the arguments of call that leaves
// a type parameter open. That innermost open call has the E040 (#20368).
func (c *checker) holdsOpenCall(call *ast.Call) bool {
	inScope := c.typeParamsInScope()
	found := false
	ast.Walk(call, func(n ast.Node) bool {
		if x, ok := n.(*ast.Call); ok && x != call && c.genericCallOf(x) != nil && c.openTypeArg(x, inScope) >= 0 {
			found = true
		}
		_, nested := n.(*ast.FuncDecl)
		return !found && !nested
	})
	return found
}

// namesOpenCallResult reports a diagnostic argument that is a type with a
// part that a generic call left open.
func namesOpenCallResult(args []any) bool {
	for _, a := range args {
		if t, ok := a.(ast.Type); ok && holdsOpenCallResult(t) {
			return true
		}
	}
	return false
}

func holdsOpenCallResult(t ast.Type) bool {
	switch x := t.(type) {
	case ast.UnboundType:
		return x.OfCall
	case ast.ArrayType:
		return holdsOpenCallResult(x.Elem)
	case ast.SliceType:
		return holdsOpenCallResult(x.Elem)
	case ast.TupleType:
		return slices.ContainsFunc(x.Elems, holdsOpenCallResult)
	case ast.EnumType:
		return slices.ContainsFunc(x.Args, holdsOpenCallResult)
	case ast.StructType:
		return slices.ContainsFunc(x.Args, holdsOpenCallResult)
	case *ast.FuncType:
		return x != nil && (slices.ContainsFunc(x.Params, holdsOpenCallResult) || holdsOpenCallResult(x.Result))
	}
	return false
}

// settleOpenCallByMethod gives an open generic-call local the type
// arguments that a method call on it binds, such as `m.insert(1, 2)` for
// `insert(k: K, v: V)` on `OrdMap[K, V]`.
func (c *checker) settleOpenCallByMethod(call *ast.Call, fa *ast.FieldAccess, s *scope) {
	id, ok := fa.Target.(*ast.Ident)
	if !ok {
		return
	}
	decl := s.lookupVarDecl(id.Name)
	if decl == nil || c.openGenericCalls[decl] == nil {
		return
	}
	name, have, ok := nominalParts(decl.Type)
	if !ok {
		return
	}
	ft := c.info.FuncSigs[c.info.Methods[name+"."+fa.Field]]
	if ft == nil || len(ft.Params) != len(call.Args)+1 {
		return
	}
	recvName, recvArgs, ok := nominalParts(ft.Params[0])
	if !ok || recvName != name || len(recvArgs) != len(have) {
		return
	}
	tpSet := map[string]bool{}
	for _, a := range recvArgs {
		if p, ok := a.(ast.ParamType); ok {
			tpSet[p.Name] = true
		}
	}
	sub := map[string]ast.Type{}
	for i, a := range call.Args {
		if t := settledLiteralType(c.checkExpr(a, s)); t != nil {
			bindOpenParams(ft.Params[i+1], t, tpSet, sub)
		}
	}
	args := make([]ast.Type, len(have))
	for i, a := range have {
		if _, open := a.(ast.UnboundType); !open {
			args[i] = a
			continue
		}
		p, ok := recvArgs[i].(ast.ParamType)
		if !ok {
			return
		}
		v, ok := sub[p.Name]
		if !ok {
			return
		}
		args[i] = v
	}
	if _, isEnum := decl.Type.(ast.EnumType); isEnum {
		c.settleOpenEnumLocal(decl, ast.EnumType{Name: name, Args: args})
		return
	}
	c.settleOpenEnumLocal(decl, ast.StructType{Name: name, Args: args})
}

// nominalParts is the name and type arguments of a struct or enum type.
func nominalParts(t ast.Type) (string, []ast.Type, bool) {
	switch n := t.(type) {
	case ast.StructType:
		return n.Name, n.Args, true
	case ast.EnumType:
		return n.Name, n.Args, true
	}
	return "", nil, false
}

// bindOpenParams binds each type parameter in tpSet that pattern names to the
// part of got at the same place. The first binding of a parameter holds.
func bindOpenParams(pattern, got ast.Type, tpSet map[string]bool, sub map[string]ast.Type) {
	switch p := pattern.(type) {
	case ast.ParamType:
		if _, done := sub[p.Name]; tpSet[p.Name] && !done && got != nil {
			sub[p.Name] = got
		}
	case ast.StructType:
		if g, ok := got.(ast.StructType); ok && g.Name == p.Name && len(g.Args) == len(p.Args) {
			for i := range p.Args {
				bindOpenParams(p.Args[i], g.Args[i], tpSet, sub)
			}
		}
	case ast.EnumType:
		if g, ok := got.(ast.EnumType); ok && g.Name == p.Name && len(g.Args) == len(p.Args) {
			for i := range p.Args {
				bindOpenParams(p.Args[i], g.Args[i], tpSet, sub)
			}
		}
	case ast.ArrayType:
		if g, ok := got.(ast.ArrayType); ok {
			bindOpenParams(p.Elem, g.Elem, tpSet, sub)
		}
	case ast.TupleType:
		if g, ok := got.(ast.TupleType); ok && len(g.Elems) == len(p.Elems) {
			for i := range p.Elems {
				bindOpenParams(p.Elems[i], g.Elems[i], tpSet, sub)
			}
		}
	case *ast.FuncType:
		if g, ok := got.(*ast.FuncType); ok && len(g.Params) == len(p.Params) {
			for i := range p.Params {
				bindOpenParams(p.Params[i], g.Params[i], tpSet, sub)
			}
			bindOpenParams(p.Result, g.Result, tpSet, sub)
		}
	}
}

// receiverExpected gives the type that a call in receiver position must
// have: the result type of the method binds the type parameters of its
// receiver from expected. Where expected does not bind them all, the
// arguments of the method bind them. It is nil when they do not all bind.
func (c *checker) receiverExpected(call *ast.Call, fa *ast.FieldAccess, expected ast.Type, s *scope) ast.Type {
	lit, isMap := fa.Target.(*ast.MapLit)
	if _, ok := fa.Target.(*ast.Call); !ok && (!isMap || len(lit.Entries) == 0) {
		return nil
	}
	open := c.callNominal(fa.Target, true, s)
	name := c.callNominal(fa.Target, false, s)
	if name == "" {
		name = c.chainNominal(fa.Target, s)
	}
	if name == "" {
		name, _, _ = nominalParts(expected)
	}
	ft := c.info.FuncSigs[c.info.Methods[name+"."+fa.Field]]
	if name == "" || ft == nil || len(ft.Params) != len(call.Args)+1 {
		return nil
	}
	recvName, recvArgs, ok := nominalParts(ft.Params[0])
	if !ok || recvName != name {
		return nil
	}
	tpSet := map[string]bool{}
	for _, a := range recvArgs {
		if p, ok := a.(ast.ParamType); ok {
			tpSet[p.Name] = true
		}
	}
	if len(tpSet) == 0 {
		return nil
	}
	sub := map[string]ast.Type{}
	bindOpenParams(ft.Result, expected, tpSet, sub)
	if isMap && len(sub) > 0 {
		c.bindMapEntry(lit, recvArgs, sub, s)
	}
	if len(sub) == len(tpSet) {
		want := substituteType(ft.Params[0], sub)
		if _, escaped := paramTypeNotIn(want, c.typeParamsInScope()); !escaped {
			return want
		}
	}
	if open == "" {
		return nil
	}
	fromArgs := map[string]ast.Type{}
	for i, a := range call.Args {
		if !typeMentionsAny(ft.Params[i+1], tpSet) {
			continue
		}
		if t := settledLiteralType(c.checkExpr(a, s)); t != nil && !containsParamType(t) {
			bindOpenParams(ft.Params[i+1], t, tpSet, fromArgs)
		}
	}
	if len(fromArgs) == len(tpSet) {
		return substituteType(ft.Params[0], fromArgs)
	}
	if len(sub) == len(tpSet) {
		return substituteType(ft.Params[0], sub)
	}
	return nil
}

// chainNominal names the struct or enum that a method call e gives, when the
// chain of its receivers starts at a variant, a struct literal or a local. It
// is "" for each other expression.
func (c *checker) chainNominal(e ast.Expr, s *scope) string {
	call, ok := e.(*ast.Call)
	if !ok {
		return ""
	}
	fa, ok := call.Callee.(*ast.FieldAccess)
	if !ok {
		return ""
	}
	owner := c.chainNominal(fa.Target, s)
	if owner == "" {
		owner = c.chainStart(fa.Target, s)
	}
	ft := c.info.FuncSigs[c.info.Methods[owner+"."+fa.Field]]
	if owner == "" || ft == nil {
		return ""
	}
	name, _, _ := nominalParts(ft.Result)
	return name
}

func (c *checker) chainStart(e ast.Expr, s *scope) string {
	switch x := e.(type) {
	case *ast.Ident:
		t, _ := c.identValueBinding(x.Name, s)
		name, _, _ := nominalParts(t)
		return name
	case *ast.StructLit:
		if x.EnumName != "" {
			return x.EnumName
		}
		return x.TypeName
	case *ast.Call:
		id, ok := x.Callee.(*ast.Ident)
		if !ok || id.EnumName == "" && c.isUserFuncOrLocal(id.Name, s) {
			return ""
		}
		vr, _, _ := c.resolveVariant(id.Name, id.EnumName)
		return vr.enumName
	}
	return ""
}

// bindMapEntry gives each type parameter that sub does not bind the type of
// the key or the value of the first entry of lit. The receiver type of a map
// method has the arguments params.
func (c *checker) bindMapEntry(lit *ast.MapLit, params []ast.Type, sub map[string]ast.Type, s *scope) {
	entry := []ast.Expr{lit.Entries[0].Key, lit.Entries[0].Value}
	for i, a := range params {
		p, ok := a.(ast.ParamType)
		if !ok || i >= len(entry) || sub[p.Name] != nil {
			continue
		}
		if t := settledLiteralType(c.checkExpr(entry[i], s)); t != nil && !containsParamType(t) {
			sub[p.Name] = t
		}
	}
}

// callNominal names the struct or enum that a generic call gives, directly
// or through the receivers of a chain of method calls. A map literal can
// start such a chain. With open, the call
// must leave a type parameter that no argument binds. It is "" for each
// other expression.
func (c *checker) callNominal(e ast.Expr, open bool, s *scope) string {
	if _, ok := e.(*ast.MapLit); ok && !open {
		return "Map"
	}
	call, ok := e.(*ast.Call)
	if !ok {
		return ""
	}
	if fa, ok := call.Callee.(*ast.FieldAccess); ok {
		name := c.callNominal(fa.Target, open, s)
		if name == "" {
			return ""
		}
		ft := c.info.FuncSigs[c.info.Methods[name+"."+fa.Field]]
		if ft == nil {
			return ""
		}
		result, _, _ := nominalParts(ft.Result)
		return result
	}
	id, ok := call.Callee.(*ast.Ident)
	if !ok || id.Local || len(call.TypeArgs) > 0 {
		return ""
	}
	fn, ok := c.info.GenericFuncs[id.Name]
	if !ok {
		return ""
	}
	name, args, _ := nominalParts(fn.ReturnType)
	for _, a := range args {
		if p, ok := a.(ast.ParamType); ok && (!open || !c.argumentBinds(call, fn, p.Name, s)) {
			return name
		}
	}
	return ""
}

// leavesTypeParamOpen reports a call of a generic function that its own
// arguments cannot settle: a type parameter that no bound names and no
// argument binds. A method call on such a call, as in `of2([]).all()`, leaves
// the parameter open too.
func (c *checker) leavesTypeParamOpen(call *ast.Call, s *scope) bool {
	if fa, isMethod := call.Callee.(*ast.FieldAccess); isMethod {
		if recv, isCall := fa.Target.(*ast.Call); isCall && c.leavesTypeParamOpen(recv, s) {
			return true
		}
		return c.methodLeavesParamOpen(call, fa, s)
	}
	id, ok := call.Callee.(*ast.Ident)
	if !ok || len(call.TypeArgs) > 0 {
		return false
	}
	fn := c.info.GenericFuncs[id.Name]
	if fn == nil {
		return false
	}
	for _, tp := range fn.TypeParams {
		if !boundsMention(fn, tp) && !c.argumentBinds(call, fn, tp, s) {
			return true
		}
	}
	return false
}

// methodLeavesParamOpen reports a call of a method whose result names a type
// parameter of the method that no argument binds, as in `s.parse()`. It reads
// the type of the receiver only when the methods of that name differ in this.
func (c *checker) methodLeavesParamOpen(call *ast.Call, fa *ast.FieldAccess, s *scope) bool {
	if len(call.TypeArgs) > 0 {
		return false
	}
	open := map[string]bool{}
	total := 0
	for _, fn := range c.methodDecls[fa.Field] {
		if len(fn.Params) != len(call.Args)+1 {
			continue
		}
		total++
		if c.ownParamOpen(call, fn, s) {
			open[fn.MethodRecv] = true
		}
	}
	if len(open) == 0 || len(open) == total {
		return len(open) > 0
	}
	recv, ok := receiverNamespace(c.checkExpr(fa.Target, s))
	return ok && open[recv]
}

// ownParamOpen reports a type parameter of the method fn that its result names
// and that neither the receiver nor an argument of call binds.
func (c *checker) ownParamOpen(call *ast.Call, fn *ast.FuncDecl, s *scope) bool {
	for _, tp := range fn.TypeParams {
		if typeMentionsParam(fn.Params[0].Type, tp) || !typeMentionsParam(fn.ReturnType, tp) || boundsMention(fn, tp) {
			continue
		}
		bound := false
		for i, arg := range call.Args {
			if typeMentionsParam(fn.Params[i+1].Type, tp) && c.bindsTypeParam(arg, s) {
				bound = true
				break
			}
		}
		if !bound {
			return true
		}
	}
	return false
}

// mayLeaveTypeParamOpen is leavesTypeParamOpen, and it is also true for a
// method call with no type arguments. The method is not known before the check
// of its receiver. The elements settle a step on a literal array.
func (c *checker) mayLeaveTypeParamOpen(call *ast.Call, s *scope) bool {
	if _, isMethod := call.Callee.(*ast.FieldAccess); isMethod {
		return len(call.TypeArgs) == 0 && !litArrayRooted(call) && !c.litStepOnLocal(call, s)
	}
	return c.leavesTypeParamOpen(call, s)
}

// givesOpenCall reports that e is a call that leaves a type parameter open,
// or an array, a tuple, a value block or a sign that gives such a call as a
// value. It is true for each operand of `?`, which can be a method call.
func (c *checker) givesOpenCall(e ast.Expr, s *scope) bool {
	switch n := e.(type) {
	case *ast.Call:
		return c.leavesTypeParamOpen(n, s)
	case *ast.TryOp:
		return true
	case *ast.Unary:
		if call, ok := n.Operand.(*ast.Call); ok {
			return c.mayLeaveTypeParamOpen(call, s)
		}
		return c.givesOpenCall(n.Operand, s)
	case *ast.IfExpr:
		return c.givesOpenCall(n.Then, s) || c.givesOpenCall(n.Else, s)
	case *ast.MatchExpr:
		return slices.ContainsFunc(n.Arms, func(arm *ast.MatchExprArm) bool { return c.givesOpenCall(arm.Body, s) })
	case *ast.BlockExpr:
		return n.Tail != nil && c.givesOpenCall(n.Tail, s)
	case *ast.ArrayLit:
		return slices.ContainsFunc(n.Elems, func(el ast.Expr) bool { return c.givesOpenCall(el, s) })
	case *ast.TupleLit:
		return slices.ContainsFunc(n.Elems, func(el ast.Expr) bool { return c.givesOpenCall(el, s) })
	}
	return false
}

// openPartsHint is the expected type of the tuple literal e for a parameter
// of type pt that names an open type parameter. Only a part that gives an
// open call, and whose type is complete, has a type. It is nil when no part
// has one.
func (c *checker) openPartsHint(e ast.Expr, pt ast.TupleType, s *scope) ast.Type {
	lit, ok := e.(*ast.TupleLit)
	if !ok || len(lit.Elems) != len(pt.Elems) {
		return nil
	}
	parts := make([]ast.Type, len(pt.Elems))
	found := false
	inScope := c.typeParamsInScope()
	for i, el := range lit.Elems {
		if _, open := paramTypeNotIn(pt.Elems[i], inScope); !open && c.givesOpenCall(el, s) {
			parts[i] = pt.Elems[i]
			found = true
		}
	}
	if !found {
		return nil
	}
	return ast.TupleType{Elems: parts}
}

// argumentBinds reports an argument of call whose parameter type names tp
// and that has a type to bind it. A unit variant such as `None` has none.
func (c *checker) argumentBinds(call *ast.Call, fn *ast.FuncDecl, tp string, s *scope) bool {
	for i, p := range fn.Params {
		if i >= len(call.Args) || !typeMentionsParam(p.Type, tp) {
			continue
		}
		if c.bindsTypeParam(call.Args[i], s) {
			return true
		}
	}
	return false
}

// bindsTypeParam reports a value that has a type to bind a type parameter. A
// call that leaves a type parameter open binds nothing, nor does a unit variant
// such as `None`. An array literal binds nothing when no element does.
func (c *checker) bindsTypeParam(e ast.Expr, s *scope) bool {
	switch a := e.(type) {
	case *ast.ArrayLit:
		return slices.ContainsFunc(a.Elems, func(el ast.Expr) bool { return c.bindsTypeParam(el, s) })
	case *ast.Call:
		return !c.leavesTypeParamOpen(a, s) && c.callNominal(a, true, s) == ""
	case *ast.Ident:
		return !c.unitVariantOfGenericEnum(a, s)
	}
	return true
}

// boundsMention reports a bound of fn whose type arguments name tp.
func boundsMention(fn *ast.FuncDecl, tp string) bool {
	for _, bounds := range fn.BoundArgs {
		for _, args := range bounds {
			for _, a := range args {
				if typeMentionsParam(a, tp) {
					return true
				}
			}
		}
	}
	return false
}

func typeMentionsAny(t ast.Type, tpSet map[string]bool) bool {
	for tp := range tpSet {
		if typeMentionsParam(t, tp) {
			return true
		}
	}
	return false
}

// errOpenTypeArgs reports an outermost generic call of body whose type
// arguments still name a type parameter that the function does not declare.
// Monomorph gives an inner call the type arguments of the call around it, so
// only the outermost call of a chain must settle. When it does not, as in
// `row([leaf()])`, nothing gave the chain a type. The E040 goes to the
// innermost open call, where the self-hosted checker reports it.
func (c *checker) errOpenTypeArgs(body *ast.Block) {
	inScope := c.typeParamsInScope()
	var visit func(n ast.Node) bool
	visit = func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncDecl:
			return false
		case *ast.Call:
			if c.genericCallOf(x) == nil {
				return true
			}
			if c.openTypeArg(x, inScope) >= 0 {
				c.errInnermostOpenCall(x, inScope)
			}
			return false
		}
		return true
	}
	ast.Walk(body, visit)
}

// genericCallOf gives the generic function that call names, or nil.
func (c *checker) genericCallOf(call *ast.Call) *ast.FuncDecl {
	id, ok := call.Callee.(*ast.Ident)
	if !ok {
		return nil
	}
	fn := c.info.GenericFuncs[id.Name]
	if fn == nil || len(fn.TypeParams) != len(call.TypeArgs) {
		return nil
	}
	return fn
}

// openTypeArg gives the index of the first type argument of call that names
// a type parameter outside inScope, or -1. A built-in method has no instance,
// so its type arguments can stay open.
func (c *checker) openTypeArg(call *ast.Call, inScope map[string]bool) int {
	if fn := c.genericCallOf(call); fn != nil && fn.Body == nil {
		return -1
	}
	for k, arg := range call.TypeArgs {
		if _, open := paramTypeNotIn(arg, inScope); open {
			return k
		}
	}
	return -1
}

func (c *checker) errInnermostOpenCall(call *ast.Call, inScope map[string]bool) {
	inner := call
	ast.Walk(call, func(n ast.Node) bool {
		if x, ok := n.(*ast.Call); ok && x != call && c.genericCallOf(x) != nil && c.openTypeArg(x, inScope) >= 0 {
			inner = x
		}
		_, nested := n.(*ast.FuncDecl)
		return !nested
	})
	if c.failedExprs[inner] || c.anyFailed(inner.Args) || c.typedJoinCalls[inner] {
		return
	}
	fn := c.genericCallOf(inner)
	display, spelling := callSiteName(fn)
	c.errfCode(inner.P, "E040", "could not infer type parameter %s for %s — supply it explicitly at the call site (e.g. %s[i32](...)) or annotate the binding", fn.TypeParams[c.openTypeArg(inner, inScope)], display, spelling)
}

// argHint gives the expected type for an argument of a call to fn from its
// parameter type pt. A type parameter of fn that sub leaves unbound gets a
// name that no source type parameter can have when the call site has a type
// parameter of the same name. The argument then cannot bind it to the
// caller's parameter.
func (c *checker) argHint(pt ast.Type, fn *ast.FuncDecl, sub map[string]ast.Type) ast.Type {
	if fn == nil || len(fn.TypeParams) == 0 {
		if sub == nil {
			return pt
		}
		return substituteType(pt, sub)
	}
	inScope := c.typeParamsInScope()
	hint := sub
	cloned := false
	for _, tp := range fn.TypeParams {
		if _, bound := sub[tp]; bound || !inScope[tp] {
			continue
		}
		if !cloned {
			hint = maps.Clone(sub)
			if hint == nil {
				hint = map[string]ast.Type{}
			}
			cloned = true
		}
		hint[tp] = ast.ParamType{Name: unboundHintName(tp)}
	}
	if hint == nil {
		return pt
	}
	return substituteType(pt, hint)
}

// hintNames gives the name that the hint of an argument uses for each type
// parameter of fn that hintSub leaves unbound.
func (c *checker) hintNames(fn *ast.FuncDecl, hintSub map[string]ast.Type) map[string]string {
	inScope := c.typeParamsInScope()
	names := map[string]string{}
	for _, tp := range fn.TypeParams {
		if _, bound := hintSub[tp]; bound {
			continue
		}
		names[tp] = tp
		if inScope[tp] {
			names[tp] = unboundHintName(tp)
		}
	}
	return names
}

// dropHintBindings removes each binding of sub that names a type parameter
// of fn through its hint. An open call in the argument gave the hint back,
// so the binding binds nothing. Each parameter it removes goes in open. An
// array with no element type binds nothing too.
func dropHintBindings(fn *ast.FuncDecl, hints map[string]string, sub map[string]ast.Type, open map[string]bool) {
	for _, tp := range fn.TypeParams {
		bound, ok := sub[tp]
		if !ok {
			continue
		}
		if holdsOpenArrayPart(bound) {
			delete(sub, tp)
			continue
		}
		for _, name := range hints {
			if typeMentionsParam(bound, name) {
				delete(sub, tp)
				open[tp] = true
				break
			}
		}
	}
}

func unboundHintName(param string) string {
	return param + "'"
}

// A named generic function can receive its expected signature before a later
// argument binds the callee's parameters. Resolve the temporary names left in
// that function value so its instantiation survives monomorphization.
func resolveFuncValueHints(args []ast.Expr, sub map[string]ast.Type) {
	var bindings map[string]ast.Type
	for _, arg := range args {
		id, ok := arg.(*ast.Ident)
		if !ok {
			continue
		}
		for i, typ := range id.TypeArgs {
			if !containsParamType(typ) {
				continue
			}
			if bindings == nil {
				bindings = make(map[string]ast.Type, len(sub))
				for name, bound := range sub {
					bindings[unboundHintName(name)] = bound
				}
			}
			id.TypeArgs[i] = substituteType(typ, bindings)
		}
	}
}

// resolveOuterParams gives each generic call nested in args the types that
// sub binds in place of the type parameters of the outer call, as
// monomorphization does. Such a call took them from the hint of an argument.
// A second check of the body reads them. inScope holds the type parameters
// of the caller, which keep their names.
func resolveOuterParams(args []ast.Expr, sub map[string]ast.Type, inScope map[string]bool) {
	outer := make(map[string]ast.Type, len(sub))
	for name, bound := range sub {
		if !inScope[name] {
			outer[name] = bound
		}
	}
	for _, arg := range args {
		ast.Walk(arg, func(n ast.Node) bool {
			if call, ok := n.(*ast.Call); ok {
				for i, typ := range call.TypeArgs {
					call.TypeArgs[i] = substituteType(typ, outer)
				}
			}
			_, nested := n.(*ast.FuncDecl)
			return !nested
		})
	}
}

// resolveCallHints gives each generic call nested in args the types that sub
// binds in place of the hint names of an in-scope type parameter. Such a call
// took its type arguments from the hint of an argument of the outer call.
func resolveCallHints(args []ast.Expr, sub map[string]ast.Type) {
	bindings := make(map[string]ast.Type, len(sub))
	for name, bound := range sub {
		bindings[unboundHintName(name)] = bound
	}
	for _, arg := range args {
		ast.Walk(arg, func(n ast.Node) bool {
			if call, ok := n.(*ast.Call); ok {
				for i, typ := range call.TypeArgs {
					if containsParamType(typ) {
						call.TypeArgs[i] = substituteType(typ, bindings)
					}
				}
			}
			_, nested := n.(*ast.FuncDecl)
			return !nested
		})
	}
}

// joinTail gives the value of e, a value of a join: the tail of a block.
func joinTail(e ast.Expr) ast.Expr {
	for {
		b, ok := e.(*ast.BlockExpr)
		if !ok || b.Tail == nil {
			return e
		}
		e = b.Tail
	}
}

// An openValues holds the values of a join that leave type parameters open:
// the calls, the open call locals that no let or typed parameter defers, and
// the open call locals that a let defers.
type openValues struct {
	calls  []*ast.Call
	locals []*ast.Var
	held   []*ast.Var
}

// An openChain is a chain of method calls on a generic call, such as
// `text("b").wide()`. Each method keeps the type parameters of its receiver
// in its result, and no argument binds them. So the chain leaves open what
// the call at its root leaves open. fts holds the methods, outermost first.
type openChain struct {
	root *ast.Call
	fts  []*ast.FuncType
}

// openChainOf gives the open chain that call is. It is false when call is
// not a method call on a generic call, or when a method of it does not keep
// the type parameters of its receiver.
func (c *checker) openChainOf(call *ast.Call, s *scope) (openChain, bool) {
	var ch openChain
	for {
		fa, isMethod := call.Callee.(*ast.FieldAccess)
		if !isMethod {
			ch.root = call
			return ch, len(ch.fts) > 0
		}
		recv, ok := fa.Target.(*ast.Call)
		if !ok {
			return ch, false
		}
		name := c.callNominal(recv, false, s)
		ft := c.info.FuncSigs[c.info.Methods[name+"."+fa.Field]]
		if name == "" || ft == nil || len(ft.Params) != len(call.Args)+1 || !c.keepsReceiverParams(ft, call.Args, s) {
			return ch, false
		}
		ch.fts = append(ch.fts, ft)
		call = recv
	}
}

// keepsReceiverParams reports a method ft whose result names each type
// parameter of its receiver, and whose arguments args bind none of them.
func (c *checker) keepsReceiverParams(ft *ast.FuncType, args []ast.Expr, s *scope) bool {
	_, recvArgs, ok := nominalParts(ft.Params[0])
	if !ok || len(recvArgs) == 0 {
		return false
	}
	tpSet := map[string]bool{}
	for _, a := range recvArgs {
		p, ok := a.(ast.ParamType)
		if !ok || !typeMentionsParam(ft.Result, p.Name) {
			return false
		}
		tpSet[p.Name] = true
	}
	for i, a := range args {
		if typeMentionsAny(ft.Params[i+1], tpSet) && c.bindsTypeParam(a, s) {
			return false
		}
	}
	return true
}

// chainReceiver gives the type of the root receiver of a chain of the
// methods fts whose result has the type filled. It is nil when filled does
// not give each type parameter of a receiver.
func chainReceiver(fts []*ast.FuncType, filled ast.Type) ast.Type {
	for _, ft := range fts {
		_, recvArgs, _ := nominalParts(ft.Params[0])
		tpSet := map[string]bool{}
		for _, a := range recvArgs {
			tpSet[a.(ast.ParamType).Name] = true
		}
		sub := map[string]ast.Type{}
		bindOpenParams(ft.Result, filled, tpSet, sub)
		if len(sub) != len(tpSet) {
			return nil
		}
		filled = substituteType(ft.Params[0], sub)
	}
	return filled
}

// openValueCall gives the call that leaves type parameters open in the value
// e: e itself, or the root of an open chain. A named chain acts as the same
// chain in place (#20368).
func (c *checker) openValueCall(e ast.Expr, s *scope) (*ast.Call, []*ast.FuncType) {
	call, ok := e.(*ast.Call)
	if !ok {
		return nil, nil
	}
	if ch, ok := c.openChainOf(call, s); ok {
		return ch.root, ch.fts
	}
	return call, nil
}

// openJoin finds the open values of a join, such as an array literal or an
// if. Each call that is a value can leave type parameters open, and so can a
// method chain on such a call. A typed value beside an open value settles it
// (#20351).
func (c *checker) openJoin(values []ast.Expr, s *scope) openValues {
	var open openValues
	for _, v := range values {
		switch x := joinTail(v).(type) {
		case *ast.Call:
			if c.joinCalls == nil {
				c.joinCalls = map[*ast.Call]*openCall{}
			}
			root, chain := c.openValueCall(x, s)
			if chain != nil {
				if c.joinChains == nil {
					c.joinChains = map[*ast.Call]openChain{}
				}
				c.joinChains[x] = openChain{root: root, fts: chain}
			}
			c.joinCalls[root] = nil
			open.calls = append(open.calls, x)
		case *ast.Ident:
			if decl := s.lookupVarDecl(x.Name); decl != nil && c.openGenericCalls[decl] != nil {
				if c.joinLocals == nil {
					c.joinLocals = map[*ast.Ident]bool{}
				}
				c.joinLocals[x] = true
				if c.letJoins[x] {
					open.held = append(open.held, decl)
				} else {
					open.locals = append(open.locals, decl)
				}
			}
		}
	}
	return open
}

// joinRoot gives the call that leaves type parameters open in call, a value
// of a join: the root of its open chain, or call itself.
func (c *checker) joinRoot(call *ast.Call) *ast.Call {
	if ch, ok := c.joinChains[call]; ok {
		return ch.root
	}
	return call
}

// defaultJoinedFloatParts gives each float part of the let n its default when
// no use fixes it, if the value of n joins an open call local beside a typed
// value. That default settles the local through the type of n.
func (c *checker) defaultJoinedFloatParts(n *ast.Var, s *scope) {
	joined := false
	ast.Walk(n.Init, func(x ast.Node) bool {
		if id, ok := x.(*ast.Ident); ok && c.letJoins[id] && c.typedJoinLocals[s.lookupVarDecl(id.Name)] {
			joined = true
		}
		return !joined
	})
	if !joined {
		return
	}
	for _, ll := range slices.Concat(c.litNestedOf[n], c.litCompositeOf[n]) {
		if ll.float && !ll.fixed {
			ll.onFloatFix = append(ll.onFloatFix, func(ast.FloatType) {})
		}
	}
}

// joinExpects reports an expected type that a join takes as its type: one
// that names no type parameter of the call that the join is an argument of.
func (c *checker) joinExpects(want ast.Type) bool {
	if want == nil {
		return false
	}
	_, open := paramTypeNotIn(want, c.typeParamsInScope())
	return !open
}

// settleJoin gives each open value of a join the type result of the join. It
// does this when a value of the join has its own type. Otherwise each open
// value has its E040. It is false when a value stays open.
func (c *checker) settleJoin(open openValues, values []ast.Expr, result ast.Type) bool {
	if len(open.calls) == 0 && len(open.locals) == 0 && len(open.held) == 0 {
		return true
	}
	typed := result != nil && !holdsOpenCallResult(result) && slices.ContainsFunc(values, c.typedJoinValue)
	for _, v := range values {
		if id, ok := joinTail(v).(*ast.Ident); ok {
			delete(c.joinLocals, id)
		}
	}
	if typed {
		for _, decl := range slices.Concat(open.locals, open.held) {
			if c.typedJoinLocals == nil {
				c.typedJoinLocals = map[*ast.Var]bool{}
			}
			c.typedJoinLocals[decl] = true
		}
	}
	settled := true
	for _, call := range open.calls {
		root := c.joinRoot(call)
		chain := c.joinChains[call].fts
		delete(c.joinChains, call)
		oc := c.joinCalls[root]
		delete(c.joinCalls, root)
		if oc == nil {
			continue
		}
		oc.chain = chain
		if !typed {
			oc.errUnbound(c)
			settled = false
		} else if !oc.settle(c, result) {
			settled = false
		}
	}
	for _, decl := range open.locals {
		if c.openGenericCalls[decl] != nil && !typed {
			c.endOpenCallLocal(decl)
			settled = false
		}
	}
	return settled
}

// typedBesideOpen reports a join of the type result with an open value and
// a value that has a type of its own, not a literal. types holds the type of
// each value. A type is open when it names a type parameter of a call around
// the join. The typed value settles the open values when result is not open.
func (c *checker) typedBesideOpen(values []ast.Expr, types []ast.Type, result ast.Type) bool {
	inScope := c.typeParamsInScope()
	if _, names := paramTypeNotIn(result, inScope); result == nil || names || holdsOpenCallResult(result) {
		return false
	}
	open, typed := false, false
	for i, v := range values {
		_, names := paramTypeNotIn(types[i], inScope)
		switch {
		case types[i] == nil:
		case holdsOpenCallResult(types[i]) || names:
			open = true
		case c.typedJoinValue(v):
			typed = true
		}
	}
	return open && typed
}

// markTypedJoinCalls records each generic call of the open values of a
// join that a typed value settles. errInnermostOpenCall gives them no E040.
func (c *checker) markTypedJoinCalls(open openValues) {
	if c.typedJoinCalls == nil {
		c.typedJoinCalls = map[*ast.Call]bool{}
	}
	for _, call := range open.calls {
		ast.Walk(call, func(n ast.Node) bool {
			if x, ok := n.(*ast.Call); ok {
				c.typedJoinCalls[x] = true
			}
			return true
		})
	}
}

// endOpenCallLocal gives the open call of decl its E040 now. Outside a let,
// the default of a literal settles a join. But a literal does not settle a
// type parameter, as for the call written in place.
func (c *checker) endOpenCallLocal(decl *ast.Var) {
	oc := c.openGenericCalls[decl]
	delete(c.openGenericCalls, decl)
	delete(c.openEnumLocals, decl)
	oc.errUnbound(c)
}

// typedJoinValue reports a value of a join that has a type of its own. Only
// such a value settles an open value beside it. It is not an
// untypedNumberValue, not an array literal with no typed element, and not a
// call or a local that left type parameters open.
func (c *checker) typedJoinValue(v ast.Expr) bool {
	switch tail := joinTail(v).(type) {
	case *ast.ArrayLit:
		return slices.ContainsFunc(tail.Elems, c.typedJoinValue)
	case *ast.Call:
		if c.joinCalls[c.joinRoot(tail)] != nil {
			return false
		}
	case *ast.Ident:
		if c.joinLocals[tail] {
			return false
		}
	}
	return !c.untypedNumberValue(joinTail(v))
}

// untypedNumberValue reports a value with a number part that no type fixes:
// a literal tree, or a tuple, array, variant or struct literal that holds one
// at a type parameter of its type, as Some(1) (#20659).
func (c *checker) untypedNumberValue(e ast.Expr) bool {
	if unsettledNumericShape(e) || c.openLiteralTree(e) || c.openCompositeRead(e) {
		return true
	}
	if parts := c.litReadParts(e); len(parts) > 0 {
		return !slices.ContainsFunc(parts, func(p ast.Expr) bool { return !c.untypedNumberValue(p) })
	}
	switch x := e.(type) {
	case *ast.TupleLit:
		return slices.ContainsFunc(x.Elems, c.untypedNumberValue)
	case *ast.ArrayLit:
		return len(x.Elems) > 0 && !slices.ContainsFunc(x.Elems, func(el ast.Expr) bool { return !c.untypedNumberValue(el) })
	case *ast.Call:
		if x.IsVariantCall {
			return c.untypedVariantCall(x)
		}
	case *ast.StructLit:
		return c.untypedStructLit(x)
	}
	return false
}

// untypedVariantCall reports a variant constructor call with an
// untypedNumberValue payload at a type parameter of the enum.
func (c *checker) untypedVariantCall(call *ast.Call) bool {
	id, ok := call.Callee.(*ast.Ident)
	if !ok {
		return false
	}
	vr, ok, _ := c.resolveVariant(id.Name, id.EnumName)
	if !ok {
		return false
	}
	for i, a := range call.Args {
		if i < len(vr.payloads) && containsParamType(vr.payloads[i]) && c.untypedNumberValue(a) {
			return true
		}
	}
	return false
}

// untypedStructLit reports a struct literal with an untypedNumberValue field
// at a type parameter of the struct.
func (c *checker) untypedStructLit(sl *ast.StructLit) bool {
	sd, ok := c.info.Structs[sl.TypeName]
	if !ok || sl.TypeArgsWritten || len(sd.TypeParams) == 0 {
		return false
	}
	for _, f := range sl.Fields {
		if ft := structFieldDeclType(sd, f.Name); ft != nil && containsParamType(ft) && c.untypedNumberValue(f.Value) {
			return true
		}
	}
	return false
}

// isArrayOrView tells whether an array literal can fill a place of type t.
func isArrayOrView(t ast.Type) bool {
	switch t.(type) {
	case ast.ArrayType, ast.SliceType:
		return true
	}
	return false
}

// closedHere tells whether t names no type parameter other than those of the
// function that holds the call.
func (c *checker) closedHere(t ast.Type) bool {
	_, open := paramTypeNotIn(t, c.typeParamsInScope())
	return !open
}
