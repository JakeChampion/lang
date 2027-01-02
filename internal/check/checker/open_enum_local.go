package checker

import (
	"cmp"
	"slices"

	"github.com/jakechampion/lang/internal/syntax/ast"
)

// An open local is an unannotated local whose type holds a generic enum
// with no type arguments, such as `let e = Empty;`, or a map with no type
// arguments, such as `let m = Map { };`. Its first use at a known type fills the arguments in.

func (c *checker) holdsOpenEnum(t ast.Type) bool {
	switch x := t.(type) {
	case ast.UnboundType:
		return true
	case ast.EnumType:
		if len(x.Args) == 0 {
			ed := c.info.Enums[x.Name]
			return ed != nil && len(ed.TypeParams) > 0
		}
		for _, a := range x.Args {
			if _, open := a.(ast.UnboundType); open || c.holdsOpenEnum(a) {
				return true
			}
		}
	case ast.StructType:
		if len(x.Args) == 0 {
			return x.Name == "Map"
		}
		for _, a := range x.Args {
			if _, open := a.(ast.UnboundType); open || c.holdsOpenEnum(a) {
				return true
			}
		}
	case ast.ArrayType:
		return c.holdsOpenEnum(x.Elem)
	case ast.TupleType:
		for _, el := range x.Elems {
			if c.holdsOpenEnum(el) {
				return true
			}
		}
	}
	return false
}

// fillOpenEnums gives each open enum in t the arguments that hint has at
// the same place. It reports false when the two types do not have the same
// shape.
func (c *checker) fillOpenEnums(t, hint ast.Type) (ast.Type, bool) {
	switch x := t.(type) {
	case ast.UnboundType:
		return hint, hint != nil && !c.holdsOpenEnum(hint)
	case ast.EnumType:
		h, ok := hint.(ast.EnumType)
		if !ok || h.Name != x.Name {
			return t, false
		}
		if !c.holdsOpenPart(t) {
			return t, true
		}
		if len(x.Args) == 0 {
			return h, len(h.Args) > 0 && !c.holdsOpenEnum(h)
		}
		if len(h.Args) != len(x.Args) {
			return t, false
		}
		args := make([]ast.Type, len(x.Args))
		for i, a := range x.Args {
			if _, open := a.(ast.UnboundType); open {
				args[i] = h.Args[i]
				continue
			}
			filled, ok := c.fillOpenEnums(a, h.Args[i])
			if !ok {
				return t, false
			}
			args[i] = filled
		}
		return ast.EnumType{Name: x.Name, Args: args}, true
	case ast.StructType:
		h, ok := hint.(ast.StructType)
		if !ok || h.Name != x.Name {
			return t, false
		}
		if !c.holdsOpenPart(t) {
			return t, true
		}
		if len(x.Args) == 0 {
			return h, len(h.Args) > 0 && !c.holdsOpenEnum(h)
		}
		if len(h.Args) != len(x.Args) {
			return t, false
		}
		args := make([]ast.Type, len(x.Args))
		for i, a := range x.Args {
			if _, open := a.(ast.UnboundType); open {
				args[i] = h.Args[i]
				continue
			}
			filled, ok := c.fillOpenEnums(a, h.Args[i])
			if !ok {
				return t, false
			}
			args[i] = filled
		}
		return ast.StructType{Name: x.Name, Args: args}, true
	case ast.ArrayType:
		h, ok := hint.(ast.ArrayType)
		if !ok {
			return t, false
		}
		if x.Elem == nil {
			return h, !c.holdsOpenPart(h)
		}
		elem, ok := c.fillOpenEnums(x.Elem, h.Elem)
		return ast.ArrayType{Elem: elem}, ok
	case ast.TupleType:
		h, ok := hint.(ast.TupleType)
		if !ok || len(h.Elems) != len(x.Elems) {
			return t, false
		}
		elems := make([]ast.Type, len(x.Elems))
		for i, el := range x.Elems {
			filled, ok := c.fillOpenEnums(el, h.Elems[i])
			if !ok {
				return t, false
			}
			elems[i] = filled
		}
		return ast.TupleType{Elems: elems}, true
	}
	return t, true
}

// fillGivenParts is fillOpenEnums, where an open part of t that hint gives
// no type, such as the bare `Option` of `None`, stays open.
func (c *checker) fillGivenParts(t, hint ast.Type) (ast.Type, bool) {
	if !c.holdsOpenEnum(t) {
		return c.fillOpenEnums(t, hint)
	}
	if hint == nil {
		return t, true
	}
	switch x := t.(type) {
	case ast.UnboundType:
		if c.holdsOpenEnum(hint) {
			return t, true
		}
		return hint, true
	case ast.EnumType:
		h, ok := hint.(ast.EnumType)
		if !ok || h.Name != x.Name {
			return t, false
		}
		if len(x.Args) == 0 {
			if len(h.Args) == 0 || !slices.ContainsFunc(h.Args, func(a ast.Type) bool { return !c.holdsOpenEnum(a) }) {
				return t, true
			}
			x.Args = slices.Repeat([]ast.Type{ast.UnboundType{}}, len(h.Args))
		}
		args, ok := c.fillGivenArgs(x.Args, h.Args)
		return ast.EnumType{Name: x.Name, Args: args}, ok
	case ast.StructType:
		h, ok := hint.(ast.StructType)
		if !ok || h.Name != x.Name {
			return t, false
		}
		if len(x.Args) == 0 {
			return c.fillOpenEnums(t, hint)
		}
		args, ok := c.fillGivenArgs(x.Args, h.Args)
		return ast.StructType{Name: x.Name, Args: args}, ok
	case ast.ArrayType:
		h, ok := hint.(ast.ArrayType)
		if !ok {
			return t, false
		}
		elem, ok := c.fillGivenParts(x.Elem, h.Elem)
		return ast.ArrayType{Elem: elem}, ok
	case ast.TupleType:
		h, ok := hint.(ast.TupleType)
		if !ok {
			return t, false
		}
		elems, ok := c.fillGivenArgs(x.Elems, h.Elems)
		return ast.TupleType{Elems: elems}, ok
	}
	return c.fillOpenEnums(t, hint)
}

func (c *checker) fillGivenArgs(ts, hints []ast.Type) ([]ast.Type, bool) {
	if len(ts) != len(hints) {
		return ts, false
	}
	out := make([]ast.Type, len(ts))
	for i := range ts {
		filled, ok := c.fillGivenParts(ts[i], hints[i])
		if !ok {
			return ts, false
		}
		out[i] = filled
	}
	return out, true
}

func (c *checker) beginOpenEnumLocal(decl *ast.Var, s *scope) {
	if !c.holdsOpenEnum(decl.Type) || !holdsUnboundEnumArg(decl.Type) && !bareMap(decl.Type) && !c.openValue(decl.Init, s) {
		return
	}
	if c.openEnumLocals == nil {
		c.openEnumLocals = map[*ast.Var]*scope{}
	}
	if c.litCompositeReads == nil {
		c.litCompositeReads = map[*ast.Ident]*ast.Var{}
	}
	c.openEnumLocals[decl] = s
}

// settleOpenEnumLocal fills the open local decl from hint.
func (c *checker) settleOpenEnumLocal(decl *ast.Var, hint ast.Type) {
	s := c.openEnumLocals[decl]
	if s == nil {
		return
	}
	// The default of a literal beside the local is no use. The E040 of an
	// open call stays.
	if c.litDefaulting && c.openGenericCalls[decl] != nil && !c.typedJoinLocals[decl] {
		return
	}
	filled, ok := c.fillGivenParts(decl.Type, hint)
	if !ok || c.namesForeignParam(filled) {
		return
	}
	if c.holdsOpenEnum(filled) {
		// The parts that hint gives keep their types. The other parts stay open.
		decl.Type = filled
		c.info.VarTypes[decl] = filled
		s.set(decl.Name, filled)
		c.settleNumeric(decl.Init, filled)
		c.retargetOpenReceivers(decl)
		return
	}
	delete(c.openEnumLocals, decl)
	if c.openPassedOver[decl] || c.openUsePassedOver {
		c.info.recheckOpenLocals = true
	}
	decl.Type = filled
	c.info.VarTypes[decl] = filled
	s.set(decl.Name, filled)
	c.settleOpenCall(decl, filled)
	c.settleNumeric(decl.Init, filled)
	c.stampStructTypeArgs(decl.Init, filled)
	c.refineCallTypeArgsFromDest(decl.Init, filled)
	for _, jp := range c.openJoinParts[decl] {
		c.fixJoinedPart(jp, typeAt(filled, jp.rest))
	}
	delete(c.openJoinParts, decl)
	c.retargetOpenReceivers(decl)
	delete(c.openRecvCalls, decl)
}

// followOpenReceiver keeps the method call on the open local that recv
// reads, so that the call takes the parts that a later use gives the local.
func (c *checker) followOpenReceiver(call *ast.Call, recv ast.Expr) {
	id, ok := recv.(*ast.Ident)
	if !ok {
		return
	}
	decl := c.litCompositeReads[id]
	if c.openEnumLocals[decl] == nil {
		return
	}
	if c.openRecvCalls == nil {
		c.openRecvCalls = map[*ast.Var][]*ast.Call{}
	}
	c.openRecvCalls[decl] = append(c.openRecvCalls[decl], call)
}

func (c *checker) retargetOpenReceivers(decl *ast.Var) {
	for _, call := range c.openRecvCalls[decl] {
		switch t := decl.Type.(type) {
		case ast.StructType:
			c.retargetReceiver(call, t, t.Args)
		case ast.EnumType:
			c.retargetReceiver(call, t, t.Args)
		}
	}
}

// markLetJoins marks each local that the value of a `let` places in a join:
// an array, an append or a with call on one, a tuple or a branch. Such a
// local and the untyped literals beside it take one type. The type of the let
// or a later use decides it.
func (c *checker) markLetJoins(e ast.Expr) {
	switch x := e.(type) {
	case *ast.Ident:
		if c.letJoins == nil {
			c.letJoins = map[*ast.Ident]bool{}
		}
		c.letJoins[x] = true
	case *ast.ArrayLit:
		for _, el := range x.Elems {
			c.markLetJoins(el)
		}
	case *ast.TupleLit:
		for _, el := range x.Elems {
			c.markLetJoins(el)
		}
	case *ast.Call:
		if litArrayRooted(x) {
			fa := x.Callee.(*ast.FieldAccess)
			c.markLetJoins(fa.Target)
			c.markLetJoins(x.Args[litArrayStepArg(x, fa)])
		}
	case *ast.IfExpr, *ast.MatchExpr, *ast.BlockExpr:
		for _, leaf := range valueLeaves(e) {
			if leaf != e {
				c.markLetJoins(leaf)
			}
		}
	}
}

// markReadJoins is markLetJoins for the array or tuple literal e that a read
// takes a part of. The place of the read decides the type of the join. A local
// that holds an open generic call does not take its type from such a read.
func (c *checker) markReadJoins(e ast.Expr, s *scope) {
	switch e.(type) {
	case *ast.ArrayLit, *ast.TupleLit:
	default:
		return
	}
	calls := false
	ast.Walk(e, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && c.openGenericCalls[s.lookupVarDecl(id.Name)] != nil {
			calls = true
		}
		return !calls
	})
	if !calls {
		c.markLetJoins(e)
	}
}

// markReadCallArgs is markLetJoins for the arguments of the call that a read
// such as `two(t, [5000000000])[0]` takes a part of. The type of the let gives
// the call its type arguments.
func (c *checker) markReadCallArgs(e ast.Expr) {
	read := false
	for {
		switch x := e.(type) {
		case *ast.Index:
			e, read = x.Array, true
			continue
		case *ast.FieldAccess:
			e, read = x.Target, true
			continue
		case *ast.Call:
			if read && !litArrayRooted(x) {
				for _, a := range x.Args {
					c.markLetJoins(a)
				}
			}
		}
		return
	}
}

// settledLiteralParts is t with each untyped literal part at its default type.
func settledLiteralParts(t ast.Type) ast.Type {
	switch x := t.(type) {
	case ast.TupleType:
		elems := make([]ast.Type, len(x.Elems))
		for i, el := range x.Elems {
			elems[i] = settledLiteralParts(el)
		}
		return ast.TupleType{Elems: elems}
	case ast.ArrayType:
		return ast.ArrayType{Elem: settledLiteralParts(x.Elem)}
	case ast.EnumType:
		return ast.EnumType{Name: x.Name, Args: settledLiteralArgs(x.Args)}
	case ast.StructType:
		return ast.StructType{Name: x.Name, Args: settledLiteralArgs(x.Args)}
	}
	return settledLiteralType(t)
}

func settledLiteralArgs(args []ast.Type) []ast.Type {
	if args == nil {
		return nil
	}
	out := make([]ast.Type, len(args))
	for i, a := range args {
		out[i] = settledLiteralParts(a)
	}
	return out
}

// An openJoinPart is a literal part of a composite local that a value joins
// with an open local, such as the 2 of `[o, Opt.Some(2)]`. The part is at
// rest inside the type of the open local.
type openJoinPart struct {
	ll   *litLocal
	rest []int
	pos  ast.Position
}

// joinOpenPart links the literal part ll with the open local that id reads,
// so that the first use of either one decides both.
func (c *checker) joinOpenPart(ll *litLocal, id *ast.Ident, rest []int, pos ast.Position) {
	decl := c.litCompositeReads[id]
	if decl == nil || c.openEnumLocals[decl] == nil {
		return
	}
	if c.openJoinParts == nil {
		c.openJoinParts = map[*ast.Var][]openJoinPart{}
	}
	c.openJoinParts[decl] = append(c.openJoinParts[decl], openJoinPart{ll: ll, rest: slices.Clone(rest), pos: pos})
}

func (c *checker) fixJoinedPart(jp openJoinPart, t ast.Type) {
	switch w := t.(type) {
	case ast.NumberType:
		if !jp.ll.float && !w.Polymorphic {
			c.fixLitLocal(jp.ll, w, jp.pos)
		}
	case ast.FloatType:
		if jp.ll.float && !w.Polymorphic {
			c.fixLitFloat(jp.ll, w)
		}
	}
}

// An openLit is a struct literal stored to an open local, with the type
// arguments that its fields give. An open one is an UnboundType.
type openLit struct {
	lit  *ast.StructLit
	args []ast.Type
}

// holdStoredOpenLit passes over the store of the struct literal sl of type st
// to the open local decl. The program is checked again when a use gives decl
// its type. The literal has its E040 when no use gives it.
func (c *checker) holdStoredOpenLit(decl *ast.Var, sl *ast.StructLit, st ast.StructType) {
	if c.openStoredLits == nil {
		c.openStoredLits = map[*ast.Var][]openLit{}
	}
	c.openStoredLits[decl] = append(c.openStoredLits[decl], openLit{lit: sl, args: st.Args})
	if c.openPassedOver == nil {
		c.openPassedOver = map[*ast.Var]bool{}
	}
	c.openPassedOver[decl] = true
}

// errOpenStructLit reports each type argument of a struct literal local that
// only open unit variants name, such as the T of `let w = W { o: Opt.None };`.
// It is true when it reports one.
func (c *checker) errOpenStructLit(decl *ast.Var) bool {
	sl, ok := decl.Init.(*ast.StructLit)
	st, typed := decl.Type.(ast.StructType)
	before := len(c.errors)
	if ok && typed {
		c.errOpenLit(sl, st.Args)
	}
	return len(c.errors) > before
}

// errOpenLit reports at the innermost struct literal that leaves a type
// argument open.
func (c *checker) errOpenLit(sl *ast.StructLit, args []ast.Type) {
	sd := c.info.Structs[sl.TypeName]
	if sd == nil || len(args) != len(sd.TypeParams) {
		return
	}
	others := map[string]bool{}
	for i, a := range args {
		if _, open := a.(ast.UnboundType); !open {
			continue
		}
		tp := sd.TypeParams[i]
		for _, p := range sd.TypeParams {
			others[p] = p != tp
		}
		inner := false
		for _, f := range sl.Fields {
			lit, nested := f.Value.(*ast.StructLit)
			if !nested || !slices.ContainsFunc(lit.TypeArgs, isUnbound) {
				continue
			}
			if _, names := paramTypeNotIn(fieldType(sd, f.Name), others); names {
				c.errOpenLit(lit, lit.TypeArgs)
				inner = true
			}
		}
		if !inner {
			c.errE040StructUninferred(sl.P, tp, sd.Name)
		}
	}
}

func fieldType(sd *ast.StructDecl, name string) ast.Type {
	for _, f := range sd.Fields {
		if f.Name == name {
			return f.Type
		}
	}
	return nil
}

func isUnbound(t ast.Type) bool {
	_, open := t.(ast.UnboundType)
	return open
}

func emptyMapLit(e ast.Expr) bool {
	ml, ok := e.(*ast.MapLit)
	return ok && len(ml.Entries) == 0
}

func bareMap(t ast.Type) bool {
	st, ok := t.(ast.StructType)
	return ok && st.Name == "Map" && len(st.Args) == 0
}

func typedMap(t ast.Type) bool {
	st, ok := t.(ast.StructType)
	return ok && st.Name == "Map" && len(st.Args) == 2
}

func (c *checker) errMapNeedsType(decl *ast.Var) {
	c.errfCode(decl.P, "E020", "map %q needs a type annotation: no use gives the types of its keys and values", decl.Name)
}

// finishOpenEnumLocals ends a function body: a map that no use gave a type
// is an error at its `let`, and so is a struct literal that no use gave a
// type argument.
func (c *checker) finishOpenEnumLocals() {
	var open []*ast.Var
	for decl := range c.openEnumLocals {
		open = append(open, decl)
	}
	slices.SortFunc(open, func(a, b *ast.Var) int {
		return cmp.Or(cmp.Compare(a.P.Line, b.P.Line), cmp.Compare(a.P.Col, b.P.Col))
	})
	for _, decl := range open {
		if bareMap(decl.Type) {
			c.errMapNeedsType(decl)
		}
		// The E040 of the struct literal or of the call is the report of a
		// store that fits.
		lit := c.errOpenStructLit(decl) || c.openGenericCalls[decl] != nil
		for _, st := range c.openStores[decl] {
			if !lit || !st.fits {
				c.errfCode(st.pos, "E003", "%s", st.msg)
			}
		}
		if !lit {
			for _, errCall := range c.openReceiverCalls[decl] {
				errCall()
			}
		}
		for _, ol := range c.openStoredLits[decl] {
			c.errOpenLit(ol.lit, ol.args)
		}
	}
	c.finishOpenGenericCalls()
	c.openEnumLocals = nil
	c.openPassedOver = nil
	c.openReceiverCalls = nil
	c.openStoredLits = nil
	c.openJoinParts = nil
	c.openRecvCalls = nil
	c.openStores = nil
	c.openBinders = nil
	c.openBinderReads = nil
	c.openUsePassedOver = false
}

// isOpenLocal is true when target names a local whose type no use has given
// yet. Its type lt is then no destination for a store.
func (c *checker) isOpenLocal(target ast.Expr, lt ast.Type, s *scope) bool {
	id, ok := target.(*ast.Ident)
	if !ok || !c.holdsOpenEnum(lt) {
		return false
	}
	decl := s.lookupVarDecl(id.Name)
	return decl != nil && c.openEnumLocals[decl] != nil
}

// An openStore is a store to an open local whose value does not fit the open
// type. A later use can give the local a type that the value fits. fits is
// true when a type that a use could give the local fits the value.
type openStore struct {
	pos  ast.Position
	msg  string
	fits bool
}

// passOverOpenStore passes over a store of a value of type rt to an open
// local, so that a later use can give the local its type. The program is then
// checked again with that type. The error msg stays when no use gives the
// type.
func (c *checker) passOverOpenStore(target ast.Expr, lt, rt ast.Type, pos ast.Position, msg string, s *scope) bool {
	if !c.isOpenLocal(target, lt, s) {
		return false
	}
	decl := s.lookupVarDecl(target.(*ast.Ident).Name)
	if c.openStores == nil {
		c.openStores = map[*ast.Var][]openStore{}
	}
	_, fits := c.fillOpenEnums(lt, rt)
	c.openStores[decl] = append(c.openStores[decl], openStore{pos: pos, msg: msg, fits: fits})
	c.passOverOpenLocal(decl)
	return true
}

// typesOpenParts reports a stored value of type rt with no open part that
// gives each open part of the open local type lt a type with no untyped
// literal. A literal part of the local, such as the 2 of
// `Pair { a: None, b: 2 }`, stays a literal.
func (c *checker) typesOpenParts(lt, rt ast.Type) bool {
	return rt != nil && !c.holdsOpenEnum(rt) && !c.literalAtOpenPart(lt, rt)
}

// settleTypedStoreParts gives the open local decl of the bare enum type lt
// each typed part of the stored value of type rt, such as the i64 of
// `o = Two.Has(Some(n), 3)` with `n: i64`. A literal part waits for a later
// use, which checks the store again.
func (c *checker) settleTypedStoreParts(decl *ast.Var, lt, rt ast.Type) {
	et, ok := lt.(ast.EnumType)
	r, rok := rt.(ast.EnumType)
	if !ok || len(et.Args) > 0 || !rok || r.Name != et.Name {
		return
	}
	args := make([]ast.Type, len(r.Args))
	for i, a := range r.Args {
		args[i] = ast.UnboundType{}
		if !holdsPolymorphicNumeric(a) && !c.holdsOpenEnum(a) {
			args[i] = a
		}
	}
	c.settleOpenEnumLocal(decl, ast.EnumType{Name: r.Name, Args: args})
}

func (c *checker) literalAtOpenPart(lt, rt ast.Type) bool {
	if !c.holdsOpenEnum(lt) {
		return false
	}
	switch x := lt.(type) {
	case ast.ArrayType:
		if r, ok := rt.(ast.ArrayType); ok {
			return c.literalAtOpenPart(x.Elem, r.Elem)
		}
	case ast.TupleType:
		if r, ok := rt.(ast.TupleType); ok && len(r.Elems) == len(x.Elems) {
			for i := range x.Elems {
				if c.literalAtOpenPart(x.Elems[i], r.Elems[i]) {
					return true
				}
			}
			return false
		}
	}
	name, args, _ := nominalParts(lt)
	rname, rargs, _ := nominalParts(rt)
	if len(args) > 0 && rname == name && len(rargs) == len(args) {
		for i := range args {
			if c.literalAtOpenPart(args[i], rargs[i]) {
				return true
			}
		}
		return false
	}
	return holdsPolymorphicNumeric(rt)
}

// namesForeignParam is true when t names a type parameter that the function
// being checked does not declare, such as the K of a Map method.
func (c *checker) namesForeignParam(t ast.Type) bool {
	own := map[string]bool{}
	foreign := false
	var walk func(t ast.Type)
	collect := false
	walk = func(t ast.Type) {
		switch x := t.(type) {
		case ast.ParamType:
			if collect {
				own[x.Name] = true
			} else {
				foreign = foreign || !own[x.Name]
			}
		case ast.EnumType:
			for _, a := range x.Args {
				walk(a)
			}
		case ast.StructType:
			for _, a := range x.Args {
				walk(a)
			}
		case ast.ArrayType:
			walk(x.Elem)
		case ast.TupleType:
			for _, el := range x.Elems {
				walk(el)
			}
		}
	}
	if c.current != nil {
		for _, tp := range c.current.TypeParams {
			own[tp] = true
		}
		if c.current.Receiver != nil {
			collect = true
			walk(c.current.Receiver.Type)
			collect = false
		}
	}
	walk(t)
	return foreign
}

// quietOpenReceiver passes over a use of an open local that no use has given
// a type yet: the use adds no error, and a later use can still give the
// type. The program is then checked again with that type.
func (c *checker) quietOpenReceiver(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	if !ok {
		return false
	}
	decl := c.litCompositeReads[id]
	if c.openEnumLocals[decl] == nil || !bareMap(decl.Type) && c.openGenericCalls[decl] == nil {
		return false
	}
	c.passOverOpenLocal(decl)
	return true
}

// passOverOpenLocal marks a use of the open local decl that its type can
// still change. The use that settles decl checks the program again.
func (c *checker) passOverOpenLocal(decl *ast.Var) {
	if c.openPassedOver == nil {
		c.openPassedOver = map[*ast.Var]bool{}
	}
	c.openPassedOver[decl] = true
}

// openValue is false when the source text gives the type of e: a declared
// local, a literal with written type arguments or the result of a function
// that is not generic. An argument does not change such a type. A composite is
// open when a part of it is.
func (c *checker) openValue(e ast.Expr, s *scope) bool {
	switch x := e.(type) {
	case *ast.Ident:
		_, bound := s.lookup(x.Name)
		return !bound || c.openEnumReceiver(x)
	case *ast.FieldAccess:
		return c.openValue(x.Target, s)
	case *ast.Index:
		return c.openValue(x.Array, s)
	case *ast.StructLit:
		parts := make([]ast.Expr, len(x.Fields))
		for i, f := range x.Fields {
			parts[i] = f.Value
		}
		return !x.TypeArgsWritten && c.anyOpenValue(parts, s)
	case *ast.TupleLit:
		return c.anyOpenValue(x.Elems, s)
	case *ast.ArrayLit:
		return c.anyOpenValue(x.Elems, s)
	case *ast.Call:
		id, named := x.Callee.(*ast.Ident)
		if x.TypeArgsWritten {
			return false
		}
		if named && !isCellNew(x) && c.info.GenericFuncs[id.Name] == nil {
			if sig := c.info.FuncSigs[id.Name]; sig != nil && !containsParamType(sig.Result) {
				return false
			}
		}
		return !named || c.anyOpenValue(x.Args, s)
	case *ast.NumberLit, *ast.FloatLit, *ast.StringLit, *ast.BoolLit:
		return false
	}
	return true
}

func (c *checker) anyOpenValue(es []ast.Expr, s *scope) bool {
	return len(es) == 0 || slices.ContainsFunc(es, func(e ast.Expr) bool { return c.openValue(e, s) })
}

// openEnumReceiver is true when recv reads an open enum local.
func (c *checker) openEnumReceiver(recv ast.Expr) bool {
	id, ok := recv.(*ast.Ident)
	return ok && c.openEnumLocals[c.litCompositeReads[id]] != nil
}

// settleOpenOperand gives the open local that e reads the number type t of
// the other operand or of the destination, such as `i64` for `d + x` with
// `x: i64`. It is true when it settles the local.
func (c *checker) settleOpenOperand(e ast.Expr, t ast.Type) bool {
	if !c.openEnumReceiver(e) || isPolymorphicNumeric(t) || !isInteger(t) && !isFloat(t) {
		return false
	}
	decl := c.litCompositeReads[e.(*ast.Ident)]
	c.settleOpenEnumLocal(decl, t)
	return c.openEnumLocals[decl] == nil
}

// settleOpenLeaves gives the number type t of a destination to each open
// local that the arithmetic e reads, such as `d` in `-d` or `d * 2.0`.
func (c *checker) settleOpenLeaves(e ast.Expr, t ast.Type) {
	switch x := e.(type) {
	case *ast.Ident:
		c.settleOpenOperand(x, t)
	case *ast.Unary:
		if x.Op == "-" || x.Op == "+" {
			c.settleOpenLeaves(x.Operand, t)
		}
	case *ast.Binary:
		switch x.Op {
		case "+", "-", "*", "/", "%", "&", "|", "^":
			if !x.IsStringConcat {
				c.settleOpenLeaves(x.Left, t)
				c.settleOpenLeaves(x.Right, t)
			}
		}
	}
}

// operandsShareType is true for an operator whose two operands have one type.
func operandsShareType(op string) bool {
	switch op {
	case "+", "-", "*", "/", "%", "&", "|", "^", "==", "!=", "<", "<=", ">", ">=":
		return true
	}
	return false
}

// unifyOpenParts is unifyType for the type of an open local, such as the
// `Box[_]` of `let b = Box { v: None };`. An open part binds nothing, so the
// other arguments of a call that reads the local can bind it. The open part
// of a generic call result binds, and that call has the report.
func (c *checker) unifyOpenParts(expected, actual ast.Type, sub map[string]ast.Type) bool {
	if u, open := actual.(ast.UnboundType); open && !u.OfCall {
		return true
	}
	en, eArgs, eok := nominalParts(expected)
	an, aArgs, aok := nominalParts(actual)
	if !eok || !aok || en != an || !c.holdsOpenEnum(actual) {
		return c.unifyType(expected, actual, sub)
	}
	if len(aArgs) == 0 {
		return true
	}
	if len(aArgs) != len(eArgs) {
		return false
	}
	for i := range eArgs {
		if !c.unifyOpenParts(eArgs[i], aArgs[i], sub) {
			return false
		}
	}
	return true
}

// passOverOpenReceiverCall passes over a method call on an open local that
// leaves a type parameter of the receiver open, so that a later use can give
// the local its type. The program is then checked again with that type. Each
// such parameter leaves inferred, and its E040 waits for the end of the body.
// The call gives each literal part of the local the type that its arguments
// or its destination give.
func (c *checker) passOverOpenReceiverCall(n *ast.Call, callee string, fn *ast.FuncDecl, ft *ast.FuncType, sub, inferred map[string]ast.Type) {
	report := map[string]ast.Type{}
	passed := false
	for _, tp := range fn.TypeParams {
		if _, bound := inferred[tp]; !bound && c.receiverDeclares(callee, tp) {
			inferred[tp] = ast.ParamType{Name: tp}
			passed = true
		} else {
			report[tp] = ast.ParamType{Name: tp}
		}
	}
	if !passed {
		return
	}
	decl := c.litCompositeReads[n.Args[0].(*ast.Ident)]
	if len(ft.Params) > 0 {
		c.fixLitParts(decl, substituteType(ft.Params[0], sub), n.P)
	}
	if c.openPassedOver == nil {
		c.openPassedOver = map[*ast.Var]bool{}
	}
	c.openPassedOver[decl] = true
	if c.openReceiverCalls == nil {
		c.openReceiverCalls = map[*ast.Var][]func(){}
	}
	c.openReceiverCalls[decl] = append(c.openReceiverCalls[decl], func() { c.errUninferredParams(n, fn, report) })
}

// openStructLitLocal is true when e reads an open local whose value is a
// struct literal. The literal has the E040 of each type parameter that no
// use gives, so a call that e is an argument of has none.
func (c *checker) openStructLitLocal(e ast.Expr) bool {
	if !c.openEnumReceiver(e) {
		return false
	}
	_, lit := c.litCompositeReads[e.(*ast.Ident)].Init.(*ast.StructLit)
	return lit
}

// settleOpenEnumReceiver gives an open enum local the type arguments that
// the arguments of a method call on it give, such as `i64` for `o.or(x)`
// after `let o = Op.Nil;` with `x: i64`. A literal argument gives its
// default type. It is true when it settles the local.
func (c *checker) settleOpenEnumReceiver(recv ast.Expr, param ast.Type, sub map[string]ast.Type) bool {
	if !c.openEnumReceiver(recv) {
		return false
	}
	decl := c.litCompositeReads[recv.(*ast.Ident)]
	want := settledLiteralParts(substituteType(param, sub))
	if containsParamType(want) {
		return false
	}
	c.settleOpenEnumLocal(decl, want)
	return c.openEnumLocals[decl] == nil
}

// settleOpenReceiverCall gives a method call on an open enum local the type
// arguments args with each literal part at its default type, as the local
// takes them. The arguments settle to them, and the result follows.
func (c *checker) settleOpenReceiverCall(n *ast.Call, ft *ast.FuncType, tps []string, args []ast.Type) ast.Type {
	sub := make(map[string]ast.Type, len(tps))
	settled := make([]ast.Type, len(args))
	for i, a := range args {
		settled[i] = settledLiteralParts(a)
		if i < len(tps) {
			sub[tps[i]] = settled[i]
		}
	}
	n.TypeArgs = settled
	for i := 1; i < len(n.Args) && i < len(ft.Params); i++ {
		c.settleNumeric(n.Args[i], substituteType(ft.Params[i], sub))
	}
	return c.resolveProj(substituteType(ft.Result, sub))
}

// settleOpenMapByCall gives an open map local the types of the key and the
// value that a call of insert or get_or passes to it.
func (c *checker) settleOpenMapByCall(call *ast.Call, fa *ast.FieldAccess, s *scope) {
	id, ok := fa.Target.(*ast.Ident)
	if !ok || len(call.Args) != 2 || fa.Field != "insert" && fa.Field != "set" && fa.Field != "get_or" {
		return
	}
	decl := s.lookupVarDecl(id.Name)
	if decl == nil || c.openEnumLocals[decl] == nil || !bareMap(decl.Type) {
		return
	}
	k := settledLiteralType(c.checkExpr(call.Args[0], s))
	v := settledLiteralType(c.checkExpr(call.Args[1], s))
	if k == nil || v == nil {
		return
	}
	c.settleOpenEnumLocal(decl, ast.StructType{Name: "Map", Args: []ast.Type{k, v}})
}

// settleOpenArrayByCall gives an open array local the element type that an
// append or a with call on it passes, such as `i32[]` for `d.append(3)`. A
// typed destination of the call gives its type first.
func (c *checker) settleOpenArrayByCall(call *ast.Call, fa *ast.FieldAccess, want ast.Type, s *scope) {
	id, ok := fa.Target.(*ast.Ident)
	at := litArrayStepArg(call, fa)
	if !ok || at < 0 {
		return
	}
	decl := s.lookupVarDecl(id.Name)
	if decl == nil || c.openEnumLocals[decl] == nil {
		return
	}
	if _, ok := decl.Type.(ast.ArrayType); !ok {
		return
	}
	if wa, ok := want.(ast.ArrayType); ok && !containsParamType(wa) && !c.holdsOpenEnum(wa) {
		c.settleOpenEnumLocal(decl, wa)
		return
	}
	if t := settledLiteralType(c.checkExpr(call.Args[at], s)); t != nil {
		c.settleOpenEnumLocal(decl, ast.ArrayType{Elem: t})
	}
}

// settledLiteralType is the type an untyped literal settles to by default.
func settledLiteralType(t ast.Type) ast.Type {
	switch x := t.(type) {
	case ast.NumberType:
		if x.Polymorphic {
			return ast.NumberType{Width: 32, Signed: true}
		}
	case ast.FloatType:
		if x.Polymorphic {
			return ast.FloatType{Width: 64}
		}
	}
	return t
}

// An openBinder is a name that a match on the open enum local binds to a
// payload. tmpl is the type of the payload in the type parameters of the enum.
type openBinder struct {
	local *ast.Var
	enum  *ast.EnumDecl
	tmpl  ast.Type
}

// bindOpenPayloads binds each payload name of an arm of a match on the open
// enum local that tag reads, so that the first typed use of the name gives
// the local the type parameters that the payload holds.
func (c *checker) bindOpenPayloads(tag ast.Expr, ed *ast.EnumDecl, variant *ast.EnumVariant, bindings []string, patterns []*ast.TuplePatElem, armScope *scope) {
	if !c.openEnumReceiver(tag) {
		return
	}
	local := c.litCompositeReads[tag.(*ast.Ident)]
	for p, payload := range variant.Payloads {
		if p >= len(bindings) {
			continue
		}
		if p < len(patterns) && patterns[p] != nil {
			c.bindOpenPattern(local, ed, payload, patterns[p], armScope)
			continue
		}
		c.bindOpenName(local, ed, payload, bindings[p], armScope)
	}
}

// bindOpenPattern is bindOpenPayloads for a nested pattern el of a payload
// whose type is tmpl.
func (c *checker) bindOpenPattern(local *ast.Var, ed *ast.EnumDecl, tmpl ast.Type, el *ast.TuplePatElem, armScope *scope) {
	switch {
	case el.Nested != nil:
		tt, ok := tmpl.(ast.TupleType)
		if !ok || len(tt.Elems) != len(el.Nested) || len(el.NestedTypes) != len(el.Nested) {
			return
		}
		for j := range el.Nested {
			c.bindOpenPattern(local, ed, tt.Elems[j], &el.Nested[j], armScope)
		}
	case el.VariantName != "":
		et, ok := tmpl.(ast.EnumType)
		ned := c.info.Enums[et.Name]
		if !ok || ned == nil || len(et.Args) != len(ned.TypeParams) || len(el.VariantBindingTypes) != len(el.VariantBindings) {
			return
		}
		sub := make(map[string]ast.Type, len(et.Args))
		for i, tp := range ned.TypeParams {
			sub[tp] = et.Args[i]
		}
		for _, v := range ned.Variants {
			if v.Name != el.VariantName || len(v.Payloads) != len(el.VariantBindings) {
				continue
			}
			for j, payload := range v.Payloads {
				if j < len(el.VariantPayloads) && el.VariantPayloads[j] != nil {
					c.bindOpenPattern(local, ed, substituteType(payload, sub), el.VariantPayloads[j], armScope)
					continue
				}
				c.bindOpenName(local, ed, substituteType(payload, sub), el.VariantBindings[j], armScope)
			}
		}
	case el.Literal == nil && !el.IsWildcard:
		c.bindOpenName(local, ed, tmpl, el.Name, armScope)
	}
}

// bindOpenName binds name, a payload of type tmpl, as an openBinder of local.
func (c *checker) bindOpenName(local *ast.Var, ed *ast.EnumDecl, tmpl ast.Type, name string, armScope *scope) {
	t, bound := armScope.names[name]
	if !bound || !c.namesOpenParam(local, ed, tmpl) {
		return
	}
	decl := &ast.Var{Name: name, Type: t, P: local.P}
	if armScope.poisoned[name] {
		armScope.poisonVar(name, decl)
	} else {
		armScope.bindVar(name, t, decl)
	}
	if c.openBinders == nil {
		c.openBinders = map[*ast.Var]openBinder{}
		c.openBinderReads = map[*ast.Ident]*ast.Var{}
	}
	c.openBinders[decl] = openBinder{local: local, enum: ed, tmpl: tmpl}
	// The arm has the types of the open local as it is now.
	c.passOverOpenLocal(local)
}

// namesOpenParam is true when tmpl names a type parameter of ed that the
// open enum local has no type for.
func (c *checker) namesOpenParam(local *ast.Var, ed *ast.EnumDecl, tmpl ast.Type) bool {
	et, ok := local.Type.(ast.EnumType)
	if !ok || et.Name != ed.Name {
		return false
	}
	others := map[string]bool{}
	for i, tp := range ed.TypeParams {
		others[tp] = len(et.Args) == len(ed.TypeParams) && !c.holdsOpenEnum(et.Args[i])
	}
	_, names := paramTypeNotIn(tmpl, others)
	return names
}

// settleOpenBinders gives each open enum local that a value of e binds
// through a match the type parameters that the typed destination hint gives,
// such as `string` for the A of `o` in
// `let s: string = match (o) { Two.Has(Some(x), _) => x, _ => "d" };`.
func (c *checker) settleOpenBinders(e ast.Expr, hint ast.Type) {
	if hint == nil || c.litDefaulting || holdsPolymorphicNumeric(hint) || c.holdsOpenEnum(hint) {
		return
	}
	for _, leaf := range valueLeaves(e) {
		if call, ok := leaf.(*ast.Call); ok {
			c.settleOpenCallResult(call, hint)
			continue
		}
		id, ok := leaf.(*ast.Ident)
		if !ok {
			continue
		}
		ob, bound := c.openBinders[c.openBinderReads[id]]
		if !bound || c.openEnumLocals[ob.local] == nil {
			continue
		}
		sub := map[string]ast.Type{}
		if !c.unifyType(ob.tmpl, hint, sub) {
			continue
		}
		args := make([]ast.Type, len(ob.enum.TypeParams))
		for i, tp := range ob.enum.TypeParams {
			args[i] = ast.UnboundType{}
			// A never part comes from the open local itself, not from a use.
			if t, given := sub[tp]; given && !holdsNever(t) {
				args[i] = t
			}
		}
		c.settleOpenEnumLocal(ob.local, ast.EnumType{Name: ob.enum.Name, Args: args})
	}
}

// settleOpenCallResult gives the open enum local that is the receiver of
// call the type parameters that the typed destination hint of the result
// gives, such as `u8` for the B of `w` in `let y: u8 = w.right(1);`.
func (c *checker) settleOpenCallResult(call *ast.Call, hint ast.Type) {
	callee, ok := call.Callee.(*ast.Ident)
	if call.Method == nil || !ok || len(call.Args) == 0 || !c.openEnumReceiver(call.Args[0]) {
		return
	}
	local := c.litCompositeReads[call.Args[0].(*ast.Ident)]
	sig := c.info.FuncSigs[callee.Name]
	if sig == nil || len(sig.Params) == 0 {
		return
	}
	recv, ok := sig.Params[0].(ast.EnumType)
	sub := map[string]ast.Type{}
	if !ok || !c.unifyType(sig.Result, hint, sub) {
		return
	}
	args := make([]ast.Type, len(recv.Args))
	given := false
	for i, a := range recv.Args {
		args[i] = ast.UnboundType{}
		if p, ok := a.(ast.ParamType); ok && sub[p.Name] != nil && !holdsNever(sub[p.Name]) {
			args[i] = sub[p.Name]
			given = true
		}
	}
	if given {
		c.settleOpenEnumLocal(local, ast.EnumType{Name: recv.Name, Args: args})
	}
}

func holdsNever(t ast.Type) bool {
	switch x := t.(type) {
	case ast.NeverType:
		return true
	case ast.EnumType:
		return slices.ContainsFunc(x.Args, holdsNever)
	case ast.StructType:
		return slices.ContainsFunc(x.Args, holdsNever)
	case ast.TupleType:
		return slices.ContainsFunc(x.Elems, holdsNever)
	case ast.ArrayType:
		return holdsNever(x.Elem)
	}
	return false
}
