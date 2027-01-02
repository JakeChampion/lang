package checker

import (
	"cmp"
	"maps"
	"slices"
	"strconv"

	"github.com/jakechampion/lang/internal/syntax/ast"
)

type litLocal struct {
	decl  *ast.Var
	scope *scope
	arg   int
	path  []int
	fixed bool
	width ast.NumberType
	onFix []func(ast.NumberType)
	// float marks a float literal; its width is fwidth, and an unfixed one
	// stays polymorphic.
	float      bool
	fwidth     ast.FloatType
	onFloatFix []func(ast.FloatType)
	// vals are the returned literals of a lambda whose result is the group, and
	// links are the groups that get the width of this one.
	vals  []ast.Expr
	links []*litLocal
	// openFloat makes an open integer group of returned literals an open float.
	openFloat func()
}

func (c *checker) beginLitLocal(decl *ast.Var, s *scope) {
	ll := &litLocal{decl: decl, scope: s, arg: -1}
	if c.litLocalOf == nil {
		c.litLocalOf = map[*ast.Var]*litLocal{}
		c.litIdents = map[*ast.Ident]*litLocal{}
	}
	c.litLocalOf[decl] = ll
	c.litLocals = append(c.litLocals, ll)
}

func (c *checker) beginLitCompositeLocal(decl *ast.Var, args []ast.Type, s *scope) {
	var lls []*litLocal
	for i, a := range args {
		nt, isInt := a.(ast.NumberType)
		ft, isFloat := a.(ast.FloatType)
		if isInt && nt.Polymorphic || isFloat && ft.Polymorphic {
			if lls == nil {
				lls = make([]*litLocal, len(args))
			}
			lls[i] = &litLocal{decl: decl, scope: s, arg: i, float: isFloat}
			c.litLocals = append(c.litLocals, lls[i])
		}
	}
	if lls == nil {
		return
	}
	if c.litCompositeOf == nil {
		c.litCompositeOf = map[*ast.Var][]*litLocal{}
		c.litFields = map[*ast.FieldAccess]*litLocal{}
	}
	if c.litCompositeReads == nil {
		c.litCompositeReads = map[*ast.Ident]*ast.Var{}
	}
	c.litCompositeOf[decl] = lls
	if et, ok := decl.Type.(ast.EnumType); ok {
		c.defaultWideEnumLiterals(decl, et, lls)
	}
	c.linkLitCompositeParts(decl, lls)
}

// linkLitCompositeParts links each literal part of the composite local decl
// with the literal locals, and the parts of composite locals, that its value
// gives for that part.
func (c *checker) linkLitCompositeParts(decl *ast.Var, lls []*litLocal) {
	for i, ll := range lls {
		if ll != nil {
			c.linkLitInitParts(ll, decl.Init, []int{i}, decl.P)
		}
	}
}

// openFloatCall reports a generic call with a float type parameter that only
// open float literal arguments, or open float parts of arguments, bind.
func (c *checker) openFloatCall(call *ast.Call) bool {
	fn := c.genericCallOf(call)
	if fn == nil || c.shadowedGenericCalls[call] {
		return false
	}
	for k := range fn.TypeParams {
		if c.openFloatArg(call, fn, k) {
			return true
		}
	}
	return false
}

// openFloatArg reports that only open float literals bind type parameter k of
// fn in call. The call stores that type argument as f64.
func (c *checker) openFloatArg(call *ast.Call, fn *ast.FuncDecl, k int) bool {
	if !isFloat(call.TypeArgs[k]) {
		return false
	}
	if c.followsOpenFloat(call, k) && c.openBesideFunc(call, fn, fn.TypeParams[k]) {
		return true
	}
	parts, ok := typeParamArgParts(fn, call, fn.TypeParams[k])
	if !ok {
		return false
	}
	_, open := c.litPartLocalsAll(parts, nil, true)
	return open
}

// followsOpenFloat reports that type argument k of call follows a group of
// float literals that has no width yet.
func (c *checker) followsOpenFloat(call *ast.Call, k int) bool {
	ll := c.litFollowLeaders[call][k]
	return ll != nil && ll.float && !ll.fixed
}

// argPart is an argument of a call with the path of a type parameter in the
// type of its parameter. The path is empty when the parameter type is the
// type parameter itself.
type argPart struct {
	arg  ast.Expr
	path []int
}

// typeParamArgParts gives each argument of call whose parameter type names
// the type parameter tp of fn, once for each place of tp in that type. It is
// false when a parameter type names tp in a part that is not a tuple element,
// an array element or a type argument.
func typeParamArgParts(fn *ast.FuncDecl, call *ast.Call, tp string) ([]argPart, bool) {
	var parts []argPart
	for j, p := range fn.Params {
		paths, ok := paramPaths(p.Type, tp, nil)
		if !ok {
			return nil, false
		}
		if j < len(call.Args) {
			for _, path := range paths {
				parts = append(parts, argPart{arg: call.Args[j], path: path})
			}
		}
	}
	return parts, true
}

// beginLitNestedLocal tracks each polymorphic integer or float inside a tuple
// or an array of an unannotated local's type, by its path through that type.
func (c *checker) beginLitNestedLocal(decl *ast.Var, s *scope) {
	var lls []*litLocal
	var walk func(t ast.Type, path []int, nested bool)
	walk = func(t ast.Type, path []int, nested bool) {
		switch x := t.(type) {
		case ast.NumberType:
			if x.Polymorphic && nested {
				lls = append(lls, &litLocal{decl: decl, scope: s, arg: -1, path: append([]int(nil), path...)})
			}
		case ast.FloatType:
			if x.Polymorphic && nested {
				lls = append(lls, &litLocal{decl: decl, scope: s, arg: -1, path: append([]int(nil), path...), float: true})
			}
		case ast.TupleType:
			for i, el := range x.Elems {
				walk(el, append(path, i), true)
			}
		case ast.ArrayType:
			walk(x.Elem, append(path, 0), true)
		case ast.EnumType:
			for i, a := range x.Args {
				walk(a, append(path, i), nested || path != nil)
			}
		case ast.StructType:
			for i, a := range x.Args {
				walk(a, append(path, i), nested || path != nil)
			}
		}
	}
	walk(decl.Type, nil, false)
	if lls == nil {
		return
	}
	if c.litNestedOf == nil {
		c.litNestedOf = map[*ast.Var][]*litLocal{}
	}
	if c.litCompositeReads == nil {
		c.litCompositeReads = map[*ast.Ident]*ast.Var{}
	}
	c.litNestedOf[decl] = lls
	c.litLocals = append(c.litLocals, lls...)
	c.linkLitNestedParts(decl, decl.Init, decl.P)
}

// typeAt is the part of t at path, or nil when t has no such part.
func typeAt(t ast.Type, path []int) ast.Type {
	for _, i := range path {
		switch x := t.(type) {
		case ast.TupleType:
			if i >= len(x.Elems) {
				return nil
			}
			t = x.Elems[i]
		case ast.ArrayType:
			t = x.Elem
		case ast.EnumType:
			if i >= len(x.Args) {
				return nil
			}
			t = x.Args[i]
		case ast.StructType:
			if i >= len(x.Args) {
				return nil
			}
			t = x.Args[i]
		default:
			return nil
		}
	}
	return t
}

// withTypeAt is t with its part at path replaced by w.
func withTypeAt(t ast.Type, path []int, w ast.Type) ast.Type {
	if len(path) == 0 {
		return w
	}
	i := path[0]
	switch x := t.(type) {
	case ast.TupleType:
		elems := append([]ast.Type(nil), x.Elems...)
		elems[i] = withTypeAt(elems[i], path[1:], w)
		return ast.TupleType{Elems: elems}
	case ast.ArrayType:
		x.Elem = withTypeAt(x.Elem, path[1:], w)
		return x
	case ast.EnumType:
		args := append([]ast.Type(nil), x.Args...)
		args[i] = withTypeAt(args[i], path[1:], w)
		return ast.EnumType{Name: x.Name, Args: args}
	case ast.StructType:
		args := append([]ast.Type(nil), x.Args...)
		args[i] = withTypeAt(args[i], path[1:], w)
		return ast.StructType{Name: x.Name, Args: args}
	}
	return t
}

func (c *checker) defaultWideEnumLiterals(decl *ast.Var, et ast.EnumType, lls []*litLocal) {
	construction, resolved := c.info.EnumConstructions[decl.Init]
	call, called := decl.Init.(*ast.Call)
	ed := c.info.Enums[et.Name]
	if !resolved || !called || ed == nil {
		return
	}
	for p, typ := range ed.Variants[construction.VariantIndex].Payloads {
		param, ok := typ.(ast.ParamType)
		if !ok || p >= len(call.Args) {
			continue
		}
		for i, name := range ed.TypeParams {
			if name == param.Name && i < len(lls) && lls[i] != nil && !lls[i].float {
				if width := c.polymorphicIntDefault(call.Args[p]); width.Width == 64 {
					c.fixLitLocal(lls[i], width, decl.P)
				}
			}
		}
	}
}

func (c *checker) noteLitField(fa *ast.FieldAccess, t ast.Type, s *scope) {
	if c.litCompositeOf == nil {
		return
	}
	nt, isInt := t.(ast.NumberType)
	ft, isFloat := t.(ast.FloatType)
	if !(isInt && nt.Polymorphic) && !(isFloat && ft.Polymorphic) {
		return
	}
	id, ok := fa.Target.(*ast.Ident)
	if !ok {
		return
	}
	decl := c.lookupLitDecl(id.Name, s)
	lls := c.litCompositeOf[decl]
	if lls == nil {
		return
	}
	st, _ := decl.Type.(ast.StructType)
	sd := c.info.Structs[st.Name]
	if sd == nil {
		return
	}
	for _, f := range sd.Fields {
		pt, ok := f.Type.(ast.ParamType)
		if !ok || f.Name != fa.Field {
			continue
		}
		for i, tp := range sd.TypeParams {
			switch {
			case tp != pt.Name || i >= len(lls) || lls[i] == nil || lls[i].float != isFloat:
			case isFloat:
				if c.litFloatFields == nil {
					c.litFloatFields = map[*ast.FieldAccess]*litLocal{}
				}
				c.litFloatFields[fa] = lls[i]
			default:
				c.litFields[fa] = lls[i]
			}
		}
	}
}

func (c *checker) settleLitCompositeLocal(id *ast.Ident, hint ast.Type) {
	decl := c.litCompositeReads[id]
	switch {
	case decl == nil:
	case !holdsPolymorphicNumeric(hint):
		c.settleOpenEnumLocal(decl, hint)
	case c.letJoins[id]:
	case c.openGenericCalls[decl] != nil && !c.typedJoinLocals[decl]:
		c.endOpenCallLocal(decl)
	default:
		c.settleOpenEnumLocal(decl, settledLiteralParts(hint))
	}
	c.fixLitParts(decl, hint, id.P)
}

// fixLitParts gives each literal part of the composite local decl that is
// not fixed the type that hint has at its place, when that type is known.
func (c *checker) fixLitParts(decl *ast.Var, hint ast.Type, pos ast.Position) {
	for _, ll := range c.litNestedOf[decl] {
		if ll.fixed {
			continue
		}
		switch nt := typeAt(hint, ll.path).(type) {
		case ast.NumberType:
			if !ll.float && !nt.Polymorphic {
				c.fixLitLocal(ll, nt, pos)
			}
		case ast.FloatType:
			if ll.float && !nt.Polymorphic {
				c.fixLitFloatLocal(ll, nt)
			}
		}
	}
	name, args := literalNominalArgs(hint)
	if decl == nil || name == "" {
		return
	}
	declName, _ := literalNominalArgs(decl.Type)
	if declName != name {
		return
	}
	for i, ll := range c.litCompositeOf[decl] {
		if ll == nil || ll.fixed || i >= len(args) {
			continue
		}
		if nt, ok := args[i].(ast.NumberType); ok && !nt.Polymorphic && !ll.float {
			c.fixLitLocal(ll, nt, pos)
		}
		if ft, ok := args[i].(ast.FloatType); ok && !ft.Polymorphic && ll.float {
			c.fixLitFloat(ll, ft)
		}
	}
}

// settleLitArrayByCall gives a literal array local the element type
// of a typed argument to append or with, as a literal takes the type of the other
// operand of a binary operator. For a call on an array literal, the result is
// the type that a typed destination gives the literal, or nil.
func (c *checker) settleLitArrayByCall(call *ast.Call, fa *ast.FieldAccess, hint ast.Type, s *scope) ast.Type {
	at := litArrayStepArg(call, fa)
	if at < 0 {
		return nil
	}
	if c.litArraySteps == nil {
		c.litArraySteps = map[*ast.Call]litArrayStep{}
	}
	if litArrayRooted(fa.Target) {
		c.litArraySteps[call] = litArrayStep{recv: fa.Target, arg: call.Args[at]}
		return c.settleLitArrayStepByHint(call, hint, s)
	}
	id, decl, base := c.litStepRootLocal(fa.Target, s)
	if decl == nil {
		return nil
	}
	c.litCompositeReads[id] = decl
	c.litArraySteps[call] = litArrayStep{from: decl, base: base}
	if want, ok := hint.(ast.ArrayType); ok {
		c.settleLitCompositeLocal(id, withTypeAt(decl.Type, base, want))
	}
	if t := c.litStepArgType(call, call.Args[at], s); t != nil {
		c.settleLitCompositeLocal(id, withTypeAt(decl.Type, base, ast.ArrayType{Elem: t}))
		return nil
	}
	if t := c.litStepArgParts(call.Args[at], typeAt(decl.Type, append(slices.Clone(base), 0)), s); t != nil {
		c.settleLitCompositeLocal(id, withTypeAt(decl.Type, base, ast.ArrayType{Elem: t}))
	}
	if elem, ok := typeAt(decl.Type, base).(ast.ArrayType).Elem.(ast.FloatType); ok && elem.Polymorphic && c.intLiteralTree(call.Args[at]) {
		c.settleNumeric(call.Args[at], ast.FloatType{Width: 64})
		return nil
	}
	elem := append(slices.Clone(base), 0)
	for _, ll := range c.litNestedOf[decl] {
		if !slices.Equal(ll.path[:min(len(elem), len(ll.path))], elem) {
			continue
		}
		for _, e := range c.litInitParts(call.Args[at], ll.path[len(elem):]) {
			c.linkLitPart(ll, e, call.P)
		}
	}
	return nil
}

// settleLitArrayStepByHint is the type that an append or a with call on an
// array literal gives the literal: the typed destination hint, or an array of
// the type of a typed argument. The literal locals that the argument reads
// get the integer element type of the destination. The result is nil when
// neither gives a type.
func (c *checker) settleLitArrayStepByHint(call *ast.Call, hint ast.Type, s *scope) ast.Type {
	step := c.litArraySteps[call]
	want, ok := hint.(ast.ArrayType)
	w, integer := want.Elem.(ast.NumberType)
	if f, float := want.Elem.(ast.FloatType); ok && float && !f.Polymorphic {
		return want
	}
	lit, _ := litStepRoot(step.recv).(*ast.ArrayLit)
	floats := lit != nil && holdsFloatLiteral(lit)
	if ok && isCompositeType(want.Elem) && !holdsPolymorphicNumeric(want) && !containsParamType(want) {
		return want
	}
	// An integer destination refuses an array with a float literal.
	if !ok || !integer || w.Polymorphic || floats {
		have := c.litStepArgType(call, step.arg, s)
		if _, float := have.(ast.FloatType); have != nil && (!float || floats) {
			return ast.ArrayType{Elem: have}
		}
		if floats && c.intLiteralTree(step.arg) {
			c.settleNumeric(step.arg, ast.FloatType{Width: 64})
		}
		return nil
	}
	locals, _ := c.litTreeLocals(step.arg, nil)
	for _, ll := range locals {
		if !ll.fixed {
			c.fixLitLocal(ll, w, step.arg.Pos())
		}
	}
	return want
}

// stepReceiverType is the type that an append or a with call gives its receiver
// of the open type recv, a value block or a read of a composite literal: the
// typed destination hint, or an array of the type of a typed argument. The
// result is nil when neither gives a type.
func (c *checker) stepReceiverType(call *ast.Call, fa *ast.FieldAccess, recv, hint ast.Type, s *scope) ast.Type {
	at := litArrayStepArg(call, fa)
	have, array := recv.(ast.ArrayType)
	if at < 0 || !array || !holdsPolymorphicNumeric(have) || readsLocal(litStepRoot(fa.Target)) {
		return nil
	}
	if want, ok := hint.(ast.ArrayType); ok && settledNumeric(want.Elem) && sameNumberKind(have.Elem, want.Elem) {
		return want
	}
	if isCompositeType(have.Elem) {
		if elem := c.litStepArgParts(call.Args[at], have.Elem, s); elem != nil && sameButNumbers(have.Elem, elem) && !c.openSteps[call] {
			return ast.ArrayType{Elem: elem}
		}
		return nil
	}
	if elem := c.litStepArgType(call, call.Args[at], s); elem != nil && sameNumberKind(have.Elem, elem) {
		return ast.ArrayType{Elem: elem}
	}
	return nil
}

// stepChainHint is the type that an append or a with call gives a receiver that
// is such a call too, when the chain starts from a value block or from a read of
// a composite literal. The inner call gets the type before its check.
func (c *checker) stepChainHint(call *ast.Call, fa *ast.FieldAccess, hint ast.Type, s *scope) ast.Type {
	at, root := litArrayStepArg(call, fa), litStepRoot(fa.Target)
	if at < 0 || root == fa.Target || readsLocal(root) {
		return nil
	}
	switch root.(type) {
	case *ast.IfExpr, *ast.MatchExpr, *ast.BlockExpr, *ast.Index, *ast.FieldAccess:
	default:
		return nil
	}
	if want, ok := hint.(ast.ArrayType); ok && settledNumeric(want.Elem) {
		return want
	}
	if elem := c.litStepArgType(call, call.Args[at], s); elem != nil {
		return ast.ArrayType{Elem: elem}
	}
	return nil
}

// sameNumberKind is true for two integer types and for two float types.
func sameNumberKind(a, b ast.Type) bool {
	_, af := a.(ast.FloatType)
	_, bf := b.(ast.FloatType)
	_, ai := a.(ast.NumberType)
	_, bi := b.(ast.NumberType)
	return af && bf || ai && bi
}

// readsStep is true for a read of an element of an append or a with call, such
// as `[3].append(5)[1]`, and for a read of a part of that element.
func readsStep(e ast.Expr) bool { return readStep(e) != nil }

// readStep is the append or with call that e reads an element of, or nil.
func readStep(e ast.Expr) *ast.Call {
	switch x := e.(type) {
	case *ast.FieldAccess:
		return readStep(x.Target)
	case *ast.Index:
		if litStepRoot(x.Array) == x.Array {
			return readStep(x.Array)
		}
		call, _ := x.Array.(*ast.Call)
		return call
	}
	return nil
}

// stepReadHint is the type that the array of the read x must have for the read
// to yield want, when x reads an element of an append or a with call. A call
// on a local that is already checked keeps its type.
func stepReadHint(x *ast.Index, want ast.Type) ast.Type {
	if want == nil || holdsPolymorphicNumeric(want) || containsParamType(want) {
		return want
	}
	if _, checked := readStep(x).Callee.(*ast.Ident); checked && readsLocal(litStepRoot(readStep(x))) {
		return nil
	}
	return ast.ArrayType{Elem: want}
}

// stepFieldHint is the type that the object of the field read n must have for
// the field to have the type want, when the object is an element of an append
// or a with call. The stored argument of the call gives the other parts.
func (c *checker) stepFieldHint(n *ast.FieldAccess, want ast.Type, s *scope) ast.Type {
	ix, ok := n.Target.(*ast.Index)
	if !ok || !settledNumeric(want) {
		return nil
	}
	call, ok := ix.Array.(*ast.Call)
	if !ok || litStepRoot(call) == ix.Array {
		return nil
	}
	t := c.typeWithField(c.checkExpr(call.Args[len(call.Args)-1], s), n.Field, want)
	if t == nil {
		return nil
	}
	return defaultIntegerParts(cmp.Or(c.widenCompositeByLiterals(t, litStepElems(call)...), t))
}

// settleReadStep gives the append or with call that e reads an element of the
// type that makes the read yield want. The local that a chain starts from gives
// the type to its calls.
func (c *checker) settleReadStep(e ast.Expr, want ast.Type) {
	if t := c.stepPart(e); want == nil || t == nil || !holdsPolymorphicNumeric(t) {
		return
	}
	switch x := e.(type) {
	case *ast.FieldAccess:
		c.settleReadStep(x.Target, c.typeWithField(c.stepPart(x.Target), x.Field, want))
	case *ast.Index:
		if source := elementSource(x); c.stepPart(source) != nil {
			c.settleReadStep(source, ast.ArrayType{Elem: want})
		} else if !readsLocal(litStepRoot(source)) {
			c.settleLitArrayStepCall(source, ast.ArrayType{Elem: want})
		}
	}
}

// stepPart is the type of the checked read e of an element of an append or a
// with call, or of a part of that element. It is nil for another value.
func (c *checker) stepPart(e ast.Expr) ast.Type {
	switch x := e.(type) {
	case *ast.FieldAccess:
		switch t := c.stepPart(x.Target).(type) {
		case ast.TupleType:
			if i, err := strconv.Atoi(x.Field); err == nil && i >= 0 && i < len(t.Elems) {
				return t.Elems[i]
			}
		case ast.StructType:
			sd, ok := c.info.Structs[t.Name]
			if !ok || len(sd.TypeParams) != len(t.Args) {
				return nil
			}
			sub := map[string]ast.Type{}
			for i, tp := range sd.TypeParams {
				sub[tp] = t.Args[i]
			}
			if decl := structFieldDeclType(sd, x.Field); decl != nil {
				return substituteType(decl, sub)
			}
		}
	case *ast.Index:
		source := elementSource(x)
		if call, ok := source.(*ast.Call); ok && litStepRoot(call) != source && len(call.TypeArgs) == 1 {
			return call.TypeArgs[0]
		}
		t, _ := c.stepPart(source).(ast.ArrayType)
		return t.Elem
	}
	return nil
}

// keepStepsOpen keeps the integer literals of the append and with calls that e
// is a chain of without a type, unless the chain starts from a local. The place
// of a read of e gives the type to them.
func (c *checker) keepStepsOpen(e ast.Expr) {
	if readsLocal(litStepRoot(e)) {
		return
	}
	for {
		call, ok := e.(*ast.Call)
		if !ok {
			return
		}
		fa, ok := call.Callee.(*ast.FieldAccess)
		if !ok || litArrayStepArg(call, fa) < 0 {
			return
		}
		if c.openSteps == nil {
			c.openSteps = map[*ast.Call]bool{}
		}
		c.openSteps[call] = true
		e = fa.Target
	}
}

// takesStepType is true for a stored argument that leaves a type parameter
// open. It takes its type from the receiver, and gives it none. A typed
// branch or element beside an open one gives its type.
func (c *checker) takesStepType(arg ast.Expr, s *scope) bool {
	var values []ast.Expr
	switch n := arg.(type) {
	case *ast.TryOp:
		return c.takesStepType(n.Inner, s)
	case *ast.BlockExpr:
		return n.Tail != nil && c.takesStepType(n.Tail, s)
	case *ast.IfExpr:
		values = []ast.Expr{n.Then, n.Else}
	case *ast.MatchExpr:
		for _, arm := range n.Arms {
			values = append(values, arm.Body)
		}
	case *ast.ArrayLit:
		values = n.Elems
	case *ast.Call:
		id, named := n.Callee.(*ast.Ident)
		if !named {
			return c.givesOpenCall(arg, s)
		}
		if _, variant, _ := c.resolveVariant(id.Name, id.EnumName); !variant {
			return c.givesOpenCall(arg, s)
		}
		values = n.Args
	case *ast.StructLit:
		sd, ok := c.info.Structs[n.TypeName]
		if !ok || n.TypeArgsWritten {
			return false
		}
		for _, f := range n.Fields {
			if ft := structFieldDeclType(sd, f.Name); ft != nil && containsParamType(ft) {
				values = append(values, f.Value)
			}
		}
	default:
		return c.givesOpenCall(arg, s)
	}
	open := false
	for _, v := range values {
		if c.takesStepType(v, s) {
			open = true
		} else if c.typedJoinValue(v) && !c.readsOpenLitLocal(v, s) {
			return false
		}
	}
	return open
}

// readsOpenLitLocal is true when v gives a literal local, or a part of one,
// that has no type yet. v has no check yet, so litCompositeReads does not
// have it.
func (c *checker) readsOpenLitLocal(v ast.Expr, s *scope) bool {
	id, path := c.litPlacePath(joinTail(v))
	if id == nil {
		return false
	}
	decl := s.lookupVarDecl(id.Name)
	return decl != nil && decl.Type != nil && pathIn(decl.Type, path) && holdsPolymorphicNumeric(typeAt(decl.Type, path))
}

// litStepArgType is the element type that the stored argument of an append
// or a with call gives a literal array: the type of a typed argument, or i64
// for an integer literal that does not fit i32. The result is nil for another
// argument, and for an integer literal of a call in openSteps.
func (c *checker) litStepArgType(call *ast.Call, arg ast.Expr, s *scope) ast.Type {
	if c.takesStepType(arg, s) {
		return nil
	}
	t := c.checkExpr(arg, s)
	if settledNumeric(t) {
		return t
	}
	if c.openSteps[call] {
		return nil
	}
	if nt, ok := t.(ast.NumberType); ok && nt.Polymorphic {
		if def := c.polymorphicIntDefault(arg); def.Width == 64 {
			return def
		}
	}
	return nil
}

// litStepArgParts is the type of a composite stored argument of an append or
// a with call, with each wide literal at i64. Its typed and wide parts settle
// the same parts of the literal array, which has elements of the type have. An
// open part of a tuple has the type of the same part of have.
func (c *checker) litStepArgParts(arg ast.Expr, have ast.Type, s *scope) ast.Type {
	if c.takesStepType(arg, s) {
		tuple, isTuple := arg.(*ast.TupleLit)
		at, _ := have.(ast.TupleType)
		if !isTuple || len(at.Elems) != len(tuple.Elems) {
			return nil
		}
		parts := make([]ast.Type, len(at.Elems))
		for i, el := range tuple.Elems {
			if parts[i] = c.litStepArgParts(el, at.Elems[i], s); parts[i] == nil {
				parts[i] = at.Elems[i]
				if !c.takesStepType(el, s) {
					parts[i] = c.checkExpr(el, s)
					parts[i] = cmp.Or(c.widenCompositeByLiterals(parts[i], el), parts[i])
				}
			}
		}
		return ast.TupleType{Elems: parts}
	}
	t := c.checkExpr(arg, s)
	if !isCompositeType(t) {
		return nil
	}
	if w := c.widenCompositeByLiterals(t, arg); w != nil {
		return w
	}
	return t
}

// litStepRoot is the receiver that a chain of append and with calls starts from.
func litStepRoot(e ast.Expr) ast.Expr {
	for {
		call, ok := e.(*ast.Call)
		if !ok {
			return e
		}
		switch callee := call.Callee.(type) {
		case *ast.FieldAccess:
			if litArrayStepArg(call, callee) < 0 {
				return e
			}
			e = callee.Target
		case *ast.Ident:
			// The form of a step that is already checked.
			if len(call.Args) == 0 || callee.Name != "__method_Array_push" && callee.Name != "__method_Array_set" {
				return e
			}
			e = call.Args[0]
		default:
			return e
		}
	}
}

// holdsFloatLiteral is true when an element of lit is a float literal.
func holdsFloatLiteral(lit *ast.ArrayLit) bool {
	for _, el := range lit.Elems {
		if u, ok := el.(*ast.Unary); ok {
			el = u.Operand
		}
		if _, ok := el.(*ast.FloatLit); ok {
			return true
		}
	}
	return false
}

// intLiteralTree is true when e is an integer literal tree that reads no
// literal local.
func (c *checker) intLiteralTree(e ast.Expr) bool {
	locals, open := c.litTreeLocals(e, nil)
	return open && len(locals) == 0
}

// firstLocal is the first of the groups lls that is a literal local, or nil.
// The literal result of a lambda is not one: it can become a float.
func firstLocal(lls []*litLocal) *litLocal {
	for _, ll := range lls {
		if ll.openFloat == nil {
			return ll
		}
	}
	return nil
}

// intLitLocalIn is the first literal local that e reads as an integer where
// want has a float, or nil. An integer local does not become a float.
func (c *checker) intLitLocalIn(e ast.Expr, want ast.Type) *litLocal {
	switch w := want.(type) {
	case ast.FloatType:
		if locals, open := c.litTreeLocals(e, nil); open {
			if ll := firstLocal(locals); ll != nil {
				return ll
			}
		}
	case ast.ArrayType:
		if lit, ok := e.(*ast.ArrayLit); ok {
			for _, el := range lit.Elems {
				if ll := c.intLitLocalIn(el, w.Elem); ll != nil {
					return ll
				}
			}
		}
	}
	return nil
}

// litPrefixScan is how many elements before an array element hold no open
// literal local under the type t. It keeps the scan of an array literal
// linear: each element is read again only when the element type changes.
type litPrefixScan struct {
	t    ast.Type
	done int
}

// intLitLocalBesideFloat is the literal local that makes the element el
// differ from the elements before it: el reads it as an integer where they
// have a float, or one of them reads it where el has a float.
func (c *checker) intLitLocalBesideFloat(scan *litPrefixScan, before []ast.Expr, el ast.Expr, elemT, t ast.Type) *litLocal {
	if ll := c.intLitLocalIn(el, elemT); ll != nil {
		return ll
	}
	switch t.(type) {
	case ast.FloatType, ast.ArrayType:
	default:
		return nil
	}
	if scan.t == nil || !ast.Equal(scan.t, t) {
		*scan = litPrefixScan{t: t}
	}
	for _, prev := range before[scan.done:] {
		if ll := c.intLitLocalIn(prev, t); ll != nil {
			return ll
		}
		scan.done++
	}
	return nil
}

// litWidthIn is t with each open integer type replaced by w.
func litWidthIn(t ast.Type, w ast.NumberType) ast.Type {
	switch x := t.(type) {
	case ast.NumberType:
		if x.Polymorphic {
			return w
		}
	case ast.ArrayType:
		if x.Elem != nil {
			x.Elem = litWidthIn(x.Elem, w)
		}
		return x
	}
	return t
}

// litLocalsInFloatDest reports the elements of lit that have another type
// than its first element, when an element reads an integer literal local in
// the float destination want. The first element gives the array its type, as
// it does when the local has the annotation i32. The result is the type of
// the array, or nil when no element reads such a local.
func (c *checker) litLocalsInFloatDest(lit *ast.ArrayLit, types []ast.Type, want ast.FloatType) ast.Type {
	first := c.intLitLocalIn(lit.Elems[0], want)
	if first == nil && !floatPlace(types[0]) {
		return nil
	}
	mixed := false
	for i, el := range lit.Elems[1:] {
		ll := c.intLitLocalIn(el, want)
		switch {
		case ll == nil && !floatPlace(types[i+1]):
		case first == nil && ll != nil:
			c.afterLitFix(ll, func() {
				c.errfCode(el.Pos(), "E034", "array element: expected %s, got %s", want, ll.width)
			})
			mixed = true
		case first != nil && ll == nil:
			got := ast.Type(ast.FloatType{Width: 64})
			if f, ok := types[i+1].(ast.FloatType); ok && !f.Polymorphic {
				got = f
			}
			c.afterLitFix(first, func() {
				c.errfCode(el.Pos(), "E034", "array element: expected %s, got %s", first.width, got)
			})
		}
	}
	switch {
	case first != nil && first.fixed:
		return ast.ArrayType{Elem: first.width}
	case first != nil:
		return ast.ArrayType{Elem: ast.NumberType{Width: 32, Signed: true}}
	case mixed:
		return ast.ArrayType{Elem: want}
	}
	return nil
}

// heldElemErr is an E034 of an array element whose label waits for a call.
type heldElemErr struct {
	pos       ast.Position
	join, got ast.Type
}

// holdElemErr holds the E034 of the element at pos of the array literal al,
// where the literals before it join to join. The call that al is an argument
// of reports it. It counts as a failure now, so al has no type.
func (c *checker) holdElemErr(al *ast.ArrayLit, pos ast.Position, join, got ast.Type) {
	if c.heldElemErrs == nil {
		c.heldElemErrs = map[*ast.ArrayLit][]heldElemErr{}
	}
	c.heldElemErrs[al] = append(c.heldElemErrs[al], heldElemErr{pos, join, got})
	c.failures++
}

// reportHeldElemErrs reports the held E034 of the array literal argument al
// at the parameter type param. A typed argument of the call settles the
// literal join and a literal bad element to the element type that *sub
// binds. Where only literals bind it, the hint of the destination, hinted,
// settles them.
func (c *checker) reportHeldElemErrs(al *ast.ArrayLit, param ast.Type, sub *map[string]ast.Type, hinted ast.Type) {
	held := c.heldElemErrs[al]
	delete(c.heldElemErrs, al)
	var want ast.Type
	if at, ok := substituteType(param, *sub).(ast.ArrayType); ok && !containsParamType(at.Elem) {
		want = at.Elem
	}
	if ht, ok := hinted.(ast.ArrayType); ok && !containsParamType(ht.Elem) && (want == nil || holdsPolymorphicNumeric(want)) {
		want = ht.Elem
	}
	for _, h := range held {
		label, got := h.join, h.got
		if want != nil && c.elemSettleable(h.join, want) {
			label = want
		}
		if want != nil && holdsPolymorphicNumeric(got) && c.elemSettleable(got, want) {
			got = want
		}
		c.errfCode(h.pos, "E034", "array element: expected %s, got %s", label, got)
	}
}

// literalJoinAt is the type that the E034 of a bad array element names when
// the k elements before it join to join. The destination want settles a join
// of literals, but an integer literal local first in a float destination
// keeps its integer type.
func (c *checker) literalJoinAt(join, want ast.Type, lit *ast.ArrayLit, k int, toFloat bool, floatDest ast.FloatType) ast.Type {
	if !holdsPolymorphicNumeric(join) || !c.joinExpects(want) || !c.elemSettleable(join, want) {
		return c.literalDefaults(join, lit.Elems[:k])
	}
	if toFloat && c.intLitLocalIn(lit.Elems[0], floatDest) != nil {
		return join
	}
	return want
}

// literalDefaults is join, the type of the values es, with each integer
// literal part at i64 where a literal of es in it does not fit i32.
func (c *checker) literalDefaults(join ast.Type, es []ast.Expr) ast.Type {
	if w := c.widenCompositeByLiterals(join, es...); w != nil {
		return w
	}
	return join
}

// fixElemLitLocals gives the type w to each open literal local that an
// element of es reads.
func (c *checker) fixElemLitLocals(es []ast.Expr, w ast.NumberType) {
	for _, el := range es {
		if id, ok := el.(*ast.Ident); ok {
			if ll := c.litIdents[id]; ll != nil && !ll.fixed {
				c.fixLitLocal(ll, w, el.Pos())
			}
		}
	}
}

// floatPlace is true for a float type and for an open number, which a float
// destination makes a float.
func floatPlace(t ast.Type) bool {
	_, float := t.(ast.FloatType)
	return float || isPolymorphicNumeric(t)
}

// afterLitFix runs f when ll has its width.
func (c *checker) afterLitFix(ll *litLocal, f func()) {
	if ll.fixed {
		f()
		return
	}
	ll.onFix = append(ll.onFix, func(ast.NumberType) { f() })
}

// litStepRootLocal is the literal composite local that a chain of append and
// with calls starts from, the identifier that reads it, and the path of the
// array in the local, such as [0] for `t.0.append(x)`.
func (c *checker) litStepRootLocal(e ast.Expr, s *scope) (*ast.Ident, *ast.Var, []int) {
	for {
		call, ok := e.(*ast.Call)
		if !ok {
			break
		}
		fa, ok := call.Callee.(*ast.FieldAccess)
		if !ok || litArrayStepArg(call, fa) < 0 {
			return nil, nil, nil
		}
		e = fa.Target
	}
	id, base := c.litPlacePath(e)
	if id == nil {
		return nil, nil, nil
	}
	decl := s.lookupVarDecl(id.Name)
	if decl == nil || c.litNestedOf[decl] == nil || !pathIn(decl.Type, base) {
		return nil, nil, nil
	}
	if _, array := typeAt(decl.Type, base).(ast.ArrayType); !array {
		return nil, nil, nil
	}
	return id, decl, base
}

// litStepOnLocal is true for a chain of append and with calls on a literal
// array local.
func (c *checker) litStepOnLocal(e ast.Expr, s *scope) bool {
	if _, call := e.(*ast.Call); !call {
		return false
	}
	_, decl, _ := c.litStepRootLocal(e, s)
	return decl != nil
}

// litArrayRooted is true for an array literal, and for an append or a with
// call on one.
func litArrayRooted(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.ArrayLit:
		return true
	case *ast.Call:
		fa, ok := x.Callee.(*ast.FieldAccess)
		return ok && litArrayStepArg(x, fa) >= 0 && litArrayRooted(fa.Target)
	}
	return false
}

// litArrayStepArg is the index of the argument that an append or a with call
// puts in its array, or -1 for another call.
func litArrayStepArg(call *ast.Call, fa *ast.FieldAccess) int {
	switch {
	case fa.Field == "append" && len(call.Args) == 1:
		return 0
	case fa.Field == "with" && len(call.Args) == 2:
		return 1
	}
	return -1
}

// litArrayStep is an append or a with call on the literal array local from,
// or on the array literal or the step recv with the stored argument arg.
type litArrayStep struct {
	from *ast.Var
	base []int
	recv ast.Expr
	arg  ast.Expr
}

// linkLitLocals makes two literal locals one group: the width that one of
// them gets is the width of the other.
func (c *checker) linkLitLocals(a, b *litLocal, pos ast.Position) {
	switch {
	case a == b || a.float != b.float:
	case a.float:
		c.linkLitFloats(a, b)
	case a.fixed:
		c.fixLitLocal(b, a.width, pos)
	case b.fixed:
		c.fixLitLocal(a, b.width, pos)
	default:
		a.onFix = append(a.onFix, func(w ast.NumberType) { c.fixLitLocal(b, w, pos) })
		b.onFix = append(b.onFix, func(w ast.NumberType) { c.fixLitLocal(a, w, pos) })
		a.links, b.links = append(a.links, b), append(b.links, a)
	}
}

func (c *checker) linkLitFloats(a, b *litLocal) {
	switch {
	case a.fixed:
		c.fixLitFloat(b, a.fwidth)
	case b.fixed:
		c.fixLitFloat(a, b.fwidth)
	default:
		a.onFloatFix = append(a.onFloatFix, func(w ast.FloatType) { c.fixLitFloat(b, w) })
		b.onFloatFix = append(b.onFloatFix, func(w ast.FloatType) { c.fixLitFloat(a, w) })
	}
}

// linkLitPart links ll with the literal locals that e reads.
func (c *checker) linkLitPart(ll *litLocal, e ast.Expr, pos ast.Position) {
	if ll.float {
		c.linkLitFloatTree(ll, e)
		return
	}
	locals, _ := c.litTreeLocals(e, nil)
	for _, other := range locals {
		c.linkLitLocals(ll, other, pos)
	}
}

// linkLitOperands makes the literal locals that the two open operands of a
// comparison read one group.
func (c *checker) linkLitOperands(l, r ast.Expr, pos ast.Position) {
	locals, _ := c.litTreeLocals(l, nil)
	locals, _ = c.litTreeLocals(r, locals)
	for _, other := range locals[min(1, len(locals)):] {
		c.linkLitLocals(locals[0], other, pos)
	}
}

// linkLitInitParts links ll with what value gives for the part at path: the
// literal locals that a part reads, and the part of a composite local that a
// part reads.
func (c *checker) linkLitInitParts(ll *litLocal, value ast.Expr, path []int, pos ast.Position) {
	c.walkLitInitParts(value, path, func(e ast.Expr, rest []int) {
		if id, ok := e.(*ast.Ident); ok {
			c.joinOpenPart(ll, id, rest, pos)
		}
		if len(rest) == 0 {
			c.linkLitPart(ll, e, pos)
			return
		}
		if other := c.litPartGroup(e, rest); other != nil {
			c.linkLitLocals(ll, other, pos)
		}
	})
}

// litPartGroup is the open literal group of the part at path of e, a read of a
// composite local or a generic call.
func (c *checker) litPartGroup(e ast.Expr, path []int) *litLocal {
	if call, ok := e.(*ast.Call); ok {
		return c.litCallLeader(call, path)
	}
	return c.litReadPart(e, path)
}

// litCallLeader is the open literal group that the type argument of the
// generic call follows, where its result has that type argument at path.
func (c *checker) litCallLeader(call *ast.Call, path []int) *litLocal {
	_, fn, declared := c.genericCallProjection(call)
	if fn == nil {
		return nil
	}
	at, ok := typeAt(declared, path).(ast.ParamType)
	if !ok {
		return nil
	}
	return c.litFollowLeaders[call][slices.Index(fn.TypeParams, at.Name)]
}

// litReadPart is the literal part at path of the composite local part that e
// reads, such as `p` or `t[0]`.
func (c *checker) litReadPart(e ast.Expr, path []int) *litLocal {
	id, base, tmpl, owner := c.litPlace(e)
	if id == nil {
		return nil
	}
	if tmpl != nil {
		k, rest, ok := tmplParamPath(tmpl, owner, path)
		if !ok {
			return nil
		}
		base, path = append(slices.Clone(base), k), rest
	}
	return c.litPartAt(c.litCompositeReads[id], append(slices.Clone(base), path...))
}

// linkLitNestedParts links each part of the literal array or tuple local r
// with the literal locals that value reads for that part. For an append or a
// with call on a literal array local, the parts are those of that local.
func (c *checker) linkLitNestedParts(r *ast.Var, value ast.Expr, pos ast.Position) {
	for _, ll := range c.litNestedOf[r] {
		c.linkLitInitParts(ll, value, ll.path, pos)
	}
	call, ok := value.(*ast.Call)
	if !ok {
		return
	}
	// The parts that one type parameter of the call gives are one group.
	parts := c.litNestedOf[r]
	for i, a := range parts {
		_, ap := c.litCallParam(call, a.path)
		for _, b := range parts[i+1:] {
			if _, bp := c.litCallParam(call, b.path); ap != "" && ap == bp {
				c.linkLitLocals(a, b, pos)
			}
		}
	}
	step, ok := c.litArraySteps[call]
	if !ok {
		return
	}
	for _, b := range c.litNestedOf[step.from] {
		if !slices.Equal(b.path[:min(len(step.base), len(b.path))], step.base) {
			continue
		}
		for _, a := range c.litNestedOf[r] {
			if slices.Equal(a.path, b.path[len(step.base):]) {
				c.linkLitLocals(a, b, pos)
			}
		}
	}
}

// settleLitPlace gives a literal composite local the type of a typed
// destination of one of its parts, such as `let m: u8 = z[0];`,
// `let y: u8 = t.0;`, `let k: u8 = rows[0][0];` or `let b: u8[] = rows[0];`.
func (c *checker) settleLitPlace(e ast.Expr, hint ast.Type) {
	if !settledNumeric(hint) && !isCompositeType(hint) {
		return
	}
	if fa, ok := e.(*ast.FieldAccess); ok {
		c.settleLitStructField(fa, hint)
	}
	id, path := c.litPlacePath(e)
	if id == nil || len(path) == 0 {
		return
	}
	decl := c.litCompositeReads[id]
	if decl == nil || !pathIn(decl.Type, path) {
		return
	}
	c.settleLitCompositeLocal(id, withTypeAt(decl.Type, path, hint))
}

// settleLitStructField gives a literal struct local the type arguments that
// a typed destination of a field gives, when the type of that field nests a
// type parameter, such as `let z: P[u8] = q.p;` for a field `p: P[T]`, or
// `let b: Box[u8] = q.w.b;` through two fields.
func (c *checker) settleLitStructField(e ast.Expr, hint ast.Type) {
	id, base, tmpl, owner := c.litPlace(e)
	if id == nil || tmpl == nil {
		return
	}
	decl := c.litCompositeReads[id]
	st, ok := typeAt(decl.Type, base).(ast.StructType)
	if !ok || len(owner) != len(st.Args) {
		return
	}
	sub := map[string]ast.Type{}
	if !c.unifyType(tmpl, hint, sub) {
		return
	}
	args := slices.Clone(st.Args)
	for i, tp := range owner {
		if t, ok := sub[tp]; ok {
			args[i] = t
		}
	}
	c.settleLitCompositeLocal(id, withTypeAt(decl.Type, base, ast.StructType{Name: st.Name, Args: args}))
}

// litStructFieldType is the type of the field fa of a literal struct local,
// with the type arguments that the local has now.
func (c *checker) litStructFieldType(fa *ast.FieldAccess) ast.Type {
	if _, err := strconv.Atoi(fa.Field); err == nil {
		return nil
	}
	id, path, tmpl, owner := c.litPlace(fa)
	if id == nil || c.litCompositeReads[id] == nil {
		return nil
	}
	decl := c.litCompositeReads[id]
	if tmpl == nil {
		return typeAt(decl.Type, path)
	}
	st, ok := typeAt(decl.Type, path).(ast.StructType)
	if !ok || len(owner) != len(st.Args) {
		return nil
	}
	sub := make(map[string]ast.Type, len(owner))
	for i, tp := range owner {
		sub[tp] = st.Args[i]
	}
	return substituteType(tmpl, sub)
}

// litPlaceType is the type that the read e of a part of a literal composite
// local has now, when its prior type prior holds an open number.
func (c *checker) litPlaceType(e ast.Expr, prior ast.Type) ast.Type {
	if !holdsPolymorphicNumeric(prior) {
		return nil
	}
	id, path := c.litPlacePath(e)
	if id == nil || len(path) == 0 {
		return nil
	}
	decl := c.litCompositeReads[id]
	if decl == nil || !pathIn(decl.Type, path) {
		return nil
	}
	return typeAt(decl.Type, path)
}

// tryPayloadArg gives the type argument of the operand enum that is the
// payload of the checked `?` e, and that enum. The index is -1 when the
// payload is not a type parameter.
func (c *checker) tryPayloadArg(e *ast.TryOp) (int, ast.EnumType) {
	src, ok := e.SrcEnum.(ast.EnumType)
	if !ok {
		return -1, src
	}
	payload, ok := c.info.TryShapes[src.Name].Ok.(ast.ParamType)
	if !ok || c.info.Enums[src.Name] == nil {
		return -1, src
	}
	return slices.Index(c.info.Enums[src.Name].TypeParams, payload.Name), src
}

// litPlacePath is the local that e reads a part of, and the path of that
// part in the type of the local. An array element has the step 0.
func (c *checker) litPlacePath(e ast.Expr) (*ast.Ident, []int) {
	id, path, tmpl, _ := c.litPlace(e)
	if tmpl != nil {
		return nil, nil
	}
	return id, path
}

// litPlace is litPlacePath that also reads a place inside a field whose type
// nests a type parameter of its struct, such as `w.b` for
// `struct W[T] { b: Box[T] }`. Then tmpl is the type of the place, written in
// the type parameters owner of the struct part at path.
func (c *checker) litPlace(e ast.Expr) (*ast.Ident, []int, ast.Type, []string) {
	switch x := e.(type) {
	case *ast.Ident:
		return x, nil, nil, nil
	case *ast.Index:
		if x.IsString || x.IsSlice {
			return nil, nil, nil, nil
		}
		array := x.Array
		if call, ok := array.(*ast.Call); ok && c.litArraySteps[call].from != nil {
			// The elements that the calls on a local give are of the element type of that local.
			array = litStepRoot(call)
		}
		id, path, tmpl, owner := c.litPlace(array)
		if id == nil || tmpl == nil {
			return id, append(path, 0), nil, nil
		}
		if at, ok := tmpl.(ast.ArrayType); ok {
			return litPlaceStep(id, path, at.Elem, owner)
		}
	case *ast.TryOp:
		id, path, tmpl, owner := c.litPlace(x.Inner)
		i, _ := c.tryPayloadArg(x)
		if id == nil || tmpl != nil || i < 0 {
			return nil, nil, nil, nil
		}
		return id, append(path, i), nil, owner
	case *ast.FieldAccess:
		id, path, tmpl, owner := c.litPlace(x.Target)
		if id == nil {
			return nil, nil, nil, nil
		}
		i, err := strconv.Atoi(x.Field)
		if tmpl == nil && err == nil {
			return id, append(path, i), nil, nil
		}
		if tmpl == nil {
			decl := c.litCompositeReads[id]
			if decl == nil {
				return nil, nil, nil, nil
			}
			st, ok := typeAt(decl.Type, path).(ast.StructType)
			if !ok {
				return nil, nil, nil, nil
			}
			if sd := c.info.Structs[st.Name]; sd != nil && len(sd.TypeParams) == len(st.Args) {
				if f := structField(sd, x.Field); f != nil {
					return litPlaceStep(id, path, f.Type, sd.TypeParams)
				}
			}
			return nil, nil, nil, nil
		}
		if tt, ok := tmpl.(ast.TupleType); ok && err == nil && i < len(tt.Elems) {
			return litPlaceStep(id, path, tt.Elems[i], owner)
		}
		if st, ok := tmpl.(ast.StructType); ok {
			if sd := c.info.Structs[st.Name]; sd != nil && len(sd.TypeParams) == len(st.Args) {
				if f := structField(sd, x.Field); f != nil {
					sub := map[string]ast.Type{}
					for k, tp := range sd.TypeParams {
						sub[tp] = st.Args[k]
					}
					return litPlaceStep(id, path, substituteType(f.Type, sub), owner)
				}
			}
		}
	}
	return nil, nil, nil, nil
}

// litPlaceStep gives the place of type t inside the struct part at path of
// the local id, where t is written in the type parameters owner of that part.
func litPlaceStep(id *ast.Ident, path []int, t ast.Type, owner []string) (*ast.Ident, []int, ast.Type, []string) {
	if pt, ok := t.(ast.ParamType); ok {
		if k := slices.Index(owner, pt.Name); k >= 0 {
			return id, append(slices.Clone(path), k), nil, nil
		}
	}
	for _, tp := range owner {
		if typeMentionsParam(t, tp) {
			return id, path, t, owner
		}
	}
	return nil, nil, nil, nil
}

// tmplParamPath follows rest through the type tmpl to a type parameter in
// owner. It gives the index of that parameter and the rest of the path after
// it.
func tmplParamPath(tmpl ast.Type, owner []string, rest []int) (int, []int, bool) {
	for {
		if pt, ok := tmpl.(ast.ParamType); ok {
			k := slices.Index(owner, pt.Name)
			return k, rest, k >= 0
		}
		if len(rest) == 0 {
			return 0, nil, false
		}
		switch x := tmpl.(type) {
		case ast.ArrayType:
			tmpl = x.Elem
		case ast.TupleType:
			if rest[0] >= len(x.Elems) {
				return 0, nil, false
			}
			tmpl = x.Elems[rest[0]]
		case ast.StructType:
			if rest[0] >= len(x.Args) {
				return 0, nil, false
			}
			tmpl = x.Args[rest[0]]
		case ast.EnumType:
			if rest[0] >= len(x.Args) {
				return 0, nil, false
			}
			tmpl = x.Args[rest[0]]
		default:
			return 0, nil, false
		}
		rest = rest[1:]
	}
}

func structField(sd *ast.StructDecl, name string) *ast.Param {
	for i := range sd.Fields {
		if sd.Fields[i].Name == name {
			return &sd.Fields[i]
		}
	}
	return nil
}

// pathIn is true when each step of path names an array element or a tuple
// part of t.
func pathIn(t ast.Type, path []int) bool {
	for _, i := range path {
		switch x := t.(type) {
		case ast.ArrayType:
			t = x.Elem
		case ast.TupleType:
			if i < 0 || i >= len(x.Elems) {
				return false
			}
			t = x.Elems[i]
		case ast.StructType:
			if i < 0 || i >= len(x.Args) {
				return false
			}
			t = x.Args[i]
		default:
			return false
		}
	}
	return true
}

// settledNumeric is true for an integer or float type that is not polymorphic.
func settledNumeric(t ast.Type) bool {
	switch x := t.(type) {
	case ast.NumberType:
		return !x.Polymorphic
	case ast.FloatType:
		return !x.Polymorphic
	}
	return false
}

func literalNominalArgs(t ast.Type) (string, []ast.Type) {
	switch t := t.(type) {
	case ast.StructType:
		return t.Name, t.Args
	case ast.EnumType:
		return t.Name, t.Args
	}
	return "", nil
}

func (c *checker) bindEnumLiteralPayloads(tag ast.Expr, ed *ast.EnumDecl, variant *ast.EnumVariant, bindings []string, types []ast.Type, patterns []*ast.TuplePatElem, armScope *scope, lls []*litLocal) {
	for p, payload := range variant.Payloads {
		if p < len(patterns) && patterns[p] != nil {
			if p < len(types) {
				c.bindLitPayloadPattern(tag, ed, payload, patterns[p], &types[p], armScope)
			}
			continue
		}
		param, ok := payload.(ast.ParamType)
		if !ok || p >= len(bindings) || p >= len(types) || bindings[p] == "" || bindings[p] == "_" {
			continue
		}
		for i, name := range ed.TypeParams {
			if name == param.Name && (i >= len(lls) || lls[i] == nil) {
				c.bindLitPayloadParts(tag, i, bindings[p], &types[p], armScope)
			}
			if name != param.Name || i >= len(lls) || lls[i] == nil {
				continue
			}
			decl := &ast.Var{Name: bindings[p], Type: types[p], P: tag.Pos()}
			c.bindLitPart(lls[i], decl, armScope, func(w ast.Type) {
				decl.Type = w
				types[p] = w
				armScope.set(decl.Name, w)
			})
		}
	}
}

// litAt gives the path in the type of a literal local of the part at path of a
// value inside that local. It is false when no type argument gives the part.
type litAt func(path []int) ([]int, bool)

// under is the place of the element k of the value at at.
func (at litAt) under(k int) litAt {
	return func(path []int) ([]int, bool) { return at(append([]int{k}, path...)) }
}

// declared is the place of a value of the declared type tmpl, which names the
// type parameters params of the struct or enum at at.
func (at litAt) declared(tmpl ast.Type, params []string) litAt {
	return func(path []int) ([]int, bool) {
		k, rest, ok := tmplParamPath(tmpl, params, path)
		if !ok {
			return nil, false
		}
		return at(append([]int{k}, rest...))
	}
}

// bindLitPayloadPattern binds each name of a pattern on a payload of the
// declared type payload, such as `Some((x, y))`, to the literal part of the
// enum local tag at its place. t is the type of the payload.
func (c *checker) bindLitPayloadPattern(tag ast.Expr, ed *ast.EnumDecl, payload ast.Type, pat *ast.TuplePatElem, t *ast.Type, armScope *scope) {
	owner, _ := c.litTagArgPath(tag, 0)
	if owner == nil {
		return
	}
	at := litAt(func(path []int) ([]int, bool) {
		_, base := c.litTagArgPath(tag, path[0])
		return append(slices.Clone(base), path[1:]...), base != nil
	})
	c.bindLitPattern(owner, at.declared(payload, ed.TypeParams), pat, t, armScope, tag.Pos())
}

// bindLitPayloadParts gives the binding name of a composite payload the
// literal parts that the enum local tag holds under its type argument arg.
func (c *checker) bindLitPayloadParts(tag ast.Expr, arg int, name string, t *ast.Type, armScope *scope) {
	if owner, base := c.litTagArgPath(tag, arg); owner != nil {
		c.bindLitName(owner, func(path []int) ([]int, bool) { return append(slices.Clone(base), path...), true }, name, t, armScope, tag.Pos())
	}
}

// bindLitName binds name, a value of type t at the place at of owner, to the
// literal parts of owner. Each part of a composite links with the part of owner.
func (c *checker) bindLitName(owner *ast.Var, at litAt, name string, t *ast.Type, armScope *scope, pos ast.Position) {
	part := func(path []int) *litLocal {
		if full, ok := at(path); ok {
			return c.litPartAt(owner, full)
		}
		return nil
	}
	decl := &ast.Var{Name: name, Type: *t, P: pos}
	if !isCompositeType(*t) {
		if ll := part(nil); ll != nil {
			c.bindLitPart(ll, decl, armScope, func(w ast.Type) {
				decl.Type = w
				*t = w
				armScope.set(name, w)
			})
		}
		return
	}
	var parts []*litLocal
	for _, path := range numberPaths(*t, nil) {
		b := part(path)
		if b == nil {
			continue
		}
		a := &litLocal{decl: decl, scope: armScope, arg: -1, path: path, float: b.float}
		parts = append(parts, a)
		retype := func(w ast.Type) {
			*t = withTypeAt(*t, a.path, w)
			decl.Type = *t
			c.info.VarTypes[decl] = *t
			armScope.set(name, *t)
		}
		if a.float {
			a.onFloatFix = append(a.onFloatFix, func(w ast.FloatType) { retype(w) })
		} else {
			a.onFix = append(a.onFix, func(w ast.NumberType) { retype(w) })
		}
		c.linkLitLocals(a, b, pos)
	}
	if parts == nil {
		return
	}
	armScope.bindVar(name, decl.Type, decl)
	if c.litNestedOf == nil {
		c.litNestedOf = map[*ast.Var][]*litLocal{}
	}
	c.litNestedOf[decl] = parts
	c.litLocals = append(c.litLocals, parts...)
}

// bindTupleLiteralParts binds each name of a tuple pattern to its literal
// part of the scrutinee tag: a part of the literal local that tag reads, or
// a part of holder, the hidden local of a literal scrutinee.
func (c *checker) bindTupleLiteralParts(tag ast.Expr, holder *ast.Var, elems []ast.TuplePatElem, types []ast.Type, armScope *scope) {
	if holder != nil {
		c.bindLitPatternParts(holder, nil, elems, types, armScope, tag.Pos())
		return
	}
	id, path := c.litPlacePath(tag)
	if id == nil {
		return
	}
	c.bindLitPatternParts(c.litCompositeReads[id], path, elems, types, armScope, tag.Pos())
}

// structScrutinee is a hidden literal struct local that holds tag, a struct
// scrutinee, so that the names of a struct pattern follow their first use. It
// is nil when tag holds no literal part.
func (c *checker) structScrutinee(tag ast.Expr, st ast.StructType, s *scope) *ast.Var {
	holder := &ast.Var{P: tag.Pos(), Name: c.destructTempName(tag.Pos()), Type: st, Init: tag}
	c.beginLitCompositeLocal(holder, st.Args, s)
	c.beginLitNestedLocal(holder, s)
	if c.litCompositeOf[holder] == nil && c.litNestedOf[holder] == nil {
		return nil
	}
	return holder
}

// bindStructLiteralField binds name to the literal part that a struct
// pattern takes from field of holder, the hidden local of the scrutinee.
func (c *checker) bindStructLiteralField(holder *ast.Var, field, name string, t *ast.Type, armScope *scope) {
	if holder == nil {
		return
	}
	armScope.bindVar(holder.Name, holder.Type, holder)
	v := &ast.Var{P: holder.P, Name: name, Type: *t}
	c.bindDestructuredPart(holder, field, v, armScope, func(w ast.Type) { *t = w })
}

// literalScrutinee is a hidden literal tuple local that holds tag, a tuple
// scrutinee that is not a place, so that the names of a tuple pattern follow
// their first use. It is nil when tag is a place or holds no literal part.
// A wide literal widens its part of tup, the same as in a `let`.
func (c *checker) literalScrutinee(tag ast.Expr, tup ast.TupleType, s *scope) (*ast.Var, ast.TupleType) {
	if id, _ := c.litPlacePath(tag); id != nil {
		return nil, tup
	}
	if widened, ok := c.widenCompositeByLiterals(tup, tag).(ast.TupleType); ok {
		c.settleNumeric(tag, widened)
		tup = widened
	}
	holder := &ast.Var{P: tag.Pos(), Type: tup, Init: tag}
	c.beginLitNestedLocal(holder, s)
	if c.litNestedOf[holder] == nil {
		return nil, tup
	}
	return holder, tup
}

// bindLitPatternParts binds the names of the elements of a tuple pattern on the
// part at path of owner.
func (c *checker) bindLitPatternParts(owner *ast.Var, path []int, elems []ast.TuplePatElem, types []ast.Type, armScope *scope, pos ast.Position) {
	at := litAt(func(rest []int) ([]int, bool) { return append(slices.Clone(path), rest...), true })
	for k := range min(len(elems), len(types)) {
		c.bindLitPattern(owner, at.under(k), &elems[k], &types[k], armScope, pos)
	}
}

// bindLitPattern binds each name of the pattern el, which matches the value of
// type t at the place at of owner, to the literal parts of owner.
func (c *checker) bindLitPattern(owner *ast.Var, at litAt, el *ast.TuplePatElem, t *ast.Type, armScope *scope, pos ast.Position) {
	if el.AtBinding != "" {
		c.bindLitName(owner, at, el.AtBinding, t, armScope, pos)
	}
	if el.Nested != nil {
		for k := range min(len(el.Nested), len(el.NestedTypes)) {
			c.bindLitPattern(owner, at.under(k), &el.Nested[k], &el.NestedTypes[k], armScope, pos)
		}
		return
	}
	if el.VariantName == "" {
		if el.Name != "" && !el.IsWildcard && el.Literal == nil && *t != nil {
			c.bindLitName(owner, at, el.Name, t, armScope, pos)
		}
		return
	}
	for i, name := range el.VariantBindings {
		if i >= len(el.VariantBindingTypes) || el.VariantBindingTypes[i] == nil {
			continue
		}
		tmpl, params := c.patternBindingDecl(el, *t, i)
		if tmpl == nil {
			continue
		}
		in := at.declared(tmpl, params)
		if i < len(el.VariantPayloads) && el.VariantPayloads[i] != nil {
			c.bindLitPattern(owner, in, el.VariantPayloads[i], &el.VariantBindingTypes[i], armScope, pos)
		} else if name != "" && name != "_" {
			c.bindLitName(owner, in, name, &el.VariantBindingTypes[i], armScope, pos)
		}
	}
}

// patternBindingDecl is the declared type of binding i of the struct or variant
// pattern el on a value of type t, and the type parameters that it names.
func (c *checker) patternBindingDecl(el *ast.TuplePatElem, t ast.Type, i int) (ast.Type, []string) {
	switch t := t.(type) {
	case ast.StructType:
		sd := c.info.Structs[t.Name]
		if sd == nil {
			return nil, nil
		}
		field := patternFields(el.VariantBindings, el.VariantFieldNames)[i]
		if f := structField(sd, field); f != nil {
			return f.Type, sd.TypeParams
		}
	case ast.EnumType:
		ed := c.info.Enums[t.Name]
		if ed == nil {
			return nil, nil
		}
		for _, v := range ed.Variants {
			if v.Name == el.VariantName && i < len(v.Payloads) {
				return v.Payloads[i], ed.TypeParams
			}
		}
	}
	return nil, nil
}

// bindStructLiteralPattern binds each name of pat, the pattern on field of
// holder, the hidden local of the scrutinee, to the literal parts of holder.
func (c *checker) bindStructLiteralPattern(holder *ast.Var, field string, pat *ast.TuplePatElem, t *ast.Type, armScope *scope) {
	if holder == nil {
		return
	}
	sd := c.info.Structs[holder.Type.(ast.StructType).Name]
	root := litAt(func(path []int) ([]int, bool) { return path, true })
	c.bindLitPattern(holder, root.declared(structField(sd, field).Type, sd.TypeParams), pat, t, armScope, holder.P)
}

// bindDestructuredPart binds v, the name that a destructure takes from field
// of its holder, to the literal part of the holder that the field reads. A
// composite name reads its part of the holder as a literal local of its own.
// settled, when it is not nil, takes the type that a scalar part settles to.
func (c *checker) bindDestructuredPart(holder *ast.Var, field string, v *ast.Var, s *scope, settled func(ast.Type)) {
	if c.litNestedOf[holder] == nil && c.litCompositeOf[holder] == nil {
		return
	}
	id := &ast.Ident{P: v.P, Name: holder.Name}
	c.noteLitIdent(id, holder.Type, holder)
	read := &ast.FieldAccess{P: v.P, Target: id, Field: field}
	if ll := c.litReadPart(read, nil); ll != nil {
		c.bindLitPart(ll, v, s, func(w ast.Type) {
			v.Type = w
			c.info.VarTypes[v] = w
			s.set(v.Name, w)
			if settled != nil {
				settled(w)
			}
		})
		return
	}
	if !isCompositeType(v.Type) {
		return
	}
	c.checkExpr(read, s)
	v.Init = read
	s.bindVar(v.Name, v.Type, v)
	switch t := v.Type.(type) {
	case ast.StructType:
		c.beginLitCompositeLocal(v, t.Args, s)
	case ast.EnumType:
		c.beginLitCompositeLocal(v, t.Args, s)
	}
	c.beginLitNestedLocal(v, s)
}

// bindLitPart binds decl to the part ll of a literal local. The binding takes
// the width that the part gets, through set.
func (c *checker) bindLitPart(ll *litLocal, decl *ast.Var, s *scope, set func(ast.Type)) {
	s.bindVar(decl.Name, decl.Type, decl)
	if c.litLocalOf == nil {
		c.litLocalOf = map[*ast.Var]*litLocal{}
		c.litIdents = map[*ast.Ident]*litLocal{}
	}
	c.litLocalOf[decl] = ll
	if ll.float {
		if ll.fixed {
			set(ll.fwidth)
		} else {
			ll.onFloatFix = append(ll.onFloatFix, func(w ast.FloatType) { set(w) })
		}
		return
	}
	if ll.fixed {
		set(ll.width)
	} else {
		ll.onFix = append(ll.onFix, func(w ast.NumberType) { set(w) })
	}
}

// litNestedPart is the literal part of the tuple or array local owner at path.
func (c *checker) litNestedPart(owner *ast.Var, path []int) *litLocal {
	for _, ll := range c.litNestedOf[owner] {
		if slices.Equal(ll.path, path) {
			return ll
		}
	}
	return nil
}

// litTagArgPath gives the literal local that the match scrutinee tag reads,
// and the path in its type of the type argument arg of the enum of tag.
func (c *checker) litTagArgPath(tag ast.Expr, arg int) (*ast.Var, []int) {
	id, base, tmpl, owner := c.litPlace(tag)
	if id == nil || arg < 0 || c.litCompositeReads[id] == nil {
		return nil, nil
	}
	if tmpl == nil {
		return c.litCompositeReads[id], append(slices.Clone(base), arg)
	}
	et, ok := tmpl.(ast.EnumType)
	if !ok || arg >= len(et.Args) {
		return nil, nil
	}
	k, rest, ok := tmplParamPath(et.Args[arg], owner, nil)
	if !ok {
		return nil, nil
	}
	return c.litCompositeReads[id], append(append(slices.Clone(base), k), rest...)
}

// litTagParts gives, for each of the n type arguments of the enum of the
// match scrutinee tag, the literal part of the local that tag reads.
func (c *checker) litTagParts(tag ast.Expr, n int) []*litLocal {
	var parts []*litLocal
	for i := range n {
		owner, path := c.litTagArgPath(tag, i)
		if owner == nil {
			continue
		}
		ll := c.litNestedPart(owner, path)
		if top := c.litCompositeOf[owner]; ll == nil && len(path) == 1 && path[0] < len(top) {
			ll = top[path[0]]
		}
		if ll == nil {
			continue
		}
		if parts == nil {
			parts = make([]*litLocal, n)
		}
		parts[i] = ll
	}
	return parts
}

func (c *checker) enumLiteralLocals(tag ast.Expr, et ast.EnumType, s *scope) []*litLocal {
	if id, ok := tag.(*ast.Ident); ok {
		return c.litCompositeOf[c.litCompositeReads[id]]
	}
	if id, _, _, _ := c.litPlace(tag); id != nil {
		return c.litTagParts(tag, len(et.Args))
	}
	decl := &ast.Var{Type: et, Init: tag, P: tag.Pos()}
	c.beginLitCompositeLocal(decl, et.Args, s)
	return c.litCompositeOf[decl]
}

func (c *checker) litCompositeType(id *ast.Ident) ast.Type {
	if decl := c.litCompositeReads[id]; decl != nil {
		return decl.Type
	}
	return nil
}

func (c *checker) noteLitIdent(id *ast.Ident, t ast.Type, decl *ast.Var) {
	if _, open := c.openBinders[decl]; open {
		c.openBinderReads[id] = decl
		return
	}
	if decl == nil || c.litLocalOf == nil && c.litCompositeOf == nil && c.litNestedOf == nil && c.openEnumLocals == nil {
		return
	}
	if c.litCompositeOf[decl] != nil || c.litNestedOf[decl] != nil || c.openEnumLocals[decl] != nil {
		c.litCompositeReads[id] = decl
		return
	}
	if ft, ok := t.(ast.FloatType); ok && ft.Polymorphic {
		if ll := c.litLocalOf[decl]; ll != nil && ll.float {
			if c.litFloatIdents == nil {
				c.litFloatIdents = map[*ast.Ident]*litLocal{}
			}
			c.litFloatIdents[id] = ll
		}
		return
	}
	if nt, ok := t.(ast.NumberType); !ok || !nt.Polymorphic {
		return
	}
	if ll := c.litLocalOf[decl]; ll != nil {
		c.litIdents[id] = ll
	}
}

func (c *checker) restampLitCaptures(caps []ast.Param, s *scope) {
	if c.litLocalOf == nil && c.litCompositeOf == nil {
		return
	}
	for i := range caps {
		if _, args := literalNominalArgs(caps[i].Type); args != nil {
			c.restampLitCompositeCapture(&caps[i], args, c.lookupLitDecl(caps[i].Name, s))
			continue
		}
		if ft, ok := caps[i].Type.(ast.FloatType); ok && ft.Polymorphic {
			ll := c.litLocalOf[c.lookupLitDecl(caps[i].Name, s)]
			switch {
			case ll == nil || !ll.float:
			case ll.fixed:
				caps[i].Type = ll.fwidth
			default:
				ll.onFloatFix = append(ll.onFloatFix, func(w ast.FloatType) { caps[i].Type = w })
			}
			continue
		}
		if nt, ok := caps[i].Type.(ast.NumberType); !ok || !nt.Polymorphic {
			continue
		}
		ll := c.litLocalOf[c.lookupLitDecl(caps[i].Name, s)]
		switch {
		case ll == nil:
		case ll.fixed:
			caps[i].Type = ll.width
		default:
			ll.onFix = append(ll.onFix, func(w ast.NumberType) { caps[i].Type = w })
		}
	}
}

func (c *checker) restampLitCompositeCapture(cp *ast.Param, originalArgs []ast.Type, decl *ast.Var) {
	for k, ll := range c.litCompositeOf[decl] {
		if ll == nil || k >= len(originalArgs) {
			continue
		}
		k := k
		set := func(w ast.Type) {
			name, current := literalNominalArgs(cp.Type)
			if name == "" || k >= len(current) {
				return
			}
			args := append([]ast.Type(nil), current...)
			args[k] = w
			if _, ok := cp.Type.(ast.EnumType); ok {
				cp.Type = ast.EnumType{Name: name, Args: args}
			} else {
				cp.Type = ast.StructType{Name: name, Args: args}
			}
		}
		switch {
		case ll.float && ll.fixed:
			set(ll.fwidth)
		case ll.float:
			ll.onFloatFix = append(ll.onFloatFix, func(w ast.FloatType) { set(w) })
		case ll.fixed:
			set(ll.width)
		default:
			ll.onFix = append(ll.onFix, func(w ast.NumberType) { set(w) })
		}
	}
}

func (c *checker) lookupLitDecl(name string, s *scope) *ast.Var {
	decl := s.lookupVarDecl(name)
	for j := len(c.captureChain) - 1; decl == nil && j >= 0; j-- {
		if ent := c.captureChain[j]; ent.scope != nil {
			decl = ent.scope.lookupVarDecl(name)
		}
	}
	return decl
}

// noteLitDefault notes that the default of a literal types the local, the
// literal or the array literal n, so that a recheck can give n no type again.
func (c *checker) noteLitDefault(n ast.Node) {
	if !c.litDefaulting {
		return
	}
	switch x := n.(type) {
	case *ast.Var:
		c.info.litDefaults = append(c.info.litDefaults, func() { x.Type = nil })
	case *ast.ArrayLit:
		was := x.ElemType
		c.info.litDefaults = append(c.info.litDefaults, func() { x.ElemType = was })
	case *ast.NumberLit:
		was := *x
		c.info.litDefaults = append(c.info.litDefaults, func() { *x = was })
	case *ast.FloatLit:
		was := *x
		c.info.litDefaults = append(c.info.litDefaults, func() { *x = was })
	}
}

func (c *checker) fixLitLocal(ll *litLocal, w ast.NumberType, pos ast.Position) {
	w = ast.NumberType{Width: w.Width, Signed: w.Signed}
	if ll.fixed {
		if !ast.Equal(ll.width, w) && ll.decl != nil {
			c.errfCode(pos, "E003", "cannot use %q as %s: its type was already inferred as %s", ll.decl.Name, w, ll.width)
		}
		return
	}
	ll.fixed = true
	ll.width = w
	if ll.decl == nil {
	} else if ll.path != nil {
		c.retypeLitPath(ll, w)
	} else if ll.arg >= 0 {
		if et, ok := ll.decl.Type.(ast.EnumType); ok {
			args := append([]ast.Type(nil), et.Args...)
			args[ll.arg] = w
			nt := ast.EnumType{Name: et.Name, Args: args}
			ll.decl.Type = nt
			c.info.VarTypes[ll.decl] = nt
			if ll.scope.vars[ll.decl.Name] == ll.decl {
				ll.scope.set(ll.decl.Name, nt)
			}
			c.settleNumeric(ll.decl.Init, nt)
		} else {
			c.fixLitStructArg(ll, w)
		}
	} else {
		c.noteLitDefault(ll.decl)
		ll.decl.Type = w
		c.info.VarTypes[ll.decl] = w
		if ll.scope.vars[ll.decl.Name] == ll.decl {
			ll.scope.set(ll.decl.Name, w)
		}
		c.settleInt(ll.decl.Init, w)
	}
	for _, f := range ll.onFix {
		f(w)
	}
	ll.onFix = nil
}

// fixLitFloat gives a float literal local, or a float argument of a literal
// enum local, the width of its first use.
func (c *checker) fixLitFloat(ll *litLocal, w ast.FloatType) {
	if ll.fixed {
		return
	}
	if ll.path != nil {
		c.fixLitFloatLocal(ll, w)
		return
	}
	ll.fixed = true
	ll.fwidth = ast.FloatType{Width: w.Width}
	var nt ast.Type = ll.fwidth
	if ll.decl == nil {
		for _, f := range ll.onFloatFix {
			f(ll.fwidth)
		}
		ll.onFloatFix = nil
		return
	}
	if ll.arg >= 0 {
		name, current := literalNominalArgs(ll.decl.Type)
		args := append([]ast.Type(nil), current...)
		args[ll.arg] = ll.fwidth
		if _, ok := ll.decl.Type.(ast.EnumType); ok {
			nt = ast.EnumType{Name: name, Args: args}
		} else {
			nt = ast.StructType{Name: name, Args: args}
			c.stampLitStructFloat(ll, args)
		}
	}
	ll.decl.Type = nt
	c.info.VarTypes[ll.decl] = nt
	if ll.scope.vars[ll.decl.Name] == ll.decl {
		ll.scope.set(ll.decl.Name, nt)
	}
	c.settleNumeric(ll.decl.Init, nt)
	for _, f := range ll.onFloatFix {
		f(ll.fwidth)
	}
	ll.onFloatFix = nil
}

// stampLitStructFloat gives a struct literal the type arguments of its local
// once a float argument is fixed.
func (c *checker) stampLitStructFloat(ll *litLocal, args []ast.Type) {
	sl, ok := ll.decl.Init.(*ast.StructLit)
	sd := c.info.Structs[literalName(ll.decl.Type)]
	if !ok || sd == nil || ll.arg >= len(sd.TypeParams) {
		return
	}
	sl.TypeArgs = append([]ast.Type(nil), args...)
	for _, e := range c.structParamExprs(sd, sd.TypeParams[ll.arg], []ast.Expr{sl}) {
		// A field that reads an integer literal local stays an integer.
		if !c.readsIntLitLocal(e) {
			c.settleFloat(e, ll.fwidth)
		}
	}
}

func literalName(t ast.Type) string {
	name, _ := literalNominalArgs(t)
	return name
}

// fixLitFloatLocal gives a nested float literal of a local the width w.
func (c *checker) fixLitFloatLocal(ll *litLocal, w ast.FloatType) {
	ll.fixed = true
	ll.fwidth = ast.FloatType{Width: w.Width}
	c.retypeLitPath(ll, ll.fwidth)
	for _, f := range ll.onFloatFix {
		f(ll.fwidth)
	}
	ll.onFloatFix = nil
}

// retypeLitPath sets the part at ll.path of the local's type to w. A
// payload binding has no value of its own.
func (c *checker) retypeLitPath(ll *litLocal, w ast.Type) {
	nt := withTypeAt(ll.decl.Type, ll.path, w)
	ll.decl.Type = nt
	c.info.VarTypes[ll.decl] = nt
	if ll.scope.vars[ll.decl.Name] == ll.decl {
		ll.scope.set(ll.decl.Name, nt)
	}
	if ll.decl.Init != nil {
		c.settleNumeric(ll.decl.Init, nt)
	}
}

func (c *checker) fixLitStructArg(ll *litLocal, w ast.NumberType) {
	st := ll.decl.Type.(ast.StructType)
	args := append([]ast.Type(nil), st.Args...)
	args[ll.arg] = w
	nt := ast.StructType{Name: st.Name, Args: args}
	ll.decl.Type = nt
	c.info.VarTypes[ll.decl] = nt
	if ll.scope.vars[ll.decl.Name] == ll.decl {
		ll.scope.set(ll.decl.Name, nt)
	}
	sl, ok := ll.decl.Init.(*ast.StructLit)
	if !ok {
		c.settleNumeric(ll.decl.Init, nt)
		return
	}
	sd := c.info.Structs[st.Name]
	if sd == nil || ll.arg >= len(sd.TypeParams) {
		return
	}
	sl.TypeArgs = append([]ast.Type(nil), args...)
	for _, e := range c.structParamExprs(sd, sd.TypeParams[ll.arg], []ast.Expr{sl}) {
		c.settleInt(e, w)
	}
	c.stampInnerStructLits(sl, nt)
}

// stampInnerStructLits gives each struct literal in a field of sl the type
// arguments that t, the type of sl, gives to that field.
func (c *checker) stampInnerStructLits(sl *ast.StructLit, t ast.StructType) {
	fieldT := c.instanceFieldTypes(sl, t)
	for _, f := range sl.Fields {
		inner, ok := f.Value.(*ast.StructLit)
		ft, isStruct := fieldT[f.Name].(ast.StructType)
		if !ok || !isStruct || inner.TypeArgsWritten || inner.TypeName != ft.Name {
			continue
		}
		inner.TypeArgs = keepSettledArgs(inner.TypeArgs, ft.Args)
		c.stampInnerStructLits(inner, ft)
	}
}

func (c *checker) settleLitLocals(body *ast.Block) {
	defer func() { c.onLitSettled = nil }()
	if len(c.litLocals) == 0 {
		return
	}
	c.propagateLitLocals(body)
	c.settleWideReceivers(0)
	for {
		c.propagateLitLocals(body)
		var open *litLocal
		for _, ll := range c.litLocals {
			if !ll.fixed && (!ll.float || len(ll.onFloatFix) > 0 || c.floatPartHoldsInteger(ll)) {
				open = ll
				break
			}
		}
		if open == nil {
			break
		}
		c.litDefaulting = true
		if open.float {
			c.fixLitFloat(open, ast.FloatType{Width: 64})
		} else {
			c.fixLitLocal(open, c.litGroupDefault(open), open.decl.P)
		}
		c.litDefaulting = false
	}
	c.propagateLitLocals(body)
	c.stampLitArraySteps()
	for _, f := range c.onLitSettled {
		f()
	}
	c.litLocals = nil
	c.litLocalOf = nil
	c.litIdents = nil
	c.litCalls = nil
	c.litLambdaResults = nil
	c.litFuncValues = nil
	c.litFuncKeep = nil
	c.litFuncFollowed = nil
	c.litFloatIdents = nil
	c.litFloatFields = nil
	c.litCompositeOf = nil
	c.litNestedOf = nil
	c.litFields = nil
	c.litCompositeReads = nil
	c.litRecvCalls = nil
	c.litFollowCalls = nil
	c.litFollowLeaders = nil
	c.litArraySteps = nil
}

// floatPartHoldsInteger is true when an integer literal, or an integer
// literal local, gives the float part ll of a composite local, such as the 2
// of `idt([2])` beside `[2.5]`. The default of the part makes that literal a
// float, and reads that local as a float.
func (c *checker) floatPartHoldsInteger(ll *litLocal) bool {
	path := ll.path
	if path == nil && ll.arg >= 0 {
		path = []int{ll.arg}
	}
	if ll.decl == nil || ll.decl.Init == nil || path == nil {
		return false
	}
	holds := false
	c.walkLitInitParts(ll.decl.Init, path, func(part ast.Expr, rest []int) {
		holds = holds || len(rest) == 0 && (c.intLiteralTree(part) || c.readsIntLitLocal(part) || c.holdsArmLocal(part)) || c.readsIntLitPart(part, rest)
	})
	return holds
}

// readsIntLitPart reports whether e reads a composite literal local, or a part
// of one, whose part at path is an integer literal part.
func (c *checker) readsIntLitPart(e ast.Expr, path []int) bool {
	id, base := c.litPlacePath(e)
	if id == nil || len(path) == 0 || c.litCompositeReads[id] == nil {
		return false
	}
	ll := c.litPartOf(c.litCompositeReads[id], append(slices.Clone(base), path...))
	return ll != nil && !ll.float
}

// stampLitArraySteps gives each append or with call on a literal array
// local, and its stored argument, the element type that the local settled to. A
// use after the call can settle the local, so the type that the call recorded
// can be the default.
func (c *checker) stampLitArraySteps() {
	for call := range c.litArraySteps {
		c.stampLocalStep(call)
	}
}

// stampLocalStep is stampLitArraySteps for one call.
func (c *checker) stampLocalStep(call *ast.Call) {
	step := c.litArraySteps[call]
	if step.from == nil || !pathIn(step.from.Type, step.base) {
		return
	}
	arr, ok := typeAt(step.from.Type, step.base).(ast.ArrayType)
	if !ok || holdsPolymorphicNumeric(arr.Elem) || len(call.TypeArgs) != 1 {
		return
	}
	c.settleNumeric(call.Args[len(call.Args)-1], arr.Elem)
	c.stampLitArrayStep(call, arr)
}

func (c *checker) propagateLitLocals(body *ast.Block) {
	for {
		before := c.fixedLitLocals()
		ast.Walk(body, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.Var:
				if ll := c.litLocalOf[x]; ll != nil && !ll.float {
					c.settleLitGroup(ll, x.Init)
				}
				if id, ok := x.Init.(*ast.Ident); ok {
					c.linkLitCompositeCopy(x, c.litCompositeReads[id], id.P)
				}
			case *ast.Assign:
				if id, ok := x.Target.(*ast.Ident); ok {
					if ll := c.litIdents[id]; ll != nil {
						c.settleLitGroup(ll, x.Value)
					}
				}
			case *ast.Binary:
				c.settleLitBinary(x)
			case *ast.Call:
				c.settleLitCall(x)
			case *ast.CastExpr:
				if nt, ok := x.InnerType.(ast.NumberType); ok && nt.Polymorphic {
					if w, ok := c.litGroupWidth(nil, x.Inner); ok {
						c.settleInt(x.Inner, w)
						x.InnerType = w
					}
				}
			}
			return true
		})
		if c.fixedLitLocals() == before {
			return
		}
	}
}

// litInitParts is the expressions inside an array or tuple literal that give
// the part of its type at path.
func (c *checker) litInitParts(e ast.Expr, path []int) []ast.Expr {
	var out []ast.Expr
	c.walkLitInitParts(e, path, func(x ast.Expr, rest []int) {
		if len(rest) == 0 {
			out = append(out, x)
		}
	})
	return out
}

// walkLitInitParts calls visit with each expression inside e that gives the
// part of its type at path, and with the rest of path inside that expression.
// The rest is not empty when the expression is not a literal, such as a local.
// It looks through a block tail and the branches of an if or a match. An append or a with call on an array literal gives the parts of the literal
// and of the stored argument.
func (c *checker) walkLitInitParts(e ast.Expr, path []int, visit func(ast.Expr, []int)) {
	if len(path) == 0 {
		visit(e, nil)
		return
	}
	if construction, ok := c.info.EnumConstructions[e]; ok {
		// A unit variant, such as `None`, has no part.
		if call, ok := e.(*ast.Call); ok {
			c.walkLitPayloadParts(call, construction, path, visit)
		}
		return
	}
	switch x := e.(type) {
	case *ast.IfExpr, *ast.MatchExpr, *ast.BlockExpr:
		for _, leaf := range valueLeaves(e) {
			if leaf != e {
				c.walkLitInitParts(leaf, path, visit)
			}
		}
		return
	case *ast.ArrayLit:
		for _, el := range x.Elems {
			c.walkLitInitParts(el, path[1:], visit)
		}
		return
	case *ast.TupleLit:
		if path[0] < len(x.Elems) {
			c.walkLitInitParts(x.Elems[path[0]], path[1:], visit)
		}
		return
	case *ast.MapLit:
		for _, ent := range x.Entries {
			c.walkLitInitParts([]ast.Expr{ent.Key, ent.Value}[path[0]], path[1:], visit)
		}
		return
	case *ast.StructLit:
		if sd := c.info.Structs[x.TypeName]; sd != nil && path[0] < len(sd.TypeParams) {
			for _, part := range c.structParamExprs(sd, sd.TypeParams[path[0]], []ast.Expr{x}) {
				c.walkLitInitParts(part, path[1:], visit)
			}
		}
		if x.Base != nil {
			c.walkLitInitParts(x.Base, path, visit)
		}
		return
	case *ast.Index, *ast.FieldAccess, *ast.TryOp:
		if parts := c.litCompositeReadParts(e); len(parts) > 0 {
			for _, part := range parts {
				c.walkLitInitParts(part, path, visit)
			}
			return
		}
		source, whole := c.readSource(e, path)
		switch source.(type) {
		case *ast.ArrayLit, *ast.Call, *ast.StructLit, *ast.TupleLit:
			if len(whole) > 0 {
				c.walkLitInitParts(source, whole, visit)
				return
			}
		}
	case *ast.Call:
		if step := c.litArraySteps[x]; step.recv != nil {
			c.walkLitInitParts(step.recv, path, visit)
			c.walkLitInitParts(step.arg, path[1:], visit)
			return
		}
		if litStepRoot(x) != e && len(path) > 0 && len(x.Args) > 1 && !readsLocal(litStepRoot(x)) {
			c.walkLitInitParts(x.Args[0], path, visit)
			c.walkLitInitParts(x.Args[len(x.Args)-1], path[1:], visit)
			return
		}
		if fn, tp, k := c.litCallParamAt(x, path); fn != nil {
			parts, _ := typeParamArgParts(fn, x, tp)
			for _, a := range parts {
				c.walkLitInitParts(a.arg, append(slices.Clone(a.path), path[k:]...), visit)
			}
			return
		}
	}
	visit(e, path)
}

// walkLitPayloadParts is walkLitInitParts for the payloads of an enum
// construction. The first step of path is a type argument of the enum.
func (c *checker) walkLitPayloadParts(call *ast.Call, construction EnumConstruction, path []int, visit func(ast.Expr, []int)) {
	ed := c.info.Enums[construction.Type.Name]
	if ed == nil || path[0] >= len(ed.TypeParams) {
		return
	}
	for p, t := range ed.Variants[construction.VariantIndex].Payloads {
		if p < len(call.Args) {
			for _, part := range c.paramExprs(t, ed.TypeParams[path[0]], []ast.Expr{call.Args[p]}) {
				c.walkLitInitParts(part, path[1:], visit)
			}
		}
	}
}

// litPartAt is the literal part of the composite local decl at path.
func (c *checker) litPartAt(decl *ast.Var, path []int) *litLocal {
	if decl == nil {
		return nil
	}
	if ll := c.litNestedPart(decl, path); ll != nil {
		return ll
	}
	if parts := c.litCompositeOf[decl]; len(path) == 1 && path[0] < len(parts) {
		return parts[path[0]]
	}
	return nil
}

// litCallParamAt is litCallParam for the shortest prefix of path that reaches
// a type parameter in the result type. It also gives the length of that prefix.
func (c *checker) litCallParamAt(call *ast.Call, path []int) (*ast.FuncDecl, string, int) {
	for k := 0; k <= len(path); k++ {
		if fn, tp := c.litCallParam(call, path[:k]); fn != nil {
			return fn, tp, k
		}
	}
	return nil, "", 0
}

// litCallParam gives the generic function of call and the type parameter at
// path in its result type, when only arguments of that parameter type bind it.
func (c *checker) litCallParam(call *ast.Call, path []int) (*ast.FuncDecl, string) {
	fn := c.genericCallOf(call)
	if fn == nil || c.shadowedGenericCalls[call] {
		return nil, ""
	}
	p, ok := typeAt(fn.ReturnType, path).(ast.ParamType)
	if !ok {
		return nil, ""
	}
	if _, ok := typeParamArgParts(fn, call, p.Name); !ok {
		return nil, ""
	}
	return fn, p.Name
}

func (c *checker) linkLitCompositeCopy(r *ast.Var, q *ast.Var, pos ast.Position) {
	rs, qs := c.litCompositeOf[r], c.litCompositeOf[q]
	for i := 0; i < len(rs) && i < len(qs); i++ {
		a, b := rs[i], qs[i]
		switch {
		case a == nil || b == nil || !a.fixed && !b.fixed:
		case a.fixed:
			c.fixLitLocal(b, a.width, pos)
		default:
			c.fixLitLocal(a, b.width, pos)
		}
	}
}

func (c *checker) fixedLitLocals() int {
	n := 0
	for _, ll := range c.litLocals {
		if ll.fixed {
			n++
		}
	}
	return n
}

func (c *checker) settleLitBinary(b *ast.Binary) {
	if b.IntWidth != 0 || b.IsFloat || b.IsStringConcat || b.IsStringCmp || b.IsStringOrd ||
		b.EqCall != nil || b.CmpCall != nil || b.ArithCall != nil {
		return
	}
	switch b.Op {
	case "<", ">", "<=", ">=", "==", "!=":
		w, ok := c.litGroupWidth(nil, b.Left, b.Right)
		if !ok {
			return
		}
		c.settleInt(b.Left, w)
		c.settleInt(b.Right, w)
		b.IntWidth = w.NormalWidth()
		b.IsUnsigned = !w.IsSigned()
	default:
		if w, ok := c.litGroupWidth(nil, b); ok {
			c.settleInt(b, w)
		}
	}
}

func (c *checker) settleLitGroup(ll *litLocal, e ast.Expr) {
	w, ok := c.litGroupWidth(ll, e)
	if !ok {
		return
	}
	if !ll.fixed {
		c.fixLitLocal(ll, w, ll.decl.P)
	}
	c.settleInt(e, w)
}

func (c *checker) litGroupWidth(own *litLocal, es ...ast.Expr) (ast.NumberType, bool) {
	var locals []*litLocal
	if own != nil {
		locals = append(locals, own)
	}
	unsettled := false
	for _, e := range es {
		var ok bool
		locals, ok = c.litTreeLocals(e, locals)
		unsettled = unsettled || ok
	}
	if !unsettled {
		return ast.NumberType{}, false
	}
	for _, ll := range locals {
		if ll.fixed {
			return ll.width, true
		}
	}
	return ast.NumberType{}, false
}

func (c *checker) litTreeLocals(e ast.Expr, acc []*litLocal) ([]*litLocal, bool) {
	switch x := e.(type) {
	case *ast.NumberLit:
		return acc, x.Width == 0 && !x.IsFloat
	case *ast.Ident:
		if ll := c.litIdents[x]; ll != nil {
			return append(acc, ll), true
		}
	case *ast.TryOp:
		if i, src := c.tryPayloadArg(x); i >= 0 {
			if parts := c.litTagParts(x.Inner, len(src.Args)); i < len(parts) && parts[i] != nil && !parts[i].float {
				return append(acc, parts[i]), true
			}
		}
		return c.litCallPartLocals(x, acc)
	case *ast.FieldAccess:
		if ll := c.litFields[x]; ll != nil {
			return append(acc, ll), true
		}
		if ll := c.litPlaceLocal(x); ll != nil {
			return append(acc, ll), true
		}
		return c.litCallPartLocals(x, acc)
	case *ast.Index:
		if ll := c.litPlaceLocal(x); ll != nil {
			return append(acc, ll), true
		}
		return c.litCallPartLocals(x, acc)
	case *ast.Unary:
		if x.Op == "-" || x.Op == "+" {
			return c.litTreeLocals(x.Operand, acc)
		}
	case *ast.Binary:
		if x.IntWidth != 0 || x.IsFloat || x.FloatWidth != 0 || x.IsStringConcat || x.ArithCall != nil {
			return acc, false
		}
		switch x.Op {
		case "+", "-", "*", "/", "%", "&", "|", "^", "<<", ">>", "+|", "-|", "*|", "<<|":
			acc, l := c.litTreeLocals(x.Left, acc)
			acc, r := c.litTreeLocals(x.Right, acc)
			return acc, l && r
		}
	case *ast.IfExpr:
		if x.Then == nil || x.Else == nil {
			return acc, false
		}
		acc, t := c.litTreeLocals(x.Then, acc)
		acc, f := c.litTreeLocals(x.Else, acc)
		return acc, t && f
	case *ast.MatchExpr:
		all := len(x.Arms) > 0
		for _, arm := range x.Arms {
			var open bool
			acc, open = c.litTreeLocals(arm.Body, acc)
			all = all && open
		}
		return acc, all
	case *ast.BlockExpr:
		if x.Tail != nil {
			return c.litTreeLocals(x.Tail, acc)
		}
	case *ast.Call:
		if ll := c.litCalls[x]; ll != nil && !ll.float {
			return append(acc, ll), true
		}
		if _, open := c.litRecvCalls[x]; open {
			return c.litTreeLocals(x.Args[0], acc)
		}
		if parts, k := c.literalCallArgs(x); k >= 0 {
			if _, isInt := x.TypeArgs[k].(ast.NumberType); isInt {
				return c.litPartLocalsAll(parts, acc, false)
			}
		}
	}
	return acc, false
}

// litCallPartLocals is litReadLocals that also takes a part of a generic call
// of literals, such as `mk(2).v`.
func (c *checker) litCallPartLocals(e ast.Expr, acc []*litLocal) ([]*litLocal, bool) {
	if call, parts, k := c.literalReadArgs(e); k >= 0 {
		// A wide literal gives the part the type i64.
		if _, isInt := call.TypeArgs[k].(ast.NumberType); isInt && c.polymorphicIntDefault(call.Args...).Width != 64 {
			return c.litPartLocalsAll(parts, acc, false)
		}
	}
	return c.litReadLocals(e, acc, false)
}

// litReadLocals is litTreeLocals, or litFloatTreeLocals when float holds, for e,
// a read of a composite literal such as `(x, 1).0`, or of a generic call of a
// local such as `id(x).v`.
func (c *checker) litReadLocals(e ast.Expr, acc []*litLocal, float bool) ([]*litLocal, bool) {
	source, path := c.readSource(e, nil)
	if len(path) == 0 {
		return acc, false
	}
	locals, open := c.litPartLocalsAll([]argPart{{arg: source, path: path}}, nil, float)
	_, call := source.(*ast.Call)
	_, literal := c.info.EnumConstructions[source]
	if !open || call && !literal && len(locals) == 0 {
		return acc, false
	}
	return append(acc, locals...), true
}

// litFloatTreeLocals is litTreeLocals for a float literal tree.
func (c *checker) litFloatTreeLocals(e ast.Expr, acc []*litLocal) ([]*litLocal, bool) {
	switch x := e.(type) {
	case *ast.FloatLit:
		return acc, x.Width == 0
	case *ast.NumberLit:
		return acc, x.Width == 0 && x.FloatWidth == 0
	case *ast.Ident:
		if ll := c.litFloatIdents[x]; ll != nil {
			return append(acc, ll), true
		}
	case *ast.FieldAccess:
		if ll := c.litFloatFields[x]; ll != nil {
			return append(acc, ll), true
		}
		if ll := c.litFloatPlaceLocal(x); ll != nil {
			return append(acc, ll), true
		}
		if acc, open := c.litReadLocals(x, acc, true); open {
			return acc, true
		}
		return c.litFloatCallLocals(x, acc)
	case *ast.Index:
		if ll := c.litFloatPlaceLocal(x); ll != nil {
			return append(acc, ll), true
		}
		if acc, open := c.litReadLocals(x, acc, true); open {
			return acc, true
		}
		return c.litFloatCallLocals(x, acc)
	case *ast.TryOp:
		if acc, open := c.litReadLocals(x, acc, true); open {
			return acc, true
		}
		return c.litFloatCallLocals(x, acc)
	case *ast.Unary:
		if x.Op == "-" || x.Op == "+" {
			return c.litFloatTreeLocals(x.Operand, acc)
		}
	case *ast.Binary:
		if x.FloatWidth != 0 || x.IsStringConcat {
			return acc, false
		}
		switch x.Op {
		case "+", "-", "*", "/":
			acc, l := c.litFloatTreeLocals(x.Left, acc)
			acc, r := c.litFloatTreeLocals(x.Right, acc)
			return acc, l && r
		}
	case *ast.IfExpr:
		if x.Then == nil || x.Else == nil {
			return acc, false
		}
		acc, t := c.litFloatTreeLocals(x.Then, acc)
		acc, f := c.litFloatTreeLocals(x.Else, acc)
		return acc, t && f
	case *ast.MatchExpr:
		all := len(x.Arms) > 0
		for _, arm := range x.Arms {
			var open bool
			acc, open = c.litFloatTreeLocals(arm.Body, acc)
			all = all && open
		}
		return acc, all
	case *ast.BlockExpr:
		if x.Tail != nil {
			return c.litFloatTreeLocals(x.Tail, acc)
		}
	case *ast.Call:
		if ll := c.litCalls[x]; ll != nil && ll.float {
			return append(acc, ll), true
		}
		return c.litFloatCallLocals(x, acc)
	}
	return acc, false
}

// litFloatCallLocals is litFloatTreeLocals for a generic call, or for a read
// of one such as `wrap(2.5).v`.
func (c *checker) litFloatCallLocals(e ast.Expr, acc []*litLocal) ([]*litLocal, bool) {
	call, parts, k := c.literalReadArgs(e)
	if k < 0 || !isFloat(call.TypeArgs[k]) {
		return acc, false
	}
	return c.litPartLocalsAll(parts, acc, true)
}

// literalCallArgs gives the argument parts that bind the type parameter T of
// a generic call that returns T, such as the x of `id(x)` or the `n` of
// `first((n, 2))`, while T is an unsettled literal type. The index is that of
// T, or -1 when the call is not of this shape or a parameter type names T
// inside a function type.
func (c *checker) literalCallArgs(call *ast.Call) ([]argPart, int) {
	_, parts, k := c.literalReadArgs(call)
	return parts, k
}

// literalReadArgs is literalCallArgs for the generic call that e is or reads
// from, where the type of e is T, such as the `wrap(2.5)` of `wrap(2.5).v`.
func (c *checker) literalReadArgs(e ast.Expr) (*ast.Call, []argPart, int) {
	call, fn, declared := c.genericCallProjection(e)
	if call == nil {
		return nil, nil, -1
	}
	rt, ok := declared.(ast.ParamType)
	if !ok {
		return nil, nil, -1
	}
	k := slices.Index(fn.TypeParams, rt.Name)
	if k < 0 {
		return nil, nil, -1
	}
	_, isFloat := call.TypeArgs[k].(ast.FloatType)
	if !isFloat && !isPolymorphicNumeric(call.TypeArgs[k]) {
		return nil, nil, -1
	}
	parts, ok := typeParamArgParts(fn, call, rt.Name)
	if !ok {
		return nil, nil, -1
	}
	// The call stores a float type argument as f64, so only its arguments
	// show that it is still open.
	if isFloat {
		if _, open := c.litPartLocalsAll(parts, nil, true); !open {
			return nil, nil, -1
		}
	}
	return call, parts, k
}

// litPartLocalsAll is litTreeLocals, or litFloatTreeLocals when float holds,
// for each argument part of a call. A part inside an argument is a
// literal tree of a tuple, array or struct literal, or a literal part of a
// composite local, such as the `n` of `b` after `let b = (n, 2);`.
func (c *checker) litPartLocalsAll(parts []argPart, acc []*litLocal, float bool) ([]*litLocal, bool) {
	open := len(parts) > 0
	for _, p := range parts {
		c.walkLitInitParts(p.arg, p.path, func(e ast.Expr, rest []int) {
			if len(rest) > 0 {
				ll := c.litPartGroup(e, rest)
				if ll == nil || ll.float != float {
					open = false
					return
				}
				acc = append(acc, ll)
				return
			}
			var ok bool
			if float {
				acc, ok = c.litFloatTreeLocals(e, acc)
			} else {
				acc, ok = c.litTreeLocals(e, acc)
			}
			open = open && ok
		})
	}
	return acc, open
}

// literalArg reports an argument that is a literal tree, so a generic call
// can give it the width of its type parameter.
func (c *checker) literalArg(e ast.Expr) bool {
	if _, ok := c.litTreeLocals(e, nil); ok {
		return true
	}
	locals, ok := c.litFloatTreeLocals(e, nil)
	return ok && len(locals) > 0
}

// literalRefuses reports a literal tree e with a number literal that cannot
// take its part of the type t: a float literal at an integer part, or a
// number literal at a boolean, char or string part.
func (c *checker) literalRefuses(e ast.Expr, t ast.Type, s *scope) bool {
	switch x := e.(type) {
	case *ast.ArrayLit:
		at, ok := t.(ast.ArrayType)
		return ok && slices.ContainsFunc(x.Elems, func(el ast.Expr) bool { return c.literalRefuses(el, at.Elem, s) })
	case *ast.TupleLit:
		tt, ok := t.(ast.TupleType)
		return ok && len(tt.Elems) == len(x.Elems) && c.literalsRefuse(x.Elems, tt.Elems, s)
	case *ast.StructLit:
		st, ok := t.(ast.StructType)
		sd := c.info.Structs[x.TypeName]
		if !ok || sd == nil || st.Name != x.TypeName || x.TypeArgsWritten || x.Base != nil || len(sd.TypeParams) != len(st.Args) {
			return false
		}
		sub := make(map[string]ast.Type, len(sd.TypeParams))
		for i, tp := range sd.TypeParams {
			sub[tp] = st.Args[i]
		}
		for _, f := range x.Fields {
			if ft := structFieldDeclType(sd, f.Name); ft != nil && c.literalRefuses(f.Value, substituteType(ft, sub), s) {
				return true
			}
		}
		return false
	case *ast.Call:
		payloads, ok := c.variantCallPayloads(x, t, s)
		return ok && len(payloads) == len(x.Args) && c.literalsRefuse(x.Args, payloads, s)
	}
	if containsParamType(t) {
		return false
	}
	float := c.floatLitTree(e)
	if _, isInt := c.litTreeLocals(e, nil); !float && !isInt {
		return false
	}
	switch t.(type) {
	case ast.BoolType, ast.CharType, ast.StringType, ast.StrType:
		return true
	}
	return float && isInteger(t)
}

// literalJoin reports elements of an array literal that join an integer
// literal with a float literal at one place. The join makes the integer a
// float.
func (c *checker) literalJoin(es []ast.Expr) bool {
	ints, floats := false, false
	var arrays, tuples [][]ast.Expr
	for _, e := range es {
		_, isInt := c.litTreeLocals(e, nil)
		ints = ints || isInt
		floats = floats || !isInt && c.floatLitTree(e)
		switch x := e.(type) {
		case *ast.ArrayLit:
			arrays = append(arrays, x.Elems)
		case *ast.TupleLit:
			if len(tuples) > 0 && len(tuples[0]) != len(x.Elems) {
				return ints && floats
			}
			tuples = append(tuples, x.Elems)
		}
	}
	switch {
	case ints && floats:
		return true
	case len(es) == 0:
		return false
	case len(arrays) == len(es):
		return c.literalJoin(slices.Concat(arrays...))
	case len(tuples) == len(es):
		for i := range tuples[0] {
			place := make([]ast.Expr, len(tuples))
			for k, t := range tuples {
				place[k] = t[i]
			}
			if c.literalJoin(place) {
				return true
			}
		}
	}
	return false
}

func (c *checker) literalsRefuse(es []ast.Expr, ts []ast.Type, s *scope) bool {
	for i, e := range es {
		if c.literalRefuses(e, ts[i], s) {
			return true
		}
	}
	return false
}

// variantCallPayloads is the payload types of call at the enum type t, when
// call constructs a variant of t.
func (c *checker) variantCallPayloads(call *ast.Call, t ast.Type, s *scope) ([]ast.Type, bool) {
	et, ok := t.(ast.EnumType)
	if !ok {
		return nil, false
	}
	switch callee := call.Callee.(type) {
	case *ast.FieldAccess:
		tid, ok := callee.Target.(*ast.Ident)
		if !ok || tid.Name != et.Name {
			return nil, false
		}
		if _, shadowed := c.identValueBinding(tid.Name, s); shadowed {
			return nil, false
		}
	case *ast.Ident:
		if callee.EnumName != "" && callee.EnumName != et.Name || callee.EnumName == "" && c.isUserFuncOrLocal(callee.Name, s) {
			return nil, false
		}
		if _, ok, _ := c.resolveVariant(callee.Name, et.Name); !ok {
			return nil, false
		}
	default:
		return nil, false
	}
	return c.variantPayloadsAt(et, variantCallName(call))
}

// openLiteralTree reports a literal tree that reads no fixed literal local.
// A tree that reads a fixed local has the type of that local.
func (c *checker) openLiteralTree(e ast.Expr) bool {
	fixed := func(ll *litLocal) bool { return ll.fixed }
	if locals, ok := c.litTreeLocals(e, nil); ok {
		return !slices.ContainsFunc(locals, fixed)
	}
	locals, ok := c.litFloatTreeLocals(e, nil)
	return ok && len(locals) > 0 && !slices.ContainsFunc(locals, fixed)
}

// openCompositeTypeArg reports a composite type argument of call that differs
// from want only in number parts that literals and literal locals give. Each
// argument of the type parameter tp must give each such part from a literal.
func (c *checker) openCompositeTypeArg(fn *ast.FuncDecl, call *ast.Call, tp string, have, want ast.Type) bool {
	// The default of a literal is no destination: a wide literal can still join.
	if !isCompositeType(have) || ast.Equal(have, want) && (c.litDefaulting || !settlesOpenPart(have, want)) {
		return false
	}
	parts, ok := typeParamArgParts(fn, call, tp)
	if !ok || len(parts) == 0 {
		return false
	}
	paths, ok := numberPartPaths(have, want, nil)
	if !ok || len(paths) == 0 {
		return false
	}
	open := true
	for _, a := range parts {
		if len(a.path) == 0 && c.openCallPlace(a.arg) {
			continue
		}
		for _, path := range paths {
			// An integer literal becomes a float, and an integer local does not.
			_, ints := typeAt(have, path).(ast.NumberType)
			toFloat := ints && isFloat(typeAt(want, path))
			c.walkLitInitParts(a.arg, append(slices.Clone(a.path), path...), func(e ast.Expr, rest []int) {
				switch {
				case len(rest) == 0:
					open = open && (unsettledNumericShape(e) || !toFloat && c.openNumericArg(e))
				default:
					open = open && c.litReadPart(e, rest) != nil
				}
			})
		}
	}
	return open
}

// settlesOpenPart is true when want has a settled float where have has an
// open float. ast.Equal does not see it: an open float is f64.
func settlesOpenPart(have, want ast.Type) bool {
	switch h := have.(type) {
	case ast.FloatType:
		return h.Polymorphic && !isPolymorphicNumeric(want)
	case ast.ArrayType:
		w, ok := want.(ast.ArrayType)
		return ok && settlesOpenPart(h.Elem, w.Elem)
	case ast.TupleType:
		w, ok := want.(ast.TupleType)
		return ok && settlesOpenPartAll(h.Elems, w.Elems)
	case ast.StructType:
		w, ok := want.(ast.StructType)
		return ok && settlesOpenPartAll(h.Args, w.Args)
	case ast.EnumType:
		w, ok := want.(ast.EnumType)
		return ok && settlesOpenPartAll(h.Args, w.Args)
	}
	return false
}

func settlesOpenPartAll(have, want []ast.Type) bool {
	if len(have) != len(want) {
		return false
	}
	for i := range have {
		if settlesOpenPart(have[i], want[i]) {
			return true
		}
	}
	return false
}

// settleCompositeTypeArg gives each part of an argument at a place of the
// type parameter tp the type want.
func (c *checker) settleCompositeTypeArg(fn *ast.FuncDecl, call *ast.Call, tp string, want ast.Type) {
	for j, p := range fn.Params {
		if j < len(call.Args) && typeMentionsParam(p.Type, tp) {
			c.settleParamParts(fn, call, j, tp, want)
		}
	}
}

// settleLitArrayStepCall gives an append or a with call on a literal array
// local the element type of hint, once each part that hint changes is a fixed
// literal part of that local. The stored element, the last argument, takes the
// type too.
func (c *checker) settleLitArrayStepCall(e ast.Expr, hint ast.Type) {
	call, ok := e.(*ast.Call)
	want, isArray := hint.(ast.ArrayType)
	if !ok || !isArray || len(call.TypeArgs) != 1 || len(call.Args) < 2 {
		return
	}
	root := litStepRoot(call)
	step, isStep := c.litArraySteps[call]
	if !isStep && (root == e || readsLocal(root)) {
		return
	}
	if !isStep || step.recv != nil {
		c.settleNumeric(call.Args[0], want)
		c.settleNumeric(call.Args[len(call.Args)-1], want.Elem)
		c.stampLitArrayStep(call, want)
		return
	}
	paths, ok := numberPartPaths(call.TypeArgs[0], want.Elem, nil)
	if !ok {
		return
	}
	for _, path := range paths {
		part := c.litReadPart(call.Args[0], append([]int{0}, path...))
		if part == nil {
			return
		}
		if !part.fixed {
			c.afterLitFix(part, func() { c.settleLitArrayStepCall(e, hint) })
			return
		}
	}
	c.settleNumeric(call.Args[len(call.Args)-1], want.Elem)
	c.stampLitArrayStep(call, want)
}

// settleLitStore gives the value of a store to a literal composite local the
// type of the local once each literal part of the local is fixed.
func (c *checker) settleLitStore(decl *ast.Var, value ast.Expr) {
	settle := func() { c.settleNumeric(value, decl.Type) }
	for _, ll := range append(slices.Clone(c.litNestedOf[decl]), c.litCompositeOf[decl]...) {
		switch {
		case ll == nil:
		case ll.float && !ll.fixed:
			ll.onFloatFix = append(ll.onFloatFix, func(ast.FloatType) { settle() })
		default:
			c.afterLitFix(ll, settle)
		}
	}
}

// stampLitArrayStep gives an append or a with call the array type arr.
func (c *checker) stampLitArrayStep(call *ast.Call, arr ast.ArrayType) {
	call.TypeArgs[0] = arr.Elem
	if call.Method != nil {
		call.Method.Receiver = arr
	}
}

// openParamParts reports an argument arg of the parameter type t whose parts
// at each place of the type parameter tp are open. Such a part is a literal
// tree of a tuple, array or struct literal, or an open part of a composite
// literal local, such as the receiver `a` of `a.append(0.2)` after
// `let a = [x];`. A field or an element of an open generic call, such as
// `of2([3, 1]).v`, is open too.
func (c *checker) openParamParts(t ast.Type, tp string, arg ast.Expr) bool {
	paths, ok := paramPaths(t, tp, nil)
	if !ok || len(paths) == 0 {
		return false
	}
	if c.openCallPlace(arg) {
		return true
	}
	open := true
	for _, path := range paths {
		c.walkLitInitParts(arg, path, func(e ast.Expr, rest []int) {
			if len(rest) == 0 {
				open = open && (c.openNumericArg(e) || c.openCallPlace(e))
				return
			}
			open = open && c.litReadPart(e, rest) != nil
		})
	}
	return open
}

// settleParamParts gives argument j of call the type of its parameter, with
// want for the type parameter tp and the type arguments of call for the
// others.
func (c *checker) settleParamParts(fn *ast.FuncDecl, call *ast.Call, j int, tp string, want ast.Type) {
	sub := map[string]ast.Type{}
	for k, p := range fn.TypeParams {
		if k >= len(call.TypeArgs) {
			continue
		}
		sub[p] = call.TypeArgs[k]
		if p != tp && c.openFloatArg(call, fn, k) {
			// The call stores f64 for a float that is still open.
			sub[p] = ast.FloatType{Polymorphic: true}
		}
	}
	sub[tp] = want
	c.settleNumeric(call.Args[j], substituteType(fn.Params[j].Type, sub))
}

// paramPaths gives the paths at which the type parameter tp stands in t. It is
// false when tp stands inside a type that has no path, such as a function type.
func paramPaths(t ast.Type, tp string, path []int) ([][]int, bool) {
	switch x := t.(type) {
	case ast.ParamType:
		if x.Name == tp {
			return [][]int{slices.Clone(path)}, true
		}
		return nil, true
	case ast.ArrayType:
		return paramPaths(x.Elem, tp, append(slices.Clone(path), 0))
	case ast.TupleType:
		return paramPathsAll(x.Elems, tp, path)
	case ast.StructType:
		return paramPathsAll(x.Args, tp, path)
	case ast.EnumType:
		return paramPathsAll(x.Args, tp, path)
	}
	return nil, !typeMentionsParam(t, tp)
}

func paramPathsAll(ts []ast.Type, tp string, path []int) ([][]int, bool) {
	var out [][]int
	for i, t := range ts {
		ps, ok := paramPaths(t, tp, append(slices.Clone(path), i))
		if !ok {
			return nil, false
		}
		out = append(out, ps...)
	}
	return out, true
}

func isCompositeType(t ast.Type) bool {
	switch t.(type) {
	case ast.TupleType, ast.ArrayType, ast.StructType, ast.EnumType:
		return true
	}
	return false
}

// numberPartPaths gives the paths at which have and want differ, or at which
// have holds an open number. It is false when they differ in a part that is
// not a number, or in their shape.
func numberPartPaths(have, want ast.Type, path []int) ([][]int, bool) {
	if ast.Equal(have, want) && !holdsPolymorphicNumeric(have) {
		return nil, true
	}
	switch h := have.(type) {
	case ast.NumberType, ast.FloatType:
		switch want.(type) {
		case ast.NumberType, ast.FloatType:
			return [][]int{slices.Clone(path)}, true
		}
		return nil, false
	case ast.UnboundType:
		// No value gives an unbound part, so want gives it.
		return nil, true
	case ast.TupleType:
		w, ok := want.(ast.TupleType)
		if !ok || len(w.Elems) != len(h.Elems) {
			return nil, false
		}
		return numberPartPathsAll(h.Elems, w.Elems, path)
	case ast.ArrayType:
		w, ok := want.(ast.ArrayType)
		if !ok {
			return nil, false
		}
		return numberPartPaths(h.Elem, w.Elem, append(slices.Clone(path), 0))
	case ast.StructType:
		w, ok := want.(ast.StructType)
		if !ok || w.Name != h.Name || len(w.Args) != len(h.Args) {
			return nil, false
		}
		return numberPartPathsAll(h.Args, w.Args, path)
	case ast.EnumType:
		w, ok := want.(ast.EnumType)
		if ok && w.Name == h.Name && len(h.Args) == 0 {
			// No value gives the type arguments of an open enum, so want gives them.
			return nil, true
		}
		if !ok || w.Name != h.Name || len(w.Args) != len(h.Args) {
			return nil, false
		}
		return numberPartPathsAll(h.Args, w.Args, path)
	}
	return nil, false
}

func numberPartPathsAll(have, want []ast.Type, path []int) ([][]int, bool) {
	var out [][]int
	for i := range have {
		ps, ok := numberPartPaths(have[i], want[i], append(slices.Clone(path), i))
		if !ok {
			return nil, false
		}
		out = append(out, ps...)
	}
	return out, true
}

// settleLitCall gives a generic call that returns its literal type parameter
// the width of a fixed literal local among its arguments.
func (c *checker) settleLitCall(call *ast.Call) {
	_, k := c.literalCallArgs(call)
	if k < 0 || c.litFollowCalls[call] {
		return
	}
	if _, isFloat := call.TypeArgs[k].(ast.FloatType); isFloat {
		locals, _ := c.litFloatTreeLocals(call, nil)
		for _, ll := range locals {
			if ll.fixed {
				c.settleFloat(call, ll.fwidth)
				return
			}
		}
		return
	}
	if w, ok := c.litGroupWidth(nil, call); ok {
		c.settleInt(call, w)
	}
}

// linkLitFloatTree links the float literal local ll with the float literal
// locals that e reads.
func (c *checker) linkLitFloatTree(ll *litLocal, e ast.Expr) {
	locals, _ := c.litFloatTreeLocals(e, nil)
	for _, other := range locals {
		c.linkLitFloats(ll, other)
	}
}

// litPlaceLocal is the integer part of a literal tuple or array local that e
// reads, such as `t.0` or `a[0]`.
func (c *checker) litPlaceLocal(e ast.Expr) *litLocal {
	id, path := c.litPlacePath(e)
	if id == nil || len(path) == 0 {
		return nil
	}
	if ll := c.litNestedPart(c.litCompositeReads[id], path); ll != nil && !ll.float {
		return ll
	}
	return nil
}

// litFloatPlaceLocal is the float part of a literal tuple or array local that
// e reads, such as `t.0` or `a[0]`.
func (c *checker) litFloatPlaceLocal(e ast.Expr) *litLocal {
	id, path := c.litPlacePath(e)
	if id == nil || len(path) == 0 {
		return nil
	}
	if ll := c.litNestedPart(c.litCompositeReads[id], path); ll != nil && ll.float {
		return ll
	}
	return nil
}

func (c *checker) holdsPendingLitLocal(e ast.Expr) bool {
	if c.litIdents == nil {
		return false
	}
	locals, ok := c.litTreeLocals(e, nil)
	if !ok {
		return false
	}
	for _, ll := range locals {
		if !ll.fixed {
			return true
		}
	}
	return false
}

// followLitFloatCast leaves the operand of a cast open when it holds an open
// float literal local. The operand takes the width that the local gets.
func (c *checker) followLitFloatCast(n *ast.CastExpr) bool {
	locals, ok := c.litFloatTreeLocals(n.Inner, nil)
	if !ok || len(locals) == 0 || slices.ContainsFunc(locals, func(ll *litLocal) bool { return ll.fixed }) {
		return false
	}
	for _, ll := range locals {
		ll.onFloatFix = append(ll.onFloatFix, func(w ast.FloatType) {
			c.settleNumeric(n.Inner, w)
			n.InnerType = w
		})
	}
	return true
}

func (c *checker) settleLitReturns(fn *ast.FuncDecl) {
	if nt, ok := fn.ReturnType.(ast.NumberType); !ok || !nt.Polymorphic || c.litIdents == nil {
		return
	}
	var vals []ast.Expr
	var locals []*litLocal
	ast.Walk(fn.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.Lambda, *ast.FuncDecl:
			return false
		case *ast.Return:
			if x.Value != nil {
				var ok bool
				if locals, ok = c.litTreeLocals(x.Value, locals); ok {
					vals = append(vals, x.Value)
				}
			}
		}
		return true
	})
	if len(locals) == 0 {
		return
	}
	w := ast.NumberType{Width: 32, Signed: true}
	for _, ll := range locals {
		if ll.fixed {
			w = ll.width
			break
		}
	}
	for _, v := range vals {
		c.settleInt(v, w)
	}
	fn.ReturnType = w
	if sig := c.info.FuncSigs[fn.Name]; sig != nil {
		sig.Result = w
	}
}

// openLitReturn links the literal locals that the returns of the lambda fn
// read. When that group is still open, it gives the group and the returned
// values, and the result of fn waits for the group. A wide literal in a
// returned value makes the group i64.
func (c *checker) openLitReturn(fn *ast.FuncDecl) (*litLocal, []ast.Expr) {
	nt, isInt := fn.ReturnType.(ast.NumberType)
	ft, isFloat := fn.ReturnType.(ast.FloatType)
	if !(isInt && nt.Polymorphic || isFloat && ft.Polymorphic) {
		return nil, nil
	}
	var vals []ast.Expr
	var locals []*litLocal
	ast.Walk(fn.Body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.Lambda, *ast.FuncDecl:
			return false
		case *ast.Return:
			if x.Value == nil {
				return true
			}
			var ok bool
			if isFloat {
				locals, ok = c.litFloatTreeLocals(x.Value, locals)
			} else {
				locals, ok = c.litTreeLocals(x.Value, locals)
			}
			if ok {
				vals = append(vals, x.Value)
			}
		}
		return true
	})
	if len(locals) == 0 {
		return nil, nil
	}
	for _, other := range locals[1:] {
		c.linkLitLocals(locals[0], other, fn.P)
	}
	if def := c.polymorphicIntDefault(vals...); isInt && !locals[0].fixed && def.Width == 64 {
		c.fixLitLocal(locals[0], def, fn.P)
		for _, v := range vals {
			c.settleInt(v, def)
		}
		fn.ReturnType = def
	}
	if locals[0].fixed {
		return nil, nil
	}
	return locals[0], vals
}

// openLiteralReturn gives a group of its own to the literal result of the
// lambda n, an argument at a parameter of function type, when each of its
// returns is a literal tree. The result then follows the type the call
// settles.
func (c *checker) openLiteralReturn(n *ast.Lambda, fn *ast.FuncDecl) (*litLocal, []ast.Expr) {
	nt, isInt := fn.ReturnType.(ast.NumberType)
	ft, isFloat := fn.ReturnType.(ast.FloatType)
	if !c.litFuncArgs[n] || !(isInt && nt.Polymorphic || isFloat && ft.Polymorphic) {
		return nil, nil
	}
	var vals []ast.Expr
	literal := true
	ast.Walk(fn.Body, func(nd ast.Node) bool {
		switch x := nd.(type) {
		case *ast.Lambda, *ast.FuncDecl:
			return false
		case *ast.Return:
			if x.Value == nil {
				return true
			}
			var locals []*litLocal
			var ok bool
			if isFloat {
				locals, ok = c.litFloatTreeLocals(x.Value, nil)
			} else {
				locals, ok = c.litTreeLocals(x.Value, nil)
			}
			if ok && len(locals) == 0 {
				vals = append(vals, x.Value)
			} else {
				literal = false
			}
		}
		return true
	})
	if !literal || len(vals) == 0 {
		return nil, nil
	}
	return &litLocal{arg: -1, float: isFloat, vals: vals}, vals
}

// followLitReturn gives the lambda signature sig, and the returned values,
// the width that the group ll gets. A call of the lambda reads the group.
func (c *checker) followLitReturn(ll *litLocal, vals []ast.Expr, sig *ast.FuncType, set func(ast.Type)) {
	if c.litLambdaResults == nil {
		c.litLambdaResults = map[*ast.FuncType]*litLocal{}
	}
	c.litLambdaResults[sig] = ll
	fix := func(w ast.Type) {
		for _, v := range vals {
			c.settleNumeric(v, w)
		}
		sig.Result = w
		set(w)
	}
	if ll.float {
		ll.onFloatFix = append(ll.onFloatFix, func(w ast.FloatType) { fix(w) })
		return
	}
	ll.onFix = append(ll.onFix, func(w ast.NumberType) { fix(w) })
	ll.onFloatFix = append(ll.onFloatFix, func(w ast.FloatType) {
		for _, v := range vals {
			c.promoteIntLiterals(v, w)
		}
		fix(w)
	})
	if ll.decl == nil {
		ll.openFloat = func() {
			ll.float = true
			w := ast.FloatType{Polymorphic: true}
			for _, v := range vals {
				c.promoteIntLiterals(v, w)
			}
			sig.Result = w
			set(w)
		}
	}
}

// noteLitFuncValue records the group of the open literal result of the
// lambda value e of type t.
func (c *checker) noteLitFuncValue(e ast.Expr, t ast.Type) {
	ft, ok := t.(*ast.FuncType)
	if !ok {
		return
	}
	ll := c.litLambdaResults[ft]
	if ll == nil {
		return
	}
	if c.litFuncValues == nil {
		c.litFuncValues = map[ast.Expr]*litLocal{}
	}
	c.litFuncValues[e] = ll
	if !c.litFuncKeep[e] {
		c.settleLitFuncDefault(ll, e.Pos())
	}
}

// keepLitFuncValue lets the lambda value e keep an open literal result.
func (c *checker) keepLitFuncValue(e ast.Expr) {
	if c.litFuncKeep == nil {
		c.litFuncKeep = map[ast.Expr]bool{}
	}
	c.litFuncKeep[e] = true
}

// funcParamAt is true when the parameter i of the function that the call n
// names has a function type, and the result of the function names no type
// parameter inside a function type.
func (c *checker) funcParamAt(n *ast.Call, s *scope, i int) bool {
	id, ok := n.Callee.(*ast.Ident)
	if !ok {
		return false
	}
	if gen := c.info.GenericFuncs[id.Name]; gen != nil {
		if slices.ContainsFunc(gen.TypeParams, func(tp string) bool { return paramInFuncType(gen.ReturnType, tp) }) {
			return false
		}
	}
	ft := c.info.FuncSigs[id.Name]
	if t, local := s.lookup(id.Name); local {
		ft, _ = t.(*ast.FuncType)
	}
	if ft == nil || i >= len(ft.Params) {
		return false
	}
	_, isFunc := ft.Params[i].(*ast.FuncType)
	return isFunc
}

// paramInFuncType reports whether t names the type parameter tp inside a
// function type, such as the result `() => T`.
func paramInFuncType(t ast.Type, tp string) bool {
	switch x := t.(type) {
	case *ast.FuncType:
		return typeMentionsParam(x, tp)
	case ast.TupleType:
		return slices.ContainsFunc(x.Elems, func(e ast.Type) bool { return paramInFuncType(e, tp) })
	case ast.ArrayType:
		return paramInFuncType(x.Elem, tp)
	case ast.SliceType:
		return paramInFuncType(x.Elem, tp)
	case ast.StructType:
		return slices.ContainsFunc(x.Args, func(e ast.Type) bool { return paramInFuncType(e, tp) })
	case ast.EnumType:
		return slices.ContainsFunc(x.Args, func(e ast.Type) bool { return paramInFuncType(e, tp) })
	}
	return false
}

// noteLitFuncArgs lets each argument of n at a parameter of function type keep
// an open literal result. The callee of a method call names a function only
// after the check of its receiver.
func (c *checker) noteLitFuncArgs(n *ast.Call, s *scope) {
	for i, a := range n.Args {
		if c.funcParamAt(n, s, i) {
			c.keepLitFuncValue(a)
			c.noteLitFuncArg(a)
		}
	}
}

// noteLitFuncArg records a, an argument at a parameter of function type.
func (c *checker) noteLitFuncArg(a ast.Expr) {
	if c.litFuncArgs == nil {
		c.litFuncArgs = map[ast.Expr]bool{}
	}
	c.litFuncArgs[a] = true
}

// keepLitFuncValueFor keeps the lambda value e open when its destination
// has the function type want, so that want settles its result.
func (c *checker) keepLitFuncValueFor(e ast.Expr, want ast.Type) {
	if ft, ok := want.(*ast.FuncType); ok && !containsParamType(ft) {
		c.keepLitFuncValue(e)
	}
}

// settleLitFuncArgs settles the open literal result of each lambda argument
// of the call n that no type argument follows.
func (c *checker) settleLitFuncArgs(n *ast.Call) {
	for _, a := range n.Args {
		if ll := c.litFuncValues[a]; ll != nil && !c.litFuncFollowed[a] {
			c.settleLitFuncDefault(ll, a.Pos())
		}
	}
}

// settleLitFuncDefault gives the open group ll its default width.
func (c *checker) settleLitFuncDefault(ll *litLocal, pos ast.Position) {
	switch {
	case ll.fixed:
	case ll.float:
		c.fixLitFloat(ll, ast.FloatType{Width: 64})
	default:
		c.fixLitLocal(ll, c.litGroupDefault(ll), pos)
	}
}

// litGroupDefault is the default type of the open integer group ll: i64 when a
// lambda of the group returns a literal that an i32 cannot hold.
func (c *checker) litGroupDefault(ll *litLocal) ast.NumberType {
	var vals []ast.Expr
	seen := map[*litLocal]bool{}
	todo := []*litLocal{ll}
	for len(todo) > 0 {
		g := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		if !seen[g] {
			seen[g] = true
			vals = append(vals, g.vals...)
			todo = append(todo, g.links...)
		}
	}
	return c.polymorphicIntDefault(vals...)
}

// settleLitFuncValue gives the open literal result of the lambda value e
// the result of the function type hint.
func (c *checker) settleLitFuncValue(e ast.Expr, hint *ast.FuncType) {
	ll := c.litFuncValues[e]
	if ll == nil {
		return
	}
	switch w := hint.Result.(type) {
	case ast.NumberType:
		if !w.Polymorphic && !ll.float && !ll.fixed {
			c.fixLitLocal(ll, w, e.Pos())
		}
	case ast.FloatType:
		switch {
		case !ll.float && ll.decl != nil:
			// An integer local does not become a float.
		case !ll.float && !ll.fixed:
			// Integer literals take the float that another argument binds.
			if w.Polymorphic && ll.openFloat != nil {
				ll.openFloat()
				return
			}
			if w.Polymorphic {
				w = ast.FloatType{Width: 64}
			}
			ll.float = true
			c.fixLitFloat(ll, w)
		case !w.Polymorphic && ll.float:
			c.fixLitFloat(ll, w)
		}
	}
}

// funcHint is the function type that the types dest, which the destination
// gives, and sub give argument i of a call of fn, or nil. A float of the
// destination takes the place of an open number literal in sub.
func (c *checker) funcHint(ft *ast.FuncType, i int, fn *ast.FuncDecl, sub, dest map[string]ast.Type) *ast.FuncType {
	if len(dest) == 0 || i >= len(ft.Params) {
		return nil
	}
	if _, ok := ft.Params[i].(*ast.FuncType); !ok {
		return nil
	}
	at := maps.Clone(sub)
	for tp, t := range dest {
		if isFloat(t) && settledNumeric(t) && isPolymorphicNumeric(at[tp]) {
			at[tp] = t
		}
	}
	hint, _ := c.argHint(ft.Params[i], fn, at).(*ast.FuncType)
	return hint
}

// integerBindings is hint with each integer that args, the checked arguments of
// a call of ft, give in sub to a type parameter that the destination types dest
// make a float. A typed integer or an integer literal local does not take that
// float.
func (c *checker) integerBindings(args []ast.Expr, ft *ast.FuncType, hint, sub, dest map[string]ast.Type) map[string]ast.Type {
	out := maps.Clone(hint)
	for tp, want := range dest {
		t := sub[tp]
		if !isInteger(t) || !isFloat(want) {
			continue
		}
		for i, a := range args {
			if isPolymorphicNumeric(t) && typeMentionsParam(paramAt(ft, i), tp) && c.readsLitLocal(a) {
				t = ast.NumberType{Width: 32, Signed: true}
			}
		}
		if !isPolymorphicNumeric(t) {
			out[tp] = t
		}
	}
	return out
}

// onlyParamNames reports that the result of parameter i of ft is a type
// parameter that no other parameter of ft names.
func onlyParamNames(ft *ast.FuncType, i int) bool {
	fp, ok := paramAt(ft, i).(*ast.FuncType)
	if !ok {
		return false
	}
	tp, ok := fp.Result.(ast.ParamType)
	if !ok {
		return false
	}
	for k, p := range ft.Params {
		if k != i && typeMentionsParam(p, tp.Name) {
			return false
		}
	}
	return true
}

// giveLambdaResult gives the lambda e the result type of hint when e has no
// written result type and returns only literals that can take it. For a number
// type, number must report that no other argument gives the result type. Other
// results take the type of place when the body of e is checked.
func (c *checker) giveLambdaResult(e ast.Expr, hint, place *ast.FuncType, number bool, s *scope) {
	n, ok := e.(*ast.Lambda)
	if !ok || !n.ReturnUnannotated {
		return
	}
	closed := func(ft *ast.FuncType) bool {
		return ft != nil && !containsParamType(ft.Result) && !holdsPolymorphicNumeric(ft.Result)
	}
	values := returnedValues(n.Body)
	if len(values) == 0 {
		return
	}
	if closed(hint) && (isCompositeType(hint.Result) || number && settledNumeric(hint.Result)) &&
		!slices.ContainsFunc(values, func(v ast.Expr) bool { return v == nil || !c.literalTakes(v, hint.Result, s) }) {
		n.ReturnType, n.ReturnUnannotated = hint.Result, false
		return
	}
	if !closed(place) || !isCompositeType(place.Result) && !settledNumeric(place.Result) {
		return
	}
	if c.lambdaPlaces == nil {
		c.lambdaPlaces, c.callPlaces = map[*ast.Lambda]ast.Type{}, map[*ast.Call]ast.Type{}
	}
	c.lambdaPlaces[n] = place.Result
	for _, v := range values {
		c.giveCallPlaces(v, place.Result)
	}
}

// lambdaPlace is the function type that the destination types dest give
// argument i of a call of fn. It is nil when an earlier argument binds a type
// parameter in sub to a type that cannot take its destination.
func (c *checker) lambdaPlace(ft *ast.FuncType, i int, fn *ast.FuncDecl, sub, dest map[string]ast.Type) *ast.FuncType {
	at := maps.Clone(sub)
	for tp, t := range dest {
		if have := sub[tp]; have != nil && !openPartsTake(have, t) {
			return nil
		}
		at[tp] = t
	}
	return c.funcHint(ft, i, fn, at, dest)
}

// returnedValues gives the value of each return in body, less the returns of
// the functions in it.
func returnedValues(body ast.Node) []ast.Expr {
	var values []ast.Expr
	ast.Walk(body, func(nd ast.Node) bool {
		switch x := nd.(type) {
		case *ast.Lambda, *ast.FuncDecl:
			return false
		case *ast.Return:
			values = append(values, x.Value)
		}
		return true
	})
	return values
}

// giveCallPlaces gives each call in the result e its part of the type want,
// when the call holds a lambda or puts a literal in an array literal. The
// lambda or the literal then takes the type of its place.
func (c *checker) giveCallPlaces(e ast.Expr, want ast.Type) {
	switch x := e.(type) {
	case *ast.IfExpr:
		c.giveCallPlaces(x.Then, want)
		c.giveCallPlaces(x.Else, want)
	case *ast.MatchExpr:
		for _, arm := range x.Arms {
			c.giveCallPlaces(arm.Body, want)
		}
	case *ast.BlockExpr:
		c.giveCallPlaces(x.Tail, want)
	case *ast.TupleLit:
		if t, ok := want.(ast.TupleType); ok && len(t.Elems) == len(x.Elems) {
			for i, el := range x.Elems {
				c.giveCallPlaces(el, t.Elems[i])
			}
		}
	case *ast.ArrayLit:
		if t, ok := want.(ast.ArrayType); ok {
			for _, el := range x.Elems {
				c.giveCallPlaces(el, t.Elem)
			}
		}
	case *ast.StructLit:
		if t, ok := want.(ast.StructType); ok && t.Name == x.TypeName && !x.TypeArgsWritten {
			fields := c.instanceFieldTypes(x, t)
			for _, f := range x.Fields {
				c.giveCallPlaces(f.Value, fields[f.Name])
			}
		}
	case *ast.Call:
		if want == nil {
			return
		}
		if payloads, ok := c.variantCallPayloads(x, want, nil); ok && len(payloads) == len(x.Args) {
			for i, arg := range x.Args {
				c.giveCallPlaces(arg, payloads[i])
			}
			return
		}
		typed := func(el ast.Expr) bool { return !c.intLiteralTree(el) && !c.floatLitTree(el) }
		step := litArrayRooted(x) && !slices.ContainsFunc(litStepElems(x), typed)
		ast.Walk(x, func(nd ast.Node) bool {
			if _, ok := nd.(*ast.Lambda); ok || step {
				c.callPlaces[x] = want
			}
			return c.callPlaces[x] == nil
		})
	}
}

// settleLambdaAtPlace gives the results of the lambda n, checked as synth, the
// type of its place. It reports false when a part that is not open has a
// different type.
func (c *checker) settleLambdaAtPlace(n *ast.Lambda, synth *ast.FuncDecl) bool {
	want := c.lambdaPlaces[n]
	if want == nil || synth.ReturnType == nil {
		return false
	}
	values := returnedValues(n.Body)
	if slices.ContainsFunc(values, func(v ast.Expr) bool { return v == nil || !c.partsTake(v, synth.ReturnType, want) }) {
		return false
	}
	for _, v := range values {
		c.settleNumeric(v, want)
	}
	synth.ReturnType = want
	return true
}

// partsTake reports a value e of the type have whose open parts can take the
// type want and whose other parts have it.
func (c *checker) partsTake(e ast.Expr, have, want ast.Type) bool {
	all := func(es []ast.Expr, hs, ws func(int) ast.Type) bool {
		for i, el := range es {
			if !c.partsTake(el, hs(i), ws(i)) {
				return false
			}
		}
		return true
	}
	switch x := e.(type) {
	case *ast.IfExpr:
		return c.partsTake(x.Then, have, want) && c.partsTake(x.Else, have, want)
	case *ast.MatchExpr:
		for _, arm := range x.Arms {
			if !c.partsTake(arm.Body, have, want) {
				return false
			}
		}
		return true
	case *ast.BlockExpr:
		return x.Tail != nil && c.partsTake(x.Tail, have, want)
	case *ast.TupleLit:
		ht, ok := have.(ast.TupleType)
		wt, same := want.(ast.TupleType)
		return ok && same && len(ht.Elems) == len(x.Elems) && len(wt.Elems) == len(x.Elems) &&
			all(x.Elems, func(i int) ast.Type { return ht.Elems[i] }, func(i int) ast.Type { return wt.Elems[i] })
	case *ast.ArrayLit:
		ht, ok := have.(ast.ArrayType)
		wt, same := want.(ast.ArrayType)
		return ok && same && all(x.Elems, func(int) ast.Type { return ht.Elem }, func(int) ast.Type { return wt.Elem })
	case *ast.StructLit:
		ht, ok := have.(ast.StructType)
		wt, same := want.(ast.StructType)
		sd := c.info.Structs[x.TypeName]
		if !ok || !same || sd == nil || ht.Name != wt.Name || x.TypeArgsWritten || x.Base != nil || len(sd.TypeParams) != len(ht.Args) || len(sd.TypeParams) != len(wt.Args) {
			break
		}
		hs, ws := map[string]ast.Type{}, map[string]ast.Type{}
		for i, tp := range sd.TypeParams {
			hs[tp], ws[tp] = ht.Args[i], wt.Args[i]
		}
		for _, f := range x.Fields {
			ft := structFieldDeclType(sd, f.Name)
			if ft == nil || !c.partsTake(f.Value, substituteType(ft, hs), substituteType(ft, ws)) {
				return false
			}
		}
		return true
	case *ast.Call:
		hp, ok := c.variantCallPayloads(x, have, nil)
		wp, same := c.variantCallPayloads(x, want, nil)
		if ok && same && len(hp) == len(x.Args) && len(wp) == len(x.Args) {
			return all(x.Args, func(i int) ast.Type { return hp[i] }, func(i int) ast.Type { return wp[i] })
		}
	}
	if isFloat(want) && c.floatLitTree(e) || (isInteger(want) || isFloat(want)) && c.intLiteralTree(e) {
		return true
	}
	if he, ok := have.(ast.EnumType); ok && len(he.Args) == 0 {
		we, same := want.(ast.EnumType)
		return same && we.Name == he.Name
	}
	if have == nil || !openPartsTake(have, want) {
		return false
	}
	// An integer local does not become a float.
	paths, _ := numberPartPaths(have, want, nil)
	return !c.readsLitLocal(e) || !slices.ContainsFunc(paths, func(path []int) bool {
		return isInteger(typeAt(have, path)) && isFloat(typeAt(want, path))
	})
}

// literalTakes reports a literal e, or a composite of literals, that can take
// the type t.
func (c *checker) literalTakes(e ast.Expr, t ast.Type, s *scope) bool {
	all := func(es []ast.Expr, ts func(int) ast.Type) bool {
		for i, el := range es {
			if !c.literalTakes(el, ts(i), s) {
				return false
			}
		}
		return true
	}
	switch x := e.(type) {
	case *ast.ArrayLit:
		at, ok := t.(ast.ArrayType)
		return ok && all(x.Elems, func(int) ast.Type { return at.Elem })
	case *ast.TupleLit:
		tt, ok := t.(ast.TupleType)
		return ok && len(tt.Elems) == len(x.Elems) && all(x.Elems, func(i int) ast.Type { return tt.Elems[i] })
	case *ast.StructLit:
		st, ok := t.(ast.StructType)
		sd := c.info.Structs[x.TypeName]
		if !ok || sd == nil || st.Name != x.TypeName || x.TypeArgsWritten || x.Base != nil || len(sd.TypeParams) != len(st.Args) {
			return false
		}
		sub := make(map[string]ast.Type, len(sd.TypeParams))
		for i, tp := range sd.TypeParams {
			sub[tp] = st.Args[i]
		}
		for _, f := range x.Fields {
			ft := structFieldDeclType(sd, f.Name)
			if ft == nil || !c.literalTakes(f.Value, substituteType(ft, sub), s) {
				return false
			}
		}
		return true
	case *ast.Call:
		payloads, ok := c.variantCallPayloads(x, t, s)
		return ok && len(payloads) == len(x.Args) && all(x.Args, func(i int) ast.Type { return payloads[i] })
	case *ast.StringLit:
		return ast.Equal(t, ast.StringType{})
	case *ast.BoolLit:
		return ast.Equal(t, ast.BoolType{})
	case *ast.CharLit:
		return ast.Equal(t, ast.CharType{})
	}
	return isFloat(t) && c.floatLitTree(e) || (isInteger(t) || isFloat(t)) && c.intLiteralTree(e)
}

// settleLitFuncFloat gives the open literal result of the lambda value e the
// float type that hint gives it.
func (c *checker) settleLitFuncFloat(e ast.Expr, hint *ast.FuncType) {
	if hint == nil {
		return
	}
	if w, ok := hint.Result.(ast.FloatType); ok && !w.Polymorphic {
		c.settleLitFuncValue(e, hint)
	}
}

// literalFuncResult reports an argument e that is a lambda with a result that
// only literals give, where the result of the parameter type t is the type
// parameter tp.
func (c *checker) literalFuncResult(t ast.Type, tp string, e ast.Expr) bool {
	if ft, ok := t.(*ast.FuncType); ok && c.litFuncValues[e] != nil {
		r, bare := ft.Result.(ast.ParamType)
		return bare && r.Name == tp
	}
	return false
}

// defaultLitFuncWide gives the open integer result of the lambda value e its
// default type when an i32 cannot hold it, and e is an argument beside a
// literal receiver. A float in the types sub of the receiver, then a number type
// that the destination types dest give the result of t, comes before that
// default. The receiver then takes it.
func (c *checker) defaultLitFuncWide(e ast.Expr, t ast.Type, sub, dest map[string]ast.Type) {
	ll := c.litFuncValues[e]
	if ll == nil || ll.float || c.litGroupDefault(ll).Width != 64 {
		return
	}
	if ft, ok := t.(*ast.FuncType); ok {
		// The receiver gives no part of such a result, as in `o.map((v) => n)`.
		if containsParamType(substituteType(ft.Result, sub)) {
			return
		}
		if w := substituteType(ft.Result, sub); isFloat(w) {
			c.settleLitFuncValue(e, &ast.FuncType{Result: w})
			return
		}
		if w := substituteType(ft.Result, dest); settledNumeric(w) {
			c.settleLitFuncValue(e, &ast.FuncType{Result: w})
		}
	}
	c.settleLitFuncDefault(ll, e.Pos())
}

// defaultLitFuncFloat gives the open float result of the lambda value e, an
// argument at the parameter type t, its default type when the receiver recv at
// the parameter type rt is an integer that takes no float. Such a receiver has
// an integer type in sub, or reads an integer literal local.
func (c *checker) defaultLitFuncFloat(e ast.Expr, t ast.Type, recv ast.Expr, rt ast.Type, sub map[string]ast.Type) {
	ll := c.litFuncValues[e]
	ft, ok := t.(*ast.FuncType)
	if ll == nil || !ll.float || !ok {
		return
	}
	tp, ok := ft.Result.(ast.ParamType)
	if !ok || !isInteger(sub[tp.Name]) {
		return
	}
	if isPolymorphicNumeric(sub[tp.Name]) && !c.readsIntLocalAt(recv, rt, tp.Name) {
		return
	}
	c.settleLitFuncDefault(ll, e.Pos())
}

// readsIntLocalAt is true when a part of arg at the type parameter tp of the
// parameter type t reads an open integer literal local. Such a local does not
// become a float.
func (c *checker) readsIntLocalAt(arg ast.Expr, t ast.Type, tp string) bool {
	paths, _ := paramPaths(t, tp, nil)
	var parts []argPart
	for _, path := range paths {
		parts = append(parts, argPart{arg: arg, path: path})
	}
	locals, _ := c.litPartLocalsAll(parts, nil, false)
	return slices.ContainsFunc(locals, c.readsIntLocal)
}

// readsIntLocal is true for the group of an integer literal local, and for the
// group of a lambda result with a value that reads one.
func (c *checker) readsIntLocal(ll *litLocal) bool {
	return ll.decl != nil || slices.ContainsFunc(ll.vals, func(v ast.Expr) bool {
		read, _ := c.litTreeLocals(v, nil)
		return len(read) > 0
	})
}

func isOpenFloat(t ast.Type) bool {
	return isFloat(t) && isPolymorphicNumeric(t)
}

// openFuncResult gives the returned literals of the lambda value e, an
// argument at a parameter of type t, when the result of t is the type
// parameter tp and the result of e is open.
func (c *checker) openFuncResult(t ast.Type, tp string, e ast.Expr) []ast.Expr {
	if !c.literalFuncResult(t, tp, e) || c.litFuncValues[e].fixed {
		return nil
	}
	return c.litFuncValues[e].vals
}

// noteLitCall records the group that a call of a lambda with an open literal
// result reads.
func (c *checker) noteLitCall(call *ast.Call, ft *ast.FuncType) {
	ll := c.litLambdaResults[ft]
	if ll == nil {
		return
	}
	if c.litCalls == nil {
		c.litCalls = map[*ast.Call]*litLocal{}
	}
	c.litCalls[call] = ll
}

func (c *checker) settleIndexOperand(e ast.Expr, t ast.Type) ast.Type {
	if nt, ok := t.(ast.NumberType); ok && nt.Polymorphic {
		c.settleInt(e, ast.NumberType{Width: 32, Signed: true})
		return c.postSettleType(e, t)
	}
	return t
}

// litReceiverLocal is the literal local that a receiver of type t reads: the
// local itself, a local that a generic call such as `id(x)` returns, or a local
// in a literal that it reads, such as `(x, 1).0`.
func (c *checker) litReceiverLocal(recv ast.Expr, t ast.Type) *litLocal {
	_, isFloat := t.(ast.FloatType)
	_, isInt := t.(ast.NumberType)
	if ll := c.litPartLocal(recv); ll != nil && (isInt || isFloat) && ll.float == isFloat {
		return ll
	}
	if !isPolymorphicNumeric(t) {
		return nil
	}
	if id, ok := recv.(*ast.Ident); ok {
		if isFloat {
			return c.litFloatIdents[id]
		}
		return c.litIdents[id]
	}
	switch x := recv.(type) {
	case *ast.Call:
		if ll := c.litCalls[x]; ll != nil && ll.float == isFloat {
			return ll
		}
		if _, k := c.literalCallArgs(x); k < 0 {
			return nil
		}
	case *ast.Binary, *ast.Unary, *ast.IfExpr, *ast.MatchExpr, *ast.BlockExpr:
	case *ast.FieldAccess, *ast.Index, *ast.TryOp:
	default:
		return nil
	}
	var locals []*litLocal
	open := false
	if isFloat {
		locals, open = c.litFloatTreeLocals(recv, nil)
	} else {
		locals, open = c.litTreeLocals(recv, nil)
	}
	if len(locals) == 0 {
		return nil
	}
	if _, isCall := recv.(*ast.Call); !isCall && !open {
		return nil
	}
	return locals[0]
}

// readSource gives the value that e, the part at path of a chain of reads, reads
// from, and the path of the part in its type. For `id((x, 1)).0` it is the call
// and the path 0. The path is nil when a field has no type parameter at path.
func (c *checker) readSource(e ast.Expr, path []int) (ast.Expr, []int) {
	switch x := e.(type) {
	case *ast.Index:
		if x.IsString || x.IsSlice {
			return nil, nil
		}
		return c.readSource(x.Array, append([]int{0}, path...))
	case *ast.TryOp:
		i, _ := c.tryPayloadArg(x)
		if i < 0 {
			return nil, nil
		}
		return c.readSource(x.Inner, append([]int{i}, path...))
	case *ast.FieldAccess:
		if k, err := strconv.Atoi(x.Field); err == nil {
			return c.readSource(x.Target, append([]int{k}, path...))
		}
		st, ok := c.readType(x.Target).(ast.StructType)
		if !ok {
			return nil, nil
		}
		sd := c.info.Structs[st.Name]
		f := structField(sd, x.Field)
		if f == nil {
			return nil, nil
		}
		for k := range len(path) + 1 {
			if pt, ok := typeAt(f.Type, path[:k]).(ast.ParamType); ok {
				return c.readSource(x.Target, append([]int{slices.Index(sd.TypeParams, pt.Name)}, path[k:]...))
			}
		}
		return nil, nil
	}
	return e, path
}

// readsLiteralPart is true for a read of a tuple, array or struct literal or of
// a constructor call, such as `[x, 2][0]` and `Some(x)?`, and for arithmetic on
// one.
func (c *checker) readsLiteralPart(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.Unary:
		return c.readsLiteralPart(x.Operand)
	case *ast.Binary:
		return c.readsLiteralPart(x.Left) || c.readsLiteralPart(x.Right)
	}
	source, path := c.readSource(e, nil)
	if _, ok := c.info.EnumConstructions[source]; ok {
		return len(path) > 0
	}
	switch source.(type) {
	case *ast.ArrayLit, *ast.StructLit, *ast.TupleLit:
		return len(path) > 0
	}
	return false
}

// readType is the type of e, a local, a literal, a generic call, a branch on
// them or a chain of reads of one. It is nil for another value.
func (c *checker) readType(e ast.Expr) ast.Type {
	switch x := e.(type) {
	case *ast.Ident:
		if decl := c.litCompositeReads[x]; decl != nil {
			return decl.Type
		}
	case *ast.StructLit:
		if x.EnumName != "" && len(x.TypeArgs) == 0 {
			return nil
		}
		return writtenLitType(x)
	case *ast.IfExpr, *ast.MatchExpr, *ast.BlockExpr:
		for _, leaf := range valueLeaves(e) {
			if leaf != e {
				if t := c.readType(leaf); t != nil {
					return t
				}
			}
		}
	case *ast.Call:
		call, fn, t := c.genericCallProjection(x)
		if call == nil {
			return nil
		}
		sub := map[string]ast.Type{}
		for k, tp := range fn.TypeParams {
			sub[tp] = call.TypeArgs[k]
		}
		return substituteType(t, sub)
	case *ast.Index:
		if al, ok := x.Array.(*ast.ArrayLit); ok && len(al.Elems) > 0 {
			return c.readType(al.Elems[0])
		}
		if at, ok := c.readType(x.Array).(ast.ArrayType); ok {
			return at.Elem
		}
	case *ast.FieldAccess:
		if tl, ok := x.Target.(*ast.TupleLit); ok {
			if k, err := strconv.Atoi(x.Field); err == nil && k < len(tl.Elems) {
				return c.readType(tl.Elems[k])
			}
			return nil
		}
		return c.declaredFieldType(c.readType(x.Target), x.Field)
	}
	return nil
}

// litPartLocal is the literal part of a composite local that recv reads,
// such as `t.0`, `p.x` or `xs[0]`.
func (c *checker) litPartLocal(recv ast.Expr) *litLocal {
	if fa, ok := recv.(*ast.FieldAccess); ok {
		if ll := c.litFields[fa]; ll != nil {
			return ll
		}
		if ll := c.litFloatFields[fa]; ll != nil {
			return ll
		}
	}
	id, path := c.litPlacePath(recv)
	if id == nil || len(path) == 0 {
		return nil
	}
	return c.litNestedPart(c.litCompositeReads[id], path)
}

// followLitReceiver gives the method call the type arguments of its array,
// struct or enum receiver, a literal local, once a use settles a part of
// that receiver. An append or a with step follows its result instead.
func (c *checker) followLitReceiver(call *ast.Call, recv ast.Expr, t ast.Type, s *scope) {
	retarget := func(t ast.Type) {
		switch t := t.(type) {
		case ast.ArrayType:
			c.retargetReceiver(call, t, []ast.Type{t.Elem})
		case ast.StructType:
			c.retargetReceiver(call, t, t.Args)
		case ast.EnumType:
			c.retargetReceiver(call, t, t.Args)
		}
	}
	if c.followLitPlace(recv, retarget) != nil || !holdsPolymorphicNumeric(t) || !c.buildsFromLitLocal(recv) && !c.readsOpenParts(recv, t) {
		return
	}
	// The receiver has no name. Its parts follow the locals in it as those of
	// a local with the same value do.
	decl := &ast.Var{P: recv.Pos(), Type: t, Init: recv}
	switch t := t.(type) {
	case ast.StructType:
		c.beginLitCompositeLocal(decl, t.Args, s)
	case ast.EnumType:
		c.beginLitCompositeLocal(decl, t.Args, s)
	}
	c.beginLitNestedLocal(decl, s)
	for _, ll := range append(slices.Clone(c.litCompositeOf[decl]), c.litNestedOf[decl]...) {
		switch {
		case ll == nil || ll.fixed:
		case ll.float:
			ll.onFloatFix = append(ll.onFloatFix, func(ast.FloatType) { retarget(decl.Type) })
		default:
			ll.onFix = append(ll.onFix, func(ast.NumberType) { retarget(decl.Type) })
		}
	}
}

// readsOpenParts is true when an open literal local gives a number part of e,
// a value of type t, such as the `xs` of `id(xs)` or `(xs, 1).0`.
func (c *checker) readsOpenParts(e ast.Expr, t ast.Type) bool {
	reads := false
	c.visitOpenParts(e, t, func([]int, *litLocal) { reads = true })
	return reads
}

// visitOpenParts calls visit for each open literal local that gives a number
// part of e, a value of type t, with the path of that part.
func (c *checker) visitOpenParts(e ast.Expr, t ast.Type, visit func([]int, *litLocal)) {
	for _, path := range numberPaths(t, nil) {
		c.walkLitInitParts(e, path, func(part ast.Expr, rest []int) {
			var ll *litLocal
			if len(rest) > 0 {
				ll = c.litReadPart(part, rest)
			} else if id, ok := part.(*ast.Ident); ok {
				ll = cmp.Or(c.litIdents[id], c.litFloatIdents[id])
			}
			if ll != nil && !ll.fixed {
				visit(path, ll)
			}
		})
	}
}

// followStepReceiver gives an append or a with call the type of its receiver
// recv, a value block or a read, after the uses settle the literal locals in
// recv.
func (c *checker) followStepReceiver(call *ast.Call, recv ast.Expr, t ast.ArrayType) {
	c.visitOpenParts(recv, t, func(path []int, ll *litLocal) {
		c.onLitSettled = append(c.onLitSettled, func() {
			var w ast.Type = ll.width
			if ll.float {
				w = ll.fwidth
			}
			want := withTypeAt(t, path, w).(ast.ArrayType)
			if !ll.fixed || ast.Equal(t, want) {
				return
			}
			t = want
			c.settleNumeric(recv, t)
			c.settleNumeric(call.Args[len(call.Args)-1], t.Elem)
			c.stampLitArrayStep(call, t)
		})
	})
}

// buildsFromLitLocal is true for a composite literal or a variant that has an
// open number literal local in it, such as `[k]` or `Some((k, 1))`.
func (c *checker) buildsFromLitLocal(e ast.Expr) bool {
	holds := func(e ast.Expr) bool {
		if id, ok := e.(*ast.Ident); ok {
			ll := cmp.Or(c.litIdents[id], c.litFloatIdents[id])
			return ll != nil && !ll.fixed
		}
		return c.buildsFromLitLocal(e)
	}
	switch x := e.(type) {
	case *ast.ArrayLit:
		return slices.ContainsFunc(x.Elems, holds)
	case *ast.TupleLit:
		return slices.ContainsFunc(x.Elems, holds)
	case *ast.StructLit:
		return slices.ContainsFunc(x.Fields, func(f ast.FieldInit) bool { return holds(f.Value) })
	case *ast.Call:
		return isVariantCall(x) && slices.ContainsFunc(x.Args, holds)
	}
	return false
}

// followLitArgs gives the generic call n each type argument that the literal
// part of an argument binds, once a use fixes that part. The argument reads a
// literal composite local, as `p` in `keep(p, "s")`. The other arguments of
// that type argument then settle to it. A tuple receiver follows here, and any
// other receiver of a method call with followLitReceiver.
func (c *checker) followLitArgs(n *ast.Call, fn *ast.FuncDecl, recvIsArg0 bool, sub map[string]ast.Type) {
	if len(n.TypeArgs) != len(fn.TypeParams) {
		return
	}
	open := make([]bool, len(fn.TypeParams))
	for k, tp := range fn.TypeParams {
		open[k] = holdsPolymorphicNumeric(sub[tp])
	}
	for i, arg := range n.Args {
		if i >= len(fn.Params) || !containsParamType(fn.Params[i].Type) {
			continue
		}
		param := fn.Params[i].Type
		if recvIsArg0 && i == 0 && !isTuple(param) {
			continue
		}
		now := c.followLitPlace(arg, func(t ast.Type) {
			got := map[string]ast.Type{}
			if !c.unifyType(param, t, got) {
				return
			}
			for k, tp := range fn.TypeParams {
				if a, ok := got[tp]; ok && open[k] && !holdsPolymorphicNumeric(a) {
					n.TypeArgs[k] = a
					open[k] = false
					c.settleOtherArgs(fn, n, i, tp, a)
				}
			}
		})
		// A float type argument stays open while a literal part gives it.
		got := map[string]ast.Type{}
		if now != nil && c.unifyType(param, now, got) {
			for k, tp := range fn.TypeParams {
				if a, ok := got[tp].(ast.FloatType); ok && a.Polymorphic && open[k] {
					n.TypeArgs[k] = a
				}
			}
		}
	}
	if slices.Contains(open, true) {
		c.followLitCompositeArgs(n, fn, open, sub)
	}
}

// followLitCompositeArgs gives the generic call n each open type argument that
// a composite literal or branch argument has when each literal local has its type, such
// as `id((x, 1))`. The literal parts of the other arguments take it too.
func (c *checker) followLitCompositeArgs(n *ast.Call, fn *ast.FuncDecl, open []bool, sub map[string]ast.Type) {
	composite := func(e ast.Expr) bool {
		switch e.(type) {
		case *ast.ArrayLit, *ast.StructLit, *ast.TupleLit, *ast.IfExpr, *ast.MatchExpr, *ast.BlockExpr:
			return true
		case *ast.Call:
			_, variant := c.info.EnumConstructions[e]
			return variant
		}
		return false
	}
	if !slices.ContainsFunc(n.Args, composite) {
		return
	}
	for k, tp := range fn.TypeParams {
		if parts, ok := typeParamArgParts(fn, n, tp); ok && open[k] {
			for _, path := range numberPaths(sub[tp], nil) {
				c.linkArgParts(parts, path, n.P)
			}
		}
	}
	c.onLitSettled = append(c.onLitSettled, func() {
		now := maps.Clone(sub)
		for k, tp := range fn.TypeParams {
			now[tp] = n.TypeArgs[k]
		}
		for i, arg := range n.Args {
			got := map[string]ast.Type{}
			if i >= len(fn.Params) || !c.unifyType(fn.Params[i].Type, c.litPartType(arg, substituteType(fn.Params[i].Type, now)), got) {
				continue
			}
			for k, tp := range fn.TypeParams {
				if open[k] && got[tp] != nil && !ast.Equal(got[tp], now[tp]) && !intPartToFloat(got[tp], now[tp]) {
					n.TypeArgs[k] = defaultLiteralParts(got[tp])
				}
			}
		}
	})
}

// linkArmParts makes the literal locals that the arms of one value of type t
// read at the same number part one group.
func (c *checker) linkArmParts(arms []ast.Expr, t ast.Type, pos ast.Position) {
	if t == nil || !holdsPolymorphicNumeric(t) {
		return
	}
	var parts []argPart
	for _, arm := range arms {
		parts = append(parts, argPart{arg: arm})
	}
	for _, path := range numberPaths(t, nil) {
		c.linkArgParts(parts, path, pos)
	}
}

// linkArgParts makes the literal locals that the argument parts of a call read
// at path one group.
func (c *checker) linkArgParts(parts []argPart, path []int, pos ast.Position) {
	var at []argPart
	for _, p := range parts {
		at = append(at, argPart{arg: p.arg, path: append(slices.Clone(p.path), path...)})
	}
	locals, _ := c.litPartLocalsAll(at, nil, false)
	for _, other := range locals[min(1, len(locals)):] {
		c.linkLitLocals(locals[0], other, pos)
	}
}

// followLitPlace runs retargetTo with the type of the place that e reads in a
// literal composite local, each time a use fixes a literal part of it. It
// returns the type of the place now, or nil when no literal part is open.
func (c *checker) followLitPlace(e ast.Expr, retargetTo func(ast.Type)) ast.Type {
	id, base, tmpl, owner := c.litPlace(e)
	if id == nil {
		return nil
	}
	decl := c.litCompositeReads[id]
	if decl == nil {
		return nil
	}
	place := func() ast.Type {
		t := typeAt(decl.Type, base)
		if tmpl != nil {
			_, args := literalNominalArgs(t)
			if len(args) != len(owner) {
				return nil
			}
			sub := map[string]ast.Type{}
			for k, tp := range owner {
				sub[tp] = args[k]
			}
			t = substituteType(tmpl, sub)
		}
		return t
	}
	retarget := func() {
		if t := place(); t != nil {
			retargetTo(t)
		}
	}
	followed := false
	follow := func(ll *litLocal, path []int) {
		if ll == nil || ll.fixed || len(path) <= len(base) || !slices.Equal(path[:len(base)], base) {
			return
		}
		followed = true
		if ll.float {
			ll.onFloatFix = append(ll.onFloatFix, func(ast.FloatType) { retarget() })
		} else {
			ll.onFix = append(ll.onFix, func(ast.NumberType) { retarget() })
		}
	}
	for i, ll := range c.litCompositeOf[decl] {
		follow(ll, []int{i})
	}
	for _, ll := range c.litNestedOf[decl] {
		follow(ll, ll.path)
	}
	if !followed {
		return nil
	}
	return place()
}

// retargetReceiver gives the method call recv as its receiver. Each argument
// of recv goes to the type parameter that the receiver names. A type
// parameter of the method itself keeps its type argument. The other arguments
// of a type parameter settle with it.
func (c *checker) retargetReceiver(call *ast.Call, recv ast.Type, args []ast.Type) {
	call.Method.Receiver = recv
	var fn *ast.FuncDecl
	if id, ok := call.Callee.(*ast.Ident); ok {
		fn = c.info.GenericFuncs[id.Name]
	}
	if fn == nil || len(call.TypeArgs) != len(fn.TypeParams) {
		call.TypeArgs = args
		return
	}
	typeArgs := slices.Clone(call.TypeArgs)
	for i, a := range args {
		if tp, ok := receiverArgParam(fn, i); ok {
			if k := slices.Index(fn.TypeParams, tp); k >= 0 {
				typeArgs[k] = a
			}
		}
	}
	was := call.TypeArgs
	call.TypeArgs = typeArgs
	for k, tp := range fn.TypeParams {
		// A type argument that only float literals gave has the default f64 already.
		if !holdsPolymorphicNumeric(typeArgs[k]) && (holdsPolymorphicNumeric(was[k]) || !ast.Equal(was[k], typeArgs[k])) {
			c.settleOtherArgs(fn, call, 0, tp, typeArgs[k])
		}
	}
}

// settleOtherArgs gives each argument of call, except argument i, the type
// want at the places of the type parameter tp.
func (c *checker) settleOtherArgs(fn *ast.FuncDecl, call *ast.Call, i int, tp string, want ast.Type) {
	for j, p := range fn.Params {
		if j != i && j < len(call.Args) && typeMentionsParam(p.Type, tp) {
			c.settleParamParts(fn, call, j, tp, want)
		}
	}
}

// integerAtFloat reports whether the destination dest of a call of fn gives an
// integer type to a part that is a float in want, the types of its type
// parameters.
func (c *checker) integerAtFloat(fn *ast.FuncDecl, dest ast.Type, want map[string]ast.Type) bool {
	for tp, t := range want {
		w, ok := c.genericResultBinding(fn.ReturnType, dest, tp)
		if !ok {
			w, ok = c.compositeResultBinding(fn.ReturnType, dest, tp)
		}
		if !ok {
			continue
		}
		paths, _ := numberPartPaths(t, w, nil)
		if slices.ContainsFunc(paths, func(p []int) bool { return isFloat(typeAt(t, p)) && isInteger(typeAt(w, p)) }) {
			return true
		}
	}
	return false
}

// decideLitReceiver gives an open literal receiver the type that a typed
// argument, or a float literal beside an integer literal, gives a type
// parameter of the receiver, such as the u8 of `y` in `xs.has(y)` for
// `let xs = [250, 1];`. It returns the signature with that type, or nil when
// the argument decides nothing.
func (c *checker) decideLitReceiver(n *ast.Call, fn *ast.FuncDecl, declared, ft *ast.FuncType, i int, at, dest ast.Type, sub map[string]ast.Type) *ast.FuncType {
	if fn == nil || sub == nil || i >= len(declared.Params) || len(n.Args) == 0 {
		return nil
	}
	probe := map[string]ast.Type{}
	if !c.unifyType(declared.Params[i], at, probe) {
		return nil
	}
	want := map[string]ast.Type{}
	for tp, t := range probe {
		have := sub[tp]
		if isCompositeType(have) {
			t = takeSettledParts(t, have)
		}
		if isFloat(have) && !isFloat(t) || isOpenFloat(t) && isPolymorphicNumeric(have) && !isFloat(have) && c.readsIntLocalAt(n.Args[0], declared.Params[0], tp) {
			continue
		}
		if isPolymorphicNumeric(have) && (settledNumeric(t) || isFloat(t)) || isCompositeType(have) && !ast.Equal(have, t) && openPartsTake(have, t) {
			want[tp] = t
		}
	}
	if len(want) == 0 {
		return nil
	}
	recv := substituteType(substituteType(declared.Params[0], want), sub)
	if containsParamType(recv) {
		return nil
	}
	c.settleNumeric(n.Args[0], recv)
	// The literals of the receiver stay integers where the destination dest gives
	// an integer type. The destination then refuses the float argument only.
	if !c.integerAtFloat(fn, dest, want) {
		c.promoteIntLiterals(n.Args[0], recv)
	}
	for tp, t := range want {
		sub[tp] = t
	}
	if ft == declared {
		return nil
	}
	id, _ := n.Callee.(*ast.Ident)
	own := map[string]ast.Type{}
	for _, tp := range fn.TypeParams {
		if t, ok := sub[tp]; ok && id != nil && c.receiverDeclares(id.Name, tp) {
			own[tp] = t
		}
	}
	params := make([]ast.Type, len(declared.Params))
	for k, p := range declared.Params {
		params[k] = substituteType(p, own)
	}
	return &ast.FuncType{Params: params, ParamOwn: ft.ParamOwn, ResultOwn: ft.ResultOwn, Result: substituteType(declared.Result, own)}
}

// deferLitReceiver keeps an open literal receiver open: the method takes
// the width the receiver settles to, from any use in the function.
func (c *checker) deferLitReceiver(call *ast.Call, recv ast.Expr, t ast.Type, prefer []string) *litLocal {
	ll := c.litReceiverLocal(recv, t)
	if ll == nil || ll.fixed {
		return nil
	}
	if c.litRecvCalls == nil {
		c.litRecvCalls = map[*ast.Call][]int{}
	}
	c.litRecvCalls[call] = nil
	field := call.Method.Field
	retarget := func(w ast.Type) {
		name, _ := methodTypeName(w)
		callee := call.Callee.(*ast.Ident)
		if mangled, owner, _, found := c.resolveMethodFrom(name, field, prefer); found {
			callee.Name = c.instForReceiver(name, field, owner, mangled, w)
		} else if builtin, found := builtinScalarMethod(name, field); found {
			callee.Name = builtin
		} else {
			c.errfCode(call.Method.FieldPos, "E043", "%s", c.unknownMethodMessage(name, field, w))
			return
		}
		call.Method.Receiver = w
		if _, tree := recv.(*ast.Call); !tree {
			_, tree = recv.(*ast.Ident)
			if !tree {
				c.settleNumeric(recv, w)
				c.retypeLitStructs(recv)
			}
		}
		ft := c.info.FuncSigs[callee.Name]
		for _, i := range c.litRecvCalls[call] {
			if ft != nil && i < len(ft.Params) {
				c.settleNumeric(call.Args[i], ft.Params[i])
			}
		}
	}
	if ll.float {
		ll.onFloatFix = append(ll.onFloatFix, func(w ast.FloatType) { retarget(w) })
	} else {
		ll.onFix = append(ll.onFix, func(w ast.NumberType) { retarget(w) })
	}
	return ll
}

// followLiteralTypeArgs gives a type argument of n that stays an open number
// the type that the first open literal argument of that type parameter
// settles to. Each other argument of the parameter must then fit that type.
// A float beside an integer literal local does not bind the type parameter:
// the type argument follows the local, and the float must fit it.
func (c *checker) followLiteralTypeArgs(n *ast.Call, fn *ast.FuncDecl, ft *ast.FuncType, argTypes []ast.Type, recvIsArg0 bool, sub map[string]ast.Type) {
	decided := make([]bool, len(fn.TypeParams))
	for k, tp := range fn.TypeParams {
		if k >= len(n.TypeArgs) {
			continue
		}
		if !isPolymorphicNumeric(sub[tp]) && !isFloat(sub[tp]) {
			c.errKeptIntCallArgs(n, ft, argTypes, recvIsArg0, tp, sub[tp])
			continue
		}
		var idx []int
		fnArgs := map[int]*litLocal{}
		callArgs := map[int]*litLocal{}
		rt, direct := fn.ReturnType.(ast.ParamType)
		followsFn := !paramInFuncType(fn.ReturnType, tp)
		for i := range n.Args {
			switch pt := paramAt(ft, i).(type) {
			case ast.ParamType:
				if pt.Name == tp && argTypes[i] != nil {
					idx = append(idx, i)
				}
			case *ast.FuncType:
				if r, ok := pt.Result.(ast.ParamType); ok && r.Name == tp && followsFn {
					if ll := c.litFuncValues[n.Args[i]]; ll != nil && !ll.fixed {
						idx = append(idx, i)
						fnArgs[i] = ll
					}
				}
			default:
				ll := c.litCallPartLocal(n.Args[i], pt, tp)
				if fnGroup := c.openFuncGroup(n, ft, tp); ll == nil && followsFn && fnGroup != nil {
					ll = c.openPartLocal(n.Args[i], pt, tp, fnGroup.float)
				}
				if ll != nil {
					idx = append(idx, i)
					callArgs[i] = ll
				}
			}
		}
		open := map[int]*litLocal{}
		leader := -1
		for _, i := range idx {
			ll := fnArgs[i]
			if ll == nil {
				ll = callArgs[i]
			}
			if ll == nil {
				ll = c.litReceiverLocal(n.Args[i], argTypes[i])
			}
			if ll == nil {
				ll = c.litCallPartLocal(n.Args[i], paramAt(ft, i), tp)
			}
			if ll != nil && !ll.fixed {
				open[i] = ll
				if leader < 0 {
					leader = i
				}
			}
		}
		if leader < 0 {
			continue
		}
		if isFloat(sub[tp]) && !open[leader].float && (leader != idx[0] && fnArgs[leader] == nil || c.readsLiteralPart(n.Args[leader])) {
			// The check of the instance reports the integer beside the float. A
			// float literal before a call has no type for that check.
			if call, _, _ := c.genericCallProjection(n.Args[leader]); call != nil && isPolymorphicNumeric(sub[tp]) {
				i := leader
				want := substituteType(paramAt(ft, i), map[string]ast.Type{tp: ast.FloatType{Width: 64}})
				open[i].onFix = append(open[i].onFix, func(w ast.NumberType) {
					c.errArgMismatch(n, i, recvIsArg0, want, c.postSettleType(n.Args[i], w))
				})
			}
			continue
		}
		if first := idx[0]; first < leader && isFloat(argTypes[first]) && fnArgs[leader] != nil && !open[leader].float && c.readsIntLocal(fnArgs[leader]) {
			// The float binds tp first, so the lambda does not fit.
			c.settleLitFuncDefault(open[leader], n.Args[leader].Pos())
			want := substituteType(paramAt(ft, leader), map[string]ast.Type{tp: argTypes[first]})
			c.errArgMismatch(n, leader, recvIsArg0, want, c.postSettleType(n.Args[leader], argTypes[leader]))
			continue
		}
		if !isPolymorphicNumeric(sub[tp]) {
			if open[leader].float {
				continue
			}
			// An integer literal local does not become a float.
			sub[tp] = ast.NumberType{Polymorphic: true}
		}
		n.TypeArgs[k] = sub[tp]
		for i, ll := range fnArgs {
			if open[i] == nil {
				continue
			}
			if i != leader {
				c.linkLitLocals(open[leader], ll, n.P)
			}
			if c.litFuncFollowed == nil {
				c.litFuncFollowed = map[ast.Expr]bool{}
			}
			c.litFuncFollowed[n.Args[i]] = true
		}
		if c.litFollowCalls == nil {
			c.litFollowCalls = map[*ast.Call]bool{}
		}
		c.litFollowCalls[n] = true
		if c.litFollowLeaders == nil {
			c.litFollowLeaders = map[*ast.Call]map[int]*litLocal{}
		}
		if c.litFollowLeaders[n] == nil {
			c.litFollowLeaders[n] = map[int]*litLocal{}
		}
		c.litFollowLeaders[n][k] = open[leader]
		if direct && rt.Name == tp && len(fnArgs) > 0 && (open[leader].float || !isFloat(sub[tp])) {
			if c.litCalls == nil {
				c.litCalls = map[*ast.Call]*litLocal{}
			}
			c.litCalls[n] = open[leader]
		}
		k := k
		fits := func(j int) {
			want := substituteType(paramAt(ft, j), map[string]ast.Type{tp: n.TypeArgs[k]})
			if open[j] == nil {
				c.settleNumeric(n.Args[j], want)
			}
			got := c.postSettleType(n.Args[j], argTypes[j])
			if fnArgs[j] != nil {
				have := argTypes[j].(*ast.FuncType)
				if !ast.Equal(want.(*ast.FuncType).Result, have.Result) {
					c.errArgMismatch(n, j, recvIsArg0, want, have)
				}
				return
			}
			if !ast.Equal(want, got) && !losslessNumericWiden(got, want) && !c.argAssignable(want, got, false) {
				c.errArgMismatch(n, j, recvIsArg0, want, got)
			}
		}
		for _, i := range idx {
			ll := open[i]
			if ll == nil {
				continue
			}
			i := i
			follow := func(w ast.Type) {
				if i != leader {
					if decided[k] {
						fits(i)
					}
					return
				}
				decided[k] = true
				n.TypeArgs[k] = w
				// The literal `W { v: 3 }` of `W { v: 3 }.or(() => 4)` has no group to follow.
				for j, p := range fn.Params {
					if j < len(n.Args) && !slices.Contains(idx, j) && typeMentionsParam(p.Type, tp) && c.openParamParts(p.Type, tp, n.Args[j]) {
						c.settleParamParts(fn, n, j, tp, w)
					}
				}
				for _, j := range idx {
					if j != leader && (open[j] == nil || open[j].fixed) {
						fits(j)
					}
				}
			}
			if ll.float {
				ll.onFloatFix = append(ll.onFloatFix, func(w ast.FloatType) { follow(w) })
			} else {
				ll.onFix = append(ll.onFix, func(w ast.NumberType) { follow(w) })
			}
		}
	}
}

// errKeptIntCallArgs reports each argument of n at the type parameter tp whose
// type differs from the type of the first such argument, when one of them
// keeps an integer type argument where bound, the binding of tp, has a float.
// Such an argument holds a generic call that follows an integer literal
// local. The report waits for the type of that local.
func (c *checker) errKeptIntCallArgs(n *ast.Call, ft *ast.FuncType, argTypes []ast.Type, recvIsArg0 bool, tp string, bound ast.Type) {
	var idx []int
	var leader *litLocal
	for i, arg := range n.Args {
		if pt, ok := paramAt(ft, i).(ast.ParamType); !ok || pt.Name != tp || argTypes[i] == nil {
			continue
		}
		idx = append(idx, i)
		if _, ll := c.keptIntCallsType(arg, bound, c.polymorphicIntDefault(), false); leader == nil {
			leader = ll
		}
	}
	if leader == nil {
		return
	}
	report := func() {
		var first ast.Type
		for _, i := range idx {
			own := c.keptIntCallsOr(n.Args[i], bound, argTypes[i])
			if first == nil {
				first = own
			} else if !ast.Equal(own, first) {
				c.errArgMismatch(n, i, recvIsArg0, first, own)
			}
		}
	}
	if leader.fixed {
		report()
		return
	}
	leader.onFix = append(leader.onFix, func(ast.NumberType) { report() })
}

// litCallPartLocal gives the literal group that the type parameter tp follows
// in arg, a generic call at the parameter type pt, such as the group of `n`
// in `mk(n)` at `Box[T]`. It is nil when no part of arg follows a group.
func (c *checker) litCallPartLocal(arg ast.Expr, pt ast.Type, tp string) *litLocal {
	paths, ok := paramPaths(pt, tp, nil)
	call, fn, declared := c.genericCallProjection(arg)
	if !ok || call == nil {
		return nil
	}
	for _, path := range paths {
		inner, ok := typeAt(declared, path).(ast.ParamType)
		if !ok {
			continue
		}
		k := slices.Index(fn.TypeParams, inner.Name)
		if ll := c.litFollowLeaders[call][k]; ll != nil && !ll.fixed {
			return ll
		}
	}
	return nil
}

// openFuncGroup is the group of the first lambda argument of n with an open
// literal result that binds the type parameter tp.
func (c *checker) openFuncGroup(n *ast.Call, ft *ast.FuncType, tp string) *litLocal {
	for i, a := range n.Args {
		if c.literalFuncResult(paramAt(ft, i), tp, a) && !c.litFuncValues[a].fixed {
			return c.litFuncValues[a]
		}
	}
	return nil
}

// openReceiverBesideFunc is true when only literals and open literal locals
// give the receiver of the method call n its type parameter, or a float does,
// and a lambda argument with an open literal result binds it too. An example is
// `m.unwrap_or_else(() => 4)` for `let m = Some(3);`.
func (c *checker) openReceiverBesideFunc(n *ast.Call, fn *ast.FuncDecl, declared *ast.FuncType, method bool) bool {
	return method && slices.ContainsFunc(fn.TypeParams, func(tp string) bool {
		ll := c.openFuncGroup(n, declared, tp)
		return ll != nil && (ll.float || c.openParamParts(paramAt(declared, 0), tp, n.Args[0]))
	})
}

// openPartLocal is the open literal local, a float or an integer one, that arg
// gives the type parameter tp of the parameter type pt, such as `m` in
// `two(m, f)` for `let m = Some(3);`.
func (c *checker) openPartLocal(arg ast.Expr, pt ast.Type, tp string, float bool) *litLocal {
	paths, ok := paramPaths(pt, tp, nil)
	if !ok {
		return nil
	}
	for _, path := range paths {
		locals, _ := c.litPartLocalsAll([]argPart{{arg: arg, path: path}}, nil, float)
		if i := slices.IndexFunc(locals, func(ll *litLocal) bool { return !ll.fixed && ll.float == float }); i >= 0 {
			return locals[i]
		}
	}
	return nil
}

func paramAt(ft *ast.FuncType, i int) ast.Type {
	if i < len(ft.Params) {
		return ft.Params[i]
	}
	return nil
}

// floatArmsType is the type t of a value if or match. A float value that a
// branch fills with an integer literal local has the float type want of its
// place, or f64. A float part of a tuple or an enum value keeps its width open.
func (c *checker) floatArmsType(want, t ast.Type, arms ...ast.Expr) ast.Type {
	if tt, ok := t.(ast.FloatType); ok && tt.Polymorphic {
		wt, placed := want.(ast.FloatType)
		if !placed || wt.Polymorphic {
			wt = ast.FloatType{Width: 64}
		}
		for _, arm := range arms {
			if locals, ok := c.litTreeLocals(arm, nil); ok && len(locals) > 0 {
				return wt
			}
		}
	}
	return t
}

// payloadsOfParam gives the payloads of the enum construction e whose
// declared type is the type parameter param of ed.
func (c *checker) payloadsOfParam(e ast.Expr, ed *ast.EnumDecl, param string) []ast.Expr {
	call, ok := e.(*ast.Call)
	if !ok {
		return nil
	}
	construction, ok := c.info.EnumConstructions[e]
	if !ok || construction.Type.Name != ed.Name || construction.VariantIndex >= len(ed.Variants) {
		return nil
	}
	var out []ast.Expr
	for j, pt := range ed.Variants[construction.VariantIndex].Payloads {
		if p, ok := pt.(ast.ParamType); ok && p.Name == param && j < len(call.Args) {
			out = append(out, call.Args[j])
		}
	}
	return out
}

// settleFloatArm settles a branch of a float if or match. The branch reads an
// integer literal local as a float, and the local stays an integer.
func (c *checker) settleFloatArm(e ast.Expr, hf ast.FloatType) {
	switch x := e.(type) {
	case *ast.Ident:
		if ll := c.litIdents[x]; ll != nil {
			c.readLitLocalAsFloat(x, ll, hf)
			return
		}
	case *ast.Unary:
		if x.Op == "-" || x.Op == "+" {
			c.settleFloatArm(x.Operand, hf)
			x.CheckedType = c.postSettleType(x.Operand, x.CheckedType)
			return
		}
	case *ast.Binary:
		switch x.Op {
		case "+", "-", "*", "/":
			if x.FloatWidth == 0 && x.IntWidth == 0 && !x.IsStringConcat {
				c.settleFloatArm(x.Left, hf)
				c.settleFloatArm(x.Right, hf)
				x.IsFloat = true
				x.FloatWidth = hf.NormalWidth()
				return
			}
		}
	case *ast.BlockExpr:
		if x.Tail != nil {
			c.settleFloatArm(x.Tail, hf)
		}
		return
	case *ast.IfExpr, *ast.MatchExpr:
		if c.armReadsIntLitLocal(x) {
			for _, leaf := range valueLeaves(x) {
				c.settleFloatArm(leaf, hf)
			}
			switch v := x.(type) {
			case *ast.IfExpr:
				v.IsFloat = true
			case *ast.MatchExpr:
				v.IsFloat = true
			}
			return
		}
	case *ast.Call, *ast.Index, *ast.FieldAccess, *ast.TryOp:
		if cast := c.numericCasts[x]; cast != nil && isFloat(cast.Target) {
			cast.Target = ast.FloatType{Width: hf.NormalWidth()}
			return
		}
		c.noteArmLocals(x)
		if ll := c.armLocals[x]; ll != nil {
			c.readLitLocalAsFloat(x, ll, hf)
			return
		}
	}
	c.settleNumeric(e, hf)
}

// noteArmLocals records the integer literal local that gives each call and
// read in the branch e its type. The type is settled before the float width of
// the branch is known.
func (c *checker) noteArmLocals(e ast.Expr) {
	switch x := e.(type) {
	case *ast.Unary:
		c.noteArmLocals(x.Operand)
	case *ast.Binary:
		c.noteArmLocals(x.Left)
		c.noteArmLocals(x.Right)
	case *ast.Call, *ast.Index, *ast.FieldAccess, *ast.TryOp:
		if locals, open := c.litTreeLocals(x, nil); open && len(locals) > 0 {
			if c.armLocals == nil {
				c.armLocals = map[ast.Expr]*litLocal{}
			}
			c.armLocals[x] = locals[0]
		}
	}
}

// holdsArmLocal is true when noteArmLocals recorded a call or a read in e.
func (c *checker) holdsArmLocal(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.Unary:
		return c.holdsArmLocal(x.Operand)
	case *ast.Binary:
		return c.holdsArmLocal(x.Left) || c.holdsArmLocal(x.Right)
	}
	return c.armLocals[e] != nil
}

// settleArm settles a branch of a value if or match to hint.
func (c *checker) settleArm(e ast.Expr, hint ast.Type) {
	if c.unjoined[e] {
		return
	}
	join := c.branchJoin
	c.branchJoin = nil
	if hf, ok := hint.(ast.FloatType); ok && !hf.Polymorphic {
		c.settleFloatArm(e, hf)
		return
	}
	if block, ok := e.(*ast.BlockExpr); ok {
		if block.Tail != nil {
			c.branchJoin = join
			c.settleArm(block.Tail, hint)
		}
		return
	}
	if lit := c.placeAsFloat(e, hint); lit != nil {
		if c.armRewrites == nil {
			c.armRewrites = map[ast.Expr]ast.Expr{}
		}
		c.armRewrites[e] = lit
		return
	}
	if isFloat(hint) {
		if c.floatArms == nil {
			c.floatArms = map[ast.Expr]bool{}
		}
		c.floatArms[e] = true
		c.noteArmLocals(e)
	}
	c.branchValue = true
	c.branchJoin = join
	c.settleNumeric(e, hint)
}

// placeAsFloat rebuilds e, a read of a literal tuple or enum local or of a
// part of one, as a value of type hint. Each integer literal part that hint
// makes a float reads as a float. It is nil when no part changes. A tuple
// place that can do more than read is read once, into a new local.
func (c *checker) placeAsFloat(e ast.Expr, hint ast.Type) ast.Expr {
	id, path := c.litPlacePath(e)
	if id == nil || c.litCompositeReads[id] == nil {
		return nil
	}
	place := copyPlace(e)
	switch h := hint.(type) {
	case ast.TupleType:
		if purePlace(e) {
			return c.tupleLocalAsFloat(id, path, place, h)
		}
		held := &ast.Ident{P: e.Pos(), Name: "__lft"}
		if lit := c.tupleLocalAsFloat(id, path, held, h); lit != nil {
			return &ast.BlockExpr{P: e.Pos(), Stmts: []ast.Stmt{&ast.Var{P: e.Pos(), Name: held.Name, Init: place}}, Tail: lit}
		}
	case ast.EnumType:
		if lit := c.enumLocalAsFloat(id, path, place, h); lit != nil {
			return lit
		}
	}
	return nil
}

// copyPlace is a new node for the place e, so that a rewrite of e does not
// also rewrite the read inside its result.
func copyPlace(e ast.Expr) ast.Expr {
	switch x := e.(type) {
	case *ast.Ident:
		copied := *x
		return &copied
	case *ast.Index:
		copied := *x
		return &copied
	case *ast.FieldAccess:
		copied := *x
		return &copied
	}
	return e
}

// purePlace reports whether e reads a local, or a part or an element of one
// at a literal or a local index. Each read of e then gives the same value
// and does nothing else.
func purePlace(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.Ident:
		return true
	case *ast.FieldAccess:
		return purePlace(x.Target)
	case *ast.Index:
		switch x.Idx.(type) {
		case *ast.NumberLit, *ast.Ident:
			return purePlace(x.Array)
		}
	}
	return false
}

// litPartOf is the literal part at path of the composite literal local decl.
func (c *checker) litPartOf(decl *ast.Var, path []int) *litLocal {
	if ll := c.litNestedPart(decl, path); ll != nil {
		return ll
	}
	if parts := c.litCompositeOf[decl]; len(path) == 1 && path[0] < len(parts) {
		return parts[path[0]]
	}
	return nil
}

// enumLocalAsFloat is a match on place that rebuilds the part at path of
// the enum local id variant by variant. Each integer literal payload that he makes a float
// reads as a float. It is nil when no payload changes, and for an enum with
// a variant that has named fields.
func (c *checker) enumLocalAsFloat(id *ast.Ident, path []int, place ast.Expr, he ast.EnumType) ast.Expr {
	decl := c.litCompositeReads[id]
	ed := c.info.Enums[he.Name]
	if decl == nil || ed == nil || len(ed.TypeParams) != len(he.Args) {
		return nil
	}
	arms := make([]*ast.MatchExprArm, len(ed.Variants))
	changed := false
	for k, v := range ed.Variants {
		if len(v.FieldNames) > 0 {
			return nil
		}
		bindings := make([]string, len(v.Payloads))
		args := make([]ast.Expr, len(v.Payloads))
		for j, pt := range v.Payloads {
			bindings[j] = "__lfp" + strconv.Itoa(j)
			binder := &ast.Ident{P: id.P, Name: bindings[j]}
			args[j] = binder
			p, ok := pt.(ast.ParamType)
			a := slices.Index(ed.TypeParams, p.Name)
			if !ok || a < 0 {
				continue
			}
			at := append(slices.Clone(path), a)
			switch w := he.Args[a].(type) {
			case ast.FloatType:
				if ll := c.litPartOf(decl, at); ll != nil && !ll.float && !w.Polymorphic {
					args[j] = c.litPartAsFloat(binder, ll, w)
					changed = true
				}
			case ast.TupleType:
				if lit := c.tupleLocalAsFloat(id, at, binder, w); lit != nil {
					args[j] = lit
					changed = true
				}
			}
		}
		ctor := &ast.Call{P: id.P, Callee: &ast.Ident{P: id.P, Name: v.Name, EnumName: ed.Name}, Args: args, IsVariantCall: true}
		arms[k] = &ast.MatchExprArm{P: id.P, VariantName: v.Name, Bindings: bindings, EnumName: ed.Name, VariantIndex: k, Body: ctor}
	}
	if !changed {
		return nil
	}
	return &ast.MatchExpr{P: id.P, Tag: place, Arms: arms}
}

// tupleLocalAsFloat is the tuple literal that reads the part at path of the
// tuple local id through place, with each integer literal part that ht makes
// a float read as a float. It is nil when no part changes.
func (c *checker) tupleLocalAsFloat(id *ast.Ident, path []int, place ast.Expr, ht ast.TupleType) ast.Expr {
	elems := make([]ast.Expr, len(ht.Elems))
	changed := false
	for i, want := range ht.Elems {
		at := append(slices.Clone(path), i)
		part := &ast.FieldAccess{P: id.P, Target: place, Field: strconv.Itoa(i)}
		elems[i] = part
		switch w := want.(type) {
		case ast.FloatType:
			if ll := c.litNestedPart(c.litCompositeReads[id], at); ll != nil && !ll.float && !w.Polymorphic {
				elems[i] = c.litPartAsFloat(part, ll, w)
				changed = true
			}
		case ast.TupleType:
			if lit := c.tupleLocalAsFloat(id, at, part, w); lit != nil {
				elems[i] = lit
				changed = true
			}
		}
	}
	if !changed {
		return nil
	}
	return &ast.TupleLit{P: id.P, Elems: elems}
}

// litPartAsFloat reads the integer literal part ll at part as a float.
func (c *checker) litPartAsFloat(part ast.Expr, ll *litLocal, hf ast.FloatType) *ast.CastExpr {
	cast := &ast.CastExpr{P: part.Pos(), Inner: part, Target: ast.FloatType{Width: hf.NormalWidth()}, InnerType: ast.NumberType{Width: 32, Signed: true}}
	if ll.fixed {
		cast.InnerType = ll.width
	} else {
		ll.onFix = append(ll.onFix, func(w ast.NumberType) { cast.InnerType = w })
	}
	return cast
}

// readLitLocalAsFloat converts e, a value with the type of the integer literal
// local ll, to the float type hf.
func (c *checker) readLitLocalAsFloat(e ast.Expr, ll *litLocal, hf ast.FloatType) {
	if c.numericCasts == nil {
		c.numericCasts = make(map[ast.Expr]*ast.CastExpr)
	}
	cast := &ast.CastExpr{P: e.Pos(), Inner: e, Target: ast.FloatType{Width: hf.NormalWidth()}, InnerType: ast.NumberType{Width: 32, Signed: true}}
	c.numericCasts[e] = cast
	if ll.fixed {
		cast.InnerType = ll.width
		return
	}
	ll.onFix = append(ll.onFix, func(w ast.NumberType) { cast.InnerType = w })
}

// openArrayLit is true when e is, or holds in a tuple or array part, an empty
// array literal that nothing gives an element type. It reads the literal as
// the self-host checker does.
func openArrayLit(e ast.Expr) bool {
	switch x := litStepRoot(e).(type) {
	case *ast.TupleLit:
		for _, el := range x.Elems {
			if openArrayLit(el) {
				return true
			}
		}
	case *ast.ArrayLit:
		return openElements(x.Elems)
	}
	return false
}

// openElements is true when an array literal with the elements els has an
// open element type. Each element must leave the same part open, such as the
// second part of each tuple in `[([1], []), ([2], [])]`.
func openElements(els []ast.Expr) bool {
	if len(els) == 0 {
		return true
	}
	if first, ok := els[0].(*ast.TupleLit); ok {
		for i := range first.Elems {
			column := make([]ast.Expr, 0, len(els))
			for _, el := range els {
				t, ok := el.(*ast.TupleLit)
				if !ok || len(t.Elems) != len(first.Elems) {
					return false
				}
				column = append(column, t.Elems[i])
			}
			if openElements(column) {
				return true
			}
		}
		return false
	}
	var inner []ast.Expr
	for _, el := range els {
		if emptyArrayRooted(el) {
			continue
		}
		a, ok := litStepRoot(el).(*ast.ArrayLit)
		if !ok {
			return false
		}
		inner = append(inner, a.Elems...)
	}
	return openElements(inner)
}

// emptyArrayRooted is true for an empty array literal, and for an append or a
// with call on one.
func emptyArrayRooted(e ast.Expr) bool {
	lit, ok := litStepRoot(e).(*ast.ArrayLit)
	return ok && len(lit.Elems) == 0
}

// elemlessArray reports the type of an empty array literal.
func elemlessArray(t ast.Type) bool {
	at, ok := t.(ast.ArrayType)
	return ok && at.Elem == nil
}

// readsLocal is true when e is a local, or an element or a field of one.
func readsLocal(e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.Ident:
		return true
	case *ast.Index:
		return readsLocal(e.Array)
	case *ast.FieldAccess:
		return readsLocal(e.Target)
	}
	return false
}

// holdsOpenArrayPart reports an array with no element type in any part of t,
// such as the payload of `Option[[]]`.
func holdsOpenArrayPart(t ast.Type) bool {
	if a, ok := t.(ast.ArrayType); ok && a.Elem == nil {
		return true
	}
	for _, child := range typeChildren(t) {
		if child != nil && holdsOpenArrayPart(child) {
			return true
		}
	}
	return false
}

// keepsOpenArray reports that e, a value of the type t, is or holds an empty
// array literal that nothing gives an element type. An array literal whose
// elements do not join has its E034 instead. An element that has an error of
// its own can be the one that gives the type, so the array has no E020 too.
func (c *checker) keepsOpenArray(t ast.Type, e ast.Expr) bool {
	root := litStepRoot(e)
	if lit, ok := root.(*ast.ArrayLit); ok && c.joinFailedArrays[lit] {
		return false
	}
	return holdsOpenArray(t) && openArrayLit(e) || holdsOpenArrayPart(t) && !readsLocal(root) && !c.arrayElemFailed(root)
}

// arrayElemFailed reports an array literal that is or is in e, and that has an
// element with an error at any depth.
func (c *checker) arrayElemFailed(e ast.Expr) bool {
	switch x := litStepRoot(e).(type) {
	case *ast.ArrayLit:
		return c.literalFailed(x)
	case *ast.TupleLit:
		return slices.ContainsFunc(x.Elems, c.arrayElemFailed)
	case *ast.Index:
		return c.arrayElemFailed(x.Array)
	}
	return false
}

// literalFailed reports an error in e or in an element of the literal e.
func (c *checker) literalFailed(e ast.Expr) bool {
	if c.failedExprs[e] {
		return true
	}
	switch x := e.(type) {
	case *ast.ArrayLit:
		return slices.ContainsFunc(x.Elems, c.literalFailed)
	case *ast.TupleLit:
		return slices.ContainsFunc(x.Elems, c.literalFailed)
	case *ast.Call:
		return slices.ContainsFunc(x.Args, c.literalFailed)
	}
	return false
}

func (c *checker) errOpenArray(pos ast.Position) {
	c.errfCode(pos, "E020", "empty array literal needs a type annotation")
}

// holdsOpenArray is true when t is, or holds in a tuple or array part, an
// array with no element type.
func holdsOpenArray(t ast.Type) bool {
	switch t := t.(type) {
	case ast.ArrayType:
		return t.Elem == nil || holdsOpenArray(t.Elem)
	case ast.TupleType:
		for _, e := range t.Elems {
			if holdsOpenArray(e) {
				return true
			}
		}
	}
	return false
}
