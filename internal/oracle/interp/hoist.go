package interp

import (
	"strings"

	"github.com/jakechampion/lang/internal/syntax/ast"
)

// hoistRoot gives the root of the update chain c when the arguments of c after
// the first read that root, and "" when they do not. Such an argument reads the
// array from before the writes of the chain. Each argument of the chain is
// pure, so evalCallOn can run the arguments of c before those writes, which
// then go in place.
func (i *Interp) hoistRoot(c *ast.Call, e *env) string {
	if _, nested := c.Args[0].(*ast.Call); !nested {
		return ""
	}
	if root, ok := i.hoistRoots[c]; ok {
		return root
	}
	if i.hoistRoots == nil {
		i.hoistRoots = map[*ast.Call]string{}
	}
	shadowed := func(name string) bool {
		_, ok := e.get(name)
		return ok
	}
	root := i.pureChainRoot(c, shadowed)
	if root != "" {
		used := false
		for _, arg := range c.Args[1:] {
			used = used || mentions(arg, root)
		}
		if !used {
			root = ""
		}
	}
	i.hoistRoots[c] = root
	return root
}

// pureChainRoot gives the root of the chain c of array updates when each of
// its other arguments is pure, or "".
func (i *Interp) pureChainRoot(c *ast.Call, shadowed func(string) bool) string {
	for isArrayUpdate(c) {
		for _, arg := range c.Args[1:] {
			if !i.pure(arg, shadowed) {
				return ""
			}
		}
		switch first := c.Args[0].(type) {
		case *ast.Ident:
			return first.Name
		case *ast.Call:
			c = first
		default:
			return ""
		}
	}
	return ""
}

// hoistArgs runs the arguments of c after the first. It holds root while they
// run, because the holder of the root can have moved it. On an error it gives
// the values before the error.
func (i *Interp) hoistArgs(c *ast.Call, root string, e *env) ([]Value, error) {
	v, _ := e.get(root)
	arrOwn(v)
	defer arrDisown(v)
	vals := make([]Value, 0, len(c.Args)-1)
	for _, arg := range c.Args[1:] {
		v, err := i.evalExpr(arg, e)
		if err != nil {
			return vals, err
		}
		vals = append(vals, v)
	}
	return vals, nil
}

// pure reports whether e only computes a value from locals: a run of it has no
// effect other than an abort. shadowed tells whether a local hides a function.
func (i *Interp) pure(e ast.Expr, shadowed func(string) bool) bool {
	switch x := e.(type) {
	case *ast.Ident, *ast.NumberLit, *ast.BoolLit, *ast.CharLit, *ast.FloatLit:
		return true
	case *ast.CastExpr:
		return i.pure(x.Inner, shadowed)
	case *ast.FieldAccess:
		return i.pure(x.Target, shadowed)
	case *ast.Index:
		return i.pure(x.Array, shadowed) && i.pure(x.Idx, shadowed)
	case *ast.Unary:
		return x.NegCall == nil && i.pure(x.Operand, shadowed)
	case *ast.Binary:
		return x.EqCall == nil && x.CmpCall == nil && x.ArithCall == nil && x.CheckedLowered == nil &&
			i.pure(x.Left, shadowed) && i.pure(x.Right, shadowed)
	case *ast.Call:
		id, ok := x.Callee.(*ast.Ident)
		if !ok || x.DynTrait != "" || id.EnumName != "" || shadowed(id.Name) {
			return false
		}
		for _, arg := range x.Args {
			if !i.pure(arg, shadowed) {
				return false
			}
		}
		if _, builtin := i.Builtins[id.Name]; builtin {
			return id.Name == "len"
		}
		fn, ok := i.Funcs[id.Name]
		return ok && i.pureFunc(fn)
	}
	return false
}

// pureFunc reports whether the body of fn is only declarations, branches and
// returns of pure expressions. A recursive function is not pure here.
func (i *Interp) pureFunc(fn *ast.FuncDecl) bool {
	if is, ok := i.pureFuncs[fn]; ok {
		return is
	}
	if i.pureFuncs == nil {
		i.pureFuncs = map[*ast.FuncDecl]bool{}
	}
	i.pureFuncs[fn] = false
	if fn.Body == nil {
		return false
	}
	locals := map[string]bool{}
	for _, p := range fn.Params {
		locals[p.Name] = true
	}
	shadowed := func(name string) bool { return locals[name] }
	var stmts func(list []ast.Stmt) bool
	stmt := func(st ast.Stmt) bool {
		switch x := st.(type) {
		case nil:
			return true
		case *ast.Block:
			return x == nil || stmts(x.Stmts)
		case *ast.Return:
			return x.Value == nil || i.pure(x.Value, shadowed)
		case *ast.Var:
			locals[x.Name] = true
			return i.pure(x.Init, shadowed)
		case *ast.If:
			return i.pure(x.Cond, shadowed) && stmts([]ast.Stmt{x.Then, x.Else})
		}
		return false
	}
	stmts = func(list []ast.Stmt) bool {
		for _, st := range list {
			if !stmt(st) {
				return false
			}
		}
		return true
	}
	i.pureFuncs[fn] = stmts(fn.Body.Stmts)
	return i.pureFuncs[fn]
}

// isArrayUpdate reports whether c calls a builtin that writes elements of the
// array in its first argument.
func isArrayUpdate(c *ast.Call) bool {
	id, ok := c.Callee.(*ast.Ident)
	if !ok || len(c.Args) == 0 {
		return false
	}
	switch id.Name {
	case "__method_Array_set", "__method_Array_swap":
		return true
	}
	// The lane stores, as __u8x16_with and __f32x4_with_bytes.
	name, ok := strings.CutPrefix(id.Name, "__")
	shape, store, _ := strings.Cut(name, "_")
	return ok && laneShape(shape) && (store == "with" || store == "with_bytes" || store == "with_elems")
}

// laneShape reports whether name is the type of a vector, as u8x16.
func laneShape(name string) bool {
	elem, count, ok := strings.Cut(name, "x")
	return ok && len(elem) > 1 && strings.IndexByte("uif", elem[0]) >= 0 &&
		strings.Trim(elem[1:], "0123456789") == "" && count != "" && strings.Trim(count, "0123456789") == ""
}
