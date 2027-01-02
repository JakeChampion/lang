package checker

import (
	"slices"

	"github.com/jakechampion/lang/internal/syntax/ast"
)

// losslessNumericWiden permits only scalar conversions that preserve every
// source value. Pointer widths need a target and keep their separate rules.
func losslessNumericWiden(from, to ast.Type) bool {
	if a, ok := from.(ast.NumberType); ok {
		b, ok := to.(ast.NumberType)
		if !ok || a.Polymorphic || b.Polymorphic || a.IsPointerWidth() || b.IsPointerWidth() {
			return false
		}
		if a.IsSigned() == b.IsSigned() {
			return a.NormalWidth() < b.NormalWidth()
		}
		return !a.IsSigned() && b.IsSigned() && a.NormalWidth() < b.NormalWidth()
	}
	if a, ok := from.(ast.FloatType); ok {
		b, ok := to.(ast.FloatType)
		return ok && !a.Polymorphic && !b.Polymorphic && a.NormalWidth() < b.NormalWidth()
	}
	return false
}

func (c *checker) postNumericType(e ast.Expr, prior ast.Type) ast.Type {
	if cast := c.numericCasts[e]; cast != nil {
		return cast.Target
	}
	return prior
}

func scalarNumericJoin(a, b ast.Type) ast.Type {
	if losslessNumericWiden(a, b) {
		return b
	}
	if losslessNumericWiden(b, a) {
		return a
	}
	if _, ok := a.(ast.NumberType); ok {
		if _, ok := b.(ast.NumberType); ok {
			if t, ok := commonIntegerWidth(a, b); ok {
				return t
			}
		}
	}
	return nil
}

// nestedArrayJoin is the array type that a and b share when their innermost
// element types have a numeric join, or nil.
func nestedArrayJoin(a, b ast.Type) ast.Type {
	at, aOK := a.(ast.ArrayType)
	bt, bOK := b.(ast.ArrayType)
	if !aOK || !bOK {
		return nil
	}
	inner := scalarNumericJoin(at.Elem, bt.Elem)
	if inner == nil {
		inner = nestedArrayJoin(at.Elem, bt.Elem)
	}
	if inner == nil {
		return nil
	}
	return ast.ArrayType{Elem: inner}
}

// nestedArrayLiteralJoin is the type that the last element in types shares
// with the element type so far, when both are array types. Each element that
// gets another type must be an array literal, because only a literal can
// take a wider element type. The result is nil when there is no such type.
func nestedArrayLiteralJoin(elems []ast.Expr, types []ast.Type, so ast.Type) ast.Type {
	joined := nestedArrayJoin(so, types[len(types)-1])
	if joined == nil {
		return nil
	}
	for i, t := range types {
		if t != nil && !ast.Equal(t, joined) && !arrayLiteralTree(elems[i], joined) {
			return nil
		}
	}
	return joined
}

// arrayLiteralTree is true for an array literal whose elements are array
// literals down to the innermost element type of want.
func arrayLiteralTree(e ast.Expr, want ast.Type) bool {
	lit, ok := e.(*ast.ArrayLit)
	at, array := want.(ast.ArrayType)
	if !ok || !array {
		return false
	}
	if _, nested := at.Elem.(ast.ArrayType); !nested {
		return true
	}
	for _, el := range lit.Elems {
		if !arrayLiteralTree(el, at.Elem) {
			return false
		}
	}
	return true
}

var (
	i32Type = ast.NumberType{Width: 32, Signed: true}
	i64Type = ast.NumberType{Width: 64, Signed: true}
)

// destElemType is the element type that the destination want gives an array
// literal whose elements es join to join. A scalar widens to want without
// loss. A part of a tuple literal widens in the same way, but a typed tuple
// value keeps its type.
func destElemType(join, want ast.Type, es []ast.Expr) ast.Type {
	if losslessNumericWiden(join, want) {
		return want
	}
	jt, ok := join.(ast.TupleType)
	wt, wok := want.(ast.TupleType)
	if !ok || !wok || len(jt.Elems) != len(wt.Elems) {
		return join
	}
	cols := make([][]ast.Expr, len(jt.Elems))
	for _, e := range es {
		tl, ok := e.(*ast.TupleLit)
		if !ok || len(tl.Elems) != len(cols) {
			return join
		}
		for k, part := range tl.Elems {
			cols[k] = append(cols[k], part)
		}
	}
	parts := make([]ast.Type, len(cols))
	for k := range cols {
		parts[k] = destElemType(jt.Elems[k], wt.Elems[k], cols[k])
	}
	return ast.TupleType{Elems: parts}
}

// joinHoldsFloats is true when join, the type that the elements of an array
// literal agree on, holds each float part of want. The elements are then
// branches of a join, and an integer literal local in them reads as a float.
func joinHoldsFloats(join, want ast.Type) bool {
	paths, ok := numberPartPaths(join, want, nil)
	if !ok {
		return false
	}
	for _, path := range paths {
		if isFloat(typeAt(want, path)) && !isFloat(typeAt(join, path)) {
			return false
		}
	}
	return true
}

func (c *checker) settleArrayLiteral(al *ast.ArrayLit, want ast.Type) {
	if !c.elemSettleable(al.ElemType, want) {
		return
	}
	for _, el := range al.Elems {
		c.settleNumeric(el, want)
		if got := c.postSettleType(el, al.ElemType); got != nil && !c.valueFits(el, want, got) {
			return
		}
	}
	c.noteLitDefault(al)
	al.ElemType = want
}

// settledElemType is the element type of al, where each open float part takes
// the type of an element that a destination settled through a read of al.
func (c *checker) settledElemType(al *ast.ArrayLit) ast.Type {
	t := al.ElemType
	for _, el := range al.Elems {
		if !holdsUntypedFloat(t) {
			break
		}
		if got := c.postSettleType(el, t); got != nil {
			t = takeSettledParts(t, got)
		}
	}
	return t
}

// settleReadArray gives the array literal that ix reads the element type want.
func (c *checker) settleReadArray(ix *ast.Index, want ast.Type) {
	if al, ok := elementSource(ix).(*ast.ArrayLit); ok && !holdsPolymorphicNumeric(want) {
		c.settleArrayLiteral(al, want)
	}
}

// settleReadArrayLiterals gives each array literal that an index reads the
// default type of its open floats, when nothing in the function settled it. An
// integer literal of `[2, 2.5][0]` is then a float.
func (c *checker) settleReadArrayLiterals(body *ast.Block) {
	if body == nil {
		return
	}
	c.litDefaulting = true
	defer func() { c.litDefaulting = false }()
	ast.Walk(body, func(n ast.Node) bool {
		if ix, ok := n.(*ast.Index); ok {
			if al, ok := elementSource(ix).(*ast.ArrayLit); ok && holdsUntypedFloat(al.ElemType) {
				c.settleArrayLiteral(al, defaultLiteralParts(c.settledElemType(al)))
			}
		}
		return true
	})
}

// settleComparedArrayLiteral gives an array literal on one side of == or !=
// the element type of the array on the other side, as an assignment does.
func (c *checker) settleComparedArrayLiteral(n *ast.Binary, lt, rt ast.Type, s *scope) (ast.Type, ast.Type) {
	if ast.Equal(lt, rt) || c.floatLiteralAtInteger(n.Left, lt, rt, s) || c.floatLiteralAtInteger(n.Right, rt, lt, s) {
		return lt, rt
	}
	if c.settleComparedRead(n.Left, lt, rt) {
		return rt, rt
	}
	if c.settleComparedRead(n.Right, rt, lt) {
		return lt, lt
	}
	la, lok := lt.(ast.ArrayType)
	ra, rok := rt.(ast.ArrayType)
	if !lok || !rok {
		return lt, rt
	}
	if al, ok := n.Right.(*ast.ArrayLit); ok {
		c.settleArrayLiteral(al, la.Elem)
		if ast.Equal(al.ElemType, la.Elem) {
			return lt, lt
		}
	}
	if al, ok := n.Left.(*ast.ArrayLit); ok {
		c.settleArrayLiteral(al, ra.Elem)
		if ast.Equal(al.ElemType, ra.Elem) {
			return rt, rt
		}
	}
	return lt, rt
}

// settleComparedRead gives the read e of a composite literal, such as
// `[[0.1]][0]`, the type other of the other operand. It is true when e takes it.
func (c *checker) settleComparedRead(e ast.Expr, t, other ast.Type) bool {
	if !isCompositeType(other) || holdsPolymorphicNumeric(other) || len(c.litCompositeReadParts(e)) == 0 || !openPartsTake(t, other) {
		return false
	}
	c.settleNumeric(e, other)
	return ast.Equal(c.postSettleType(e, t), other)
}

func settledBranchJoin(a, b ast.Type) ast.Type {
	if joined := unifyIfArms(a, b); joined != nil {
		return joined
	}
	return scalarNumericJoin(a, b)
}

// widenOpenGenericCalls gives i64 to each type argument that nothing in the
// function settled, when a literal bound to it does not fit i32.
func (c *checker) widenOpenGenericCalls(body *ast.Block) {
	if body == nil {
		return
	}
	ast.Walk(body, func(n ast.Node) bool {
		if call, ok := n.(*ast.Call); ok {
			c.widenGenericCallByLiterals(call)
			c.settleOpenFloatCall(call)
		}
		return true
	})
}

// settleOpenFloatCall settles the open arguments of a call to the float type
// argument that they gave it, when no use of the call settled them. The inner
// call of `pr(id(2), 2.5) == 2.0` then gives a float.
func (c *checker) settleOpenFloatCall(call *ast.Call) {
	fn := c.genericCallOf(call)
	if fn == nil || c.shadowedGenericCalls[call] {
		return
	}
	for i, tp := range fn.TypeParams {
		if !isFloat(call.TypeArgs[i]) {
			have := call.TypeArgs[i]
			if wide, _ := c.widenCompositeTypeArg(call, fn, tp, have); wide != nil {
				have = wide
			}
			if whole := defaultLiteralParts(have); holdsUntypedFloat(have) && c.openCompositeTypeArg(fn, call, tp, have, whole) {
				c.settleCompositeTypeArg(fn, call, tp, whole)
				call.TypeArgs[i] = whole
			}
			continue
		}
		bound, nested, open := c.openTypeArgBinders(call, fn, tp)
		if !open {
			continue
		}
		for _, a := range bound {
			c.settleNumeric(a, call.TypeArgs[i])
		}
		for _, j := range nested {
			c.settleParamParts(fn, call, j, tp, call.TypeArgs[i])
		}
	}
}

// widenBesideLitLocals gives i64 to each open part of a type argument in sub
// that a wide literal argument binds beside an open composite local, such as
// `t` in `two(t, Some(5000000000))`. The call settles the local, so the local
// takes the width of the literal.
func (c *checker) widenBesideLitLocals(call *ast.Call, fn *ast.FuncDecl, sub map[string]ast.Type) {
	for _, tp := range fn.TypeParams {
		if t := sub[tp]; t == nil || !holdsPolymorphicNumeric(t) {
			continue
		}
		var es []ast.Expr
		for j, p := range fn.Params {
			if j < len(call.Args) {
				parts, _ := c.paramBoundParts(p.Type, call.Args[j], tp)
				es = append(es, parts...)
			}
		}
		if w := c.wideBesideLitLocal(sub[tp], es); w != nil {
			sub[tp] = w
		}
	}
}

// wideBesideLitLocal is the type t of the values es with i64 at each open
// part that a wide literal binds, when one of es is an open composite local
// that takes its type now. Otherwise it is nil.
func (c *checker) wideBesideLitLocal(t ast.Type, es []ast.Expr) ast.Type {
	if !slices.ContainsFunc(es, func(e ast.Expr) bool {
		id, ok := e.(*ast.Ident)
		return ok && !c.letJoins[id] && c.openCompositeRead(id)
	}) {
		return nil
	}
	return c.widenCompositeByLiterals(t, es...)
}

// wideLiteralTypeArgs gives i64 to each open integer type argument that an
// argument too wide for i32 binds. The bounds of the call are checked at the
// type that literal computes at.
func (c *checker) wideLiteralTypeArgs(fn *ast.FuncDecl, callArgs []ast.Expr, args []ast.Type, sub map[string]ast.Type) ([]ast.Type, map[string]ast.Type) {
	out, outSub := args, sub
	for i, tp := range fn.TypeParams {
		if i >= len(args) || !isPolymorphicNumeric(args[i]) {
			continue
		}
		wide := false
		for j, p := range fn.Params {
			if pt, ok := p.Type.(ast.ParamType); ok && pt.Name == tp && j < len(callArgs) {
				wide = wide || c.unsettledIntLitExceeds(callArgs[j], false, i32Type)
			}
		}
		if !wide {
			continue
		}
		if &out[0] == &args[0] {
			out = append([]ast.Type(nil), args...)
			outSub = make(map[string]ast.Type, len(sub))
			for k, v := range sub {
				outSub[k] = v
			}
		}
		out[i] = i64Type
		outSub[tp] = i64Type
	}
	return out, outSub
}

// wideRecv is the receiver e of a method call, of the open type t. It takes
// the type wide when no use gives it one.
type wideRecv struct {
	e       ast.Expr
	t, wide ast.Type
}

// wideReceiver is the type t of the receiver e with i64 at each open part
// that a wide literal binds, when e joins that literal and an open composite
// local. Otherwise it is nil.
func (c *checker) wideReceiver(t ast.Type, e ast.Expr) ast.Type {
	parts := c.litReadParts(e)
	if len(parts) == 0 {
		parts = valueExprs([]ast.Expr{e})
	}
	if !slices.ContainsFunc(parts, c.openCompositeRead) {
		return nil
	}
	return c.widenCompositeByLiterals(t, parts...)
}

// settleWideReceivers gives its wide type to each receiver from index from that
// is still open.
func (c *checker) settleWideReceivers(from int) {
	for _, r := range c.wideRecvs[from:] {
		if holdsPolymorphicNumeric(c.postSettleType(r.e, r.t)) {
			c.settleNumeric(r.e, r.wide)
		}
	}
	c.wideRecvs = c.wideRecvs[:from]
}
