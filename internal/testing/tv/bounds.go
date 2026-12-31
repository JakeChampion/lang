package tv

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Inst is one instruction of a bounds dump. A claim is an element access that
// a pass left with no check, or with a part of its check.
type Inst struct {
	Kind, Type, Op, Str string
	Result, Imm         int
	Args                []int
	Claim               bool
}

type Block struct {
	ID    int
	Preds []int
	Insts []Inst
	Term  Term
}

// Term is how a block ends. A switch goes to Else when no entry of Targets
// has the value of Cond.
type Term struct {
	Kind                            string
	Cond, Target, Then, Else, Value int
	Targets                         []int
}

// Fact is something that a pass knows of a value from other functions
// (fact_lines in compiler/ssabounds.fern).
type Fact struct {
	Kind  string
	Value int
	Arg   int64
}

// BoundsFunc is a function after the pass that made its claims.
type BoundsFunc struct {
	Pass, Name string
	Entry      int
	Facts      []Fact
	Blocks     []Block
}

// Claim is the place of a claim in the blocks of its function.
type Claim struct{ Block, Inst int }

// claimAfterFields gives the place of the claim `c` of `f` in withFields(f).
func claimAfterFields(f BoundsFunc, c Claim) Claim {
	result := f.Blocks[c.Block].Insts[c.Inst].Result
	for k, ins := range withFields(f).Blocks[c.Block].Insts {
		if ins.Result == result {
			return Claim{c.Block, k}
		}
	}
	panic("tv: withFields lost a claim")
}

// ParseBounds reads the functions of FERN_DEBUG_TV_DUMP=bounds.
func ParseBounds(stderr string) ([]BoundsFunc, error) {
	var out []BoundsFunc
	var f *BoundsFunc
	for n, line := range strings.Split(stderr, "\n") {
		if pass, ok := strings.CutPrefix(line, prefix+"bounds "); ok {
			if f != nil {
				return nil, fmt.Errorf("tv: line %d: a function starts in another one", n+1)
			}
			f = &BoundsFunc{Pass: pass}
			continue
		}
		if f == nil {
			continue
		}
		if line == prefix+"end" {
			out = append(out, *f)
			f = nil
			continue
		}
		if err := f.add(strings.SplitN(line, " ", 8)); err != nil {
			return nil, fmt.Errorf("tv: line %d: %q: %v", n+1, line, err)
		}
	}
	if f != nil {
		return nil, fmt.Errorf("tv: the dump of %s does not end", f.Name)
	}
	return out, nil
}

func (f *BoundsFunc) add(w []string) error {
	p := numbers{}
	switch {
	case len(w) == 3 && w[0] == "func":
		f.Name, f.Entry = w[1], p.one(w[2])
	case len(w) == 4 && w[0] == "fact":
		f.Facts = append(f.Facts, Fact{Kind: w[1], Value: p.one(w[2]), Arg: p.long(w[3])})
	case len(w) == 3 && w[0] == "block":
		f.Blocks = append(f.Blocks, Block{ID: p.one(w[1]), Preds: p.list(w[2])})
	case len(f.Blocks) == 0:
		return fmt.Errorf("want a block first")
	case len(w) == 8 && w[0] == "term" && !termKinds[w[1]]:
		return fmt.Errorf("unknown end of a block")
	case len(w) == 8 && w[0] == "term":
		f.last().Term = Term{Kind: w[1], Cond: p.one(w[2]), Target: p.one(w[3]), Then: p.one(w[4]), Else: p.one(w[5]), Value: p.one(w[6]), Targets: p.list(w[7])}
	case len(w) == 8 && (w[0] == "!" || w[0] == "."):
		b := f.last()
		b.Insts = append(b.Insts, Inst{Claim: w[0] == "!", Kind: w[1], Result: p.one(w[2]), Type: w[3], Op: w[4], Imm: p.one(w[5]), Args: p.list(w[6]), Str: w[7]})
	default:
		return fmt.Errorf("unknown line")
	}
	return p.err
}

func (f *BoundsFunc) last() *Block { return &f.Blocks[len(f.Blocks)-1] }

type numbers struct{ err error }

func (p *numbers) long(s string) int64 {
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		p.err = err
	}
	return v
}

func (p *numbers) one(s string) int { return int(p.long(s)) }

func (p *numbers) list(s string) []int {
	if s == "-" {
		return nil
	}
	var out []int
	for _, x := range strings.Split(s, ",") {
		out = append(out, p.one(x))
	}
	return out
}

func (f BoundsFunc) Claims() []Claim {
	var out []Claim
	for b := range f.Blocks {
		for k, ins := range f.Blocks[b].Insts {
			if ins.Claim {
				out = append(out, Claim{b, k})
			}
		}
	}
	return out
}

// WithClaim gives `f` with a claim at the access `c`, which has its check, or
// false when there is no such access. A test uses it to show that the prover
// refuses a claim that is not true.
func (f BoundsFunc) WithClaim(c Claim) (BoundsFunc, bool) {
	ins := f.Blocks[c.Block].Insts[c.Inst]
	if !isAccess(ins) || ins.Imm != accessChecked {
		return f, false
	}
	ins.Claim, ins.Imm = true, 1
	f.Blocks = slices.Clone(f.Blocks)
	b := &f.Blocks[c.Block]
	b.Insts = slices.Clone(b.Insts)
	b.Insts[c.Inst] = ins
	return f, true
}

// The instruction kinds and the operators of compiler/ssa.fern and
// compiler/ast.fern that the model has. The value of any other instruction is
// unknown, which can only make a proof fail.
const (
	sConstInt  = "const_int"
	sConstBool = "const_bool"
	sConstI64  = "const_i64"
	sConstStr  = "const_str"
	sParam     = "param"
	sCopy      = "copy"
	sPhi       = "phi"
	sBinary    = "binary"
	sUnary     = "unary"
	sBound     = "bound"

	semArrayNew    = "array_new"
	semTupleNew    = "tuple_new"
	semArrayGet    = "array_get"
	semTupleGet    = "tuple_get"
	semRecordNew   = "record_new"
	semRecordGet   = "record_get"
	semCall        = "call"
	semLength      = "length"
	semAppend      = "append"
	semStrIndex    = "str_index"
	semCast        = "cast"
	semStrAs       = "str_as"
	semWith        = "with"
	semStrBytes    = "str_bytes"
	semArrayLend   = "array_lend"
	semStrByteView = "str_byte_view"
	semReserve     = "array_reserve"
	semBytesNew    = "bytes_new"
	semArrayZero   = "array_zero"
	semArrSwap     = "arr_swap"

	accessChecked = 0
	accessGroup   = 2
	accessLanes   = 3
	accessBelow   = 4
)

// A part of a value that the model holds as one integer or boolean: `v` is
// the value of an integer or a boolean, `l` the length of an array or a
// string, and `lo` and `hi` a lower and an upper bound of the elements of an
// array of integers.
type part struct {
	kind  string
	value int
}

func (p part) name() string { return p.kind + strconv.Itoa(p.value) }

// ranges of the integer types. A value of a type that is not here has no
// part `v`.
var ranges = map[string][2]string{
	"i8": {"-128", "127"}, "i16": {"-32768", "32767"},
	"i32": {"-2147483648", "2147483647"}, "i64": {"-9223372036854775808", "9223372036854775807"},
	"u8": {"0", "255"}, "u16": {"0", "65535"},
	"u32": {"0", "4294967295"}, "u64": {"0", "18446744073709551615"},
	"char": {"0", "1114111"},
}

type prover struct {
	f      BoundsFunc
	defs   map[int]Inst
	home   map[int]int
	types  map[int]string
	at     map[int]int
	facts  map[int][]Fact
	same   map[int]int
	needed map[part]bool
	// The checks and the branches that say something of a needed part.
	access map[Claim]bool
	branch map[int]bool
}

// EncodeClaim gives the Horn clauses whose only solution has no path to a
// failure of the claim `c`: Z3 answers `sat` when the access is in range on
// each path. `rounds` is how often the clauses take in the branches and the
// checks that say something of the values that they already have. A small
// number leaves more out, and what is left out can only make a proof fail.
//
// The clauses take each access before the claim as in range, and the claims
// between them. That is sound for all the claims together: the first access
// of a run that is not in range has a claim, and each access before it is in
// range, so the clauses of that claim have no solution.
func EncodeClaim(f BoundsFunc, c Claim, rounds int) string {
	f, c = withFields(f), claimAfterFields(f, c)
	p := &prover{f: f, defs: map[int]Inst{}, home: map[int]int{}, types: map[int]string{}, at: map[int]int{}, facts: map[int][]Fact{}, same: repeats(f), needed: map[part]bool{}, access: map[Claim]bool{}, branch: map[int]bool{}}
	for b, blk := range f.Blocks {
		p.at[blk.ID] = b
		for _, ins := range blk.Insts {
			if ins.Result >= 0 && ins.Type != "-" {
				p.defs[ins.Result], p.home[ins.Result], p.types[ins.Result] = ins, b, ins.Type
			}
		}
	}
	for _, x := range f.Facts {
		p.facts[x.Value] = append(p.facts[x.Value], x)
	}
	ins := f.Blocks[c.Block].Insts[c.Inst]
	p.need(p.v(ins.Args[1]))
	p.need(p.l(ins.Args[0]))
	for n := range rounds {
		p.widen(n > 0)
	}
	return p.clauses(c)
}

// withFields gives `f` with one value for each field of a record or a tuple
// that `f` reads. No code changes a record that has a name, so two reads of a
// field give one value, and that value is there from the start of the record.
func withFields(f BoundsFunc) BoundsFunc {
	type field struct{ record, slot int }
	defs, next := map[int]Inst{}, 0
	for _, blk := range f.Blocks {
		for _, ins := range blk.Insts {
			if ins.Result >= 0 {
				defs[ins.Result] = ins
				next = max(next, ins.Result+1)
			}
		}
	}
	root := func(v int) int {
		for defs[v].Kind == sCopy && len(defs[v].Args) == 1 {
			v = defs[v].Args[0]
		}
		return v
	}
	isGet := func(ins Inst) bool {
		_, ok := defs[root(firstArg(ins))]
		return ok && (ins.Kind == semRecordGet || ins.Kind == semTupleGet) && len(ins.Args) == 1
	}
	values, fields := map[field]int{}, map[int][]Inst{}
	facts := append([]Fact{}, f.Facts...)
	for _, blk := range f.Blocks {
		for _, ins := range blk.Insts {
			if !isGet(ins) {
				continue
			}
			at := field{root(ins.Args[0]), ins.Imm}
			if _, ok := values[at]; ok {
				continue
			}
			one := Inst{Kind: ins.Kind, Result: next, Imm: ins.Imm, Type: ins.Type, Str: "-", Args: []int{at.record}}
			if d := defs[at.record]; (d.Kind == semRecordNew || d.Kind == semTupleNew) && at.slot < len(d.Args) {
				one.Kind, one.Args = sCopy, []int{d.Args[at.slot]}
			}
			values[at] = next
			fields[at.record] = append(fields[at.record], one)
			for _, x := range f.Facts {
				if x.Value == ins.Result {
					facts = append(facts, Fact{x.Kind, next, x.Arg})
				}
			}
			next++
		}
	}
	blocks := make([]Block, len(f.Blocks))
	for b, blk := range f.Blocks {
		var insts, late []Inst
		for k, ins := range blk.Insts {
			made := fields[ins.Result]
			if isGet(ins) {
				ins = Inst{Kind: sCopy, Result: ins.Result, Type: ins.Type, Str: "-", Args: []int{values[field{root(ins.Args[0]), ins.Imm}]}}
			}
			insts = append(insts, ins)
			late = append(late, made...)
			// The phis of a block come before its other instructions.
			if ins.Kind != sPhi || k+1 == len(blk.Insts) || blk.Insts[k+1].Kind != sPhi {
				insts = append(insts, late...)
				late = nil
			}
		}
		blk.Insts = insts
		blocks[b] = blk
	}
	f.Blocks, f.Facts = blocks, facts
	return f
}

// repeats gives for each pure instruction that repeats one of a block that
// dominates it, or of its own block, the first value. The two are equal.
func repeats(f BoundsFunc) map[int]int {
	above := dominators(f)
	root := map[int]int{}
	of := func(v int) int {
		if r, ok := root[v]; ok {
			return r
		}
		return v
	}
	type def struct{ block, value int }
	seen := map[string][]def{}
	for _, b := range above.order {
		for _, ins := range f.Blocks[b].Insts {
			if ins.Kind == sCopy && len(ins.Args) == 1 {
				root[ins.Result] = of(ins.Args[0])
			}
			if !pure(ins) {
				continue
			}
			args := make([]int, len(ins.Args))
			for i, a := range ins.Args {
				args[i] = of(a)
			}
			key := fmt.Sprint(ins.Kind, ins.Op, ins.Type, ins.Str, args)
			if ins.Kind != semArrayGet {
				key += fmt.Sprint(" ", ins.Imm)
			}
			for _, d := range seen[key] {
				if above.dominates(d.block, b) {
					root[ins.Result] = d.value
					break
				}
			}
			if _, ok := root[ins.Result]; !ok {
				seen[key] = append(seen[key], def{b, ins.Result})
			}
		}
	}
	return root
}

// pure tells whether `ins` gives equal values for equal operands. An array is
// a value here, so the read of an element is pure.
func pure(ins Inst) bool {
	switch ins.Kind {
	case sConstInt, sConstI64, sBinary, sUnary, semLength, semCast:
		return ins.Result >= 0
	case semArrayGet:
		return ins.Result >= 0 && len(ins.Args) == 2 && ins.Imm != accessGroup
	}
	return false
}

// dominance has the blocks that the entry reaches in reverse postorder, and
// the block above each one in the dominator tree.
type dominance struct {
	order []int
	up    map[int]int
}

func (d dominance) dominates(a, b int) bool {
	for {
		if a == b {
			return true
		}
		up, ok := d.up[b]
		if !ok || up == b {
			return false
		}
		b = up
	}
}

func dominators(f BoundsFunc) dominance {
	at := map[int]int{}
	for b, blk := range f.Blocks {
		at[blk.ID] = b
	}
	visited, order := map[int]bool{}, []int{}
	var visit func(int)
	visit = func(b int) {
		visited[b] = true
		t := f.Blocks[b].Term
		var next []int
		switch t.Kind {
		case "br":
			next = []int{t.Target}
		case "brif":
			next = []int{t.Then, t.Else}
		case "switch":
			next = append(append(next, t.Targets...), t.Else)
		}
		for _, id := range next {
			if to, ok := at[id]; ok && !visited[to] {
				visit(to)
			}
		}
		order = append([]int{b}, order...)
	}
	entry := at[f.Entry]
	visit(entry)
	pos := map[int]int{}
	for i, b := range order {
		pos[b] = i
	}
	up := map[int]int{entry: entry}
	for changed := true; changed; {
		changed = false
		for _, b := range order[1:] {
			best := -1
			for _, id := range f.Blocks[b].Preds {
				p := at[id]
				if _, ok := up[p]; !ok {
					continue
				}
				if best < 0 {
					best = p
				}
				for best != p {
					if pos[best] > pos[p] {
						best = up[best]
					} else {
						p = up[p]
					}
				}
			}
			if was, ok := up[b]; best >= 0 && (!ok || was != best) {
				up[b], changed = best, true
			}
		}
	}
	return dominance{order, up}
}

func firstArg(ins Inst) int {
	if len(ins.Args) == 0 {
		return -1
	}
	return ins.Args[0]
}

// allocates tells whether `d` calls a builtin that gives an array of as many
// elements as its argument.
func allocates(d Inst) bool {
	return d.Kind == semArrayZero || d.Kind == semCall && len(d.Args) == 1 && strings.HasPrefix(d.Str, "__alloc_")
}

func (p *prover) v(value int) part { return part{"v", value} }
func (p *prover) l(value int) part { return part{"l", value} }

// has tells whether the type of the value of `x` has such a part.
func (p *prover) has(x part) bool {
	t := p.types[x.value]
	switch x.kind {
	case "v":
		_, ok := ranges[t]
		return ok || t == "b"
	case "l":
		return t == "s" || strings.HasPrefix(t, "a")
	}
	_, ok := ranges[strings.TrimPrefix(t, "a")]
	return ok && strings.HasPrefix(t, "a")
}

// need adds `x` and each part that its definition reads.
func (p *prover) need(x part) {
	if !p.has(x) || p.needed[x] {
		return
	}
	p.needed[x] = true
	for _, y := range p.reads(x) {
		p.need(y)
	}
}

// reads gives the parts that the constraint of the definition of `x` names.
func (p *prover) reads(x part) []part {
	d := p.defs[x.value]
	if to, ok := p.same[x.value]; ok {
		return []part{{x.kind, to}}
	}
	var out []part
	for _, y := range p.facts[x.value] {
		switch {
		case x.kind == "v" && y.Kind == "under":
			out = append(out, p.l(int(y.Arg)))
		case x.kind == "l" && y.Kind == "count":
			out = append(out, p.v(int(y.Arg)))
		case x.kind == "l" && y.Kind == "like":
			out = append(out, p.l(int(y.Arg)))
		case x.kind == "hi" && y.Kind == "elemsof":
			out = append(out, p.v(int(y.Arg)))
		}
	}
	each := func(kind string, args []int) {
		for _, a := range args {
			out = append(out, part{kind, a})
		}
	}
	switch {
	case d.Kind == sPhi || d.Kind == sCopy:
		each(x.kind, d.Args)
	case x.kind == "v" && (d.Kind == sBinary || d.Kind == sUnary || d.Kind == semCast):
		each("v", d.Args)
	case x.kind == "v" && d.Kind == semLength:
		each("l", d.Args)
	case x.kind == "v" && d.Kind == semArrayGet:
		out = append(out, part{"lo", d.Args[0]}, part{"hi", d.Args[0]})
	case x.kind == "l" && allocates(d):
		each("v", d.Args)
	case x.kind == "l" && (sameLength(d) || d.Kind == semAppend):
		out = append(out, p.l(d.Args[0]))
	case (x.kind == "lo" || x.kind == "hi") && d.Kind == semArrayNew:
		each("v", d.Args)
	case (x.kind == "lo" || x.kind == "hi") && (d.Kind == semWith || d.Kind == semAppend):
		out = append(out, part{x.kind, d.Args[0]}, p.v(d.Args[len(d.Args)-1]))
	case (x.kind == "lo" || x.kind == "hi") && sameElements(d):
		out = append(out, part{x.kind, d.Args[0]})
	}
	return out
}

// sameLength tells whether the result of `d` has the length of its first
// operand.
func sameLength(d Inst) bool {
	switch d.Kind {
	case semWith, semStrAs, semStrBytes, semStrByteView, semArrayLend, semReserve, semArrSwap:
		return true
	}
	return unique(d) || d.Kind == semCall && len(d.Args) > 0 && copyKernels[d.Str]
}

// copyKernels has the calls of KERNEL_NAMES in compiler/rtbytecopy.fern. Each
// writes some elements of its first operand.
var copyKernels = map[string]bool{"__fern_arr_fill_u8": true, "__fern_arr_fill_u16": true, "__fern_arr_fill_u32": true, "__fern_arr_fill_u64": true, "__fern_arr_move_u8": true, "__fern_arr_move_u16": true, "__fern_arr_move_u32": true, "__fern_arr_move_u64": true, "__fern_arr_write_u16": true, "__fern_arr_write_u32": true, "__fern_arr_write_u64": true, "__fern_arr_slide_u16": true, "__fern_arr_fill_ref": true}

// unique tells whether `d` copies an array that another owner holds.
func unique(d Inst) bool {
	return d.Kind == semCall && len(d.Args) == 1 && strings.HasPrefix(d.Str, "__sem_unique")
}

func sameElements(d Inst) bool {
	return d.Kind == semArrayLend || d.Kind == semReserve || d.Kind == semArrSwap || unique(d)
}

// widen takes in each branch and each check that compares a needed part, with
// the parts that it reads. With `joins` it also takes in each branch on a
// boolean that a join gives, because the way to the join can tell something.
func (p *prover) widen(joins bool) {
	var more []part
	for b, blk := range p.f.Blocks {
		if blk.Term.Kind == "brif" && !p.branch[b] && (joins && p.defs[blk.Term.Cond].Kind == sPhi || p.touches(p.v(blk.Term.Cond), map[part]bool{})) {
			p.branch[b] = true
			more = append(more, p.v(blk.Term.Cond))
		}
		for k, ins := range blk.Insts {
			at := Claim{b, k}
			if p.access[at] || !isAccess(ins) || !p.has(p.v(ins.Args[1])) {
				continue
			}
			if p.needed[p.v(ins.Args[1])] || p.needed[p.l(ins.Args[0])] {
				p.access[at] = true
				more = append(more, p.v(ins.Args[1]), p.l(ins.Args[0]))
			}
		}
	}
	for _, x := range more {
		p.need(x)
	}
}

// touches tells whether the definition of `x` reads a needed part, at any
// depth. A constant has no other part to tell of.
func (p *prover) touches(x part, seen map[part]bool) bool {
	d := p.defs[x.value]
	if seen[x] || x.kind == "v" && (d.Kind == sConstInt || d.Kind == sConstI64) {
		return false
	}
	seen[x] = true
	if p.needed[x] {
		return true
	}
	for _, y := range p.reads(x) {
		if p.has(y) && p.touches(y, seen) {
			return true
		}
	}
	return false
}

func isAccess(ins Inst) bool {
	return (ins.Kind == semArrayGet || ins.Kind == semStrIndex) && len(ins.Args) == 2 || ins.Kind == semWith && len(ins.Args) == 3
}

// reaching gives the blocks from which a path goes to the block at `b`.
func (p *prover) reaching(b int) map[int]bool {
	reach := map[int]bool{b: true}
	for changed := true; changed; {
		changed = false
		for k := range p.f.Blocks {
			for _, e := range p.edges(k) {
				if reach[p.at[e.to]] && !reach[k] {
					reach[k], changed = true, true
				}
			}
		}
	}
	return reach
}

// The clauses have one relation for each block, over the needed parts that
// live into it.
func (p *prover) clauses(c Claim) string {
	reach := p.reaching(c.Block)
	live := p.liveness(reach)
	var out strings.Builder
	out.WriteString("(set-logic HORN)\n")
	for b, blk := range p.f.Blocks {
		if !reach[b] {
			continue
		}
		sorts := make([]string, len(live[b]))
		for i, x := range live[b] {
			sorts[i] = p.sort(x)
		}
		fmt.Fprintf(&out, "(declare-fun B%d (%s) Bool)\n", blk.ID, strings.Join(sorts, " "))
	}
	entry := p.at[p.f.Entry]
	if !reach[entry] {
		return "(set-logic HORN)\n(check-sat)\n"
	}
	p.rule(&out, nil, live[entry], p.head(p.f.Entry, live[entry]))
	for b, blk := range p.f.Blocks {
		if !reach[b] {
			continue
		}
		var body []string
		vars := map[part]bool{}
		for x := range p.needed {
			if _, ok := p.literal(x); ok {
				vars[x] = true
			}
		}
		body = append(body, p.head(blk.ID, live[b]))
		for _, x := range live[b] {
			vars[x] = true
		}
		for k, ins := range blk.Insts {
			at := Claim{b, k}
			if at == c {
				bad := append(append([]string{}, body...), "(not "+p.inRange(ins, false)+")")
				p.rule(&out, bad, sortedParts(vars), "false")
			}
			if p.access[at] {
				body = append(body, p.inRange(ins, true))
				for _, x := range []part{p.v(ins.Args[1]), p.l(ins.Args[0])} {
					vars[x] = true
				}
			}
			if ins.Result < 0 || ins.Kind == sPhi {
				continue
			}
			for _, kind := range []string{"l", "lo", "hi", "v"} {
				x := part{kind, ins.Result}
				if _, ok := p.literal(x); !ok && p.needed[x] {
					vars[x] = true
					body = append(body, p.typed(x)...)
					body = append(body, p.define(x, ins)...)
				}
			}
			body = append(body, p.known(ins.Result)...)
		}
		for _, e := range p.edges(b) {
			to := p.at[e.to]
			if !reach[to] {
				continue
			}
			body := append(append([]string{}, body...), e.when...)
			next := p.nextNames(to)
			body = append(body, p.phis(blk.ID, to, next)...)
			all := map[part]bool{}
			for x := range vars {
				all[x] = true
			}
			for _, x := range live[to] {
				all[x] = true
			}
			var fresh []part
			for _, x := range live[to] {
				if next(x) != x {
					fresh = append(fresh, x)
					all[next(x)] = true
				}
			}
			p.rule(&out, body, sortedParts(all), renamed(p.head(e.to, live[to]), fresh))
		}
	}
	out.WriteString("(check-sat)\n")
	return out.String()
}

// literal gives the text of the part `x` when it is a constant. The clauses
// have the text in the place of its name.
func (p *prover) literal(x part) (string, bool) {
	switch d := p.defs[x.value]; {
	case x.kind == "v" && (d.Kind == sConstInt || d.Kind == sConstI64):
		n, ok := p.constant(x.value)
		return number(strconv.FormatInt(n, 10)), ok
	case x.kind == "l" && d.Kind == semArrayNew:
		return strconv.Itoa(len(d.Args)), true
	case x.kind == "l" && d.Kind == semBytesNew:
		return strconv.Itoa(d.Imm), true
	}
	return "", false
}

func (p *prover) rule(out *strings.Builder, body []string, vars []part, head string) {
	texts := map[string]string{}
	vars = slices.DeleteFunc(vars, func(x part) bool {
		text, ok := p.literal(x)
		if ok {
			texts[x.name()] = text
		}
		return ok
	})
	body = slices.Clone(body)
	for i := range body {
		body[i] = names.ReplaceAllStringFunc(body[i], func(name string) string {
			if text, ok := texts[name]; ok {
				return text
			}
			return name
		})
	}
	b := "true"
	if len(body) > 0 {
		b = "(and " + strings.Join(body, " ") + ")"
	}
	if len(vars) == 0 {
		fmt.Fprintf(out, "(assert (=> %s %s))\n", b, head)
		return
	}
	names := make([]string, len(vars))
	for i, x := range vars {
		names[i] = "(" + x.name() + " " + p.sort(x) + ")"
	}
	fmt.Fprintf(out, "(assert (forall (%s) (=> %s %s)))\n", strings.Join(names, " "), b, head)
}

func (p *prover) head(id int, live []part) string {
	if len(live) == 0 {
		return fmt.Sprintf("B%d", id)
	}
	names := make([]string, len(live))
	for i, x := range live {
		names[i] = x.name()
	}
	return fmt.Sprintf("(B%d %s)", id, strings.Join(names, " "))
}

func (p *prover) sort(x part) string {
	if strings.TrimPrefix(x.kind, nextMark) == "v" && p.types[x.value] == "b" {
		return "Bool"
	}
	return "Int"
}

type edge struct {
	to   int
	when []string
}

func (p *prover) edges(b int) []edge {
	t := p.f.Blocks[b].Term
	switch t.Kind {
	case "br":
		return []edge{{to: t.Target}}
	case "brif":
		if !p.branch[b] {
			return []edge{{to: t.Then}, {to: t.Else}}
		}
		x := p.v(t.Cond).name()
		return []edge{{t.Then, []string{x}}, {t.Else, []string{"(not " + x + ")"}}}
	case "switch":
		var out []edge
		for _, to := range append(append([]int{}, t.Targets...), t.Else) {
			if _, ok := p.at[to]; ok {
				out = append(out, edge{to: to})
			}
		}
		return out
	}
	return nil
}

// nextMark is in the name of a phi that a block gives a value on the way into
// it. The value that the phi had before keeps its name, because a phi of the
// block can read it.
const nextMark = "n"

func (p *prover) nextNames(to int) func(part) part {
	phis := map[int]bool{}
	for _, ins := range p.f.Blocks[to].Insts {
		if ins.Kind == sPhi {
			phis[ins.Result] = true
		}
	}
	return func(x part) part {
		if phis[x.value] {
			return part{nextMark + x.kind, x.value}
		}
		return x
	}
}

var names = regexp.MustCompile(`[a-z]+[0-9]+`)

// renamed gives `s` with the next name of each part of `fresh`.
func renamed(s string, fresh []part) string {
	is := map[string]bool{}
	for _, x := range fresh {
		is[x.name()] = true
	}
	return names.ReplaceAllStringFunc(s, func(name string) string {
		if is[name] {
			return nextMark + name
		}
		return name
	})
}

// phis gives the values that the phis of the block at `to` take from the
// block `from`.
func (p *prover) phis(from, to int, next func(part) part) []string {
	blk := p.f.Blocks[to]
	var fresh []part
	for x := range p.needed {
		if next(x) != x {
			fresh = append(fresh, x)
		}
	}
	var out []string
	for _, ins := range blk.Insts {
		if ins.Kind != sPhi {
			continue
		}
		for _, kind := range []string{"v", "l", "lo", "hi"} {
			x := part{kind, ins.Result}
			if !p.needed[x] {
				continue
			}
			var from1 []string
			for k, pred := range blk.Preds {
				if pred == from && k < len(ins.Args) && p.needed[part{kind, ins.Args[k]}] {
					from1 = append(from1, "(= "+next(x).name()+" "+part{kind, ins.Args[k]}.name()+")")
				}
			}
			for _, of := range append(p.typed(x), p.known(ins.Result)...) {
				out = append(out, renamed(of, fresh))
			}
			if len(from1) == 1 {
				out = append(out, from1[0])
			}
		}
	}
	return out
}

// liveness gives the needed parts that each block reads and does not define,
// or that a block after it does. The phis of a block are live into it.
func (p *prover) liveness(reach map[int]bool) [][]part {
	in := make([]map[part]bool, len(p.f.Blocks))
	for b := range in {
		in[b] = map[part]bool{}
	}
	for changed := true; changed; {
		changed = false
		for b := len(p.f.Blocks) - 1; b >= 0; b-- {
			if !reach[b] {
				continue
			}
			blk := p.f.Blocks[b]
			live := map[part]bool{}
			add := func(x part) {
				if p.needed[x] {
					live[x] = true
				}
			}
			for _, e := range p.edges(b) {
				if !reach[p.at[e.to]] {
					continue
				}
				to := p.f.Blocks[p.at[e.to]]
				phis := map[int]bool{}
				for _, ins := range to.Insts {
					if ins.Kind != sPhi {
						continue
					}
					phis[ins.Result] = true
					for k, pred := range to.Preds {
						if pred == blk.ID && k < len(ins.Args) {
							for _, kind := range []string{"v", "l", "lo", "hi"} {
								if p.needed[part{kind, ins.Result}] {
									add(part{kind, ins.Args[k]})
								}
							}
						}
					}
				}
				for x := range in[p.at[e.to]] {
					if !phis[x.value] {
						live[x] = true
					}
				}
			}
			if p.branch[b] {
				add(p.v(blk.Term.Cond))
			}
			for k := len(blk.Insts) - 1; k >= 0; k-- {
				ins := blk.Insts[k]
				if ins.Kind != sPhi && ins.Result >= 0 {
					for _, kind := range []string{"v", "l", "lo", "hi"} {
						x := part{kind, ins.Result}
						delete(live, x)
						if p.needed[x] {
							for _, y := range p.reads(x) {
								add(y)
							}
						}
					}
				}
				if isAccess(ins) && (p.access[Claim{b, k}] || ins.Claim) {
					add(p.v(ins.Args[1]))
					add(p.l(ins.Args[0]))
				}
			}
			for _, ins := range blk.Insts {
				if ins.Kind == sPhi {
					for _, kind := range []string{"v", "l", "lo", "hi"} {
						add(part{kind, ins.Result})
					}
				}
			}
			for x := range live {
				if !in[b][x] {
					in[b][x] = true
					changed = true
				}
			}
		}
	}
	out := make([][]part, len(in))
	for b := range in {
		out[b] = slices.DeleteFunc(sortedParts(in[b]), func(x part) bool {
			_, ok := p.literal(x)
			return ok
		})
	}
	return out
}

func sortedParts(m map[part]bool) []part {
	out := make([]part, 0, len(m))
	for x := range m {
		out = append(out, x)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].value < out[j].value || out[i].value == out[j].value && out[i].kind < out[j].kind
	})
	return out
}

// inRange is the test that the check of `ins` makes. A claim of `below` keeps
// the test of the sign, so with `whole` it has the two halves.
func (p *prover) inRange(ins Inst, whole bool) string {
	i, n := p.v(ins.Args[1]).name(), p.l(ins.Args[0]).name()
	if ins.Imm == accessBelow && !whole {
		return "(< " + i + " " + n + ")"
	}
	if ins.Imm == accessLanes || ins.Str == "lane_bytes" {
		return "(and (<= 0 " + i + ") (< (+ " + i + " 15) " + n + "))"
	}
	return "(and (<= 0 " + i + ") (< " + i + " " + n + "))"
}

func between(x, lo, hi string) []string {
	return []string{"(<= " + number(lo) + " " + x + ")", "(<= " + x + " " + number(hi) + ")"}
}

func number(s string) string {
	if rest, ok := strings.CutPrefix(s, "-"); ok {
		return "(- " + rest + ")"
	}
	return s
}

// typed gives the range of the type of `x`.
func (p *prover) typed(x part) []string {
	t := p.types[x.value]
	switch x.kind {
	case "l":
		return between(x.name(), "0", "2147483647")
	case "lo", "hi":
		r := ranges[strings.TrimPrefix(t, "a")]
		return between(x.name(), r[0], r[1])
	}
	if t == "b" {
		return nil
	}
	return between(x.name(), ranges[t][0], ranges[t][1])
}

// known gives the facts of the value `v` that come from other functions.
func (p *prover) known(v int) []string {
	var out []string
	var tops []string
	for _, f := range p.facts[v] {
		n := number(strconv.FormatInt(f.Arg, 10))
		x, l := p.v(v), p.l(v)
		switch {
		case f.Kind == "sure" && p.needed[x]:
			out = append(out, "(<= 0 "+x.name()+")")
		case f.Kind == "max" && p.needed[x]:
			out = append(out, "(<= "+x.name()+" "+n+")")
		case f.Kind == "under" && p.needed[x]:
			out = append(out, "(< "+x.name()+" "+p.l(int(f.Arg)).name()+")")
		case f.Kind == "len" && p.needed[l]:
			out = append(out, "(<= "+n+" "+l.name()+")")
		case f.Kind == "count" && p.needed[l]:
			out = append(out, "(= "+l.name()+" "+p.v(int(f.Arg)).name()+")")
		case f.Kind == "like" && p.needed[l]:
			out = append(out, "(= "+l.name()+" "+p.l(int(f.Arg)).name()+")")
		case f.Kind == "elems" && p.needed[part{"hi", v}]:
			tops = append(tops, n)
		case f.Kind == "elemsof" && p.needed[part{"hi", v}]:
			tops = append(tops, p.v(int(f.Arg)).name())
		}
	}
	if len(tops) > 0 {
		hi := part{"hi", v}.name()
		var any []string
		for _, t := range tops {
			any = append(any, "(<= "+hi+" "+t+")")
		}
		out = append(out, "(or "+strings.Join(any, " ")+")")
		if p.needed[part{"lo", v}] {
			out = append(out, "(<= 0 "+part{"lo", v}.name()+")")
		}
	}
	return out
}

// define gives what the instruction `d` says of the part `x` of its result.
func (p *prover) define(x part, d Inst) []string {
	r := x.name()
	eq := func(e string) []string { return []string{"(= " + r + " " + e + ")"} }
	arg := func(k int, kind string) (string, bool) {
		if k >= len(d.Args) {
			return "", false
		}
		y := part{kind, d.Args[k]}
		return y.name(), p.needed[y]
	}
	if to, ok := p.same[x.value]; ok && p.needed[part{x.kind, to}] {
		return eq(part{x.kind, to}.name())
	}
	switch {
	case x.kind == "l" && d.Kind == semArrayNew:
		return eq(strconv.Itoa(len(d.Args)))
	case x.kind == "l" && d.Kind == semBytesNew:
		return eq(strconv.Itoa(d.Imm))
	case x.kind == "l" && allocates(d):
		if a, ok := arg(0, "v"); ok {
			// The program aborts when the count is below 0.
			return append(eq(a), "(<= 0 "+a+")")
		}
	case x.kind == "l" && sameLength(d):
		if a, ok := arg(0, "l"); ok {
			return eq(a)
		}
	case x.kind == "l" && d.Kind == semAppend:
		if a, ok := arg(0, "l"); ok {
			return eq("(+ " + a + " 1)")
		}
	case (x.kind == "lo" || x.kind == "hi") && (d.Kind == semArrayNew || d.Kind == semWith || d.Kind == semAppend):
		// A bound of the elements that the array had, and of each new one.
		rel := map[string]string{"lo": "<=", "hi": ">="}[x.kind]
		var out []string
		for k, a := range d.Args {
			kind := "v"
			if d.Kind != semArrayNew && k == 0 {
				kind = x.kind
			} else if d.Kind == semWith && k == 1 {
				continue
			}
			if y := (part{kind, a}); p.needed[y] {
				out = append(out, "("+rel+" "+r+" "+y.name()+")")
			} else {
				return p.widest(x)
			}
		}
		if len(d.Args) == 0 || len(out) == 0 {
			return p.tightest(x)
		}
		// The bound is one of them, so it is not wider than it must be.
		var one []string
		for _, o := range out {
			one = append(one, "(= "+strings.TrimPrefix(strings.TrimPrefix(o, "(<= "), "(>= "))
		}
		return append(out, "(or "+strings.Join(one, " ")+")")
	case (x.kind == "lo" || x.kind == "hi") && sameElements(d):
		if a, ok := arg(0, x.kind); ok {
			return eq(a)
		}
	case x.kind == "lo" || x.kind == "hi":
		return p.widest(x)
	case d.Kind == sConstInt || d.Kind == sConstI64:
		if d.Str != "-" {
			if _, err := strconv.ParseInt(d.Str, 10, 64); err != nil {
				return nil
			}
			return eq(number(d.Str))
		}
		return eq(number(strconv.Itoa(d.Imm)))
	case d.Kind == sConstBool:
		return eq(strconv.FormatBool(d.Imm != 0))
	case d.Kind == semLength:
		if a, ok := arg(0, "l"); ok {
			return eq(a)
		}
	case d.Kind == semArrayGet && d.Imm != accessGroup:
		lo, ok := arg(0, "lo")
		hi, ok2 := arg(0, "hi")
		if ok && ok2 {
			return []string{"(<= " + lo + " " + r + ")", "(<= " + r + " " + hi + ")"}
		}
	case d.Kind == semCall:
		return p.call(r, d)
	case d.Kind == semCast:
		if a, ok := arg(0, "v"); ok && p.types[x.value] != "b" && p.types[d.Args[0]] != "b" {
			return p.cast(r, a, p.types[x.value])
		}
	case d.Kind == sUnary:
		if a, ok := arg(0, "v"); ok && p.types[x.value] == "b" && p.types[d.Args[0]] == "b" {
			return eq("(not " + a + ")")
		}
	case d.Kind == sBinary && len(d.Args) == 2:
		a, ok := arg(0, "v")
		b, ok2 := arg(1, "v")
		if ok && ok2 {
			return p.binary(r, d, a, b)
		}
	}
	return nil
}

// widest is the bound that each element of the type has, for an array that
// the model knows nothing of.
func (p *prover) widest(x part) []string {
	r := ranges[strings.TrimPrefix(p.types[x.value], "a")]
	if x.kind == "lo" {
		return []string{"(= " + x.name() + " " + number(r[0]) + ")"}
	}
	return []string{"(= " + x.name() + " " + number(r[1]) + ")"}
}

// tightest is the bound of an array with no elements.
func (p *prover) tightest(x part) []string {
	r := ranges[strings.TrimPrefix(p.types[x.value], "a")]
	if x.kind == "lo" {
		return []string{"(= " + x.name() + " " + number(r[1]) + ")"}
	}
	return []string{"(= " + x.name() + " " + number(r[0]) + ")"}
}

func (p *prover) call(r string, d Inst) []string {
	switch d.Str {
	case "__clz32", "__ctz32", "__popcount32":
		return between(r, "0", "32")
	case "__clz64", "__ctz64", "__popcount64":
		return between(r, "0", "64")
	case "__scan_set", "__scan_set_bytes":
		return []string{"(<= 0 " + r + ")"}
	}
	return nil
}

// cast is a value of the same number when the type `t` has it. Another value
// wraps, and the model does not tell to what.
func (p *prover) cast(r, a, t string) []string {
	return []string{"(=> (and (<= " + number(ranges[t][0]) + " " + a + ") (<= " + a + " " + number(ranges[t][1]) + ")) (= " + r + " " + a + "))"}
}

func (p *prover) constant(v int) (int64, bool) {
	d := p.defs[v]
	for d.Kind == sCopy && len(d.Args) == 1 {
		d = p.defs[d.Args[0]]
	}
	if d.Kind != sConstInt && d.Kind != sConstI64 {
		return 0, false
	}
	if d.Str == "-" {
		return int64(d.Imm), true
	}
	n, err := strconv.ParseInt(d.Str, 10, 64)
	return n, err == nil
}

var termKinds = map[string]bool{"none": true, "ret": true, "br": true, "brif": true, "unreachable": true, "switch": true}

var comparisons = map[string]string{"<": "(< %s %s)", "<=": "(<= %s %s)", ">": "(> %s %s)", ">=": "(>= %s %s)", "==": "(= %s %s)", "!=": "(not (= %s %s))", "&&": "(and %s %s)", "||": "(or %s %s)"}

// binary gives the meaning of docs/INTEGER-SEMANTICS.md: arithmetic wraps,
// `x / 0` is 0 and `x % 0` is x.
func (p *prover) binary(r string, d Inst, a, b string) []string {
	if form, ok := comparisons[d.Op]; ok {
		if (d.Op[0] == '<' || d.Op[0] == '>') && p.types[d.Args[0]] == "b" {
			return nil
		}
		return []string{"(= " + r + " " + fmt.Sprintf(form, a, b) + ")"}
	}
	t := p.types[d.Result]
	if t == "b" {
		return nil
	}
	c, isConst := p.constant(d.Args[1])
	signs := "(<= 0 " + a + ") (<= 0 " + b + ")"
	switch d.Op {
	case "+", "-":
		return p.wrapped(r, "("+d.Op+" "+a+" "+b+")", t)
	case "*":
		if n, ok := p.constant(d.Args[0]); ok {
			return p.cast(r, fmt.Sprintf("(* %s %s)", number(strconv.FormatInt(n, 10)), b), t)
		}
		if isConst {
			return p.cast(r, fmt.Sprintf("(* %s %s)", number(strconv.FormatInt(c, 10)), a), t)
		}
		return nil
	case "<<":
		if isConst && c >= 0 && c < 31 {
			return p.cast(r, fmt.Sprintf("(* %d %s)", int64(1)<<c, a), t)
		}
		return nil
	case ">>":
		if isConst && c >= 0 && c < 63 && (c < 32 || strings.HasSuffix(t, "64")) {
			return floored(r, a, int64(1)<<c)
		}
		return []string{"(=> (<= 0 " + a + ") (and (<= 0 " + r + ") (<= " + r + " " + a + ")))"}
	case "/":
		if isConst && c > 0 {
			return []string{
				"(=> (<= 0 " + a + ") (and " + strings.Join(floored(r, a, c), " ") + "))",
				"(=> (< " + a + " 0) (and " + strings.Join(floored("(- "+r+")", "(- "+a+")", c), " ") + "))",
			}
		}
		return []string{"(=> (and " + signs + ") (and (<= 0 " + r + ") (<= " + r + " " + a + ")))"}
	case "%":
		if isConst && c > 0 {
			return []string{fmt.Sprintf("(< (- %d) %s %d)", c, r, c),
				"(=> (<= 0 " + a + ") (and (<= 0 " + r + ") (<= " + r + " " + a + ")))",
				fmt.Sprintf("(=> (< (- %d) %s %d) (= %s %s))", c, a, c, r, a)}
		}
		return []string{"(=> (and " + signs + ") (and (<= 0 " + r + ") (<= " + r + " " + a + ") (=> (< 0 " + b + ") (< " + r + " " + b + "))))"}
	case "&":
		if isConst && c >= 0 && c&(c+1) == 0 && c < 1<<62 {
			return []string{fmt.Sprintf("(<= 0 %s %d)", r, c),
				"(=> (<= 0 " + a + ") (<= " + r + " " + a + "))",
				fmt.Sprintf("(=> (<= 0 %s %d) (= %s %s))", a, c, r, a)}
		}
		return []string{
			"(=> (<= 0 " + a + ") (and (<= 0 " + r + ") (<= " + r + " " + a + ")))",
			"(=> (<= 0 " + b + ") (and (<= 0 " + r + ") (<= " + r + " " + b + ")))",
		}
	case "|":
		return []string{
			"(=> (= " + b + " 0) (= " + r + " " + a + "))",
			"(=> (= " + a + " 0) (= " + r + " " + b + "))",
			"(= (< " + r + " 0) (or (< " + a + " 0) (< " + b + " 0)))",
			"(=> (and " + signs + ") (and (<= " + a + " " + r + ") (<= " + b + " " + r + ") (<= " + r + " (+ " + a + " " + b + "))))",
		}
	case "^":
		return []string{"(=> (and " + signs + ") (and (<= 0 " + r + ") (<= " + r + " (+ " + a + " " + b + "))))"}
	}
	return nil
}

// floored says that `r` is the floor of a / c.
func floored(r, a string, c int64) []string {
	return []string{fmt.Sprintf("(<= (* %d %s) %s)", c, r, a), fmt.Sprintf("(< %s (+ (* %d %s) %d))", a, c, r, c)}
}

// wrapped is the sum `e` of two values of the type `t`, which wraps one time
// at most.
func (p *prover) wrapped(r, e, t string) []string {
	bits := 8
	fmt.Sscanf(strings.TrimLeft(t, "iu"), "%d", &bits)
	if t == "char" {
		return nil
	}
	full := map[int]string{8: "256", 16: "65536", 32: "4294967296", 64: "18446744073709551616"}[bits]
	lo, hi := number(ranges[t][0]), ranges[t][1]
	return []string{"(= " + r + " (ite (> " + e + " " + hi + ") (- " + e + " " + full + ") (ite (< " + e + " " + lo + ") (+ " + e + " " + full + ") " + e + ")))"}
}
