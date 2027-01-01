package checker

import (
	"slices"

	"github.com/jakechampion/lang/internal/syntax/ast"
)

// A `send` parameter is a worker boundary: its argument is copied into
// another heap, so the argument's type, and a closure argument's captures,
// must be send-safe (E100). compiler/checker.fern's send_guard_call holds
// the same rule. The result of the closure crosses only where the callee
// copies it, and the `Send` bound or `__send_copy` checks it there.
//
// A `send` parameter of the enclosing function holds an argument that its
// own call checked, so it crosses again: as the argument, or as a capture.
func (c *checker) guardSendArg(arg ast.Expr, pname string, at ast.Type, s *scope) {
	if id, ok := arg.(*ast.Ident); ok && c.isSendParam(id.Name, s) {
		return
	}
	if lam, ok := arg.(*ast.Lambda); ok {
		for _, capture := range lam.Captures {
			if c.isSendParam(capture.Name, s) {
				continue
			}
			if why := c.sendUnsafeReason(capture.Type, nil, map[string]bool{}); why != "" {
				c.errfCode(arg.Pos(), "E100", "closure passed to `send` parameter %q captures %q of type %s, which cannot cross a worker boundary: %s", pname, capture.Name, capture.Type, why)
			}
		}
		return
	}
	if why := c.sendUnsafeReason(at, nil, map[string]bool{}); why != "" {
		c.errfCode(arg.Pos(), "E100", "argument to `send` parameter %q has type %s, which cannot cross a worker boundary: %s", pname, at, why)
	}
}

// isSendParam reports whether name is a `send` parameter of the enclosing
// function at this place.
func (c *checker) isSendParam(name string, s *scope) bool {
	if b := s.binder(name); b != nil {
		return b.sends[name]
	}
	for i := len(c.captureChain) - 1; i >= 0; i-- {
		if ent := c.captureChain[i]; ent.scope != nil {
			if b := ent.scope.binder(name); b != nil {
				return b.sends[name]
			}
		}
	}
	return false
}

// markSendLambdas records each closure in args that is the argument of a
// `send` parameter of callee, before its body is checked.
func (c *checker) markSendLambdas(args []ast.Expr, callee string) {
	sends := c.sendFuncs[callee]
	for i, arg := range args {
		if lam, ok := arg.(*ast.Lambda); ok && i < len(sends) && sends[i] {
			c.sendLambdas[lam] = c.sendParamNames[callee][i]
		}
	}
}

// capturedAcrossSend is the `send` parameter of a closure that name is
// declared outside of and assigned inside of, or "". The worker gets a copy
// of each capture, so the write would not reach the variable.
func (c *checker) capturedAcrossSend(name string, s *scope) string {
	if _, ok := s.lookup(name); ok {
		return ""
	}
	send := ""
	for i := len(c.captureChain) - 1; i >= 0; i-- {
		ent := c.captureChain[i]
		if send == "" {
			send = ent.send
		}
		if ent.scope == nil {
			continue
		}
		if _, ok := ent.scope.lookup(name); ok {
			return send
		}
	}
	return ""
}

// sendUnsafeReason is why a value of type t cannot be copied into another
// worker's heap, or "" when every part of it can. own has the type parameters
// of the declaration that holds t: the argument for each one is a part of its
// own. seen has the declarations whose fields the walk has read, which give the
// same answer for each instance.
func (c *checker) sendUnsafeReason(t ast.Type, own []string, seen map[string]bool) string {
	switch v := t.(type) {
	case ast.StrType, ast.SliceType:
		return "a view borrows another value's storage"
	case ast.ArrayType:
		return c.sendUnsafeReason(v.Elem, own, seen)
	case ast.StreamType:
		return c.sendUnsafeReason(v.Elem, own, seen)
	case ast.TupleType:
		return c.sendUnsafeReasonList(v.Elems, own, seen)
	case *ast.FuncType:
		return "a function value carries its environment"
	case ast.DynTraitType:
		return "a dyn value hides its concrete type"
	case ast.HandleType:
		return "a resource handle is not copied"
	case ast.ParamType:
		if slices.Contains(own, v.Name) || c.paramBoundSend(v.Name) {
			return ""
		}
		return "type parameter " + v.Name + " is not known to be send-safe"
	case ast.SelfType:
		return "type parameter Self is not known to be send-safe"
	case ast.ProjType:
		return "type parameter " + v.String() + " is not known to be send-safe"
	case ast.StructType:
		return c.sendUnsafeStructReason(v, own, seen)
	case ast.EnumType:
		return c.sendUnsafeEnumReason(v, own, seen)
	}
	return ""
}

// SendTrait is the mangled name of `std/worker`'s `Send`: the marker every
// send-safe type satisfies and no impl declares.
const SendTrait = "worker__Send"

// paramBoundSend reports whether the type parameter name is bounded by
// `worker.Send` in the function that declares it.
func (c *checker) paramBoundSend(name string) bool {
	decl := c.typeParamDecl(name)
	if decl == nil {
		return false
	}
	for _, b := range decl.Bounds[name] {
		if b == SendTrait {
			return true
		}
	}
	return false
}

const sendFinalizer = "its `drop` releases what the value owns, and a copy would own it too"

func (c *checker) sendUnsafeStructReason(v ast.StructType, own []string, seen map[string]bool) string {
	if len(v.Args) == 0 && slices.Contains(own, v.Name) {
		return ""
	}
	if v.Name == "Cell" {
		return "a Cell is shared by aliasing"
	}
	if builtinHandle(v.Name) {
		return "a built-in handle owns a descriptor"
	}
	if seen[v.Name] {
		return c.sendUnsafeReasonList(v.Args, own, seen)
	}
	if sd, ok := c.info.Structs[v.Name]; ok && sd.MustConsume {
		return "a @must_consume value carries an obligation that a copy would double"
	}
	if c.hasDropImpl(v.Name) {
		return sendFinalizer
	}
	if why := c.sendUnsafeReasonList(v.Args, own, seen); why != "" || seen[v.Name] {
		return why
	}
	seen[v.Name] = true
	sd, ok := c.info.Structs[v.Name]
	if !ok {
		return ""
	}
	for _, f := range sd.Fields {
		if why := c.sendUnsafeReason(f.Type, sd.TypeParams, seen); why != "" {
			return why
		}
	}
	return ""
}

func (c *checker) sendUnsafeEnumReason(v ast.EnumType, own []string, seen map[string]bool) string {
	if seen[v.Name] {
		return c.sendUnsafeReasonList(v.Args, own, seen)
	}
	if ed, ok := c.info.Enums[v.Name]; ok && ed.MustConsume {
		return "a @must_consume value carries an obligation that a copy would double"
	}
	if c.hasDropImpl(v.Name) {
		return sendFinalizer
	}
	if why := c.sendUnsafeReasonList(v.Args, own, seen); why != "" || seen[v.Name] {
		return why
	}
	seen[v.Name] = true
	ed, ok := c.info.Enums[v.Name]
	if !ok {
		return ""
	}
	for _, variant := range ed.Variants {
		if why := c.sendUnsafeReasonList(variant.Payloads, ed.TypeParams, seen); why != "" {
			return why
		}
	}
	return ""
}

func (c *checker) sendUnsafeReasonList(ts []ast.Type, own []string, seen map[string]bool) string {
	for _, t := range ts {
		if why := c.sendUnsafeReason(t, own, seen); why != "" {
			return why
		}
	}
	return ""
}
