package tv

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

const (
	kConstI32     = "const_i32"
	kConstI32Text = "const_i32_text"
	kConstI64     = "const_i64"
	kIntExtend    = "int_extend"
	kIntWrap      = "int_wrap"
	kIntCast      = "int_cast"
	kU32Wrap      = "u32_wrap"
	kLoadLocal    = "load_local"
	kStoreLocal   = "store_local"
	kTeeLocal     = "tee_local"
	kAdd          = "add"
	kSub          = "sub"
	kMul          = "mul"
	kDivS         = "div_s"
	kDivU         = "div_u"
	kRemS         = "rem_s"
	kRemU         = "rem_u"
	kAnd          = "and"
	kOr           = "or"
	kXor          = "xor"
	kShl          = "shl"
	kShrS         = "shr_s"
	kShrU         = "shr_u"
	kNot          = "not"
	kEq           = "eq"
	kNe           = "ne"
	kLtS          = "lt_s"
	kLeS          = "le_s"
	kGtS          = "gt_s"
	kGeS          = "ge_s"
	kLtU          = "lt_u"
	kLeU          = "le_u"
	kGtU          = "gt_u"
	kGeU          = "ge_u"
	kDrop         = "drop"
)

func Modelled(op Op) bool {
	switch op.Name {
	case kConstI32:
		return op.Str == ""
	case kConstI32Text:
		v, err := strconv.ParseInt(op.Str, 10, 32)
		return err == nil && strconv.FormatInt(v, 10) == op.Str
	case kConstI64:
		if op.Str == "" {
			return true
		}
		v, err := strconv.ParseInt(op.Str, 10, 64)
		return err == nil && strconv.FormatInt(v, 10) == op.Str
	case kIntExtend, kIntWrap, kU32Wrap, kLoadLocal, kStoreLocal, kTeeLocal, kDrop:
		return true
	case kIntCast:
		return op.Str == "i32" || op.Str == "u32" || op.Str == "u8"
	case kNot:
		return op.Width == 0
	case kAdd, kSub, kMul, kDivS, kDivU, kRemS, kRemU, kAnd, kOr, kXor, kShl, kShrS, kShrU,
		kEq, kNe, kLtS, kLeS, kGtS, kGeS, kLtU, kLeU, kGtU, kGeU:
		return op.Width == 0 || op.Width == 64
	}
	return false
}

type Pair struct {
	Before, After []Op
}

func Split(rw Rewrite) ([]Pair, error) {
	bRuns, bBars := runs(rw.Before)
	aRuns, aBars := runs(rw.After)
	if len(bBars) != len(aBars) {
		return nil, fmt.Errorf("the pass changed the unmodelled ops: %d before, %d after", len(bBars), len(aBars))
	}
	for i := range bBars {
		if bBars[i].Line != aBars[i].Line {
			return nil, fmt.Errorf("the pass changed unmodelled op %d: %s became %s", i, bBars[i], aBars[i])
		}
	}
	var out []Pair
	for i := range bRuns {
		if !sameOps(bRuns[i], aRuns[i]) {
			out = append(out, Pair{Before: bRuns[i], After: aRuns[i]})
		}
	}
	return out, nil
}

func runs(ops []Op) (runs [][]Op, barriers []Op) {
	cur := []Op{}
	for _, op := range ops {
		if Modelled(op) {
			cur = append(cur, op)
			continue
		}
		runs = append(runs, cur)
		barriers = append(barriers, op)
		cur = []Op{}
	}
	return append(runs, cur), barriers
}

func sameOps(a, b []Op) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Line != b[i].Line {
			return false
		}
	}
	return true
}

type Mismatch struct{ Reason string }

func (m *Mismatch) Error() string { return m.Reason }

type value struct {
	term    string
	width   int
	literal bool
}

type definition struct {
	name  string
	width int
	expr  string
}

type encoder struct {
	symbolicDivisor bool
	inputs          map[string]int
	order           []string
	defs            []definition
	err             error
}

func (e *encoder) input(name string) value {
	if _, ok := e.inputs[name]; !ok {
		e.inputs[name] = 0
		e.order = append(e.order, name)
	}
	return value{term: name}
}

func (e *encoder) fail(format string, args ...any) {
	if e.err == nil {
		e.err = &Mismatch{Reason: fmt.Sprintf(format, args...)}
	}
}

func (e *encoder) widthOf(v value) int {
	if v.width != 0 {
		return v.width
	}
	return e.inputs[v.term]
}

func (e *encoder) use(v value, w int) string {
	got := e.widthOf(v)
	if got == 0 {
		e.inputs[v.term] = w
	} else if got != w {
		e.fail("%s is read at %d bits and at %d", v.term, got, w)
	}
	return v.term
}

type side struct {
	e      *encoder
	tag    string
	stack  []value
	pulled int
	locals map[int]value
	temps  int
}

func (s *side) push(v value) { s.stack = append(s.stack, v) }

func (s *side) pop() value {
	if n := len(s.stack); n > 0 {
		v := s.stack[n-1]
		s.stack = s.stack[:n-1]
		return v
	}
	v := s.e.input("s" + strconv.Itoa(s.pulled))
	s.pulled++
	return v
}

func (s *side) local(n int) value {
	if v, ok := s.locals[n]; ok {
		return v
	}
	return s.e.input("l" + strconv.Itoa(n))
}

func (s *side) define(w int, expr string) value {
	name := s.tag + strconv.Itoa(s.temps)
	s.temps++
	s.e.defs = append(s.e.defs, definition{name: name, width: w, expr: expr})
	return value{term: name, width: w}
}

func lit(v int64, w int) string {
	if w == 32 {
		return fmt.Sprintf("(_ bv%d 32)", uint32(v))
	}
	return fmt.Sprintf("(_ bv%d 64)", uint64(v))
}

func opWidth(op Op) int {
	if op.Width == 64 {
		return 64
	}
	return 32
}

func (s *side) step(op Op) {
	switch op.Name {
	case kConstI32:
		s.push(value{term: lit(int64(op.I32), 32), width: 32, literal: true})
	case kConstI32Text:
		v, _ := strconv.ParseInt(op.Str, 10, 32)
		s.push(value{term: lit(v, 32), width: 32, literal: true})
	case kConstI64:
		v := op.I64
		if op.Str != "" {
			v, _ = strconv.ParseInt(op.Str, 10, 64)
		}
		s.push(value{term: lit(v, 64), width: 64, literal: true})
	case kLoadLocal:
		s.push(s.local(int(op.I32)))
	case kStoreLocal:
		s.locals[int(op.I32)] = s.pop()
	case kTeeLocal:
		v := s.pop()
		s.locals[int(op.I32)] = v
		s.push(v)
	case kDrop:
		s.pop()
	default:
		s.convert(op)
	}
}

func (s *side) convert(op Op) {
	switch op.Name {
	case kNot:
		a := s.e.use(s.pop(), 32)
		s.push(s.define(32, fmt.Sprintf("(ite (= %s %s) %s %s)", a, lit(0, 32), lit(1, 32), lit(0, 32))))
	case kIntExtend:
		ext := "sign_extend"
		if op.Unsigned {
			ext = "zero_extend"
		}
		s.push(s.define(64, fmt.Sprintf("((_ %s 32) %s)", ext, s.e.use(s.pop(), 32))))
	case kIntWrap:
		s.push(s.define(32, fmt.Sprintf("((_ extract 31 0) %s)", s.e.use(s.pop(), 64))))
	case kIntCast, kU32Wrap:
		v := s.pop()
		a := s.e.use(v, 32)
		if op.Str == "u8" {
			s.push(s.define(32, fmt.Sprintf("(bvand %s %s)", a, lit(255, 32))))
		} else {
			s.push(v)
		}
	default:
		w := opWidth(op)
		rhs := s.pop()
		switch op.Name {
		case kDivS, kDivU, kRemS, kRemU:
			if !rhs.literal {
				s.e.symbolicDivisor = true
			}
		}
		b := s.e.use(rhs, w)
		a := s.e.use(s.pop(), w)
		expr, rw := binary(op.Name, a, b, w)
		s.push(s.define(rw, expr))
	}
}

func binary(kind, a, b string, w int) (string, int) {
	zero := lit(0, w)
	switch kind {
	case kShl, kShrS, kShrU:
		fn := map[string]string{kShl: "bvshl", kShrS: "bvashr", kShrU: "bvlshr"}[kind]
		return fmt.Sprintf("(%s %s (bvand %s %s))", fn, a, b, lit(int64(w-1), w)), w
	case kDivS, kDivU:
		fn := map[string]string{kDivS: "bvsdiv", kDivU: "bvudiv"}[kind]
		return fmt.Sprintf("(ite (= %s %s) %s (%s %s %s))", b, zero, zero, fn, a, b), w
	case kRemS, kRemU:
		fn := map[string]string{kRemS: "bvsrem", kRemU: "bvurem"}[kind]
		return fmt.Sprintf("(ite (= %s %s) %s (%s %s %s))", b, zero, a, fn, a, b), w
	}
	if fn, ok := map[string]string{kAdd: "bvadd", kSub: "bvsub", kMul: "bvmul", kAnd: "bvand", kOr: "bvor", kXor: "bvxor"}[kind]; ok {
		return fmt.Sprintf("(%s %s %s)", fn, a, b), w
	}
	pred := map[string]string{
		kEq: "(= %s %s)", kNe: "(not (= %s %s))",
		kLtS: "(bvslt %s %s)", kLeS: "(bvsle %s %s)", kGtS: "(bvsgt %s %s)", kGeS: "(bvsge %s %s)",
		kLtU: "(bvult %s %s)", kLeU: "(bvule %s %s)", kGtU: "(bvugt %s %s)", kGeU: "(bvuge %s %s)",
	}[kind]
	return fmt.Sprintf("(ite "+pred+" %s %s)", a, b, lit(1, 32), lit(0, 32)), 32
}

func Encode(p Pair) (string, error) {
	e := &encoder{inputs: map[string]int{}}
	for _, op := range append(append([]Op{}, p.Before...), p.After...) {
		if !Modelled(op) {
			return "", fmt.Errorf("tv: %s is outside the model; Split keeps it out of every pair", op)
		}
	}
	before := &side{e: e, tag: "b", locals: map[int]value{}}
	after := &side{e: e, tag: "a", locals: map[int]value{}}
	for _, op := range p.Before {
		before.step(op)
	}
	for _, op := range p.After {
		after.step(op)
	}
	eqs := e.compare(before, after)
	if e.err != nil {
		return "", e.err
	}
	var q strings.Builder
	q.WriteString("; before: " + Render(p.Before) + "\n")
	q.WriteString("; after:  " + Render(p.After) + "\n")
	for _, name := range e.order {
		w := e.inputs[name]
		if w == 0 {
			w = 32
		}
		fmt.Fprintf(&q, "(declare-const %s (_ BitVec %d))\n", name, w)
	}
	for _, d := range e.defs {
		if e.symbolicDivisor {
			// Simplify the divisor before substituting the intermediate definitions.
			fmt.Fprintf(&q, "(declare-const %s (_ BitVec %d))\n(assert (= %s %s))\n", d.name, d.width, d.name, d.expr)
		} else {
			// Inline arithmetic chains so Z3 shares equivalent subexpressions.
			fmt.Fprintf(&q, "(define-fun %s () (_ BitVec %d) %s)\n", d.name, d.width, d.expr)
		}
	}
	// Run the bit-vector preprocessing for each query, even inside Prove's push/pop batch.
	fmt.Fprintf(&q, "(assert (not (and true %s)))\n", strings.Join(eqs, " "))
	if e.symbolicDivisor {
		// Substitute definitions first so identical operands on the two sides are shared.
		// Some shift/multiply rewrites need mul2concat before substitution instead.
		q.WriteString("(check-sat-using (or-else " +
			"(then (try-for (then solve-eqs simplify smt) 1000) fail-if-undecided) " +
			"(then (try-for (then (using-params simplify :mul2concat true) solve-eqs ctx-simplify smt) 1000) fail-if-undecided) qfbv))\n")
	} else {
		// A multiplication by a power of two and the shift that replaces it become one form.
		q.WriteString("(check-sat-using (or-else " +
			"(then (try-for (then (using-params simplify :mul2concat true) qfbv) 1000) fail-if-undecided) qfbv))\n")
	}
	return q.String(), nil
}

func (e *encoder) compare(b, a *side) []string {
	depth := max(b.pulled, a.pulled)
	full := func(s *side) []value {
		var st []value
		for i := depth - 1; i >= s.pulled; i-- {
			st = append(st, e.input("s"+strconv.Itoa(i)))
		}
		return append(st, s.stack...)
	}
	bs, as := full(b), full(a)
	if len(bs) != len(as) {
		e.fail("the stack grows by %d before and by %d after", len(b.stack)-b.pulled, len(a.stack)-a.pulled)
		return nil
	}
	var eqs []string
	for i := range bs {
		eqs = e.equal(eqs, bs[i], as[i], fmt.Sprintf("stack slot %d", i))
	}
	slots := map[int]bool{}
	for n := range b.locals {
		slots[n] = true
	}
	for n := range a.locals {
		slots[n] = true
	}
	ns := make([]int, 0, len(slots))
	for n := range slots {
		ns = append(ns, n)
	}
	sort.Ints(ns)
	for _, n := range ns {
		eqs = e.equal(eqs, b.local(n), a.local(n), fmt.Sprintf("local %d", n))
	}
	return eqs
}

func (e *encoder) equal(eqs []string, x, y value, where string) []string {
	if x.term == y.term {
		return eqs
	}
	wx, wy := e.widthOf(x), e.widthOf(y)
	switch {
	case wx == 0 && wy == 0:
		e.use(x, 32)
		e.use(y, 32)
	case wx == 0:
		e.use(x, wy)
	case wy == 0:
		e.use(y, wx)
	case wx != wy:
		e.fail("%s is %d bits before and %d after", where, wx, wy)
	}
	return append(eqs, fmt.Sprintf("(= %s %s)", x.term, y.term))
}
