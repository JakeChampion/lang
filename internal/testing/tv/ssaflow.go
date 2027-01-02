package tv

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// A pass that changes the blocks or the branches is proved along segments. The
// two graphs start in one block that they share. Each goes along a path, and
// the two paths end in the next block that they share. Each pair of paths that
// one input can take must have such an end, with equal values, and with no
// effect between the two blocks. The segments then make the two executions
// equal step by step.

// segment is one pair of paths from the block `from`. Each path ends in the
// shared block, or `end` is -1 and each function returns.
type segment struct {
	from, end int
	b, a      []int
	// tests has the branches that the paths take.
	tests []test
}

// test is a value that a branch of one path or of both paths reads.
type test struct {
	cond      int
	yes       bool
	byB, byA  bool
	dominates bool
}

// agreed is whether the two paths take the same branches, so that no query is
// necessary to keep the segment.
func (s *segment) agreed() bool {
	return !slices.ContainsFunc(s.tests, func(t test) bool { return !t.dominates && t.byB != t.byA })
}

// The limits of the search for the segments of one block.
const (
	flowSteps   = 24
	flowPaths   = 64
	flowQueries = 20000
)

// absent marks a block of the first graph that the second one does not have.
const absent = "absent"

// aligned gives `after` the block positions of `before`. A pass that fuses a
// block into the one before it moves its effects, so each fused block becomes
// a block again. To cut a block in two changes nothing that the code does.
func aligned(before, after SSAFunc) (SSAFunc, string) {
	after = after.clone()
	if before.Entry != after.Entry {
		return after, "control flow: the entry"
	}
	for _, b := range before.Blocks {
		if at(after, b.ID) < 0 {
			after = cut(after, b)
		}
	}
	out := after
	out.Blocks = nil
	for _, b := range before.Blocks {
		if i := at(after, b.ID); i >= 0 {
			out.Blocks = append(out.Blocks, after.Blocks[i])
			continue
		}
		out.Blocks = append(out.Blocks, SSABlock{ID: b.ID, Term: SSATerm{Kind: absent}})
	}
	for _, b := range after.Blocks {
		if at(before, b.ID) < 0 {
			return after, "control flow: a new block"
		}
	}
	return out, ""
}

func at(f SSAFunc, id int) int {
	return slices.IndexFunc(f.Blocks, func(b SSABlock) bool { return b.ID == id })
}

// cut makes the block `b` again, when `f` has its effects, loads or phis in a
// different block.
func cut(f SSAFunc, b SSABlock) SSAFunc {
	own := map[int]bool{}
	needed := false
	for _, d := range b.Insts {
		if d.Result >= 0 && d.Kind != "line" {
			own[d.Result] = true
		}
		needed = needed || d.Kind == "phi" || classOf(d) != plain && d.Kind != "line"
	}
	if !needed {
		return f
	}
	for i := range f.Blocks {
		x := &f.Blocks[i]
		k := slices.IndexFunc(x.Insts, func(d SSAInst) bool { return own[d.Result] && d.Kind != "phi" })
		if k < 0 {
			continue
		}
		tail := SSABlock{ID: b.ID, Preds: []int{x.ID}, Insts: slices.Clone(x.Insts[k:]), Term: x.Term}
		x.Insts, x.Term = x.Insts[:k], SSATerm{Kind: "br", Cond: -1, Target: b.ID, Value: -1}
		for _, t := range tail.Term.targets() {
			if s := at(f, t); s >= 0 {
				preds := slices.Clone(f.Blocks[s].Preds)
				for j := range preds {
					if preds[j] == x.ID {
						preds[j] = b.ID
					}
				}
				f.Blocks[s].Preds = preds
			}
		}
		if at(f, b.ID) < 0 {
			f.Blocks = append(f.Blocks, tail)
		}
		return f
	}
	return f
}

func (g *graph) absent(block int) bool { return g.f.Blocks[block].Term.Kind == absent }

// explore finds the segments of each block that the two graphs reach together.
func (p *ssaProver) explore() error {
	entry := p.b.index[p.b.f.Entry]
	p.met = make([]bool, len(p.b.f.Blocks))
	p.met[entry] = true
	p.segments = nil
	for work := []int{entry}; len(work) > 0; work = work[1:] {
		found, err := p.leave(work[0])
		if err != nil || p.stuck != "" {
			return err
		}
		for _, s := range found {
			p.segments = append(p.segments, s)
			if s.end >= 0 && !p.met[s.end] {
				p.met[s.end] = true
				work = append(work, s.end)
			}
		}
	}
	return nil
}

// leave gives the segments that start at the end of the block `from`.
func (p *ssaProver) leave(from int) ([]segment, error) {
	x, y := p.b.f.Blocks[from].Term, p.a.f.Blocks[from].Term
	if x.Kind == "ret" && y.Kind == "ret" {
		return nil, nil
	}
	var out []segment
	if u := x.operand(); x.Kind == y.Kind && slices.Equal(x.targets(), y.targets()) && u == y.operand() && (u < 0 || p.level[u] == 64) {
		for i, t := range p.b.next(from) {
			if !slices.Contains(p.b.next(from)[:i], t) {
				out = append(out, segment{from: from, end: t, b: []int{t}, a: []int{t}})
			}
		}
		return out, nil
	}
	seen := map[string]bool{}
	for work := []segment{{from: from, end: -1, tests: p.known(from)}}; len(work) > 0; {
		s := work[len(work)-1]
		work = work[:len(work)-1]
		if s.end < 0 && len(s.b) > 0 && len(s.a) > 0 && !s.agreed() {
			never, err := p.impossible(from, &s)
			if err != nil {
				return nil, err
			}
			if never {
				continue
			}
		}
		next := p.longer(s)
		if p.stuck != "" {
			return nil, nil
		}
		if next != nil {
			work = append(work, next...)
			if len(work)+len(out) > flowPaths || p.queries > flowQueries {
				p.stuck = "many paths"
				return nil, nil
			}
			continue
		}
		if key := fmt.Sprint(s.end, s.b, s.a); seen[key] {
			continue
		} else {
			seen[key] = true
		}
		never := false
		if s.end >= 0 && !s.agreed() {
			var err error
			if never, err = p.impossible(from, &s); err != nil {
				return nil, err
			}
		}
		if !never {
			out = append(out, s)
		}
	}
	return out, nil
}

// same is whether the two graphs have one value for `v` from before the
// segment.
func (p *ssaProver) same(v, from int) bool {
	return p.level[v] == 64 && p.b.def[v] != nil && p.a.def[v] != nil &&
		p.b.dominates(p.b.at[v].block, from) && p.a.dominates(p.a.at[v].block, from)
}

// known is the tests that lead to the block `from` in the two graphs.
func (p *ssaProver) known(from int) []test {
	var out []test
	for _, g := range []*graph{p.b, p.a} {
		for b := from; b >= 0; b = g.idom[b] {
			if cond, yes, ok := g.entered(b); ok && p.same(cond, from) {
				out = append(out, test{cond: cond, yes: yes, dominates: true})
			}
		}
	}
	return out
}

// impossible is whether no input takes the two paths.
func (p *ssaProver) impossible(from int, s *segment) (bool, error) {
	if p.repeats(s) {
		return false, nil
	}
	return p.holds(scope{b: from, a: from, path: s}, func(*query) string { return "false" })
}

// next is the blocks after `block`, by position.
func (g *graph) next(block int) []int {
	var out []int
	for _, t := range g.f.Blocks[block].Term.targets() {
		out = append(out, g.index[t])
	}
	return out
}

// waits says how much the path of `g` waits for the other path at its last
// block: 0 in a block that the other graph does not have, and 2 at an effect,
// which the other path must reach too.
func waits(g, other *graph, path []int) int {
	switch {
	case len(path) > 0 && len(g.effects[last(0, path)]) > 0:
		return 2
	case len(path) > 0 && other.absent(last(0, path)):
		return 0
	}
	return 1
}

// longer adds one block to one path of `s`, or is nil when the segment is
// complete.
func (p *ssaProver) longer(s segment) []segment {
	if s.end >= 0 {
		return nil
	}
	b, a := p.b.next(last(s.from, s.b)), p.a.next(last(s.from, s.a))
	if len(b) == 0 && len(a) == 0 {
		return nil
	}
	atB, atA := waits(p.b, p.a, s.b), waits(p.a, p.b, s.a)
	first := atB < atA || atB == atA && len(s.b) <= len(s.a)
	if first && len(b) == 0 || !first && len(a) == 0 {
		first = !first
	}
	if atB == 2 && atA == 2 {
		p.stuck = "two paths with different effects"
		return nil
	}
	to := a
	if first {
		to = b
	}
	g, path := p.a, s.a
	if first {
		g, path = p.b, s.b
	}
	term := g.f.Blocks[last(s.from, path)].Term
	seen := -1
	if term.Kind == "brif" && term.T != term.F && p.same(term.Cond, s.from) {
		seen = slices.IndexFunc(s.tests, func(t test) bool { return t.cond == term.Cond })
	}
	var out []segment
	for i, t := range to {
		if slices.Contains(to[:i], t) {
			continue
		}
		yes := i == 0
		if seen >= 0 && s.tests[seen].yes != yes {
			continue
		}
		n := segment{from: s.from, end: -1, b: s.b, a: s.a, tests: s.tests}
		if term.Kind == "brif" && term.T != term.F || term.Kind == "switch" {
			n.tests = slices.Clone(s.tests)
			k := seen
			if k < 0 {
				k = len(n.tests)
				// A value of one graph only never agrees with the other path.
				name := term.Cond
				if term.Kind == "switch" || !p.same(term.Cond, s.from) {
					name = -1
				}
				n.tests = append(n.tests, test{cond: name, yes: yes})
			}
			n.tests[k].byB = n.tests[k].byB || first
			n.tests[k].byA = n.tests[k].byA || !first
		}
		own, other := &n.a, &n.b
		if first {
			own, other = &n.b, &n.a
		}
		if slices.Contains(*own, t) || len(*own) >= flowSteps {
			p.stuck = "a loop on one side"
			return nil
		}
		*own = append(slices.Clone(*own), t)
		if k := slices.Index(*other, t); k >= 0 {
			*other = (*other)[:k+1]
			n.end = t
		}
		out = append(out, n)
	}
	return out
}

func last(from int, path []int) int {
	if len(path) == 0 {
		return from
	}
	return path[len(path)-1]
}

// inside is the blocks of a path that the other graph does not go through.
func (s *segment) inside(path []int) []int {
	if s.end < 0 {
		return path
	}
	return path[:len(path)-1]
}

// repeats is whether a path goes again through a block whose values the start
// of the path has. A claim cannot then tell the old values from the new ones.
func (p *ssaProver) repeats(s *segment) bool {
	again := func(g, other *graph, path []int) bool {
		return slices.ContainsFunc(s.inside(path), func(e int) bool {
			return len(g.f.Blocks[e].Insts) > 0 && (g.dominates(e, s.from) || !other.absent(e) && other.dominates(e, s.from))
		})
	}
	return again(p.b, p.a, s.b) || again(p.a, p.b, s.a)
}

// joins names the first segment of which the paths do not agree, or "".
func (p *ssaProver) joins() (string, error) {
	for bi, met := range p.met {
		if met && !sameKeys(p.b.effects[bi], p.a.effects[bi]) {
			p.stuck = "the effects of a block"
			return "", nil
		}
	}
	for i := range p.segments {
		s := &p.segments[i]
		acts := func(g *graph, path []int) bool {
			return slices.ContainsFunc(s.inside(path), func(e int) bool { return len(g.effects[e]) > 0 })
		}
		if acts(p.b, s.b) || acts(p.a, s.a) {
			p.stuck = "an effect on one path"
			return "", nil
		}
		if p.repeats(s) {
			p.stuck = "a block that one path repeats"
			return "", nil
		}
		if s.end >= 0 {
			continue
		}
		x, y := p.b.f.Blocks[last(s.from, s.b)].Term, p.a.f.Blocks[last(s.from, s.a)].Term
		if x.Kind != "ret" || y.Kind != "ret" {
			return fmt.Sprintf("the end of %v", p.paths(s)), nil
		}
		if x.Value < 0 && y.Value < 0 {
			continue
		}
		if x.Value < 0 || y.Value < 0 {
			return fmt.Sprintf("the results of %v", p.paths(s)), nil
		}
		ok, err := p.holds(scope{b: s.from, a: s.from, path: s}, func(q *query) string {
			return equalLow(64, q.value(p.b, x.Value), q.value(p.a, y.Value))
		})
		if err != nil {
			return "", err
		}
		if !ok {
			return fmt.Sprintf("the results v%d and v%d of %v", x.Value, y.Value, p.paths(s)), nil
		}
	}
	return "", nil
}

// paths is a segment with the numbers of its blocks.
func (p *ssaProver) paths(s *segment) string {
	ids := func(path []int) []int {
		out := []int{p.b.f.Blocks[s.from].ID}
		for _, b := range path {
			out = append(out, p.b.f.Blocks[b].ID)
		}
		return out
	}
	return fmt.Sprint("the paths ", ids(s.b), " and ", ids(s.a))
}

// joinLevel is the level of a value that is a phi in one graph or in both. It
// is proved for each segment that ends in the block of the phi.
func (p *ssaProver) joinLevel(x, y *SSAInst, most int) (int, error) {
	v := x.Result
	c := p.b.at[v].block
	moved := c != p.a.at[v].block
	if moved {
		if y.Kind != "phi" || !p.a.absent(c) {
			return 0, nil
		}
		c = p.a.at[v].block
	}
	for i := range p.segments {
		s := &p.segments[i]
		if s.end != c {
			continue
		}
		if (x.Kind != "phi" || y.Kind != "phi") && (c == s.from || p.b.dominates(c, s.from) || p.a.dominates(c, s.from)) {
			return 0, nil
		}
		i, okB := 0, true
		if !moved {
			i, okB = p.b.operandOn(x, s.from, s.b)
		}
		j, okA := p.a.operandOn(y, s.from, s.a)
		if !okB || !okA {
			return 0, nil
		}
		n, err := p.best(most, scope{b: s.from, a: s.from, path: s}, func(q *query) (string, string) {
			term := func(g *graph, d *SSAInst, k int) string {
				if d.Kind == "phi" {
					return q.value(g, d.Args[k])
				}
				return q.def(g, v)
			}
			if moved {
				return q.value(p.b, v), term(p.a, y, j)
			}
			return term(p.b, x, i), term(p.a, y, j)
		})
		if err != nil || n == 0 {
			return 0, err
		}
		most = n
	}
	return most, nil
}

// operandOn is the operand that a phi takes at the end of a path. It is false
// when the block before it is there two times with two values.
func (g *graph) operandOn(d *SSAInst, from int, path []int) (int, bool) {
	if d.Kind != "phi" {
		return 0, true
	}
	before := g.f.Blocks[last(from, path[:len(path)-1])].ID
	k, found := 0, false
	for i, id := range g.f.Blocks[g.at[d.Result].block].Preds {
		if id != before || i >= len(d.Args) {
			continue
		}
		if found && d.Args[i] != d.Args[k] {
			return 0, false
		}
		k, found = i, true
	}
	return k, found
}

// follow adds what the branches on the two paths say.
func (q *query) follow(s *segment) {
	for _, side := range []struct {
		g    *graph
		path []int
	}{{q.p.b, s.b}, {q.p.a, s.a}} {
		at := s.from
		for _, to := range side.path {
			q.edge(side.g, at, side.g.f.Blocks[to].ID)
			at = to
		}
	}
}

// chosen adds what a switch says when it goes to `to`.
func (q *query) chosen(g *graph, t SSATerm, to int) {
	cond := low(32, q.value(g, t.Cond))
	number := func(n int) string { return fmt.Sprintf("#x%08x", uint32(n)) }
	any := []string{"false"}
	for i, id := range t.Targets {
		if id == to {
			any = append(any, "(= "+cond+" "+number(i)+")")
		}
	}
	if to == t.F {
		any = append(any, "(bvuge "+cond+" "+number(len(t.Targets))+")")
	}
	q.assert("(or " + strings.Join(any, " ") + ")")
}

// came is the operand of a phi in a block that the path of `g` goes through.
func (q *query) came(g *graph, v int) (string, bool) {
	s := q.at.path
	if s == nil {
		return "", false
	}
	path := s.b
	if g == q.p.a {
		path = s.a
	}
	k := slices.Index(path, g.at[v].block)
	if k < 0 || g.dominates(path[k], s.from) {
		return "", false
	}
	i, ok := g.operandOn(g.def[v], s.from, path[:k+1])
	if !ok {
		return "", false
	}
	return q.value(g, g.def[v].Args[i]), true
}

// shared is whether the two graphs have a value for `v` from one step of the
// execution, so that its level holds.
func (q *query) shared(v int) bool {
	return q.has(q.p.b, v, q.at.b) && q.has(q.p.a, v, q.at.a)
}

// has is whether `g` has a value for `v` at the end of the scope, and not one
// that comes from a block that only the path of `g` goes through.
func (q *query) has(g *graph, v, block int) bool {
	if g.def[v] == nil {
		return false
	}
	def := g.at[v].block
	if g.dominates(def, block) {
		return true
	}
	s := q.at.path
	if s == nil {
		return false
	}
	path, other := s.b, q.p.a
	if g == q.p.a {
		path, other = s.a, q.p.b
	}
	if def == s.end {
		return true
	}
	if !slices.Contains(path, def) || !other.absent(def) {
		return false
	}
	for _, a := range g.def[v].Args {
		if a >= 0 && !q.has(g, a, block) {
			return false
		}
	}
	return g.def[v].Kind != "phi"
}

// fact is that the value `b` of the first graph is the value `a` of the second
// one.
type fact struct{ b, a int }

// suppose gives each block the facts that can be true there: a phi that the
// second graph has in a later block, or not at all, is one of its operands.
func (p *ssaProver) suppose() {
	p.facts = map[int][]fact{}
	for v, d := range p.b.def {
		at := p.b.at[v].block
		if y := p.a.def[v]; d.Kind != "phi" || y == nil && p.a.absent(at) || y != nil && (y.Kind != "phi" || p.a.at[v].block == at) {
			continue
		}
		for c, met := range p.met {
			if !met || !p.b.dominates(at, c) {
				continue
			}
			for _, u := range d.Args {
				if p.a.def[u] != nil && p.a.at[u].block != c && p.a.dominates(p.a.at[u].block, c) {
					p.facts[c] = append(p.facts[c], fact{v, u})
				}
			}
		}
	}
	for c := range p.facts {
		slices.SortFunc(p.facts[c], func(x, y fact) int { return cmp.Or(x.b-y.b, x.a-y.a) })
	}
}

// keep removes the facts that a segment does not give to its end. It says
// whether it removed one.
func (p *ssaProver) keep() (bool, error) {
	removed := false
	for i := range p.segments {
		s := &p.segments[i]
		if s.end < 0 {
			continue
		}
		var kept []fact
		for _, f := range p.facts[s.end] {
			if at := p.b.at[f.b].block; at == s.end && p.b.dominates(at, s.from) {
				removed = true
				continue
			}
			ok, err := p.holds(scope{b: s.from, a: s.from, path: s}, func(q *query) string {
				return equalLow(64, q.value(p.b, f.b), q.value(p.a, f.a))
			})
			if err != nil {
				return false, err
			}
			if ok {
				kept = append(kept, f)
			} else {
				removed = true
			}
		}
		p.facts[s.end] = kept
	}
	return removed, nil
}
