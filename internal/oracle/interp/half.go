package interp

import (
	"encoding/binary"
	"fmt"
	"math"
)

func registerHalf(i *Interp) {
	i.Builtins["__half_of"] = &Builtin{Fn: builtinHalfOf}
	i.Builtins["__half_rows"] = &Builtin{Fn: builtinHalfRows}
	i.Builtins["__block_rows"] = &Builtin{Fn: builtinBlockRows}
	i.Builtins["__nibble_rows"] = &Builtin{Fn: builtinNibbleRows}
	i.Builtins["__bf16_rows"] = &Builtin{Fn: builtinBf16Rows}
}

// HalfBits gives the half-precision number nearest to d, and the even one of
// two that are as near. A value that is not a number gives 0x7e00.
func HalfBits(d float64) uint16 {
	var sign uint16
	if math.Signbit(d) {
		sign = 0x8000
	}
	a := math.Abs(d)
	switch {
	case math.IsNaN(d):
		return 0x7e00
	case a >= 65520:
		return sign | 0x7c00
	case a < 0x1p-14:
		return sign | uint16(math.RoundToEven(a*0x1p24))
	}
	frac, exp := math.Frexp(a)
	// The carry of a fraction that rounds up to 2048 goes to the exponent.
	return sign | uint16((exp+13)<<10+int(math.RoundToEven(frac*2048)))
}

// HalfValue gives the number that the bits of a half stand for.
func HalfValue(h uint16) float64 {
	exp, frac := int(h>>10&31), float64(h&1023)
	v := math.Ldexp(1024+frac, exp-25)
	switch {
	case exp == 0:
		v = math.Ldexp(frac, -24)
	case exp == 31 && frac == 0:
		v = math.Inf(1)
	case exp == 31:
		v = math.NaN()
	}
	if h>>15 != 0 {
		return -v
	}
	return v
}

// HalfOf is the contract of __half_of: each number of x as a half, two bytes
// each, little-endian. A value that is not a number keeps its sign and its
// high bits.
func HalfOf(x []float32) []byte {
	out := make([]byte, 0, 2*len(x))
	for _, v := range x {
		h := HalfBits(float64(v))
		if v != v {
			b := math.Float32bits(v)
			h = uint16(b>>16&0x8000 | 0x7e00 | b>>13&0x3ff)
		}
		out = binary.LittleEndian.AppendUint16(out, h)
	}
	return out
}

// HalfRows is the contract of __half_rows: the product of a matrix x of
// `rows` rows and the transpose of a matrix w of `outs` rows, both of halves
// in rows of one length. Each result has 16 sums in half precision, one for
// each place in a run of 16 numbers, and each step rounds once. The sums and
// the numbers after the last full run are added in single precision. The
// result is nil when the lengths do not agree.
func HalfRows(x, w []byte, rows, outs int) []float32 {
	if rows <= 0 || outs <= 0 {
		return nil
	}
	n := len(x) / 2 / rows
	if n == 0 || len(x) != 2*n*rows || len(w) != 2*n*outs {
		return nil
	}
	out := make([]float32, 0, rows*outs)
	for r := range rows {
		for o := range outs {
			out = append(out, halfDot(x[2*n*r:][:2*n], w[2*n*o:][:2*n]))
		}
	}
	return out
}

func halfDot(x, w []byte) float32 {
	at := func(b []byte, k int) float64 { return HalfValue(binary.LittleEndian.Uint16(b[2*k:])) }
	n := len(x) / 2
	full := n - n%16
	var s [16]float64
	for k := range full {
		// An f64 holds the sum with no error that can change the half.
		s[k%16] = HalfValue(HalfBits(at(x, k)*at(w, k) + s[k%16]))
	}
	var q [4]float32
	for k := range q {
		a := float32(s[k]) + float32(s[k+4])
		b := float32(s[k+8]) + float32(s[k+12])
		q[k] = a + b
	}
	lo, hi := q[0]+q[1], q[2]+q[3]
	sum := lo + hi
	for k := full; k < n; k++ {
		p := float32(at(x, k) * at(w, k))
		sum += p
	}
	return sum
}

// BlockRows is the contract of __block_rows: the product of a matrix x of
// `rows` rows and the transpose of a matrix w of `outs` rows, both of blocks.
// A block has 34 bytes: a scale in half precision and 32 signed bytes. Each
// result has 4 sums. Block b adds its whole sum of 32 products, times the
// product of its two scales, to sum b % 4 in one rounding. The result is nil
// when the lengths do not agree.
func BlockRows(x, w []byte, rows, outs int) []float32 {
	if rows <= 0 || outs <= 0 {
		return nil
	}
	n := len(x) / rows
	if n == 0 || n%34 != 0 || len(x) != n*rows || len(w) != n*outs {
		return nil
	}
	out := make([]float32, 0, rows*outs)
	for r := range rows {
		for o := range outs {
			out = append(out, blockDot(x[n*r:][:n], w[n*o:][:n]))
		}
	}
	return out
}

// NibbleRows is the contract of __nibble_rows: the product of BlockRows for
// a matrix w whose blocks have 18 bytes. Such a block has a scale in half
// precision and 16 bytes for 32 values of 4 bits. Value k is the low half of
// byte k, and value 16 + k is its high half. A value is its 4 bits less 8.
// The blocks of x have 34 bytes. The result is nil when the lengths do not
// agree.
func NibbleRows(x, w []byte, rows, outs int) []float32 {
	if rows <= 0 || outs <= 0 {
		return nil
	}
	n := len(x) / rows
	if n == 0 || n%34 != 0 || len(x) != n*rows || len(w) != n/34*18*outs {
		return nil
	}
	m := n / 34 * 18
	wide := make([]byte, n)
	out := make([]float32, rows*outs)
	for o := range outs {
		row := w[m*o:][:m]
		for b := range n / 34 {
			from, to := row[18*b:][:18], wide[34*b:][:34]
			to[0], to[1] = from[0], from[1]
			for k := range 16 {
				to[2+k] = from[2+k]&15 - 8
				to[18+k] = from[2+k]>>4 - 8
			}
		}
		for r := range rows {
			out[r*outs+o] = blockDot(x[n*r:][:n], wide)
		}
	}
	return out
}

func blockDot(x, w []byte) float32 {
	var s [4]float32
	for b := range len(x) / 34 {
		xb, wb := x[34*b:][:34], w[34*b:][:34]
		whole := 0
		for k := 2; k < 34; k++ {
			whole += int(int8(xb[k])) * int(int8(wb[k]))
		}
		// The product of two halves is exact in an f64.
		scale := float32(HalfValue(binary.LittleEndian.Uint16(wb)) * HalfValue(binary.LittleEndian.Uint16(xb)))
		s[b%4] = float32(fma32(float64(whole), float64(scale), float64(s[b%4])))
	}
	lo, hi := s[0]+s[1], s[2]+s[3]
	return lo + hi
}

// Bf16Rows is the contract of __bf16_rows: the product of a matrix x of
// `rows` rows of f32 numbers and the transpose of a matrix w of `outs` rows
// of BF16 numbers, in rows of one length. A BF16 number is the high 16 bits
// of an f32 number. Each result has 8 sums in single precision, one for each
// place in a run of 8 numbers. Each step is a product and a sum with one
// rounding. Sums 4 apart are added first, then the pairs. The numbers after
// the last full run are added in their sequence, each with one rounding. The
// result is nil when the lengths do not agree.
func Bf16Rows(x []float32, w []byte, rows, outs int) []float32 {
	if rows <= 0 || outs <= 0 {
		return nil
	}
	n := len(x) / rows
	if n == 0 || len(x) != n*rows || len(w) != 2*n*outs {
		return nil
	}
	out := make([]float32, 0, rows*outs)
	for r := range rows {
		for o := range outs {
			out = append(out, bf16Dot(x[n*r:][:n], w[2*n*o:][:2*n]))
		}
	}
	return out
}

func bf16Dot(x []float32, w []byte) float32 {
	at := func(k int) float64 {
		return float64(math.Float32frombits(uint32(binary.LittleEndian.Uint16(w[2*k:])) << 16))
	}
	n := len(x)
	full := n - n%8
	var s [8]float64
	for k := range full {
		s[k%8] = fma32(float64(x[k]), at(k), s[k%8])
	}
	var q [4]float32
	for k := range q {
		q[k] = float32(s[k]) + float32(s[k+4])
	}
	lo, hi := q[0]+q[1], q[2]+q[3]
	sum := lo + hi
	for k := full; k < n; k++ {
		sum = float32(fma32(float64(x[k]), at(k), float64(sum)))
	}
	return sum
}

func builtinBf16Rows(_ *Interp, args []Value) (Value, error) {
	const name = "__bf16_rows"
	if len(args) != 4 {
		return nil, fmt.Errorf("%s: expected x, w, rows and outs, got %d args", name, len(args))
	}
	x, err := floatView(name, args[0])
	if err != nil {
		return nil, err
	}
	w, err := byteView(name, args[1])
	if err != nil {
		return nil, err
	}
	rows, ok1 := args[2].(Number)
	outs, ok2 := args[3].(Number)
	if !ok1 || !ok2 {
		return nil, fmt.Errorf("%s: rows and outs are not i32", name)
	}
	t := Bf16Rows(x, w, int(rows), int(outs))
	if t == nil {
		return nil, fmt.Errorf("%s: the matrices do not have rows of one length", name)
	}
	out := newArray(len(t))
	for at, v := range t {
		out.Elems()[at] = Float{V: float64(v), Width: 32}
	}
	return out, nil
}

func builtinHalfOf(_ *Interp, args []Value) (Value, error) {
	const name = "__half_of"
	if len(args) != 1 {
		return nil, fmt.Errorf("%s: expected one array, got %d args", name, len(args))
	}
	a, ok := args[0].(Array)
	if !ok {
		return nil, fmt.Errorf("%s: expected an [f32], got %T", name, args[0])
	}
	x := make([]float32, len(a.Elems()))
	for at, e := range a.Elems() {
		f, ok := e.(Float)
		if !ok {
			return nil, fmt.Errorf("%s: element %d is not f32", name, at)
		}
		x[at] = float32(f.V)
	}
	h := HalfOf(x)
	out := newArray(len(h))
	for at, b := range h {
		out.Elems()[at] = Number(b)
	}
	return out, nil
}

func builtinHalfRows(_ *Interp, args []Value) (Value, error) {
	return matrixRows("__half_rows", HalfRows, args)
}

func builtinBlockRows(_ *Interp, args []Value) (Value, error) {
	return matrixRows("__block_rows", BlockRows, args)
}

func builtinNibbleRows(_ *Interp, args []Value) (Value, error) {
	return matrixRows("__nibble_rows", NibbleRows, args)
}

// matrixRows runs a kernel that takes two matrices as bytes and two counts.
func matrixRows(name string, kernel func(x, w []byte, rows, outs int) []float32, args []Value) (Value, error) {
	if len(args) != 4 {
		return nil, fmt.Errorf("%s: expected x, w, rows and outs, got %d args", name, len(args))
	}
	x, err := byteView(name, args[0])
	if err != nil {
		return nil, err
	}
	w, err := byteView(name, args[1])
	if err != nil {
		return nil, err
	}
	rows, ok1 := args[2].(Number)
	outs, ok2 := args[3].(Number)
	if !ok1 || !ok2 {
		return nil, fmt.Errorf("%s: rows and outs are not i32", name)
	}
	t := kernel(x, w, int(rows), int(outs))
	if t == nil {
		return nil, fmt.Errorf("%s: the matrices do not have rows of one length", name)
	}
	out := newArray(len(t))
	for at, v := range t {
		out.Elems()[at] = Float{V: float64(v), Width: 32}
	}
	return out, nil
}
