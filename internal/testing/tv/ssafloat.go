package tv

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// The model holds an f32 as the f64 of the same value, in a register of each
// precision. So a value that becomes single keeps its number, and an operation
// on two f32 values is the f64 operation and a round. The bits of a NaN are not
// specified (docs/FLOAT-SEMANTICS.md).
//
// A lane register is a name with two halves of 64 bits. A scalar in a float
// register is its own low half.

// singleOps gives the f64 operation of each operation on f32 registers.
var singleOps = map[string]string{"fs_add": "fadd", "fs_sub": "fsub", "fs_mul": "fmul", "fs_div": "fdiv", "fs_sqrt": "fsqrt"}

// floatOrders gives each test of two floats as one of three functions, and
// whether its operands change places.
var floatOrders = map[string]struct {
	test string
	swap bool
}{
	"flt": {"flt", false}, "fgt": {"flt", true}, "fle": {"fle", false}, "fge": {"fle", true},
	"fs_lt": {"flt", false}, "fs_gt": {"flt", true}, "fs_le": {"fle", false}, "fs_ge": {"fle", true},
	"flt_pick": {"flt", false}, "fgt_pick": {"flt", true}, "fs_lt_pick": {"flt", false}, "fs_gt_pick": {"flt", true},
	"feq": {"feq", false}, "fne": {"feq", false}, "fs_eq": {"feq", false}, "fs_ne": {"feq", false},
}

// floatOrder is a test of two floats, or the pick that the test makes.
func (q *query) floatOrder(g *graph, d *SSAInst, arg func(int) string) string {
	o, ok := floatOrders[d.Op]
	if !ok {
		return ""
	}
	if !strings.HasSuffix(d.Op, "_pick") {
		if yes, ok := g.knownOrder(d); ok {
			return truth(strconv.FormatBool(yes))
		}
	}
	x, y := arg(0), arg(1)
	test := q.call(o.test, 1, x, y)
	if o.swap {
		test = q.call(o.test, 1, y, x)
	}
	switch {
	case strings.HasSuffix(d.Op, "_pick"):
		return "(ite (= " + test + " #b1) " + x + " " + y + ")"
	case strings.HasSuffix(d.Op, "ne"):
		return zero(1, "(bvnot "+test+")")
	}
	return zero(1, test)
}

// knownOrder is the result of a test of two known numbers.
func (g *graph) knownOrder(d *SSAInst) (yes, ok bool) {
	x, known := g.knownFloat(d.Args[0])
	y, same := g.knownFloat(d.Args[1])
	if !known || !same {
		return false, false
	}
	switch op := d.Op[strings.LastIndexAny(d.Op, "f_")+1:]; op {
	case "lt":
		return x < y, true
	case "le":
		return x <= y, true
	case "gt":
		return x > y, true
	case "ge":
		return x >= y, true
	case "eq":
		return x == y, true
	case "ne":
		return x != y, true
	}
	return false, false
}

// knownFloat is the number that `v` has in each run.
func (g *graph) knownFloat(v int) (float64, bool) {
	d := g.def[v]
	if d == nil {
		return 0, false
	}
	if d.Kind == "const_float" {
		n, ok := constant(d)
		return math.Float64frombits(uint64(n)), ok
	}
	if len(d.Args) != 1 || d.Args[0] < 0 || d.Kind != "copy" && d.Kind != "unary" {
		return 0, false
	}
	x, ok := g.knownFloat(d.Args[0])
	switch {
	case !ok || d.Kind == "copy" || d.Op == "fs_widen":
		return x, ok
	case d.Op == "fneg" || d.Op == "fs_neg":
		return -x, true
	case d.Op == "fs_narrow" || d.Op == "f32_round":
		return float64(float32(x)), true
	}
	return 0, false
}

// floats is the result of an operation on scalar floats, or "".
func (q *query) floats(g *graph, d *SSAInst, arg func(int) string) string {
	if x, ok := g.knownFloat(d.Result); ok && !math.IsNaN(x) {
		return word(int64(math.Float64bits(x)))
	}
	if f := singleOps[d.Op]; f != "" {
		return q.round(q.scalar(f, d, arg))
	}
	switch d.Op {
	case "fadd", "fsub", "fmul", "fdiv", "fsqrt", "fneg", "fabs":
		return q.scalar(d.Op, d, arg)
	case "fs_neg", "fs_abs":
		return q.scalar("f"+d.Op[3:], d, arg)
	case "f32_round", "fs_narrow":
		return q.round(arg(0))
	case "fs_widen":
		return arg(0)
	case "f32_bits", "fs_bits":
		return sign(32, q.narrow(arg(0)))
	case "f32_from_bits", "fs_from_bits":
		return q.widen(low(32, arg(0)))
	case "ffma32", "fs_fma":
		return q.round(q.call("ffma32", 64, q.round(arg(0)), q.round(arg(1)), q.round(arg(2))))
	}
	return ""
}

func (q *query) scalar(op string, d *SSAInst, arg func(int) string) string {
	if len(d.Args) == 1 {
		return q.call(op, 64, arg(0))
	}
	return q.arith(op, 64, arg(0), arg(1))
}

// arith is an operation on two floats of `n` bits. A product with 2 is the sum
// of two equal operands.
func (q *query) arith(op string, n int, x, y string) string {
	two := word(int64(math.Float64bits(2)))
	name := func(op string) string { return op }
	if n == 32 {
		x, y, two = zero(32, x), zero(32, y), word(int64(math.Float32bits(2)))
		name = func(op string) string { return op + "32" }
	}
	r := q.call(name(op), n, x, y)
	if op != "fmul" {
		return r
	}
	twice := func(v string) string { return q.call(name("fadd"), n, v, v) }
	return "(ite (= " + y + " " + two + ") " + twice(x) + " (ite (= " + x + " " + two + ") " + twice(y) + " " + r + "))"
}

// narrow is the bits of the f32 nearest to a float.
func (q *query) narrow(x string) string { return q.call("f32 of f64", 32, x) }

// widen is the float with the bits `n` of an f32.
func (q *query) widen(n string) string {
	r := q.call("f64 of f32", 64, zero(32, n))
	q.fact("(= " + q.narrow(r) + " " + n + ")")
	return r
}

func (q *query) round(x string) string { return q.widen(q.narrow(x)) }

// ordered says what the tests of the float `x` with itself give. `x` is not a
// NaN.
func (q *query) ordered(x string) {
	for _, t := range [][2]string{{"feq", "#b1"}, {"fle", "#b1"}, {"flt", "#b0"}} {
		q.fact("(= " + q.call(t[0], 1, x, x) + " " + t[1] + ")")
	}
}

// number says what the f32 bits of the float with the bits `n` are, and that it
// is equal to itself. Only a number that an f32 holds with no change has such
// bits.
func (q *query) number(n int64) {
	f := math.Float64frombits(uint64(n))
	if !math.IsNaN(f) {
		q.ordered(word(n))
	}
	if s := float32(f); float64(s) == f {
		q.fact("(= " + q.widen(fmt.Sprintf("#x%08x", math.Float32bits(s))) + " " + word(n) + ")")
	}
}

// fact adds an assertion one time.
func (q *query) fact(s string) {
	if !q.seen[s] {
		q.seen[s] = true
		q.assert(s)
	}
}

// singles finds the values of `g` that are an f32.
func (g *graph) singles() {
	g.single = map[int]bool{}
	from := func(d *SSAInst) []int {
		switch {
		case d.Kind == "phi" || d.Kind == "copy" || strings.HasSuffix(d.Op, "_pick") || d.Op == "fneg" || d.Op == "fabs" || d.Op == "fs_neg" || d.Op == "fs_abs":
			return d.Args
		case d.Kind == "select" && d.Imm == 0 && len(d.Args) == 3:
			return d.Args[1:]
		}
		return nil
	}
	for v, d := range g.def {
		g.single[v] = singleResult(d) || len(from(d)) > 0
	}
	for changed := true; changed; {
		changed = false
		for v, d := range g.def {
			if g.single[v] && slices.ContainsFunc(from(d), func(a int) bool { return !g.single[a] }) {
				g.single[v], changed = false, true
			}
		}
	}
}

func singleResult(d *SSAInst) bool {
	switch d.Op {
	case "f32_round", "f32_from_bits", "ffma32", "int_to_f32", "fs_add", "fs_sub", "fs_mul", "fs_div", "fs_sqrt", "fs_narrow", "fs_from_bits", "fs_from_int", "fs_fma":
		return true
	}
	if d.Kind == "const_float" {
		n, _ := constant(d)
		f := math.Float64frombits(uint64(n))
		return float64(float32(f)) == f
	}
	return d.Kind == "param" && d.Text == "f32" || d.Kind == "arr_at" && d.Text == "f32"
}

// scalars finds the values that are a scalar in a float register.
func (g *graph) scalars(out map[int]bool) {
	for v, d := range g.def {
		if d.Kind == "copy" {
			continue
		}
		if d.Kind == "const_float" || floatOps[d.Op] || d.Op == "vextract" {
			out[v] = true
		}
		if d.Op == "vsplat" || d.Op == "vreplace" {
			out[d.Args[len(d.Args)-1]] = true
		}
	}
}

var floatOps = words("fadd fsub fmul fdiv fsqrt fneg fabs f32_round f32_from_bits ffma ffma32 int_to_f32 i32_to_f64 i64_to_f64")

// laneOps gives the scalar operation of each lane.
var laneOps = map[string]string{"vadd": "fadd", "vsub": "fsub", "vmul": "fmul", "vdiv": "fdiv"}

// halves gives the low and the high half of the lane register `v`.
func (q *query) halves(g *graph, v int) [2]string {
	x := q.value(g, v)
	if q.p.scalar[v] {
		return [2]string{x, q.call("high", 64, x)}
	}
	return [2]string{q.call("low", 64, x), q.call("high", 64, x)}
}

// register is the lane register with the halves `h`.
func (q *query) register(h [2]string) string {
	r := q.call("register", 64, h[0], h[1])
	q.fact("(= " + q.call("low", 64, r) + " " + h[0] + ")")
	q.fact("(= " + q.call("high", 64, r) + " " + h[1] + ")")
	return r
}

// quarters is the four lanes of 32 bits of a register.
func quarters(h [2]string) []string {
	var out []string
	for _, x := range h {
		out = append(out, low(32, x), "((_ extract 63 32) "+x+")")
	}
	return out
}

func joined(l []string) [2]string {
	return [2]string{"(concat " + l[1] + " " + l[0] + ")", "(concat " + l[3] + " " + l[2] + ")"}
}

// repeated is the register with the low `n` bits of `x` in each lane.
func (q *query) repeated(n int, x string) string {
	h := x
	if n < 64 {
		h = "((_ repeat " + strconv.Itoa(64/n) + ") " + low(n, x) + ")"
	}
	return q.register([2]string{h, h})
}

// lanes is the result of an operation on lanes, or "".
func (q *query) lanes(g *graph, d *SSAInst) string {
	each := func(f func(i int) string) string { return q.register([2]string{f(0), f(1)}) }
	of := func(i int) [2]string { return q.halves(g, d.Args[i]) }
	_, tail, _ := strings.Cut(d.Text, ":")
	lane, err := strconv.Atoi(tail)
	if err != nil {
		lane = -1
	}
	width := int(d.Imm)
	switch d.Op {
	case "vsplat":
		if width == 32 {
			return q.repeated(32, zero(32, q.narrow(q.value(g, d.Args[0]))))
		}
		return q.repeated(64, q.value(g, d.Args[0]))
	case "visplat":
		return q.repeated(width, q.value(g, d.Args[0]))
	case "vreplace":
		if width == 64 && (lane == 0 || lane == 1) {
			h := of(0)
			h[lane] = q.value(g, d.Args[1])
			return q.register(h)
		}
	case "vextract", "viextracts", "viextractu":
		switch {
		case width == 64 && (lane == 0 || lane == 1):
			return of(0)[lane]
		case width != 32 || lane < 0 || lane > 3:
			return ""
		case d.Op == "vextract":
			return q.widen(quarters(of(0))[lane])
		case d.Op == "viextracts":
			return sign(32, quarters(of(0))[lane])
		}
		return zero(32, quarters(of(0))[lane])
	case "vand", "vor", "vxor", "vandnot":
		x, y := of(0), of(1)
		f := map[string]string{"vand": "bvand", "vor": "bvor", "vxor": "bvxor", "vandnot": "bvand"}[d.Op]
		return each(func(i int) string {
			if d.Op == "vandnot" {
				return "(bvand " + x[i] + " (bvnot " + y[i] + "))"
			}
			return "(" + f + " " + x[i] + " " + y[i] + ")"
		})
	case "vselect":
		// A select takes each bit by itself.
		x, y, mask := of(0), of(1), of(2)
		return each(func(i int) string {
			return "(bvor (bvand " + x[i] + " " + mask[i] + ") (bvand " + y[i] + " (bvnot " + mask[i] + ")))"
		})
	case "vishl", "vishru":
		if width != 64 {
			return ""
		}
		x, n := of(0), "(bvand "+q.value(g, d.Args[1])+" "+word(63)+")"
		return each(func(i int) string {
			return "(" + map[string]string{"vishl": "bvshl", "vishru": "bvlshr"}[d.Op] + " " + x[i] + " " + n + ")"
		})
	case "vpermute":
		if lane < 0 || width != 64 && width != 32 {
			return ""
		}
		from := append(quarters(of(0)), quarters(of(1))...)
		var to []string
		for _, k := range permuted(width, lane) {
			to = append(to, from[k])
		}
		return q.register(joined(to))
	}
	op := laneOps[d.Op]
	if op == "" {
		return ""
	}
	x, y := of(0), of(1)
	if width == 64 {
		return each(func(i int) string { return q.arith(op, 64, x[i], y[i]) })
	}
	l, r := quarters(x), quarters(y)
	for i := range l {
		l[i] = q.arith(op, 32, l[i], r[i])
	}
	return q.register(joined(l))
}

// permuted gives the lanes of 32 bits that a permute takes from its two
// operands (emit of ir.VpermuteKind in compiler/wasm_ir.fern).
func permuted(width, mode int) []int {
	var out []int
	count, parts := 128/width, width/32
	for lane := range count {
		k := lane
		switch {
		case mode >= 8:
			k = mode - 8
		case mode >= 6:
			k = 2*(count-1-lane) + mode&1
		case mode >= 4:
			k = 2*lane + mode&1
		case mode == 3:
			k = (lane + count/2) % count
		case mode == 0:
			k = count - 1 - lane
		default:
			k = lane&1*count + lane/2 + (mode-1)*(count/2)
		}
		for part := range parts {
			out = append(out, k*parts+part)
		}
	}
	return out
}
