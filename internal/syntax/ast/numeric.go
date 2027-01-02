package ast

// CommonInteger selects the smallest integer type that holds both
// operand ranges. Literals take the concrete operand's type first.
// usize joins only with a type that it holds on each target: usize, or an
// unsigned type of 32 bits or less.
func CommonInteger(lt, rt Type) (NumberType, bool) {
	ln, lOk := lt.(NumberType)
	rn, rOk := rt.(NumberType)
	if !lOk || !rOk {
		return NumberType{}, false
	}
	if ln.Polymorphic && !rn.Polymorphic {
		return rn, true
	}
	if rn.Polymorphic && !ln.Polymorphic {
		return ln, true
	}
	if ln.IsPointerWidth() || rn.IsPointerWidth() {
		other := rn
		pointer := ln
		if !ln.IsPointerWidth() {
			other, pointer = ln, rn
		}
		if other.IsPointerWidth() || !other.IsSigned() && other.NormalWidth() <= 32 {
			return pointer, true
		}
		return NumberType{}, false
	}
	if ln.IsSigned() != rn.IsSigned() {
		for _, candidate := range []NumberType{{Width: 16, Signed: true}, {Width: 32, Signed: true}, {Width: 64, Signed: true}} {
			if (Equal(ln, candidate) || LosslessWiden(ln, candidate)) && (Equal(rn, candidate) || LosslessWiden(rn, candidate)) {
				return candidate, true
			}
		}
		return NumberType{}, false
	}
	if ln.NormalWidth() == rn.NormalWidth() {
		ln.Integral = ln.Integral || rn.Integral
		return ln, true
	}
	if ln.NormalWidth() > rn.NormalWidth() {
		return ln, true
	}
	return rn, true
}

// LosslessWiden permits only scalar conversions that preserve every
// source value. Pointer widths need a target and keep their separate rules.
func LosslessWiden(from, to Type) bool {
	if a, ok := from.(NumberType); ok {
		b, ok := to.(NumberType)
		if !ok || a.Polymorphic || b.Polymorphic || a.IsPointerWidth() || b.IsPointerWidth() {
			return false
		}
		if a.IsSigned() == b.IsSigned() {
			return a.NormalWidth() < b.NormalWidth()
		}
		return !a.IsSigned() && b.IsSigned() && a.NormalWidth() < b.NormalWidth()
	}
	if a, ok := from.(FloatType); ok {
		b, ok := to.(FloatType)
		return ok && !a.Polymorphic && !b.Polymorphic && a.NormalWidth() < b.NormalWidth()
	}
	return false
}
