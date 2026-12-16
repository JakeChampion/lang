package checker

import (
	"fmt"

	"github.com/jakechampion/lang/internal/syntax/ast"
)

// maxTypeNodes is the limit of the types in the type of a call or of a tuple.
// A generic call that holds its argument two times doubles the type at each
// level.
const maxTypeNodes = 4096

// maxTypeDepth is the limit of the levels of nesting in a written type, and in
// the type of a call, of a tuple or of an array literal. The work on a type
// grows faster than its depth.
const maxTypeDepth = 64

// boundedType is t, or nil with an E106 when e is a call, a tuple, an array
// literal or a struct literal and t is over a limit. A nil type stops the
// growth. A value that holds e is over the limit too, and gets no diagnostic
// for it. A call of a function value whose type is over a limit gets none:
// the type of the callee has the diagnostic. An empty array literal gets none:
// its type is the written type that has the diagnostic. A struct literal gets
// one only when its own type is over the limit, and no written type argument
// is. A struct literal whose type has a type parameter, or that is in an
// instance, has no limit: a larger type there each time is polymorphic
// recursion, and has the E107 of the function.
func (c *checker) boundedType(e ast.Expr, t ast.Type) ast.Type {
	if c.overLimit[e] {
		return nil
	}
	var operands []ast.Expr
	limited := true
	switch x := e.(type) {
	case *ast.Call:
		operands = x.Args
	case *ast.TupleLit:
		operands = x.Elems
	case *ast.ArrayLit:
		operands = x.Elems
	case *ast.StructLit:
		for _, f := range x.Fields {
			operands = append(operands, f.Value)
		}
		if x.Base != nil {
			operands = append(operands, x.Base)
		}
		limited = !c.inInstance() && !containsParamType(t)
	default:
		return t
	}
	for _, operand := range operands {
		if c.overLimit[operand] {
			c.markOverLimit(e)
			return nil
		}
	}
	if !limited {
		return t
	}
	msg := c.typeLimitMessage(t)
	if msg == "" {
		return t
	}
	switch x := e.(type) {
	case *ast.ArrayLit:
		if len(x.Elems) == 0 {
			msg = ""
		}
	case *ast.StructLit:
		msg = c.ownLimitMessage(x, t)
	}
	if msg != "" {
		c.errfCode(e.Pos(), "E106", "%s", msg)
	}
	c.markOverLimit(e)
	return nil
}

// ownLimitMessage is the E106 message of the struct literal x of type t, or
// "" when a written type or the destination of x has the diagnostic.
func (c *checker) ownLimitMessage(x *ast.StructLit, t ast.Type) string {
	if x.TypeArgsWritten {
		for _, a := range x.TypeArgs {
			if c.typeLimitMessage(a) != "" {
				return ""
			}
		}
		return c.typeLimitMessage(t)
	}
	if own, ok := c.ownLitTypes[x]; ok {
		return c.typeLimitMessage(own)
	}
	return c.typeLimitMessage(t)
}

// ownValueType is the type that the value e of type t has with no
// destination, or nil when the destination gives e its type.
func (c *checker) ownValueType(e ast.Expr, t ast.Type) ast.Type {
	switch x := e.(type) {
	case *ast.ArrayLit:
		if len(x.Elems) == 0 {
			return nil
		}
	case *ast.StructLit:
		if own, ok := c.ownLitTypes[x]; ok {
			return own
		}
	}
	return t
}

// recordOwnLitType keeps the type of the generic struct literal n as its
// fields bind it, with no destination. A parameter that no field binds is
// unbound.
func (c *checker) recordOwnLitType(n *ast.StructLit, sd *ast.StructDecl, ownSub map[string]ast.Type, baseArgs []ast.Type) {
	if ownSub == nil {
		return
	}
	args := make([]ast.Type, len(sd.TypeParams))
	for i, tp := range sd.TypeParams {
		if v, ok := ownSub[tp]; ok {
			args[i] = v
		} else if i < len(baseArgs) {
			args[i] = baseArgs[i]
		} else {
			args[i] = ast.UnboundType{}
		}
	}
	if c.ownLitTypes == nil {
		c.ownLitTypes = map[*ast.StructLit]ast.Type{}
	}
	c.ownLitTypes[n] = ast.StructType{Name: sd.Name, Args: args}
}

// typeLimitMessage is the E106 message for a type over a limit, or "".
func (c *checker) typeLimitMessage(t ast.Type) string {
	switch {
	case typeDepth(t, maxTypeDepth, c.typeParts) > maxTypeDepth:
		return fmt.Sprintf("type nests deeper than %d levels", maxTypeDepth)
	case typeNodes(t, maxTypeNodes, c.typeParts) > maxTypeNodes:
		return fmt.Sprintf("type has more than %d parts", maxTypeNodes)
	}
	return ""
}

// TypeLimitError is the E106 of a call at pos whose type t is over a limit, or
// nil.
func TypeLimitError(info *Info, pos ast.Position, t ast.Type) error {
	c := &checker{info: info}
	msg := c.typeLimitMessage(t)
	if msg == "" {
		return nil
	}
	c.errfCode(pos, "E106", "%s", msg)
	return c.errors[0]
}

// inInstance reports a check in a monomorph clone of a generic function.
func (c *checker) inInstance() bool {
	if c.current != nil && c.current.Instance {
		return true
	}
	for _, entry := range c.captureChain {
		if entry.outer != nil && entry.outer.Instance {
			return true
		}
	}
	return false
}

func (c *checker) markOverLimit(e ast.Expr) {
	if c.overLimit == nil {
		c.overLimit = map[ast.Expr]bool{}
	}
	c.overLimit[e] = true
}

// TypeOverLimit reports a type that is over the depth limit or the size limit.
func TypeOverLimit(t ast.Type) bool {
	return typeDepth(t, maxTypeDepth, typeChildren) > maxTypeDepth || typeNodes(t, maxTypeNodes, typeChildren) > maxTypeNodes
}

// typeParts is typeChildren, with the type arguments of an instance that the
// monomorphizer made of a generic struct or enum. The name of such an
// instance has no type arguments.
func (c *checker) typeParts(t ast.Type) []ast.Type {
	switch x := t.(type) {
	case ast.StructType:
		if sd := c.info.Structs[x.Name]; sd != nil && len(x.Args) == 0 {
			return sd.GenericArgs
		}
	case ast.EnumType:
		if ed := c.info.Enums[x.Name]; ed != nil && len(x.Args) == 0 {
			return ed.GenericArgs
		}
	}
	return typeChildren(t)
}

// typeDepth is the levels of nesting in t: `i32` has one and `Option[i32][]`
// has three. The count stops above limit. `parts` gives the types that a type
// holds directly.
func typeDepth(t ast.Type, limit int, parts func(ast.Type) []ast.Type) int {
	if limit <= 0 {
		return 1
	}
	most := 0
	for _, child := range parts(t) {
		if d := typeDepth(child, limit-1, parts); d > most {
			most = d
		}
	}
	return most + 1
}

// typeNodes is the number of types in t, t included. The count stops above
// limit.
func typeNodes(t ast.Type, limit int, parts func(ast.Type) []ast.Type) int {
	n := 1
	for _, child := range parts(t) {
		if n > limit {
			return n
		}
		n += typeNodes(child, limit-n, parts)
	}
	return n
}

// MaxInstanceDepth is the limit of the levels of type arguments in an instance
// of a generic function. A function that calls itself with a larger type has
// no last instance.
const MaxInstanceDepth = 64

// TypeArgsDepth is the levels of type arguments in t: `W[W[i32]]` has two.
// An array has one level at the least, as its spelling has.
func TypeArgsDepth(t ast.Type) int {
	most := 0
	for _, child := range typeChildren(t) {
		if d := TypeArgsDepth(child); d > most {
			most = d
		}
	}
	switch t.(type) {
	case ast.StructType, ast.EnumType, ast.SliceType:
		if len(typeChildren(t)) > 0 {
			return most + 1
		}
	case ast.ArrayType:
		if most == 0 {
			return 1
		}
	}
	return most
}

// ResolveProjections puts the binding of each impl in for a projection on a
// concrete base, such as Byte::Item.
func ResolveProjections(info *Info, t ast.Type) ast.Type {
	c := &checker{info: info}
	return c.resolveProj(t)
}

// InstanceDepthError is the E107 of a generic function that has a call with a
// type argument over a type limit.
func InstanceDepthError(info *Info, fn *ast.FuncDecl) error {
	c := &checker{info: info}
	c.report(fn.BodyModule(), fn.P, "E107", fmt.Sprintf("generic function %q has an instance with a type argument over a type limit: a call in its body gives it a larger type each time", boundSite(fn)))
	return c.errors[0]
}

// typeChildren is the types that t holds directly.
func typeChildren(t ast.Type) []ast.Type {
	switch x := t.(type) {
	case ast.ArrayType:
		return []ast.Type{x.Elem}
	case ast.SliceType:
		return []ast.Type{x.Elem}
	case ast.TupleType:
		return x.Elems
	case ast.StructType:
		return x.Args
	case ast.EnumType:
		return x.Args
	case *ast.FuncType:
		out := make([]ast.Type, 0, len(x.Params)+1)
		for _, p := range x.Params {
			out = append(out, p)
		}
		return append(out, x.Result)
	}
	return nil
}

// anyFailed reports an argument whose check reported an error. The call that
// holds it does not report the type parameter that the argument would bind.
func (c *checker) anyFailed(args []ast.Expr) bool {
	for _, a := range args {
		if c.failedExprs[a] {
			return true
		}
	}
	return false
}
