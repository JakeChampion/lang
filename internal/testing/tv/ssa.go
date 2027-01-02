package tv

import (
	"encoding/hex"
	"fmt"
	"math"
	"slices"
	"strings"
)

// SSAInst is one instruction of the machine SSA, as FERN_DEBUG_TV_DUMP=ssa
// writes it.
type SSAInst struct {
	Kind, Op string
	Result   int
	Imm      int64
	Counted  bool
	Args     []int
	Text     string
}

type SSATerm struct {
	Kind         string
	Cond, Target int
	T, F, Value  int
	Targets      []int
}

type SSABlock struct {
	ID    int
	Preds []int
	Insts []SSAInst
	Term  SSATerm
}

type SSAFunc struct {
	Name   string
	Entry  int
	Blocks []SSABlock
}

func (f SSAFunc) clone() SSAFunc {
	f.Blocks = slices.Clone(f.Blocks)
	for bi := range f.Blocks {
		b := &f.Blocks[bi]
		b.Insts = slices.Clone(b.Insts)
		for k := range b.Insts {
			b.Insts[k].Args = slices.Clone(b.Insts[k].Args)
		}
	}
	return f
}

// SSAChange is one function that a pass changed.
type SSAChange struct {
	Pass          string
	Before, After SSAFunc
	// Typed has the parameters and the results of calls that are 32-bit
	// numbers in the first graph of the function.
	Typed map[int]interval
}

// ParseSSA reads each change that the compiler wrote to `stderr`.
func ParseSSA(stderr string) ([]SSAChange, error) {
	out, err := parseChanges(stderr, "ssa")
	if err != nil {
		return nil, err
	}
	first := map[string]map[int]interval{}
	for i := range out {
		name := out[i].Before.Name
		if first[name] == nil {
			first[name] = typed(out[i].Before)
		}
		out[i].Typed = first[name]
	}
	return out, nil
}

// parseChanges reads the graphs of each change of one part of the compiler.
func parseChanges(stderr, part string) ([]SSAChange, error) {
	var out []SSAChange
	var at *SSAChange
	var f *SSAFunc
	for line := range strings.Lines(stderr) {
		line = strings.TrimSuffix(line, "\n")
		if pass, ok := strings.CutPrefix(line, "fern-tv "+part+" "); ok {
			out = append(out, SSAChange{Pass: pass})
			at, f = &out[len(out)-1], nil
			continue
		}
		if at == nil {
			continue
		}
		switch line {
		case "before":
			f = &at.Before
		case "after":
			f = &at.After
		case "fern-tv end":
			at = nil
		default:
			if f == nil {
				return nil, fmt.Errorf("%s: a line before its graph: %q", at.Pass, line)
			}
			if err := f.add(strings.Split(line, " ")); err != nil {
				return nil, fmt.Errorf("%s: %q: %w", at.Pass, line, err)
			}
		}
	}
	if at != nil {
		return nil, fmt.Errorf("%s: the dump has no end", at.Pass)
	}
	return out, nil
}

// typed finds the values from outside a function that a 32-bit operation reads
// as a signed or an unsigned number. Each register holds such a number with
// the high half of its type, and the emitters use all 64 bits. A later pass
// can remove the cast before an operation, so only the first graph of a
// function shows this.
func typed(f SSAFunc) map[int]interval {
	outside := map[int]bool{}
	for _, b := range f.Blocks {
		for _, ins := range b.Insts {
			if ins.Result >= 0 && (ins.Kind == "param" || classOf(ins) != plain) {
				outside[ins.Result] = true
			}
		}
	}
	out := map[int]interval{}
	phis := map[int][]int{}
	var see func(v int, span interval)
	see = func(v int, span interval) {
		if outside[v] {
			out[v] = span
		}
		// The operands of a phi have the type of the phi.
		args := phis[v]
		delete(phis, v)
		for _, a := range args {
			see(a, span)
		}
	}
	for _, b := range f.Blocks {
		for _, ins := range b.Insts {
			if ins.Kind == "phi" || ins.Kind == "copy" {
				phis[ins.Result] = ins.Args
			}
		}
	}
	// A value that a test compares with a constant other than 0 is a number of
	// 32 bits, and not an address.
	constants := map[int]bool{}
	for _, b := range f.Blocks {
		for _, ins := range b.Insts {
			if ins.Kind == "const_int" && ins.Imm != 0 {
				constants[ins.Result] = true
			}
		}
	}
	for _, b := range f.Blocks {
		for _, ins := range b.Insts {
			if (ins.Op == "eq" || ins.Op == "ne") && ins.Imm == 0 && len(ins.Args) == 2 && constants[ins.Args[1]] && outside[ins.Args[0]] {
				out[ins.Args[0]] = interval{math.MinInt32, math.MaxUint32}
			}
		}
	}
	for _, b := range f.Blocks {
		for _, ins := range b.Insts {
			span, args := operandSpan(ins)
			for _, a := range ins.Args[:args] {
				see(a, span)
			}
		}
	}
	// The base of an access with an index is an array, with its length at the
	// offset 0, or a string, with its length at the offset 8.
	lengths := map[[2]int64]bool{}
	for _, b := range f.Blocks {
		for _, ins := range b.Insts {
			switch ins.Kind {
			case "arr_at", "arr_st":
				lengths[[2]int64{int64(ins.Args[0]), 0}] = true
			case "str_at":
				lengths[[2]int64{int64(ins.Args[0]), 8}] = true
			}
		}
	}
	for _, b := range f.Blocks {
		for _, ins := range b.Insts {
			if ins.Kind == "ld_at" && ins.Text == "" && !ins.Counted && len(ins.Args) == 1 && lengths[[2]int64{int64(ins.Args[0]), ins.Imm}] {
				out[ins.Result] = interval{0, math.MaxInt32}
			}
		}
	}
	return out
}

// operandSpan is the interval that the type of an operation gives to the
// first operands of `ins`, and the count of these operands.
func operandSpan(ins SSAInst) (interval, int) {
	switch {
	case ins.Op == "int_wrap" && ins.Text == "lane_wrap" && ins.Imm == 1:
		return markSpans["u32"], 1
	case ins.Op == "int_wrap" && ins.Text == "lane_wrap":
		// A callee extends each narrow lane of its result.
		return markSpans["i32"], 1
	case ins.Op == "int_extend" && ins.Imm == 1:
		return markSpans["u32"], 1
	case ins.Op == "int_extend":
		return markSpans["i32"], 1
	case ins.Kind != "binary" || ins.Imm == 64 || len(ins.Args) != 2:
		return interval{}, 0
	}
	switch ins.Op {
	case "shr_u":
		return markSpans["u32"], 1
	case "shr_s":
		return markSpans["i32"], 1
	case "lt_s", "le_s", "gt_s", "ge_s", "div_s", "rem_s":
		return markSpans["i32"], 2
	}
	return interval{}, 0
}

// String gives the graph in a form for a person to read.
func (f SSAFunc) String() string {
	var out strings.Builder
	fmt.Fprintf(&out, "%s, entry %d\n", f.Name, f.Entry)
	for _, b := range f.Blocks {
		fmt.Fprintf(&out, "block %d from %v\n", b.ID, b.Preds)
		for _, d := range b.Insts {
			fmt.Fprintf(&out, "  v%d = %s\n", d.Result, d)
		}
		fmt.Fprintf(&out, "  %s v%d to %v\n", b.Term.Kind, b.Term.operand(), b.Term.targets())
	}
	return out.String()
}

func (d SSAInst) String() string {
	return fmt.Sprintf("%s %s %d %v %q", d.Kind, d.Op, d.Imm, d.Args, d.Text)
}

func (f *SSAFunc) add(w []string) error {
	var p numbers
	switch {
	case w[0] == "func" && len(w) == 3:
		f.Name, f.Entry = w[1], p.one(w[2])
	case w[0] == "block" && len(w) == 3:
		f.Blocks = append(f.Blocks, SSABlock{ID: p.one(w[1]), Preds: p.list(w[2])})
	case len(f.Blocks) == 0:
		return fmt.Errorf("an instruction before its block")
	case w[0] == "term" && len(w) == 8:
		f.Blocks[len(f.Blocks)-1].Term = SSATerm{Kind: w[1], Cond: p.one(w[2]), Target: p.one(w[3]), T: p.one(w[4]), F: p.one(w[5]), Value: p.one(w[6]), Targets: p.list(w[7])}
	case len(w) == 7:
		text, err := hex.DecodeString(strings.TrimPrefix(w[6], "x"))
		if err != nil {
			return err
		}
		b := &f.Blocks[len(f.Blocks)-1]
		b.Insts = append(b.Insts, SSAInst{Kind: w[0], Op: w[1], Result: p.one(w[2]), Imm: p.long(w[3]), Counted: w[4] == "1", Args: p.list(w[5]), Text: string(text)})
	default:
		return fmt.Errorf("a line of %d words", len(w))
	}
	return p.err
}

func (t SSATerm) targets() []int {
	switch t.Kind {
	case "br":
		return []int{t.Target}
	case "brif":
		return []int{t.T, t.F}
	case "switch":
		return append(slices.Clone(t.Targets), t.F)
	}
	return nil
}

// operand is the value that the terminator reads, or -1.
func (t SSATerm) operand() int {
	switch t.Kind {
	case "ret":
		return t.Value
	case "brif", "switch":
		return t.Cond
	}
	return -1
}

// class says what an instruction does besides its result.
type class int

const (
	// plain: the result comes from the operands only.
	plain class = iota
	// load: the result also comes from memory.
	load
	// effect: each other instruction, and each one that the model does not know.
	effect
)

// integers are the operations that the model gives a meaning.
var integers = words(`add sub mul and or xor shl shr_s shr_u and_not low_bits
	div_s div_u rem_s rem_u mulhi_u mulhi_s
	eq ne lt_s le_s gt_s ge_s lt_u le_u gt_u ge_u
	not int_cast int_wrap int_extend u32_wrap rotr bitfield`)

// functions are the operations of which the model knows only that equal
// operands give equal results.
var functions = words(`bswap clz ctz popcount variant_index half_of
	fadd fsub fmul fdiv feq fne flt fle fgt fge fgt_pick flt_pick fs_gt_pick fs_lt_pick
	fneg fabs fsqrt fround f32_round ffma ffma32 f32_bits f32_from_bits
	i32_to_f64 i64_to_f64 f64_to_i32 f64_to_i64 int_to_f32
	fs_add fs_sub fs_mul fs_div fs_eq fs_ne fs_lt fs_le fs_gt fs_ge fs_neg fs_abs fs_sqrt
	fs_narrow fs_widen fs_from_bits fs_bits fs_from_int fs_fma
	vsplat vextract vreplace vadd vsub vmul vdiv vmin vmax vfma vsqrt vabs vneg
	vfloor vceil vtrunc vround veq vne vlt vle vgt vge vand vor vxor vandnot vselect
	vbitmask vpack vpermute vextract_bits vfromint vtoint
	viadd visub viadds viaddu visubs visubu vimins viminu vimaxs vimaxu viavg vieq vine
	vilts viltu vineg viabs visplat viextracts viextractu vibitmask vireplace vimul
	vishl vishrs vishru viwidenlos viwidenlou viwidenhis viwidenhiu vinarrows vinarrowu viswizzle`)

func words(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(s) {
		out[w] = true
	}
	return out
}

func classOf(ins SSAInst) class {
	switch ins.Kind {
	case "const_int", "const_bool", "const_i64", "const_float", "const_str", "param", "copy", "phi", "select", "carry",
		"fn_addr", "funcaddr", "shape_addr", "str_lit", "sym_addr", "frame_cell", "frame_area", "pure":
		return plain
	case "binary", "unary", "ternary":
		if integers[ins.Op] || functions[ins.Op] {
			return plain
		}
		if ins.Kind == "unary" && (ins.Op == "load_i32" || ins.Op == "load") {
			return load
		}
	case "ld_at", "ld_sum", "ld_scaled", "ld_idx", "read":
		return load
	case "arr_at", "str_at":
		if ins.Imm == 1 {
			return load
		}
	}
	return effect
}
