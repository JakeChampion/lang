package checker

import (
	"slices"
	"strconv"

	"github.com/jakechampion/lang/internal/syntax/ast"
)

// settleLitRead gives the literal parts of the read e of a composite literal
// the number type want, so that the read takes want. A read is an index of an
// array literal, or a field of a tuple literal or of a generic struct literal.
// A part that is not an unsettled number literal or an open generic call, or a
// float literal part at an integer of want, leaves the read as it is. An append
// or a with call that the read goes through gets the type too.
func (c *checker) settleLitRead(e ast.Expr, want ast.Type) {
	c.settleReadStep(e, want)
	if parts := c.litCompositeReadParts(e); len(parts) > 0 && isCompositeType(want) {
		if slices.ContainsFunc(parts, func(p ast.Expr) bool { return floatLitAtInt(p, want) }) {
			return
		}
		taken := true
		for _, p := range parts {
			call := c.openCallPlace(p)
			c.settleNumeric(p, want)
			taken = taken && (!call || ast.Equal(c.settledProjectionType(p), want))
		}
		if !taken {
			return
		}
		c.retypeLitStructs(e)
		c.noteSettledRead(e, want)
		return
	}
	if !settledNumeric(want) {
		return
	}
	parts := c.litReadParts(e)
	if len(parts) == 0 {
		return
	}
	parts = append(parts, c.litReadSiblings(e)...)
	for _, p := range parts {
		if !unsettledNumericShape(p) && !c.openLitRead(p) && !(isInteger(want) && c.openIntLitRead(p)) && !(isFloat(want) && c.openFloatLitRead(p)) && !c.openCallPlace(p) && !c.openPlaceTakes(p, want) || floatLitAtInt(p, want) || isFloat(want) && c.intOnlyLitRead(p) {
			return
		}
	}
	taken := true
	for _, p := range parts {
		call := c.openCallPlace(p)
		c.settleNumeric(p, want)
		taken = taken && (!call || ast.Equal(c.settledProjectionType(p), want))
	}
	if !taken {
		return
	}
	c.retypeLitStructs(e)
	c.noteSettledRead(e, want)
}

// settleReadOfBranches gives the type want to the read e of the value if or
// match target, whose branches join at the type join, such as
// `(if (c) { wrap(1) } else { wrap(2) }).v`. The read takes want when each
// branch then has it.
func (c *checker) settleReadOfBranches(e, target ast.Expr, join, want ast.Type) {
	var whole ast.Type
	switch x := e.(type) {
	case *ast.Index:
		if _, ok := join.(ast.ArrayType); ok {
			whole = ast.ArrayType{Elem: want}
		}
	case *ast.FieldAccess:
		whole = c.typeWithField(join, x.Field, want)
	}
	if whole == nil {
		return
	}
	c.settleNumeric(target, whole)
	for _, leaf := range valueLeaves(target) {
		t := c.settledProjectionType(leaf)
		if t == nil {
			t = c.postSettleType(leaf, join)
		}
		if !ast.Equal(t, whole) {
			return
		}
	}
	c.noteSettledRead(e, want)
}

// readsOfBranches gives the read e of a value if, match or block as the same
// read of each branch. It is empty for a read of any other value.
func readsOfBranches(e ast.Expr) []ast.Expr {
	var out []ast.Expr
	switch x := e.(type) {
	case *ast.Index:
		if x.IsString || x.IsSlice {
			return nil
		}
		for _, leaf := range valueLeaves(x.Array) {
			if leaf != x.Array {
				out = append(out, &ast.Index{P: x.P, Array: leaf, Idx: x.Idx})
			}
		}
	case *ast.FieldAccess:
		for _, leaf := range valueLeaves(x.Target) {
			if leaf != x.Target {
				out = append(out, &ast.FieldAccess{P: x.P, Target: leaf, Field: x.Field})
			}
		}
	}
	return out
}

// litReadSiblings gives, for the read e of a field of a struct literal, the
// values of the other fields whose declared type is the same type parameter.
// A settle of the read settles those fields too.
func (c *checker) litReadSiblings(e ast.Expr) []ast.Expr {
	fa, ok := e.(*ast.FieldAccess)
	if !ok {
		return nil
	}
	var out []ast.Expr
	for _, base := range c.litReadPartsOrSelf(fa.Target) {
		sl, ok := base.(*ast.StructLit)
		if !ok || c.litStructParamField(sl, fa.Field) == nil {
			continue
		}
		sd := c.info.Structs[sl.TypeName]
		tp, ok := structFieldDeclType(sd, fa.Field).(ast.ParamType)
		if !ok {
			continue
		}
		for _, f := range sl.Fields {
			if f.Name != fa.Field && ast.Equal(structFieldDeclType(sd, f.Name), tp) {
				out = append(out, f.Value)
			}
		}
	}
	return out
}

// floatLitAtInt reports whether the literal tree e holds a float literal at a
// part where want is an integer type. Such a part cannot take want.
func floatLitAtInt(e ast.Expr, want ast.Type) bool {
	if isInteger(want) {
		k := numericShapeKind(e)
		return k == shapeFloat || k == shapeMixed
	}
	switch x := e.(type) {
	case *ast.TupleLit:
		wt, ok := want.(ast.TupleType)
		if !ok || len(wt.Elems) != len(x.Elems) {
			return false
		}
		for i, el := range x.Elems {
			if floatLitAtInt(el, wt.Elems[i]) {
				return true
			}
		}
	case *ast.ArrayLit:
		wa, ok := want.(ast.ArrayType)
		if !ok {
			return false
		}
		return slices.ContainsFunc(x.Elems, func(el ast.Expr) bool { return floatLitAtInt(el, wa.Elem) })
	}
	return false
}

func (c *checker) noteSettledRead(e ast.Expr, want ast.Type) {
	if c.settledReads == nil {
		c.settledReads = make(map[ast.Expr]ast.Type)
	}
	c.settledReads[e] = want
}

// readTakes reports whether a read of the type have takes the type want: the
// two differ only in parts that have leaves open, or in a number that widens.
func readTakes(have, want ast.Type) bool {
	if have == nil || openPartsTake(have, want) {
		return true
	}
	switch h := have.(type) {
	case ast.NumberType, ast.FloatType:
		return losslessNumericWiden(have, want)
	case ast.ArrayType:
		w, ok := want.(ast.ArrayType)
		return ok && readTakes(h.Elem, w.Elem)
	case ast.TupleType:
		w, ok := want.(ast.TupleType)
		return ok && readsTake(h.Elems, w.Elems)
	case ast.StructType:
		w, ok := want.(ast.StructType)
		return ok && w.Name == h.Name && readsTake(h.Args, w.Args)
	case ast.EnumType:
		w, ok := want.(ast.EnumType)
		return ok && w.Name == h.Name && (len(h.Args) == 0 || readsTake(h.Args, w.Args))
	case ast.UnboundType:
		return true
	}
	return false
}

func readsTake(have, want []ast.Type) bool {
	if len(have) != len(want) {
		return false
	}
	for i, h := range have {
		if !readTakes(h, want[i]) {
			return false
		}
	}
	return true
}

// openCallPart reports a call of a generic function that leaves a number of
// its result open, such as `wrap(5)`.
func (c *checker) openCallPart(e ast.Expr) bool {
	call, isCall := e.(*ast.Call)
	if !isCall {
		return false
	}
	_, fn, _ := c.genericCallProjection(call)
	return fn != nil && slices.ContainsFunc(call.TypeArgs, holdsPolymorphicNumeric)
}

// litCompositeReadParts gives the composite literals and the open generic
// calls that the read e of a composite literal can yield, such as `[1, 2]`
// for `[[1, 2]][0]`. It is empty when a part is another expression.
func (c *checker) litCompositeReadParts(e ast.Expr) []ast.Expr {
	parts := c.litReadParts(e)
	if slices.ContainsFunc(parts, func(p ast.Expr) bool { return !c.compositePart(p) }) {
		return nil
	}
	return parts
}

// compositePart reports whether p is a composite literal, an open generic call,
// a read of one of these, or a branch value of them.
func (c *checker) compositePart(p ast.Expr) bool {
	if _, ok := c.info.EnumConstructions[p]; ok || c.openCallPart(p) || c.openCompositeRead(p) || c.openCallPlace(p) {
		return true
	}
	switch x := p.(type) {
	case *ast.ArrayLit, *ast.TupleLit:
		return true
	case *ast.StructLit:
		return x.Base == nil
	case *ast.Index, *ast.FieldAccess:
		return len(c.litCompositeReadParts(p)) > 0
	case *ast.IfExpr, *ast.MatchExpr, *ast.BlockExpr:
		return !slices.ContainsFunc(valueLeaves(p), func(leaf ast.Expr) bool { return leaf == p || !c.compositePart(leaf) })
	}
	return false
}

// readSources gives es with each read of a composite literal that yields
// composite literals in place of those literals.
func (c *checker) readSources(es []ast.Expr) []ast.Expr {
	var out []ast.Expr
	for i, e := range es {
		parts := c.litCompositeReadParts(e)
		if len(parts) == 0 {
			if out != nil {
				out = append(out, e)
			}
			continue
		}
		if out == nil {
			out = append([]ast.Expr(nil), es[:i]...)
		}
		out = append(out, parts...)
	}
	if out == nil {
		return es
	}
	return out
}

// openLitRead reports whether e reads an integer literal out of a composite
// literal, such as `[1, 2][1]`, `[(1, 2).0, 3][0]`, `-[1, 2][1]` or
// `[1, 2][1] + 1`.
func (c *checker) openLitRead(e ast.Expr) bool {
	if u, ok := e.(*ast.Unary); ok && u.Op == "-" {
		return c.openLitRead(u.Operand)
	}
	if b, ok := e.(*ast.Binary); ok {
		return c.openOperands(b, c.openLitRead)
	}
	switch e.(type) {
	case *ast.IfExpr, *ast.MatchExpr:
		leaves := valueLeaves(e)
		open := func(x ast.Expr) bool { return c.intLiteralTree(x) || c.openLitRead(x) }
		return !slices.ContainsFunc(leaves, func(x ast.Expr) bool { return !open(x) }) && slices.ContainsFunc(leaves, c.openLitRead)
	}
	parts := c.litReadParts(e)
	return len(parts) > 0 && !slices.ContainsFunc(parts, func(p ast.Expr) bool { return !c.intLiteralTree(p) && !c.openLitRead(p) })
}

// openPlaceTakes reports that e is a part of a literal composite local that is
// an open number of the same kind as want. An integer part stays an integer.
func (c *checker) openPlaceTakes(e ast.Expr, want ast.Type) bool {
	if !c.openCompositeRead(e) {
		return false
	}
	id, path := c.litPlacePath(e)
	return id != nil && isFloat(typeAt(c.litCompositeReads[id].Type, path)) == isFloat(want)
}

// openOperands reports whether b is arithmetic on integer literals and on one
// operand or two that open takes.
func (c *checker) openOperands(b *ast.Binary, open func(ast.Expr) bool) bool {
	switch b.Op {
	case "+", "-", "*", "/", "%", "&", "|", "^", "<<", ">>", "+|", "-|", "*|", "<<|":
		l, r := open(b.Left), open(b.Right)
		return (l || r) && (l || c.intLiteralTree(b.Left)) && (r || c.intLiteralTree(b.Right))
	}
	return false
}

// intOnlyLitRead reports whether the open literal read e has an operator that
// a float does not have, such as the `%` of `[1, 2][1] % 2`.
func (c *checker) intOnlyLitRead(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.Unary:
		return c.intOnlyLitRead(x.Operand)
	case *ast.Binary:
		switch x.Op {
		case "+", "-", "*", "/":
			return c.intOnlyLitRead(x.Left) || c.intOnlyLitRead(x.Right)
		}
		return true
	case *ast.IfExpr, *ast.MatchExpr:
		return slices.ContainsFunc(valueLeaves(e), c.intOnlyLitRead)
	case *ast.Index, *ast.FieldAccess, *ast.TryOp:
		return slices.ContainsFunc(c.litReadParts(e), c.intOnlyLitRead)
	}
	return false
}

// openCompositeRead reports a read of a literal composite local, or of a part
// of one, that still holds an open number, such as `t` or `t.0` after
// `let t = (1, 2);`.
func (c *checker) openCompositeRead(e ast.Expr) bool {
	if fa, ok := e.(*ast.FieldAccess); ok {
		if t := c.litStructFieldType(fa); t != nil {
			return holdsPolymorphicNumeric(t)
		}
	}
	id, path := c.litPlacePath(e)
	if id == nil {
		return false
	}
	decl := c.litCompositeReads[id]
	return decl != nil && pathIn(decl.Type, path) && holdsPolymorphicNumeric(typeAt(decl.Type, path))
}

// retypeLitStructs gives each generic struct literal under the read e the
// type argument that its settled field now has. The outer read reaches the
// inner struct literal, so it goes first.
func (c *checker) retypeLitStructs(e ast.Expr) {
	switch x := e.(type) {
	case *ast.Index:
		c.retypeLitStructs(x.Array)
	case *ast.FieldAccess:
		for _, base := range c.litReadPartsOrSelf(x.Target) {
			if sl, ok := base.(*ast.StructLit); ok {
				c.retypeLitStruct(sl, x.Field)
			}
		}
		c.retypeLitStructs(x.Target)
	}
}

// retypeLitStruct gives the generic struct literal sl each type argument that
// its settled field now has.
func (c *checker) retypeLitStruct(sl *ast.StructLit, field string) {
	v := c.litStructParamField(sl, field)
	sd := c.info.Structs[sl.TypeName]
	if v == nil || len(sd.TypeParams) != len(sl.TypeArgs) {
		return
	}
	params := map[string]ast.Type{}
	args := map[string]ast.Type{}
	for k, tp := range sd.TypeParams {
		params[tp] = ast.ParamType{Name: tp}
		args[tp] = sl.TypeArgs[k]
	}
	decl := substituteType(structFieldDeclType(sd, field), params)
	sub := map[string]ast.Type{}
	if !c.unifyType(decl, c.litPartType(v, substituteType(decl, args)), sub) {
		return
	}
	for k, tp := range sd.TypeParams {
		if t := sub[tp]; t != nil && !intPartToFloat(t, sl.TypeArgs[k]) {
			sl.TypeArgs[k] = t
		}
	}
}

// litPartType is the type of a settled literal part that had the type prior.
func (c *checker) litPartType(v ast.Expr, prior ast.Type) ast.Type {
	switch x := v.(type) {
	case *ast.StructLit:
		if x.EnumName != "" && len(x.TypeArgs) == 0 {
			return prior
		}
		return writtenLitType(x)
	case *ast.TupleLit:
		pt, ok := prior.(ast.TupleType)
		if !ok || len(pt.Elems) != len(x.Elems) {
			return prior
		}
		elems := make([]ast.Type, len(x.Elems))
		for i, el := range x.Elems {
			elems[i] = c.litPartType(el, pt.Elems[i])
		}
		return ast.TupleType{Elems: elems}
	case *ast.ArrayLit:
		pa, ok := prior.(ast.ArrayType)
		if !ok || len(x.Elems) == 0 {
			return prior
		}
		return ast.ArrayType{Elem: c.litPartType(x.Elems[0], pa.Elem)}
	case *ast.IfExpr, *ast.MatchExpr, *ast.BlockExpr:
		if leaves := valueLeaves(v); len(leaves) > 0 && leaves[0] != v {
			return c.litPartType(leaves[0], prior)
		}
	case *ast.Call:
		pe, ok := prior.(ast.EnumType)
		construction, built := c.info.EnumConstructions[x]
		if ok && built && len(pe.Args) > 0 {
			return c.litVariantType(x, construction, pe)
		}
	}
	return c.postSettleType(v, prior)
}

// litVariantType is litPartType for a constructor call.
func (c *checker) litVariantType(call *ast.Call, construction EnumConstruction, prior ast.EnumType) ast.Type {
	ed := c.info.Enums[prior.Name]
	if ed == nil || len(ed.TypeParams) != len(prior.Args) {
		return prior
	}
	sub := map[string]ast.Type{}
	for k, tp := range ed.TypeParams {
		sub[tp] = prior.Args[k]
	}
	args := slices.Clone(prior.Args)
	for i, payload := range ed.Variants[construction.VariantIndex].Payloads {
		got := map[string]ast.Type{}
		if i >= len(call.Args) || !c.unifyType(payload, c.litPartType(call.Args[i], substituteType(payload, sub)), got) {
			continue
		}
		for k, tp := range ed.TypeParams {
			if got[tp] != nil {
				args[k] = got[tp]
			}
		}
	}
	return ast.EnumType{Name: prior.Name, Args: args}
}

// litReadParts gives the literal parts that the read e of a composite literal
// can yield. An index of an array literal yields each element, so each element
// must be a number literal, a composite literal or a literal composite local. A
// `?` yields the value that the constructor call of the success variant holds. A
// field of a struct literal is a part only when its declared type names a type
// parameter of the struct. The part of a local is a read of the local.
func (c *checker) litReadParts(e ast.Expr) []ast.Expr {
	switch e.(type) {
	case *ast.Index, *ast.FieldAccess, *ast.TryOp:
	default:
		return nil
	}
	if c.readParts == nil {
		// Nothing settles during one scan, so a nest of reads scans each level once.
		c.readParts = map[ast.Expr][]ast.Expr{}
		defer func() { c.readParts = nil }()
	}
	parts, done := c.readParts[e]
	if !done {
		parts = slices.Clip(c.scanReadParts(e))
		c.readParts[e] = parts
	}
	return parts
}

// elementSource is the array that ix reads an element of: the array itself, or
// the array that a slice takes its elements from. It is nil for a string and
// for a view that is not a slice expression.
func elementSource(ix *ast.Index) ast.Expr {
	if ix.IsString {
		return nil
	}
	e := ix.Array
	for {
		sl, ok := e.(*ast.SliceExpr)
		if !ok {
			break
		}
		if e = sl.Source; !sl.SourceIsSlice {
			return e
		}
	}
	if ix.IsSlice {
		return nil
	}
	return e
}

// openElement reports whether the element el of an array literal has no type of
// its own, so that a read of the array can give it one.
func (c *checker) openElement(el ast.Expr) bool {
	switch el.(type) {
	case *ast.IfExpr, *ast.MatchExpr, *ast.BlockExpr:
		return !slices.ContainsFunc(valueLeaves(el), func(leaf ast.Expr) bool { return leaf == el || !c.openElement(leaf) })
	}
	return emptyArrayLit(el) || unsettledNumericShape(el) || c.litReadRoot(el) || c.openIntLitRead(el) || c.openFloatLitRead(el) || c.openLitRead(el) || c.openCompositeRead(el) || c.openCallPlace(el)
}

// scanReadParts is litReadParts with no memo for e.
func (c *checker) scanReadParts(e ast.Expr) []ast.Expr {
	switch x := e.(type) {
	case *ast.Index:
		source := elementSource(x)
		if source == nil {
			return nil
		}
		var out []ast.Expr
		for _, base := range c.litReadPartsOrSelf(source) {
			if c.readAsItself(base) && base != source {
				out = append(out, &ast.Index{P: x.P, Array: base, Idx: x.Idx})
				continue
			}
			elems := litStepElems(base)
			if len(elems) == 0 && !emptyArrayLit(base) {
				return nil
			}
			for _, el := range elems {
				if !c.openElement(el) {
					return nil
				}
				out = append(out, el)
			}
		}
		return out
	case *ast.FieldAccess:
		var out []ast.Expr
		for _, base := range c.litReadPartsOrSelf(x.Target) {
			if c.readAsItself(base) && base != x.Target {
				out = append(out, &ast.FieldAccess{P: x.P, Target: base, Field: x.Field})
				continue
			}
			switch b := base.(type) {
			case *ast.TupleLit:
				if k, err := strconv.Atoi(x.Field); err == nil && k >= 0 && k < len(b.Elems) {
					out = append(out, b.Elems[k])
				}
			case *ast.StructLit:
				if v := c.litStructParamField(b, x.Field); v != nil {
					out = append(out, v)
				}
			}
		}
		return out
	case *ast.TryOp:
		var out []ast.Expr
		for _, base := range c.litReadPartsOrSelf(x.Inner) {
			if construction, ok := c.info.EnumConstructions[base]; ok {
				if call, ok := base.(*ast.Call); ok && construction.VariantIndex == 0 && len(call.Args) == 1 {
					out = append(out, call.Args[0])
				}
				continue
			}
			if c.readAsItself(base) && base != x.Inner {
				step := *x
				step.Inner = base
				out = append(out, &step)
			}
		}
		return out
	}
	return nil
}

// openIntLitRead is true when e reads an integer literal local that no use
// has settled, or is a sign or arithmetic on such a read and on integer
// literals, or reads one of these out of a composite literal. A read of a
// literal part settles that local too.
func (c *checker) openIntLitRead(e ast.Expr) bool {
	if u, ok := e.(*ast.Unary); ok {
		return u.Op == "-" && c.openIntLitRead(u.Operand)
	}
	if b, ok := e.(*ast.Binary); ok {
		return c.openOperands(b, c.openIntLitRead)
	}
	if id, ok := e.(*ast.Ident); ok {
		ll := c.litIdents[id]
		return ll != nil && !ll.fixed && !ll.float
	}
	parts := c.litReadParts(e)
	local := false
	for _, p := range parts {
		open := c.openIntLitRead(p)
		if !open && !c.intLiteralTree(p) {
			return false
		}
		local = local || open
	}
	return local
}

// openFloatLitRead is true when e reads a float literal local that no use has
// settled, or is a sign or arithmetic on such a read and on number literals,
// or reads one of these out of a composite literal.
func (c *checker) openFloatLitRead(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.Unary:
		return x.Op == "-" && c.openFloatLitRead(x.Operand)
	case *ast.Binary:
		switch x.Op {
		case "+", "-", "*", "/":
			l, r := c.openFloatLitRead(x.Left), c.openFloatLitRead(x.Right)
			return (l || r) && (l || unsettledNumericShape(x.Left)) && (r || unsettledNumericShape(x.Right))
		}
		return false
	case *ast.Ident:
		ll := c.litFloatIdents[x]
		return ll != nil && !ll.fixed
	}
	parts := c.litReadParts(e)
	local := false
	for _, p := range parts {
		open := c.openFloatLitRead(p)
		if !open && !unsettledNumericShape(p) {
			return false
		}
		local = local || open
	}
	return local
}

// readAsItself is true for a part that a further read keeps as a read: a call,
// or a literal composite local.
func (c *checker) readAsItself(part ast.Expr) bool {
	_, call := part.(*ast.Call)
	return call || c.openCompositeRead(part)
}

// litStepElems gives the elements of the array literal e, or those of the
// literal that a chain of append and with calls starts from and the stored
// arguments of the calls. It is empty for another value.
func litStepElems(e ast.Expr) []ast.Expr {
	if al, ok := e.(*ast.ArrayLit); ok {
		return al.Elems
	}
	call, ok := e.(*ast.Call)
	if !ok || litStepRoot(call) == e {
		return nil
	}
	recv := call.Args[:1]
	if fa, ok := call.Callee.(*ast.FieldAccess); ok {
		recv = []ast.Expr{fa.Target}
	}
	elems := litStepElems(recv[0])
	if len(elems) == 0 {
		return nil
	}
	return append(slices.Clone(elems), call.Args[len(call.Args)-1])
}

func (c *checker) litReadPartsOrSelf(e ast.Expr) []ast.Expr {
	if parts := c.litReadParts(e); len(parts) > 0 {
		return parts
	}
	return []ast.Expr{e}
}

// emptyArrayLit is true for an array literal with no elements.
func emptyArrayLit(e ast.Expr) bool {
	al, ok := e.(*ast.ArrayLit)
	return ok && len(al.Elems) == 0
}

// litReadRoot is true for a composite literal, or a read of one, that a read
// can settle. An open generic call is one too. A variant construction, such as `Ok(300)` or `None`, is a
// composite literal.
func (c *checker) litReadRoot(e ast.Expr) bool {
	if _, ok := c.info.EnumConstructions[e]; ok || c.openCallPart(e) {
		return true
	}
	switch x := e.(type) {
	case *ast.ArrayLit:
		return len(x.Elems) > 0
	case *ast.TupleLit:
		return true
	case *ast.StructLit:
		return x.Base == nil && !x.TypeArgsWritten
	case *ast.Index:
		source := elementSource(x)
		return source != nil && c.litReadRoot(source)
	case *ast.FieldAccess:
		return c.litReadRoot(x.Target)
	case *ast.TryOp:
		return c.litReadRoot(x.Inner)
	}
	return false
}

// litStructParamField is the value of the field name of the struct literal
// sl, when the struct declares that field with a type that names a type
// parameter, such as `T` or `T[]`.
func (c *checker) litStructParamField(sl *ast.StructLit, name string) ast.Expr {
	if sl.Base != nil || sl.TypeArgsWritten {
		return nil
	}
	sd, ok := c.info.Structs[sl.TypeName]
	if !ok {
		return nil
	}
	decl := structFieldDeclType(sd, name)
	if decl == nil || !slices.ContainsFunc(sd.TypeParams, func(tp string) bool { return typeMentionsParam(decl, tp) }) {
		return nil
	}
	for _, f := range sl.Fields {
		if f.Name == name {
			return f.Value
		}
	}
	return nil
}
