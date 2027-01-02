package constfold

import (
	"errors"
	"fmt"
	"math"

	"github.com/jakechampion/lang/internal/syntax/ast"
)

// partType is the type of a part of a constant expression. open marks a part
// that only literals without a suffix give, which takes the type beside it. t
// is then the type that the part has alone.
type partType struct {
	t    ast.Type
	open bool
}

var (
	openInt   = partType{ast.NumberType{Width: 32, Signed: true}, true}
	openWide  = partType{ast.NumberType{Width: 64, Signed: true}, true}
	openFloat = partType{ast.FloatType{Width: 64}, true}
)

// join is the type of two operands of one operator.
func (p partType) join(q partType) partType {
	switch {
	case p.t == nil:
		return q
	case q.t == nil:
		return p
	case p.open && q.open:
		if p == openFloat || q == openInt {
			return p
		}
		return q
	case p.open:
		return q
	case q.open:
		return p
	}
	if common, ok := ast.CommonInteger(p.t, q.t); ok {
		return partType{t: common}
	}
	return p
}

// partTypeOf gives the type of the number that e computes. The t of a part
// that is not a number is nil.
func partTypeOf(e ast.Expr, values map[string]ast.Expr) partType {
	switch n := e.(type) {
	case *ast.NumberLit:
		if n.Width != 0 {
			return partType{t: ast.NumberType{Width: n.Width, Signed: !n.IsUnsigned}}
		}
		if n.ExceedsI64 || n.Value != int64(int32(n.Value)) {
			return openWide
		}
		return openInt
	case *ast.FloatLit:
		if n.Width != 0 {
			return partType{t: ast.FloatType{Width: n.Width}}
		}
		return openFloat
	case *ast.CharLit:
		if n.IsByte {
			return partType{t: ast.NumberType{Width: 8}}
		}
	case *ast.Ident:
		if v, ok := values[n.Name]; ok && n.EnumName == "" {
			return partTypeOf(v, nil)
		}
	case *ast.CastExpr:
		return partType{t: n.Target}
	case *ast.Unary:
		if lit, ok := n.Operand.(*ast.NumberLit); ok && n.Op == "-" && lit.Width == 0 && lit.Value == -math.MinInt32 {
			return openInt
		}
		if n.Op != "!" {
			return partTypeOf(n.Operand, values)
		}
	case *ast.Binary:
		switch n.Op {
		case "<<", ">>":
			return partTypeOf(n.Left, values)
		case "+", "-", "*", "/", "%", "&", "|", "^":
			return partTypeOf(n.Left, values).join(partTypeOf(n.Right, values))
		}
	}
	return partType{}
}

// isNumberType reports a type that a cast in a constant expression can have.
func isNumberType(t ast.Type) bool {
	switch t.(type) {
	case ast.NumberType, ast.FloatType:
		return true
	}
	return false
}

// evalCast gives the cast of a constant number the value that the cast has in
// code: docs/INTEGER-SEMANTICS.md and docs/FLOAT-SEMANTICS.md have the rules.
func evalCast(n *ast.CastExpr, values map[string]ast.Expr, ev func(ast.Expr, width) (ast.Expr, error)) (ast.Expr, error) {
	from := partTypeOf(n.Inner, values)
	w := declaredWidth(from.t)
	inner, err := ev(n.Inner, w)
	if err != nil {
		return nil, err
	}
	to := declaredWidth(n.Target)
	var out ast.Expr
	switch v := inner.(type) {
	case *ast.NumberLit:
		if id, ok := readName(n.Inner); ok && from.open && !v.Computed {
			if t, ok := n.Target.(ast.NumberType); ok {
				if msg := ast.IntLitOutOfRange(v, false, t); msg != "" {
					return nil, &Error{Pos: id.P, Msg: msg, ErrCode: "E047", literal: true}
				}
			}
		}
		out = castInt(n.P, v.Value, w.unsigned() || v.ExceedsI64, to)
	case *ast.CharLit:
		out = castInt(n.P, v.Value, true, to)
	case *ast.FloatLit:
		if to.float != 0 {
			out = &ast.FloatLit{P: n.P, Value: to.round(w.round(v.Value))}
		} else {
			out = &ast.NumberLit{P: n.P, Value: to.saturate(w.round(v.Value))}
		}
	default:
		return nil, errors.New("only a number can have a cast in a constant expression")
	}
	if err := settleConstLit(n.Target, out); err != nil {
		return nil, fmt.Errorf("cast to %s: %w", n.Target, err)
	}
	return out, nil
}

// readName is the name that e reads, with each negation of it removed.
func readName(e ast.Expr) (*ast.Ident, bool) {
	if u, ok := e.(*ast.Unary); ok {
		return readName(u.Operand)
	}
	id, ok := e.(*ast.Ident)
	return id, ok
}

func castInt(p ast.Position, v int64, unsigned bool, to width) ast.Expr {
	if to.float == 0 {
		return &ast.NumberLit{P: p, Value: to.trunc(v)}
	}
	// One rounding, from the integer to the width of the target.
	f := float64(v)
	switch {
	case unsigned && to.float == 32:
		f = float64(float32(uint64(v)))
	case unsigned:
		f = float64(uint64(v))
	case to.float == 32:
		f = float64(float32(v))
	}
	return &ast.FloatLit{P: p, Value: f}
}

// saturate converts f to an integer of 64 bits, or of 32 bits for a narrower
// target, and then keeps the low bits of the target.
func (w width) saturate(f float64) int64 {
	if f != f {
		return 0
	}
	bits := 64
	if w.known() && w.bits <= 32 {
		bits = 32
	}
	limit := math.Ldexp(1, bits)
	if w.signed {
		limit = math.Ldexp(1, bits-1)
	}
	t := math.Trunc(f)
	switch {
	case w.signed && t >= limit:
		return w.trunc(int64(uint64(1)<<(bits-1) - 1))
	case w.signed && t < -limit:
		return w.trunc(int64(-1) << (bits - 1))
	case w.signed:
		return w.trunc(int64(t))
	case t >= limit:
		return w.trunc(int64(^uint64(0) >> (64 - bits)))
	case t <= 0:
		return 0
	}
	return w.trunc(int64(uint64(t)))
}
