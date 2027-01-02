package tv

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// A change of the machine SSA is proved value by value. Two values with one
// number, one in each graph, are related by a level: the count of their low
// bits that are equal. Each level starts at 64 and only goes down. A value
// whose instruction or operands changed keeps the largest level that Z3
// proves from the levels of its operands. The change is correct when each
// effect and each terminator then reads equal bits.
//
// The proof is an induction over the steps of an execution, so a phi can take
// the level of a value of a later block.

// Outcome is what the prover says of a change.
type Outcome struct {
	Proved bool
	// Outside is why the model does not cover the change, or "".
	Outside string
	// Detail names what is not proved.
	Detail  string
	Queries int
}

var levels = []int{64, 32, 16, 8}

type place struct{ block, epoch int }

// graph is one side of a change.
type graph struct {
	f       SSAFunc
	name    string
	def     map[int]*SSAInst
	at      map[int]place
	effects [][]*SSAInst
	index   map[int]int
	// order has the blocks that the entry reaches, each one after its
	// dominators, and idom is the immediate dominator of each block, or -1.
	order []int
	idom  []int
	span  map[int]interval
	typed map[int]interval
	// single has the values that are an f32.
	single map[int]bool
	// middle has the result of between for each block.
	middle map[int][]int
	// fixed is whether a load keeps the place that it has in the graph.
	fixed bool
	// acts has the effects that say what can change a location. They are those
	// of the first graph, because the obligations show that the second graph
	// does the same.
	acts *graph
}

// newGraph removes the repeated checks when `once` is set.
func newGraph(f SSAFunc, name string, typed map[int]interval, fixed, once bool) (*graph, string) {
	f = f.checksApart()
	for {
		g, why := builtGraph(f, name, typed, fixed)
		if why != "" || !once || !g.dropRepeats() {
			return g, why
		}
		f = g.f
	}
}

// dropRepeats removes each check of the semantic graph that comes after an
// equal one on each path. The length of a value does not change, so the second
// check has the result of the first.
func (g *graph) dropRepeats() bool {
	first := map[string][]int{}
	dropped := false
	for _, b := range g.order {
		blk := &g.f.Blocks[b]
		blk.Insts = slices.DeleteFunc(blk.Insts, func(d SSAInst) bool {
			if !semanticCheck(&d) {
				return false
			}
			key := d.String()
			if slices.ContainsFunc(first[key], func(c int) bool { return g.dominates(c, b) }) {
				dropped = true
				return true
			}
			first[key] = append(first[key], b)
			return false
		})
	}
	return dropped
}

func builtGraph(f SSAFunc, name string, typed map[int]interval, fixed bool) (*graph, string) {
	g := &graph{f: f, name: name, def: map[int]*SSAInst{}, at: map[int]place{}, index: map[int]int{}, typed: typed, fixed: fixed, middle: map[int][]int{}}
	for bi := range f.Blocks {
		b := &f.Blocks[bi]
		g.index[b.ID] = bi
		var effects []*SSAInst
		for k := range b.Insts {
			ins := &b.Insts[k]
			if ins.Kind == "line" {
				continue
			}
			if ins.Result >= 0 {
				if g.def[ins.Result] != nil {
					return nil, "a value with two definitions"
				}
				g.def[ins.Result] = ins
				g.at[ins.Result] = place{bi, len(effects)}
			}
			if classOf(*ins) == effect {
				effects = append(effects, ins)
			}
		}
		g.effects = append(g.effects, effects)
	}
	g.acts = g
	g.idom = blockDominators(g)
	g.joinCopies()
	g.spans()
	g.singles()
	g.castCopies()
	g.sameValues()
	g.joinCopies()
	return g, ""
}

// sameValues makes a copy of each instruction that repeats one before it on
// each path. A load repeats only a load with no change of its location between
// the two.
func (g *graph) sameValues() {
	type seen struct{ v, block int }
	first := map[string][]seen{}
	for _, b := range g.order {
		for k := range g.f.Blocks[b].Insts {
			d := &g.f.Blocks[b].Insts[k]
			c := classOf(*d)
			if (d.Result < 0 || c == effect || d.Kind == "line" || d.Kind == "phi" || d.Kind == "copy") && !semanticCheck(d) {
				continue
			}
			for i := range d.Args {
				for p := g.def[d.Args[i]]; p != nil && p.Kind == "copy"; p = g.def[d.Args[i]] {
					d.Args[i] = p.Args[0]
				}
			}
			if c == effect {
				continue
			}
			key := d.String() + strconv.FormatBool(d.Counted)
			if c == load {
				key += fmt.Sprint(g.since(g.locationOf(d), g.at[d.Result]))
			}
			at := slices.IndexFunc(first[key], func(s seen) bool { return g.dominates(s.block, b) })
			if at < 0 {
				first[key] = append(first[key], seen{d.Result, b})
				continue
			}
			d.Kind, d.Args = "copy", []int{first[key][at].v}
		}
	}
}

// reached is whether a path from the entry goes to the block.
func (g *graph) reached(block int) bool {
	return g.idom[block] >= 0 || g.f.Blocks[block].ID == g.f.Entry
}

func (g *graph) dominates(a, b int) bool {
	for ; b >= 0; b = g.idom[b] {
		if a == b {
			return true
		}
	}
	return false
}

// castCopies makes a copy of each cast that does not change its operand.
func (g *graph) castCopies() {
	for _, d := range g.def {
		if d.Kind != "unary" || len(d.Args) != 1 {
			continue
		}
		t, ok := markSpans[castMark(d)]
		if s, known := g.span[d.Args[0]]; ok && known && s.within(t) {
			d.Kind = "copy"
		}
	}
}

// joinCopies makes each operand name the value that it copies. A group of phis
// that take one value from outside the group are copies of that value. The
// search starts with no value for each phi. When the operands of a phi
// disagree, the phi is a value of its own, and the search starts again.
func (g *graph) joinCopies() {
	var copies []*SSAInst
	for bi := range g.f.Blocks {
		for k := range g.f.Blocks[bi].Insts {
			if d := &g.f.Blocks[bi].Insts[k]; d.Result >= 0 && (d.Kind == "phi" || d.Kind == "copy") {
				copies = append(copies, d)
			}
		}
	}
	own := map[int]bool{}
	of := map[int]int{}
	for changed := true; changed; {
		changed = false
		for _, d := range copies {
			if own[d.Result] {
				continue
			}
			u, ok := meet(d, of, own, g.def)
			if ok && u == d.Result {
				own[d.Result], changed = true, true
				clear(of)
				break
			}
			if _, seen := of[d.Result]; ok && !seen {
				of[d.Result], changed = u, true
			}
		}
	}
	name := func(v int) int {
		if u, ok := of[v]; ok {
			return u
		}
		return v
	}
	for bi := range g.f.Blocks {
		b := &g.f.Blocks[bi]
		for k := range b.Insts {
			for i, a := range b.Insts[k].Args {
				b.Insts[k].Args[i] = name(a)
			}
		}
		b.Term.Cond, b.Term.Value = name(b.Term.Cond), name(b.Term.Value)
	}
}

// meet is the one value that the operands of `d` copy, or `d` itself. It is
// false when no operand has a value yet.
func meet(d *SSAInst, of map[int]int, own map[int]bool, def map[int]*SSAInst) (int, bool) {
	out, some := 0, false
	for _, a := range d.Args {
		u, ok := of[a]
		if p := def[a]; !ok && (own[a] || p == nil || p.Kind != "phi" && p.Kind != "copy") {
			u, ok = a, true
		}
		if !ok {
			continue
		}
		if some && u != out {
			return d.Result, true
		}
		out, some = u, true
	}
	return out, some
}

type ssaProver struct {
	z       *Solver
	b, a    *graph
	level   map[int]int
	queries int
	// budgets has the count of definitions in each try of a claim.
	budgets []int
	// params has the value of each parameter, by position.
	params map[int]int
	// scalar has the values that are a scalar in a float register.
	scalar map[int]bool
	calls  []selfCall
	// flow is whether the two graphs have different blocks or branches. The
	// proof then goes along the segments, from one shared block to the next.
	flow     bool
	segments []segment
	met      []bool
	facts    map[int][]fact
	// stuck is why the search for the segments stopped, or "".
	stuck string
	// first names the first value whose level went down.
	first string
}

// selfCall is a call of the function itself in the two graphs.
type selfCall struct {
	block int
	b, a  *SSAInst
}

// ProveSSA proves that `c.After` does what `c.Before` does.
func ProveSSA(z *Solver, c SSAChange) (Outcome, error) {
	var err error
	// A path of one graph can go through a block that the other path does not
	// have, so the two graphs then have no common name for an earlier place.
	flow := !sameBlocks(c.Before, c.After)
	b, a, why := c.graphs(flow)
	if why == "" && !flow && sameEffects(b, a) != "" {
		b, a, why = c.graphs(true)
	}
	if why != "" {
		return Outcome{Outside: why}, nil
	}
	if flow {
		after, why := aligned(c.Before, c.After)
		if why != "" {
			return Outcome{Outside: why}, nil
		}
		if a, why = newGraph(after, "a", c.Typed, flow, true); why != "" {
			return Outcome{Outside: why}, nil
		}
	} else if why := sameEffects(b, a); why != "" {
		return Outcome{Outside: why}, nil
	}
	if !flow {
		a.acts = b
	}
	p := &ssaProver{z: z, b: b, a: a, flow: flow, level: map[int]int{}, params: map[int]int{}, scalar: map[int]bool{}}
	b.scalars(p.scalar)
	a.scalars(p.scalar)
	for v, d := range b.def {
		if d.Kind == "param" {
			p.params[int(d.Imm)] = v
		}
	}
	for bi, effects := range b.effects {
		for k, d := range effects {
			// With different blocks, each call must give all bits of its operands.
			if !flow && p.selfCall(d) {
				p.calls = append(p.calls, selfCall{bi, d, a.effects[bi][k]})
			}
		}
	}
	var detail string
	// The small queries find a level that is too low for some values. It is
	// sufficient for most functions, and the large queries are slow.
	tries := [][]int{{2}, {2, 5, 12, 30, 100}}
	if flow {
		// Only a large query has the branches that exclude a path.
		tries = tries[1:]
	}
	for _, p.budgets = range tries {
		p.start()
		if err := p.settle(); err != nil {
			return Outcome{}, err
		}
		p.budgets = []int{2, 5, 12, 30, 100}
		if detail, err = p.obligations(); p.stuck != "" {
			return Outcome{Detail: p.stuck, Queries: p.queries}, err
		}
		if err != nil || detail == "" {
			return Outcome{Proved: detail == "", Queries: p.queries}, err
		}
	}
	return Outcome{Detail: detail + ", first " + p.first, Queries: p.queries}, nil
}

// graphs gives the two graphs, with each check one time when `once` is set.
func (c SSAChange) graphs(once bool) (b, a *graph, why string) {
	flow := !sameBlocks(c.Before, c.After)
	if !flow && once {
		c.After = checksInOrder(c.Before, c.After)
	}
	if b, why = newGraph(c.Before, "b", c.Typed, flow, once); why != "" {
		return nil, nil, why
	}
	a, why = newGraph(c.After, "a", c.Typed, flow, once)
	return b, a, why
}

// start gives each value the highest level.
func (p *ssaProver) start() {
	p.first = ""
	for v, d := range p.b.def {
		if p.a.def[v] != nil || d.Kind == "param" {
			p.level[v] = 64
		}
	}
}

// sameBlocks is whether the two functions have the same blocks and branches.
func sameBlocks(b, a SSAFunc) bool {
	if b.Entry != a.Entry || len(b.Blocks) != len(a.Blocks) {
		return false
	}
	for i := range b.Blocks {
		x, y := b.Blocks[i], a.Blocks[i]
		if x.ID != y.ID || !slices.Equal(x.Preds, y.Preds) || x.Term.Kind != y.Term.Kind || !slices.Equal(x.Term.targets(), y.Term.targets()) {
			return false
		}
	}
	return true
}

// sameEffects is "" when each block has the same effects in the two graphs.
func sameEffects(b, a *graph) string {
	for i := range b.f.Blocks {
		if !sameKeys(b.effects[i], a.effects[i]) {
			return "effects"
		}
	}
	return ""
}

func sameKeys(x, y []*SSAInst) bool {
	return slices.EqualFunc(x, y, func(d, e *SSAInst) bool { return effectKey(d) == effectKey(e) })
}

// effectKey is all of an effect but its operands. A check and a store of an
// element have more than one form.
func effectKey(e *SSAInst) string {
	imm, text := e.Imm, e.Text
	switch e.Kind {
	case "bound", "check":
		return fmt.Sprint("check ", imm)
	case "arr_st", "st_idx", "st_byte":
		return fmt.Sprint("store ", e.Result, " ", storeBits(e))
	case "st_at":
		imm = 0
	case "arr_at":
		text = strconv.Itoa(elementBits(text))
	}
	return fmt.Sprint(e.Kind, " ", e.Op, " ", e.Result, " ", imm, " ", e.Counted, " ", len(e.Args), " ", text)
}

// storeBits is the size of the element that a store writes.
func storeBits(e *SSAInst) int {
	if e.Kind == "st_byte" && e.Text == "" {
		return 8
	}
	return elementBits(e.Text)
}

// elementBits is the size in memory of an element with this mark.
func elementBits(mark string) int {
	switch mark {
	case "u8":
		return 8
	case "u16", "i16":
		return 16
	case "u32", "i32", "f32":
		return 32
	}
	return 64
}

// settle lowers the levels until each one is proved from the others.
func (p *ssaProver) settle() error {
	for changed := true; changed; {
		changed = false
		if p.flow {
			if err := p.explore(); err != nil || p.stuck != "" {
				return err
			}
			if p.facts == nil {
				p.suppose()
			}
			removed, err := p.keep()
			if err != nil {
				return err
			}
			changed = changed || removed
		}
		for bi, blk := range p.b.f.Blocks {
			for k := range blk.Insts {
				v := blk.Insts[k].Result
				if p.level[v] == 0 || blk.Insts[k].Kind == "line" {
					continue
				}
				n, err := p.provedLevel(v, bi)
				if err == nil && blk.Insts[k].Kind == "param" {
					n, err = p.paramLevel(v, int(blk.Insts[k].Imm))
				}
				if err != nil {
					return err
				}
				if n < p.level[v] {
					if p.first == "" {
						p.first = fmt.Sprintf("v%d is equal in %d bits: %s and %s", v, n, p.b.def[v], p.a.def[v])
					}
					p.level[v] = n
					changed = true
				}
			}
		}
	}
	return nil
}

func (p *ssaProver) provedLevel(v, bi int) (int, error) {
	x, y := p.b.def[v], p.a.def[v]
	if y == nil {
		return p.level[v], nil
	}
	if p.flow && (x.Kind == "phi" || y.Kind == "phi") {
		return p.joinLevel(x, y, p.level[v])
	}
	if x.Kind == y.Kind && x.Op == y.Op && x.Imm == y.Imm && x.Counted == y.Counted && x.Text == y.Text && len(x.Args) == len(y.Args) {
		if p.sameArgs(x.Args, y.Args) && (classOf(*x) != load || p.b.since(p.b.locationOf(x), p.b.at[v]) == p.a.since(p.a.locationOf(y), p.a.at[v])) {
			return p.level[v], nil
		}
	}
	if x.Kind == "phi" && y.Kind == "phi" {
		return p.phiLevel(x, y, bi, p.level[v])
	}
	if classOf(*x) == effect && classOf(*y) == effect && x.Kind != "arr_at" && x.Kind != "str_at" {
		// The obligation of the effect says that its operands are equal.
		return p.level[v], nil
	}
	at := scope{b: p.b.at[v].block, a: p.a.at[v].block, reads: []int{v}}
	if !p.flow {
		// What a branch or a check shows must be true at the two places.
		at.after = p.b.meeting(p.b.at[v], p.a.at[v])
		at.b, at.a = at.after.block, at.after.block
	}
	least, err := p.lowHalf(x, y, at, p.level[v])
	if err != nil || least == p.level[v] {
		return least, err
	}
	n, err := p.best(p.level[v], at, func(q *query) (string, string) {
		if indexed(x) {
			// The index of a read that occurs is in range.
			n := q.length(p.b, x.Args[0], x.Kind == "str_at", p.b.at[v])
			q.assert("(bvult " + q.value(p.b, x.Args[1]) + " " + n + ")")
		}
		return q.def(p.b, v), q.def(p.a, v)
	})
	return max(n, least), err
}

// lowHalf is a level that needs no proof of the operation. The low bits of a
// sum, a product and a logic operation come from the same low bits of the
// operands. A cast needs the bits of its type. An operation that the model does
// not define needs all the bits.
func (p *ssaProver) lowHalf(x, y *SSAInst, at scope, most int) (int, error) {
	if x.Kind != y.Kind || x.Op != y.Op || x.Kind != "binary" && x.Kind != "unary" {
		return 0, nil
	}
	whole := x.Imm == y.Imm && x.Text == y.Text && (functions[x.Op] || strings.HasPrefix(x.Op, "div_") || strings.HasPrefix(x.Op, "rem_"))
	need := 64
	if x.Op == "int_cast" && x.Text == y.Text {
		mark := strings.TrimPrefix(x.Text, "int_cast:")
		if _, narrow := markSpans[mark]; narrow {
			whole, need = true, elementBits(mark)
		}
	}
	if arithmetic[x.Op] == "" && !whole {
		return 0, nil
	}
	for i := range x.Args {
		u, v := x.Args[i], y.Args[i]
		n := p.level[u]
		if u != v {
			var err error
			n, err = p.best(most, at, func(q *query) (string, string) { return q.value(p.b, u), q.value(p.a, v) })
			if err != nil {
				return 0, err
			}
		}
		if n == 0 || whole && n < need {
			return 0, nil
		}
		if !whole {
			most = min(most, n)
		}
	}
	return most, nil
}

// paramLevel is the level that the calls of the function itself give to the
// parameter `v`.
func (p *ssaProver) paramLevel(v, i int) (int, error) {
	most := p.level[v]
	for _, c := range p.calls {
		if c.b.Args[i] == c.a.Args[i] {
			most = min(most, p.level[c.b.Args[i]])
			continue
		}
		n, err := p.best(most, scope{b: c.block, a: c.block}, func(q *query) (string, string) {
			return q.value(p.b, c.b.Args[i]), q.value(p.a, c.a.Args[i])
		})
		if err != nil {
			return 0, err
		}
		most = n
	}
	return most, nil
}

func (p *ssaProver) sameArgs(x, y []int) bool {
	for i := range x {
		if x[i] != y[i] || x[i] >= 0 && p.level[x[i]] != 64 {
			return false
		}
	}
	return true
}

func (p *ssaProver) phiLevel(x, y *SSAInst, bi, most int) (int, error) {
	preds := p.b.f.Blocks[bi].Preds
	if len(x.Args) != len(y.Args) || len(x.Args) != len(preds) {
		return 0, nil
	}
	for i := range x.Args {
		from, ok := p.b.index[preds[i]]
		if !ok {
			return 0, nil
		}
		if !p.b.reached(from) {
			continue
		}
		if x.Args[i] == y.Args[i] {
			most = min(most, p.level[x.Args[i]])
			continue
		}
		n, err := p.best(most, scope{b: from, a: from}, func(q *query) (string, string) {
			q.edge(p.b, from, p.b.f.Blocks[bi].ID)
			return q.value(p.b, x.Args[i]), q.value(p.a, y.Args[i])
		})
		if err != nil || n == 0 {
			return 0, err
		}
		most = n
	}
	return most, nil
}

// best is the largest level up to `most` at which the two terms are equal.
func (p *ssaProver) best(most int, at scope, terms func(*query) (string, string)) (int, error) {
	for _, n := range levels {
		if n > most {
			continue
		}
		ok, err := p.holds(at, func(q *query) string {
			x, y := terms(q)
			return equalLow(n, x, y)
		})
		if err != nil || ok {
			return n, err
		}
	}
	return 0, nil
}

// scope is the place of a claim: a block of each graph, or a segment.
type scope struct {
	b, a int
	path *segment
	// after is a place that the execution went through, and reads has the
	// values of the claim. The claim can use the checks before that place.
	after place
	reads []int
}

// holds proves the claim at the end of the scope. The first try reads few
// definitions, because most claims are about one small expression. The other
// tries also know the branches that lead to the block.
func (p *ssaProver) holds(at scope, claim func(*query) string) (bool, error) {
	if !p.b.reached(at.b) {
		return true, nil
	}
	for _, budget := range p.budgets {
		q := &query{p: p, at: at, seen: map[string]bool{}, funs: map[string]bool{}}
		c := claim(q)
		if budget > 2 {
			q.branches(p.b, at.b)
			if p.flow {
				q.branches(p.a, at.a)
			} else {
				q.checked(at.after, at.reads)
			}
		}
		if at.a == at.b {
			for _, f := range p.facts[at.b] {
				q.assert(equalLow(64, q.value(p.b, f.b), q.value(p.a, f.a)))
			}
		}
		if at.path != nil {
			q.follow(at.path)
		}
		q.expand(budget)
		p.queries++
		ok, err := p.z.Holds(q.text(c))
		if err != nil || ok {
			return ok, err
		}
	}
	return false, nil
}

// obligations names the first effect or terminator that is not proved.
func (p *ssaProver) obligations() (string, error) {
	if p.flow {
		if p.stuck != "" {
			return "", nil
		}
		if detail, err := p.joins(); err != nil || detail != "" || p.stuck != "" {
			return detail, err
		}
	}
	for bi := range p.b.f.Blocks {
		if p.flow && !p.met[bi] {
			continue
		}
		for k, x := range p.b.effects[bi] {
			y := p.a.effects[bi][k]
			if x.Kind == y.Kind && x.Imm == y.Imm && p.sameArgs(x.Args, y.Args) {
				continue
			}
			at := scope{b: bi, a: bi, after: place{bi, k}, reads: x.Args}
			ok, err := p.holds(at, func(q *query) string { return q.sameEffect(x, y, place{bi, k}) })
			if err != nil {
				return "", err
			}
			if !ok {
				return fmt.Sprintf("the operands of %s %s v%d in block %d: %v and %v", x.Kind, x.Op, x.Result, p.b.f.Blocks[bi].ID, x.Args, y.Args), nil
			}
		}
		x, y := p.b.f.Blocks[bi].Term, p.a.f.Blocks[bi].Term
		u, v := x.operand(), y.operand()
		if p.flow && (x.Kind != "ret" || y.Kind != "ret") {
			continue
		}
		if u < 0 && v < 0 || u == v && p.level[u] == 64 {
			continue
		}
		if u < 0 || v < 0 {
			return fmt.Sprintf("the terminator of block %d", p.b.f.Blocks[bi].ID), nil
		}
		at := scope{b: bi, a: bi, after: place{bi, len(p.b.effects[bi])}, reads: []int{u}}
		ok, err := p.holds(at, func(q *query) string {
			s, t := q.value(p.b, u), q.value(p.a, v)
			switch x.Kind {
			case "brif":
				return "(= (= " + s + " " + word(0) + ") (= " + t + " " + word(0) + "))"
			case "switch":
				return equalLow(32, s, t)
			}
			return equalLow(64, s, t)
		})
		if err != nil {
			return "", err
		}
		if !ok {
			return fmt.Sprintf("the %s of block %d: v%d and v%d", x.Kind, p.b.f.Blocks[bi].ID, u, v), nil
		}
	}
	return "", nil
}

// query is one claim with all that it reads.
type query struct {
	p     *ssaProver
	at    scope
	lines []string
	seen  map[string]bool
	decls []string
	funs  map[string]bool
	// later has the meanings that the claim can need.
	later []meaning
}

func word(v int64) string        { return fmt.Sprintf("#x%016x", uint64(v)) }
func low(n int, x string) string { return fmt.Sprintf("((_ extract %d 0) %s)", n-1, x) }
func truth(x string) string      { return "(ite " + x + " " + word(1) + " " + word(0) + ")" }
func sign(n int, x string) string {
	return fmt.Sprintf("((_ sign_extend %d) %s)", 64-n, x)
}
func zero(n int, x string) string {
	return fmt.Sprintf("((_ zero_extend %d) %s)", 64-n, x)
}

func equalLow(n int, x, y string) string {
	if n == 64 {
		return "(= " + x + " " + y + ")"
	}
	return "(= " + low(n, x) + " " + low(n, y) + ")"
}

func (q *query) text(claim string) string {
	return strings.Join(q.decls, "\n") + "\n" + strings.Join(q.lines, "\n") + "\n(assert (not " + claim + "))\n"
}

func (q *query) assert(s string) { q.lines = append(q.lines, "(assert "+s+")") }

// value is the symbol of the value `v` of `g`, with its definition.
func (q *query) value(g *graph, v int) string {
	n, both := q.p.level[v]
	pair := q.p.b.def[v] != nil && q.p.a.def[v] != nil
	both = both && (!q.p.flow || q.shared(v))
	name := g.name + strconv.Itoa(v)
	if both && n == 64 {
		name = "c" + strconv.Itoa(v)
	}
	if q.seen[g.name+name] {
		return name
	}
	q.seen[g.name+name] = true
	if !q.seen[name] {
		q.seen[name] = true
		q.decls = append(q.decls, "(declare-const "+name+" (_ BitVec 64))")
	}
	for _, side := range []*graph{q.p.b, q.p.a} {
		s, ok := side.span[v]
		if !ok || s.full() || side != g && name[0] != 'c' {
			continue
		}
		q.assert("(and (bvsle " + word(s.lo) + " " + name + ") (bvsle " + name + " " + word(s.hi) + "))")
	}
	if g.single[v] || name[0] == 'c' && (q.p.b.single[v] || q.p.a.single[v]) {
		q.fact("(= " + name + " " + q.round(name) + ")")
	}
	if both && n < 64 && n > 0 {
		other := q.p.a
		if g == q.p.a {
			other = q.p.b
		}
		q.assert(equalLow(n, name, q.value(other, v)))
	}
	d := g.def[v]
	switch {
	case d == nil || d.Kind == "param" || classOf(*d) == effect && d.Kind != "arr_at" && d.Kind != "str_at":
	case both || q.p.flow && pair:
		q.later = append(q.later, meaning{g, v, name})
		if name[0] == 'c' && q.p.flow {
			// The one symbol has the definition of each graph.
			other := q.p.a
			if g == q.p.a {
				other = q.p.b
			}
			if o := other.def[v]; o.Kind == "copy" || o.Kind == "select" || o.Kind == "phi" {
				q.later = append(q.later, meaning{other, v, name})
			}
		}
	default:
		q.define(meaning{g, v, name})
	}
	return name
}

// meaning is a value whose meaning the query does not have yet.
type meaning struct {
	g    *graph
	v    int
	name string
}

func (q *query) define(w meaning) {
	d := w.g.def[w.v]
	if d.Kind != "phi" {
		q.assert("(= " + w.name + " " + q.def(w.g, w.v) + ")")
		return
	}
	if u, ok := q.came(w.g, w.v); ok {
		q.assert("(= " + w.name + " " + u + ")")
		return
	}
	if len(d.Args) > 0 && d.Args[0] != w.v && !slices.ContainsFunc(d.Args, func(a int) bool { return a != d.Args[0] }) {
		q.assert("(= " + w.name + " " + q.value(w.g, d.Args[0]) + ")")
	}
}

// expand adds the definitions nearest to the claim first.
func (q *query) expand(budget int) {
	for k := 0; k < len(q.later) && k < budget; k++ {
		q.define(q.later[k])
	}
}

// call is an uninterpreted function of 64-bit operands.
func (q *query) call(name string, width int, args ...string) string {
	name = fmt.Sprintf("|%s/%d|", strings.NewReplacer("|", "!", "\\", "!").Replace(name), len(args))
	if !q.funs[name] {
		q.funs[name] = true
		q.decls = append(q.decls, "(declare-fun "+name+" ("+strings.Repeat("(_ BitVec 64) ", len(args))+") (_ BitVec "+strconv.Itoa(width)+"))")
	}
	if len(args) == 0 {
		return name
	}
	return "(" + name + " " + strings.Join(args, " ") + ")"
}

// def is the result of the instruction of `v` as a term of its operands.
func (q *query) def(g *graph, v int) string {
	d := g.def[v]
	arg := func(i int) string {
		if d.Args[i] < 0 {
			return word(0)
		}
		return q.value(g, d.Args[i])
	}
	if s, ok := constant(d); ok {
		if d.Kind == "const_float" {
			q.number(s)
		}
		return word(s)
	}
	if classOf(*d) == load || d.Kind == "arr_at" || d.Kind == "str_at" {
		return q.load(g, d, g.at[v], arg)
	}
	switch d.Kind {
	case "copy":
		return arg(0)
	case "phi":
		return q.value(g, v)
	case "param":
		return q.call(fmt.Sprint("param ", d.Imm), 64)
	case "select":
		return selected(d, arg)
	case "carry":
		in := zero(1, "#b0")
		if len(d.Args) == 3 {
			in = arg(2)
		}
		wide := func(x string) string { return "((_ zero_extend 2) " + x + ")" }
		if d.Imm != 0 {
			return truth("(bvult " + wide(arg(0)) + " (bvadd " + wide(arg(1)) + " " + wide(in) + "))")
		}
		return zero(1, "((_ extract 64 64) (bvadd "+wide(arg(0))+" "+wide(arg(1))+" "+wide(in)+"))")
	case "binary", "unary", "ternary":
		if s := cmp.Or(q.floatOrder(g, d, arg), q.floats(g, d, arg), q.lanes(g, d)); s != "" {
			return s
		}
	}
	switch d.Kind {
	case "binary":
		if s := q.binary(g, d, arg); s != "" {
			return s
		}
	case "unary":
		if s := q.unary(d, arg); s != "" {
			return s
		}
	}
	var args []string
	for i := range d.Args {
		args = append(args, arg(i))
	}
	return q.call(fmt.Sprint(d.Kind, " ", d.Op, " ", d.Imm, " ", d.Counted, " ", d.Text), 64, args...)
}

// constant is the number of an instruction that gives one.
func constant(d *SSAInst) (int64, bool) {
	switch d.Kind {
	case "const_int", "const_bool":
		return d.Imm, d.Text == ""
	case "const_i64":
		n, err := strconv.ParseInt(d.Text, 0, 64)
		if err != nil {
			u, err := strconv.ParseUint(d.Text, 0, 64)
			return int64(u), err == nil
		}
		return n, true
	case "const_float":
		n, err := strconv.ParseInt(d.Text, 10, 64)
		return n, err == nil
	}
	return 0, false
}

// selected gives the operand that the form in `imm` takes (ssa.select_form).
func selected(d *SSAInst, arg func(int) string) string {
	kept, worked := word(0), word(0)
	if d.Imm&8 == 0 {
		kept = arg(1)
	}
	if d.Imm&16 == 0 {
		worked = arg(len(d.Args) - 1)
	}
	switch d.Imm & 3 {
	case 1:
		worked = "(bvadd " + worked + " " + word(1) + ")"
	case 2:
		worked = "(bvnot " + worked + ")"
	case 3:
		worked = "(bvneg " + worked + ")"
	}
	if d.Imm&4 != 0 {
		kept, worked = worked, kept
	}
	return "(ite (= " + arg(0) + " " + word(0) + ") " + worked + " " + kept + ")"
}

var arithmetic = map[string]string{"add": "bvadd", "sub": "bvsub", "mul": "bvmul", "and": "bvand", "or": "bvor", "xor": "bvxor"}

var compares = map[string]string{"eq": "=", "lt_s": "bvslt", "le_s": "bvsle", "gt_s": "bvsgt", "ge_s": "bvsge", "lt_u": "bvult", "le_u": "bvule", "gt_u": "bvugt", "ge_u": "bvuge"}

var shifts = map[string]string{"shl": "bvshl", "shr_s": "bvashr", "shr_u": "bvlshr"}

// binary gives an operation its meaning on the 64 bits of its registers, as
// the emitters do. Only a division and a shift read the width: a division
// extends its result, and a shift takes its count modulo the width.
func (q *query) binary(g *graph, d *SSAInst, arg func(int) string) string {
	if len(d.Args) != 2 {
		return ""
	}
	if f := arithmetic[d.Op]; f != "" {
		return "(" + f + " " + arg(0) + " " + arg(1) + ")"
	}
	if f := compares[d.Op]; f != "" {
		return truth("(" + f + " " + arg(0) + " " + arg(1) + ")")
	}
	if f := shifts[d.Op]; f != "" {
		mask := int64(31)
		if d.Imm == 64 {
			mask = 63
		}
		return "(" + f + " " + arg(0) + " (bvand " + arg(1) + " " + word(mask) + "))"
	}
	switch d.Op {
	case "ne":
		return truth("(distinct " + arg(0) + " " + arg(1) + ")")
	case "and_not":
		return "(bvand " + arg(0) + " (bvnot " + arg(1) + "))"
	case "low_bits":
		return "(bvand " + arg(0) + " (bvnot (bvshl " + word(-1) + " (bvand " + arg(1) + " " + word(63) + "))))"
	case "div_s", "div_u", "rem_s", "rem_u":
		return q.divide(g, d, arg)
	}
	return ""
}

// divide gives a division of two known numbers its result. Each other one is
// an uninterpreted function, because Z3 is slow on a division.
func (q *query) divide(g *graph, d *SSAInst, arg func(int) string) string {
	x, known := g.span[d.Args[0]]
	y, same := g.span[d.Args[1]]
	if known && same && x.lo == x.hi && y.lo == y.hi {
		r, _ := compute(d, x.lo, y.lo)
		return word(r)
	}
	return q.call(d.Op+" "+strconv.FormatInt(d.Imm, 10), 64, arg(0), arg(1))
}

func (q *query) unary(d *SSAInst, arg func(int) string) string {
	if len(d.Args) != 1 {
		return ""
	}
	x := arg(0)
	switch d.Op {
	case "not":
		return truth("(= " + x + " " + word(0) + ")")
	case "u32_wrap":
		return zero(32, low(32, x))
	case "int_wrap", "int_extend":
		if d.Imm == 1 {
			return zero(32, low(32, x))
		}
		return sign(32, low(32, x))
	case "int_cast":
		switch strings.TrimPrefix(d.Text, "int_cast:") {
		case "u8":
			return zero(8, low(8, x))
		case "u16":
			return zero(16, low(16, x))
		case "i16":
			return sign(16, low(16, x))
		case "u32":
			return zero(32, low(32, x))
		case "i32":
			return sign(32, low(32, x))
		}
	case "rotr":
		w := strings.Split(d.Text, ":")
		if len(w) == 3 && w[1] == "64" {
			return "((_ rotate_right " + w[2] + ") " + x + ")"
		}
		if len(w) == 3 {
			return zero(32, "((_ rotate_right "+w[2]+") "+low(32, x)+")")
		}
	case "bitfield":
		return field(d.Imm, x)
	case "bswap", "clz", "ctz", "popcount":
		if strings.HasSuffix(d.Text, ":32") {
			return q.call(fmt.Sprint(d.Op, " ", d.Imm, " ", d.Text), 64, zero(32, low(32, x)))
		}
	case "i32_to_f64", "i64_to_f64", "int_to_f32", "fs_from_int":
		op := d.Op
		if op == "fs_from_int" {
			op = "int_to_f32"
		}
		switch {
		case strings.HasSuffix(d.Text, ":64"):
			op = fmt.Sprint(op, " ", d.Imm)
		case !strings.HasSuffix(d.Text, ":32"):
			return ""
		case d.Imm == 1:
			x = zero(32, low(32, x))
		default:
			x = sign(32, low(32, x))
		}
		r := q.call(op, 64, x)
		q.ordered(r)
		return r
	}
	return ""
}

// field is the bit field of ssa.field_inst.
func field(imm int64, x string) string {
	width, lsb, to := imm&127, imm>>7&127, imm>>14&127
	if width == 0 || lsb+width > 64 || to+width > 64 {
		return ""
	}
	shift := "bvlshr"
	if imm>>21&1 != 0 {
		shift = "bvashr"
	}
	up := fmt.Sprintf("(bvshl %s %s)", x, word(64-width-lsb))
	return fmt.Sprintf("(bvshl (%s %s %s) %s)", shift, up, word(64-width), word(to))
}

// load is a read of memory: a function of its address, its size, and the place
// after the last effect that can change it.
func (q *query) load(g *graph, d *SSAInst, at place, arg func(int) string) string {
	l := g.locationOf(d)
	mark, addr := d.Text, ""
	switch d.Kind {
	case "unary":
		addr, mark = arg(0), map[string]string{"load": "u16", "load_i32": "i32"}[d.Op]
	case "ld_at":
		addr = "(bvadd " + arg(0) + " " + word(d.Imm) + ")"
	case "ld_sum":
		addr = "(bvadd " + arg(0) + " " + arg(1) + " " + word(d.Imm) + ")"
		if mark == "" {
			mark = "u8"
		}
	case "arr_at":
		addr = "(bvadd " + arg(0) + " " + word(8) + " (bvmul " + arg(1) + " " + word(int64(elementBits(mark)/8)) + "))"
	case "str_at":
		// The first word of a string is the address of its bytes.
		start := location{size: 8, known: g.box(d.Args[0], map[int]bool{})}
		addr, mark = "(bvadd "+q.word(g, arg(0), start, at)+" "+arg(1)+")", "u8"
	case "ld_idx":
		addr = "(bvadd " + arg(0) + " (bvmul " + arg(1) + " " + word(8) + "))"
	case "ld_scaled":
		addr = "(bvadd " + arg(0) + " (bvmul " + arg(1) + " " + word(int64(elementBits(mark)/8)) + "))"
	default:
		args := []string{moment(g.since(l, at))}
		for i := range d.Args {
			args = append(args, arg(i))
		}
		return q.call(fmt.Sprint(d.Kind, d.Op, d.Imm, d.Text, d.Counted), 64, args...)
	}
	n := elementBits(mark)
	if n == 64 {
		return q.word(g, addr, l, at)
	}
	r := low(n, q.half(g, addr, l, at))
	if mark == "f32" {
		return q.widen(r)
	}
	if mark[0] == 'i' {
		return sign(n, r)
	}
	return zero(n, r)
}

// passes is whether the index of a check is below the length.
func (q *query) passes(g *graph, d *SSAInst, at place) string {
	if d.Kind == "bound" {
		return "(bvult " + q.value(g, d.Args[0]) + " " + q.value(g, d.Args[1]) + ")"
	}
	return "(bvult " + q.value(g, d.Args[0]) + " " + q.length(g, d.Args[1], d.Imm == 1, at) + ")"
}

// indexed is whether the index of the access is in range. A check is before
// it, or the bounds prover removed that check.
func indexed(d *SSAInst) bool {
	return (d.Kind == "arr_at" || d.Kind == "arr_st" || d.Kind == "str_at") && d.Imm == 1 && len(d.Args) >= 2
}

// word is the 64 bits of memory at `addr`: two halves of 32 bits. A narrow
// load reads its low part.
func (q *query) word(g *graph, addr string, l location, at place) string {
	return "(concat " + q.half(g, "(bvadd "+addr+" "+word(4)+")", l, at) + " " + q.half(g, addr, l, at) + ")"
}

// half is 32 bits of the location `l`. The other graph can read the same
// address as a location of which less is known, so the half is equal to the one
// at each place that such a load gives.
func (q *query) half(g *graph, addr string, l location, at place) string {
	read := func(l location) string { return q.call("half", 32, addr, moment(g.since(l, at))) }
	out := read(l)
	plain := l
	plain.field, plain.length = false, false
	for _, other := range []string{read(plain), read(location{})} {
		if other != out && !q.seen[out+other] {
			q.seen[out+other] = true
			q.assert("(= " + out + " " + other + ")")
		}
	}
	return out
}

// length is the length of the array or the string `v`, from 0 to 2^31 - 1.
func (q *query) length(g *graph, v int, text bool, at place) string {
	from := int64(0)
	if text {
		from = 8
	}
	l := location{off: int(from), size: 8, known: g.box(v, map[int]bool{}), length: true}
	n := q.word(g, "(bvadd "+q.value(g, v)+" "+word(from)+")", l, at)
	q.assert("(bvult " + n + " " + word(math.MaxInt32+1) + ")")
	return n
}

// branches adds what the branches say on each path to `block`.
func (q *query) branches(g *graph, block int) {
	for b := block; b >= 0; b = g.idom[b] {
		if cond, yes, ok := g.entered(b); ok {
			q.branch(g, cond, yes)
		}
	}
}

// edge adds what the branch at the end of `from` says when it goes to `to`.
func (q *query) edge(g *graph, from, to int) {
	t := g.f.Blocks[from].Term
	if t.Kind == "switch" {
		q.chosen(g, t, to)
		return
	}
	if t.Kind != "brif" || t.T == t.F {
		return
	}
	q.branch(g, t.Cond, to == t.T)
}

func (q *query) branch(g *graph, cond int, yes bool) {
	is := "(= " + q.value(g, cond) + " " + word(0) + ")"
	if yes {
		is = "(not " + is + ")"
	}
	q.assert(is)
}

func moment(at place) string { return word(int64(at.block)<<32 | int64(at.epoch)) }

// readBits is the count of the low bits that an effect reads of its operand
// `i`.

// laneIndex is an access to the lanes of an array at an index. No length
// reaches 2^31, so an index from there fails. The mark "@" is an access at an
// address.
func laneIndex(d *SSAInst) bool {
	return (d.Op == "vget" || d.Op == "vset") && len(d.Args) >= 2 && !strings.HasPrefix(d.Text, "@")
}

func (p *ssaProver) readBits(d *SSAInst, i int) int {
	mark := ""
	switch {
	case d.Kind == "rt_call" && i == 1 && strings.HasPrefix(d.Text, "arr_push"):
		mark = d.Text[strings.LastIndex(d.Text, "_")+1:]
	case p.selfCall(d):
		return p.level[p.params[i]]
	}
	return elementBits(mark)
}

// selfCall is whether `d` calls the function that it is in. Such a call reads
// only the bits of an operand that the uses of the parameter read.
func (p *ssaProver) selfCall(d *SSAInst) bool {
	return d.Kind == "call" && d.Text == p.b.f.Name && len(d.Args) == len(p.params)
}

// sameEffect is the claim that two effects of one kind do the same.
func (q *query) sameEffect(x, y *SSAInst, at place) string {
	b, a := q.p.b, q.p.a
	arg := func(g *graph, d *SSAInst, i int) string {
		if d.Args[i] < 0 {
			return word(0)
		}
		return q.value(g, d.Args[i])
	}
	claims := []string{"true"}
	from := 0
	switch x.Kind {
	case "st_at":
		claims = append(claims, "(= (bvadd "+arg(b, x, 0)+" "+word(x.Imm)+") (bvadd "+arg(a, y, 0)+" "+word(y.Imm)+"))")
		if len(x.Args) > 1 {
			claims = append(claims, equalLow(elementBits(x.Text), arg(b, x, 1), arg(a, y, 1)))
		}
		from = len(x.Args)
	case "arr_st", "st_idx", "st_byte":
		n := storeBits(x)
		address := func(g *graph, d *SSAInst) string {
			from := int64(8)
			if d.Kind != "arr_st" {
				from = d.Imm
			}
			return "(bvadd " + arg(g, d, 0) + " (bvmul " + arg(g, d, 1) + " " + word(int64(n/8)) + ") " + word(from) + ")"
		}
		if x.Kind == "arr_st" {
			q.assert("(bvult " + arg(b, x, 1) + " " + q.length(b, x.Args[0], false, at) + ")")
		}
		stored := func(g *graph, d *SSAInst) string {
			if d.Text == "f32" {
				return zero(32, q.narrow(arg(g, d, 2)))
			}
			return arg(g, d, 2)
		}
		return "(and " + equalLow(64, address(b, x), address(a, y)) + " " + equalLow(n, stored(b, x), stored(a, y)) + ")"
	case "bound", "check":
		return "(= " + q.passes(b, x, at) + " " + q.passes(a, y, at) + ")"
	case "arr_at", "str_at":
		if x.Imm == 3 {
			// This form tests only the sign of a 32-bit index.
			return "(= ((_ extract 31 31) " + arg(b, x, 1) + ") ((_ extract 31 31) " + arg(a, y, 1) + "))"
		}
	}
	for i := from; i < len(x.Args); i++ {
		n := q.p.readBits(x, i)
		if n == 0 {
			continue
		}
		same := equalLow(n, arg(b, x, i), arg(a, y, i))
		if i == 1 && laneIndex(x) {
			large := func(s string) string { return "(bvuge " + s + " " + word(math.MaxInt32+1) + ")" }
			same = "(or " + same + " (and " + large(arg(b, x, i)) + " " + large(arg(a, y, i)) + "))"
		}
		claims = append(claims, same)
	}
	return "(and " + strings.Join(claims, " ") + ")"
}

// blockDominators is the immediate dominator of each block, by position, or -1.
func blockDominators(g *graph) []int {
	n := len(g.f.Blocks)
	order := make([]int, 0, n)
	seen := make([]bool, n)
	var visit func(int)
	visit = func(b int) {
		seen[b] = true
		for _, t := range g.f.Blocks[b].Term.targets() {
			if s, ok := g.index[t]; ok && !seen[s] {
				visit(s)
			}
		}
		order = append(order, b)
	}
	entry := g.index[g.f.Entry]
	visit(entry)
	slices.Reverse(order)
	g.order = order
	rank := make([]int, n)
	idom := make([]int, n)
	for i := range idom {
		idom[i] = -1
	}
	for i, b := range order {
		rank[b] = i
	}
	idom[entry] = entry
	for changed := true; changed; {
		changed = false
		for _, b := range order {
			if b == entry {
				continue
			}
			d := -1
			for _, pid := range g.f.Blocks[b].Preds {
				p, ok := g.index[pid]
				if !ok || idom[p] < 0 {
					continue
				}
				if d < 0 {
					d = p
					continue
				}
				for d != p {
					for rank[d] > rank[p] {
						d = idom[d]
					}
					for rank[p] > rank[d] {
						p = idom[p]
					}
				}
			}
			if d != idom[b] {
				idom[b], changed = d, true
			}
		}
	}
	idom[entry] = -1
	return idom
}
