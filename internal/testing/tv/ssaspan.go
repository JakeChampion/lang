package tv

import (
	"math"
	"math/bits"
	"strings"
)

// interval has the signed numbers that a value can be. The zero interval of a
// map that has no entry is "no value yet".
type interval struct{ lo, hi int64 }

var whole = interval{math.MinInt64, math.MaxInt64}

func (s interval) full() bool { return s == whole }

func (s interval) within(t interval) bool { return s.lo >= t.lo && s.hi <= t.hi }

func (s interval) join(t interval) interval {
	return interval{min(s.lo, t.lo), max(s.hi, t.hi)}
}

// steps are the ends that an interval of a loop can have, so that the fixed
// point comes in a small number of rounds.
var steps = []int64{math.MinInt64, math.MinInt32, math.MinInt16, -1, 0, 1, 255, math.MaxUint16, math.MaxInt32, math.MaxUint32, math.MaxInt64}

func (s interval) widened() interval {
	out := whole
	for _, n := range steps {
		if n <= s.lo {
			out.lo = n
		}
	}
	for i := len(steps) - 1; i >= 0; i-- {
		if steps[i] >= s.hi {
			out.hi = steps[i]
		}
	}
	return out
}

// spans finds an interval for each value, from no value up to a fixed point.
func (g *graph) spans() {
	g.span = map[int]interval{}
	for round, changed := 0, true; changed; round++ {
		changed = false
		for _, b := range g.f.Blocks {
			for i := range b.Insts {
				d := &b.Insts[i]
				if d.Result < 0 || d.Kind == "line" {
					continue
				}
				now, ok := g.transfer(d)
				if !ok {
					continue
				}
				if t, ok := g.typed[d.Result]; ok && !now.within(t) {
					now = t
				}
				was, seen := g.span[d.Result]
				if seen {
					now = now.join(was)
				}
				if seen && now == was {
					continue
				}
				if round > 2 {
					now = now.widened()
				}
				g.span[d.Result], changed = now, true
			}
		}
	}
}

var markSpans = map[string]interval{
	"u8": {0, math.MaxUint8}, "u16": {0, math.MaxUint16}, "i16": {math.MinInt16, math.MaxInt16},
	"u32": {0, math.MaxUint32}, "i32": {math.MinInt32, math.MaxInt32},
}

// cast is the interval of a cast to `mark` of a value in `s`.
func cast(mark string, s interval) interval {
	t, ok := markSpans[mark]
	if !ok {
		return whole
	}
	if s.within(t) {
		return s
	}
	return t
}

// transfer is the interval of the result of `d`, or false when an operand has
// no value yet.
func (g *graph) transfer(d *SSAInst) (interval, bool) {
	if n, ok := constant(d); ok {
		return interval{n, n}, true
	}
	if d.Kind == "select" {
		return g.selectSpan(d)
	}
	args := d.Args
	if d.Kind == "phi" || d.Kind == "copy" {
		var out interval
		some := false
		for _, a := range args {
			s, ok := g.span[a]
			if !ok && g.def[a] == nil {
				return whole, true
			}
			if ok && some {
				s = s.join(out)
			}
			if ok {
				out, some = s, true
			}
		}
		return out, some
	}
	var s [2]interval
	for i, a := range args {
		x, ok := g.span[a]
		if !ok && g.def[a] == nil {
			x, ok = whole, true
		}
		if !ok {
			return interval{}, false
		}
		if i < 2 {
			s[i] = x
			if d.Op == "add" || d.Op == "sub" {
				s[i] = g.below(a, x, g.at[d.Result].block)
			}
		}
	}
	switch d.Kind {
	case "carry":
		return interval{0, 1}, true
	case "str_at":
		return markSpans["u8"], true
	case "ld_at", "arr_at", "ld_scaled", "ld_sum":
		mark := d.Text
		if d.Kind == "ld_sum" && mark == "" {
			mark = "u8"
		}
		if d.Kind == "arr_at" && d.Imm > 1 || d.Counted {
			return whole, true
		}
		if d.Op == "arr_len" {
			return interval{0, math.MaxInt32}, true
		}
		return cast(mark, whole), true
	case "unary":
		return unarySpan(d, s[0]), true
	case "binary":
		if len(d.Args) == 2 {
			return binarySpan(d, s[0], s[1]), true
		}
	}
	return whole, true
}

// castMark is the type that a cast converts to, or "".
func castMark(d *SSAInst) string {
	switch d.Op {
	case "u32_wrap":
		return "u32"
	case "int_wrap", "int_extend":
		if d.Imm == 1 {
			return "u32"
		}
		return "i32"
	case "int_cast":
		return strings.TrimPrefix(d.Text, "int_cast:")
	}
	return ""
}

// selectSpan joins the two operands of a select in its form (see selected).
func (g *graph) selectSpan(d *SSAInst) (interval, bool) {
	of := func(zero int64, arg int) (interval, bool) {
		if d.Imm&zero != 0 {
			return interval{0, 0}, true
		}
		if g.def[d.Args[arg]] == nil {
			return whole, true
		}
		s, ok := g.span[d.Args[arg]]
		return s, ok
	}
	kept, a := of(8, 1)
	worked, b := of(16, len(d.Args)-1)
	if !a || !b {
		return whole, false
	}
	if form := d.Imm & 3; form != 0 && (worked.lo == math.MinInt64 || worked.hi == math.MaxInt64) {
		worked = whole
	} else {
		switch form {
		case 1:
			worked = interval{worked.lo + 1, worked.hi + 1}
		case 2:
			worked = interval{^worked.hi, ^worked.lo}
		case 3:
			worked = interval{-worked.hi, -worked.lo}
		}
	}
	return kept.join(worked), true
}

// below is the part of the interval `s` of the value `v` that the branches on
// each path to `block` leave.
func (g *graph) below(v int, s interval, block int) interval {
	for b := block; b >= 0; b = g.idom[b] {
		cond, yes, ok := g.entered(b)
		if !ok {
			continue
		}
		c := g.def[cond]
		if c == nil || c.Kind != "binary" || len(c.Args) != 2 {
			continue
		}
		op, other := c.Op, c.Args[1]
		if c.Args[1] == v {
			op, other = swapped[op], c.Args[0]
		} else if c.Args[0] != v {
			continue
		}
		if !yes {
			op = opposite[op]
		}
		t, known := g.span[other]
		if !known {
			continue
		}
		out := s
		switch op {
		case "lt_s":
			out.hi = min(s.hi, max(t.hi, math.MinInt64+1)-1)
		case "le_s":
			out.hi = min(s.hi, t.hi)
		case "gt_s":
			out.lo = max(s.lo, min(t.lo, math.MaxInt64-1)+1)
		case "ge_s":
			out.lo = max(s.lo, t.lo)
		}
		if out.lo <= out.hi {
			s = out
		}
	}
	return s
}

// entered is the condition of the one branch that goes to the block, and
// whether it is true there.
func (g *graph) entered(block int) (cond int, yes, ok bool) {
	b := g.f.Blocks[block]
	if len(b.Preds) != 1 {
		return 0, false, false
	}
	from, known := g.index[b.Preds[0]]
	if !known {
		return 0, false, false
	}
	t := g.f.Blocks[from].Term
	return t.Cond, b.ID == t.T, t.Kind == "brif" && t.T != t.F
}

// swapped has the compare that gives the same answer with its operands the
// other way round, and opposite has the one that gives the other answer.
var swapped = map[string]string{"lt_s": "gt_s", "gt_s": "lt_s", "le_s": "ge_s", "ge_s": "le_s"}

var opposite = map[string]string{"lt_s": "ge_s", "ge_s": "lt_s", "gt_s": "le_s", "le_s": "gt_s"}

func unarySpan(d *SSAInst, s interval) interval {
	if mark := castMark(d); mark != "" {
		return cast(mark, s)
	}
	switch d.Op {
	case "not":
		return interval{0, 1}
	case "load":
		return markSpans["u16"]
	case "load_i32":
		return markSpans["i32"]
	case "bitfield":
		if s.lo == s.hi {
			width, lsb, to := d.Imm&127, d.Imm>>7&127, d.Imm>>14&127
			up := s.lo << (64 - width - lsb)
			if d.Imm>>21&1 != 0 {
				up >>= 64 - width
			} else {
				up = int64(uint64(up) >> (64 - width))
			}
			return interval{up << to, up << to}
		}
	case "bswap":
		if d.Text == "bswap:32" {
			return markSpans["i32"]
		}
	case "clz", "ctz", "popcount":
		return interval{0, 64}
	}
	return whole
}

// compute is the result of an operation on two known numbers, as the emitters
// give it, or false for one that it does not have.
func compute(d *SSAInst, x, y int64) (int64, bool) {
	mask := int64(31)
	if d.Imm == 64 {
		mask = 63
	}
	var r int64
	switch d.Op {
	case "add":
		return x + y, true
	case "sub":
		return x - y, true
	case "mul":
		return x * y, true
	case "and":
		return x & y, true
	case "or":
		return x | y, true
	case "xor":
		return x ^ y, true
	case "shl":
		return x << (y & mask), true
	case "shr_s":
		return x >> (y & mask), true
	case "shr_u":
		return int64(uint64(x) >> (y & mask)), true
	case "div_s":
		if y != 0 {
			r = x / y
		}
	case "rem_s":
		if r = x; y != 0 {
			r = x % y
		}
	case "div_u":
		if y != 0 {
			r = int64(uint64(x) / uint64(y))
		}
	case "rem_u":
		if r = x; y != 0 {
			r = int64(uint64(x) % uint64(y))
		}
	default:
		return 0, false
	}
	if d.Imm != 64 && strings.HasSuffix(d.Op, "_s") {
		r = int64(int32(r))
	}
	return r, true
}

func binarySpan(d *SSAInst, x, y interval) interval {
	if x.lo == x.hi && y.lo == y.hi {
		if r, ok := compute(d, x.lo, y.lo); ok {
			return interval{r, r}
		}
	}
	if compares[d.Op] != "" || d.Op == "ne" {
		return interval{0, 1}
	}
	switch d.Op {
	case "div_s", "rem_s":
		if d.Imm != 64 {
			return markSpans["i32"]
		}
	case "div_u", "rem_u":
		if d.Imm != 64 {
			return markSpans["u32"]
		}
	case "add":
		lo, hi := x.lo+y.lo, x.hi+y.hi
		if (lo > x.lo) == (y.lo > 0) && (hi > x.hi) == (y.hi > 0) {
			return interval{lo, hi}
		}
	case "sub":
		lo, hi := x.lo-y.hi, x.hi-y.lo
		if (lo < x.lo) == (y.hi > 0) && (hi < x.hi) == (y.lo > 0) {
			return interval{lo, hi}
		}
	case "mul":
		narrow := interval{math.MinInt32, math.MaxInt32}
		if x.within(narrow) && y.within(narrow) {
			p := []int64{x.lo * y.lo, x.lo * y.hi, x.hi * y.lo, x.hi * y.hi}
			return interval{min(p[0], p[1], p[2], p[3]), max(p[0], p[1], p[2], p[3])}
		}
	case "and":
		switch {
		case x.lo >= 0 && y.lo >= 0:
			return interval{0, min(x.hi, y.hi)}
		case x.lo >= 0:
			return interval{0, x.hi}
		case y.lo >= 0:
			return interval{0, y.hi}
		}
	case "or", "xor":
		// The result has no more bits than the longer operand.
		size := func(n int64) int { return bits.Len64(uint64(n ^ n>>63)) }
		out := interval{0, int64(uint64(1)<<max(size(x.lo), size(x.hi), size(y.lo), size(y.hi)) - 1)}
		if x.lo < 0 || y.lo < 0 {
			out.lo = ^out.hi
		}
		return out
	case "shr_u", "shr_s":
		if y.lo == y.hi {
			n := uint(y.lo & 31)
			if d.Imm == 64 {
				n = uint(y.lo & 63)
			}
			if d.Op == "shr_s" || x.lo >= 0 {
				return interval{x.lo >> n, x.hi >> n}
			}
			if n > 0 {
				return interval{0, int64(uint64(math.MaxUint64) >> n)}
			}
			return x
		}
		if x.lo >= 0 {
			return interval{0, x.hi}
		}
	}
	return whole
}
