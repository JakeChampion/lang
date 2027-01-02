package ssatext

import (
	"fmt"
	"math/bits"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
)

type contentKind uint8

const (
	valueContent contentKind = iota // an SSA value
	fresh                           // what one instruction wrote
	joined                          // two usable contents that met at a label
	later                           // a result of a call after the first
	moved                           // a copy of something that the point cannot read
	constant
	entryReg  // what a register held at the entry
	entrySlot // a word above the return address at the entry
	stackAddr // an address, as an offset from the stack pointer at the entry
)

// content is one fact about what a location holds.
type content struct {
	n    int64
	seg  int32 // the point of a fresh, joined or moved content
	kind contentKind
}

// contents is never changed in place, so two locations can share one.
type contents []content

func (c contents) has(x content) bool { return slices.Contains(c, x) }

func (c contents) with(x ...content) contents {
	out := slices.Clip(slices.Clone(c))
	for _, y := range x {
		if !out.has(y) {
			out = append(out, y)
		}
	}
	return out
}

func (c contents) without(x content) contents {
	if !c.has(x) {
		return c
	}
	out := make(contents, 0, len(c)-1)
	for _, y := range c {
		if y != x {
			out = append(out, y)
		}
	}
	return out
}

func (c contents) meets(d contents) contents {
	if slices.Equal(c, d) {
		return c
	}
	var out contents
	for _, x := range c {
		if d.has(x) {
			out = append(out, x)
		}
	}
	return out
}

func (c contents) stack() (int64, bool) {
	for _, x := range c {
		if x.kind == stackAddr {
			return x.n, true
		}
	}
	return 0, false
}

type cell struct {
	at int64
	c  contents
}

// state is the state of the machine at one line.
type state struct {
	regs  []contents
	cells []cell // in the order of `at`
	block int32  // the block that the walk is in, -1 before the first
	seg   int32  // the line of the last point, -1 before the first
}

func (s *state) clone() *state {
	return &state{slices.Clone(s.regs), slices.Clone(s.cells), s.block, s.seg}
}

func (s *state) cell(at int64) contents {
	i := sort.Search(len(s.cells), func(i int) bool { return s.cells[i].at >= at })
	if i < len(s.cells) && s.cells[i].at == at {
		return s.cells[i].c
	}
	return nil
}

func (s *state) setCell(at int64, c contents) {
	i := sort.Search(len(s.cells), func(i int) bool { return s.cells[i].at >= at })
	if i < len(s.cells) && s.cells[i].at == at {
		s.cells[i].c = c
	} else {
		s.cells = slices.Insert(s.cells, i, cell{at, c})
	}
}

// each replaces the contents of each location.
func (s *state) each(f func(contents) contents) {
	for i, c := range s.regs {
		s.regs[i] = f(c)
	}
	for i := range s.cells {
		s.cells[i].c = f(s.cells[i].c)
	}
}

// Fault is one error that Check found.
type Fault struct {
	Func string
	Line int // the line of the text
	Why  string
}

func (f Fault) String() string { return fmt.Sprintf("%s: line %d: %s", f.Func, f.Line, f.Why) }

// Report is what Check found.
type Report struct {
	Functions int
	Lines     int // the instructions of these functions
	Reached   int // the instructions that the walk reached
	Faults    []Fault
}

// Check walks each function of text that has notes. It reports the first
// fault of each function.
func Check(text string, m *ISA) (Report, error) {
	p, err := parse(text, m)
	if err != nil {
		return Report{}, err
	}
	sums := newSummaries(p)
	walks := make([]*walk, len(p.funcs))
	faults := make([]*Fault, len(p.funcs))
	var wg sync.WaitGroup
	work := make(chan int)
	for range runtime.GOMAXPROCS(0) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			decoded := map[string]*inst{}
			for i := range work {
				w := &walk{p: p, f: p.funcs[i], sums: sums, decoded: decoded}
				faults[i] = w.run(w.f.entry)
				walks[i] = &walk{f: w.f, seen: w.seen}
			}
		}()
	}
	for i := range p.funcs {
		work <- i
	}
	close(work)
	wg.Wait()
	out := Report{Functions: len(p.funcs)}
	for i, w := range walks {
		if faults[i] != nil {
			out.Faults = append(out.Faults, *faults[i])
		}
		for k := w.f.entry; k < w.f.hi; k++ {
			if p.lines[k].kind == instLine {
				out.Lines++
				if w.seen[k-w.f.entry] {
					out.Reached++
				}
			}
		}
	}
	return out, nil
}

// Kept gives, for each label that `want` picks, the registers that hold at the
// return of the routine what they held at the label.
func Kept(text string, m *ISA, want func(label string) bool) (map[string][]string, error) {
	p, err := parse(text, m)
	if err != nil {
		return nil, err
	}
	sums := newSummaries(p)
	out := map[string][]string{}
	for label := range p.labels {
		if !want(label) {
			continue
		}
		sum := sums.find(label)
		if sum.fault != nil {
			return nil, fmt.Errorf("%s: %v", label, *sum.fault)
		}
		kept := []string{}
		for r, name := range m.regs {
			if sum.kept&(1<<r) != 0 {
				kept = append(kept, name)
			}
		}
		out[label] = kept
	}
	return out, nil
}

// summary is what a call to a routine with no notes does.
type summary struct {
	kept    uint64 // the registers that hold at the return what they held at the call
	used    uint64 // the registers that it reads before it writes them
	slots   uint64 // the same for the words above the return address
	returns bool
	fault   *Fault
}

// maxSlots is the number of arguments on the stack that a summary follows.
const maxSlots = 16

type summaries struct {
	mu      sync.Mutex
	p       *program
	known   map[string]*summary
	decoded map[string]*inst
}

func newSummaries(p *program) *summaries {
	return &summaries{p: p, known: map[string]*summary{}, decoded: map[string]*inst{}}
}

// plain says if a label is the entry of a Fern function of the program. Such a
// function keeps the saved registers, and its own walk checks that. A caller
// can know more about a function of the runtime.
func (s *summaries) plain(name string) bool {
	return s.p.byEntry[name] != nil && !strings.HasPrefix(name, "__fn___fern_")
}

// of returns the summary of the routine at a label.
func (s *summaries) of(name string) *summary {
	if s.plain(name) {
		return &summary{kept: s.p.isa.saved, returns: true}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.find(name)
}

func (s *summaries) find(name string) *summary {
	if s.plain(name) {
		return &summary{kept: s.p.isa.saved, returns: true}
	}
	if k := s.known[name]; k != nil {
		return k
	}
	out := &summary{kept: s.p.isa.saved, returns: true}
	s.known[name] = out // for a routine that calls itself
	at, ok := s.p.labels[name]
	if !ok {
		out = &summary{fault: &Fault{Func: name, Why: "no such label"}}
	} else {
		w := &walk{p: s.p, sums: s, decoded: s.decoded, kept: ^uint64(0)}
		fault := w.run(at)
		out = &summary{kept: w.kept, used: w.used &^ (1 << s.p.isa.fp), slots: w.slots, returns: w.returns, fault: fault}
	}
	s.known[name] = out
	return out
}

// walk is the dataflow over one function, or over one routine with no notes
// when f is nil.
type walk struct {
	p       *program
	f       *function
	sums    *summaries
	decoded map[string]*inst
	in      map[int32]*state
	work    []int32
	at      int32
	seen    []bool // the lines that the walk reached, from the entry of f
	plant   *plant
	idle    map[int32]bool // for Plant: the stores of a value that the cell has before the store
	kept    uint64
	used    uint64
	slots   uint64
	returns bool
}

type abort struct{ why string }

func fail(format string, args ...any) { panic(abort{fmt.Sprintf(format, args...)}) }

func (w *walk) name() string {
	if w.f != nil {
		return w.f.name
	}
	return "routine"
}

func (w *walk) run(from int32) (fault *Fault) {
	defer func() {
		if r := recover(); r != nil {
			a, ok := r.(abort)
			if !ok {
				panic(r)
			}
			fault = &Fault{w.name(), int(w.p.lines[w.at].no), a.why}
		}
	}()
	w.in = map[int32]*state{}
	if w.f != nil {
		w.seen = make([]bool, w.f.hi-w.f.entry+1)
	}
	s := &state{regs: make([]contents, len(w.p.isa.regs)), block: -1, seg: -1}
	for i := range s.regs {
		s.regs[i] = contents{{n: int64(i), kind: entryReg}}
	}
	s.regs[w.p.isa.sp] = contents{{kind: stackAddr}}
	if w.f == nil {
		for i := range int64(maxSlots) {
			s.setCell(w.p.isa.pushed+w.p.isa.argSize*i, contents{{n: i, kind: entrySlot}})
		}
	}
	w.in[from] = s
	w.work = []int32{from}
	for len(w.work) > 0 {
		at := w.work[len(w.work)-1]
		w.work = w.work[:len(w.work)-1]
		w.follow(at, w.in[at].clone())
	}
	return nil
}

func (w *walk) follow(at int32, s *state) {
	for first := true; ; first = false {
		if at >= int32(len(w.p.lines)) {
			fail("the text ends in the function")
		}
		w.at = at
		if w.f != nil && at >= w.f.entry && at <= w.f.hi {
			w.seen[at-w.f.entry] = true
		}
		if w.plant != nil && at == w.plant.at {
			s.regs[w.plant.clobber] = contents{{int64(w.f.entry)<<8 | 255, -1, fresh}}
		}
		l := w.p.lines[at]
		switch l.kind {
		case noteLine:
			if w.f != nil {
				w.note(at, l.text, s)
			}
		case labelLine:
			if n := w.probe(at, s); n > 0 {
				at += n
				continue
			}
			if !first {
				w.enter(at, s)
				return
			}
		case endLine:
			fail("control reaches the end of the function")
		case instLine:
			if !w.step(at, l.text, s) {
				return
			}
		}
		at++
	}
}

// probe does the loop that touches each page of a large frame as one step. It
// returns the number of lines of the loop, or 0 when there is none at `at`.
func (w *walk) probe(at int32, s *state) int32 {
	want := w.p.isa.probe
	if len(want) == 0 || int(at)+len(want) >= len(w.p.lines) {
		return 0
	}
	label := w.p.lines[at].text
	for i, text := range want {
		if l := w.p.lines[at+1+int32(i)]; l.kind != instLine || l.text != strings.ReplaceAll(text, "LOOP", label) {
			return 0
		}
	}
	sp, ok := s.regs[w.p.isa.sp].stack()
	for _, x := range s.regs[w.p.isa.probeReg] {
		if ok && x.kind == constant {
			s.regs[w.p.isa.sp] = contents{{n: sp - x.n, kind: stackAddr}}
			s.regs[w.p.isa.probeReg] = nil
			return int32(len(want)) + 1
		}
	}
	return 0
}

func (w *walk) note(at int32, text string, s *state) {
	if strings.HasPrefix(text, "skip") {
		return
	}
	if strings.HasPrefix(text, "func") {
		for _, d := range w.f.params {
			w.set(s, d.home, w.get(s, d.home).with(content{n: int64(d.value)}))
		}
		return
	}
	if id, ok := w.f.starts[at]; ok {
		w.define(s)
		if why := w.edge(s, id); why != "" {
			fail("%s", why)
		}
		s.seg = -1
		return
	}
	if w.f.points[at] != nil {
		w.define(s)
		s.seg = at
	}
	if d, ok := w.f.defs[at]; ok {
		w.begin(s, d, w.f.points[at] == nil)
	}
}

// begin starts the definition of a value: no location holds it. An
// instruction with no text can leave its operand in the home as the result.
func (w *walk) begin(s *state, d noted, silent bool) {
	v := content{n: int64(d.def.value)}
	s.each(func(c contents) contents { return c.without(v) })
	if !silent || !d.def.home.valid {
		return
	}
	c := w.get(s, d.def.home)
	for _, a := range d.args {
		if x := (content{n: int64(a)}); c.has(x) {
			w.spread(s, contents{x}, v)
			return
		}
	}
}

// spread adds v to each location that holds one of from.
func (w *walk) spread(s *state, from contents, v content) {
	s.each(func(c contents) contents {
		for _, x := range from {
			if c.has(x) {
				return c.with(v)
			}
		}
		return c
	})
}

// enter sends the state to a label. A block note after the label takes the
// edge before the states of its predecessors meet.
func (w *walk) enter(at int32, s *state) {
	if w.f != nil {
		k := at
		for w.p.lines[k].kind == labelLine {
			k++
		}
		if _, ok := w.f.starts[k]; ok {
			w.arrive(k, s)
			return
		}
		if w.trap(k) {
			w.follow(k, s)
			return
		}
	}
	w.merge(at, s)
}

// trap says if the lines from at are a call that does not return. A function
// with no frame makes a frame record before the call. The checks of a function
// share such a call, and it has no note, so it is part of the point of each
// jump to it.
func (w *walk) trap(at int32) bool {
	for ; ; at++ {
		l := w.p.lines[at]
		if l.kind != instLine {
			return false
		}
		in, err := w.p.isa.decode(l.text)
		if err != nil {
			return false
		}
		for _, o := range in.ops {
			switch o.kind {
			case callOp:
				if o.target == "" {
					return false
				}
				sum := w.callee(o.target)
				return sum.fault == nil && !sum.returns
			case branchOp, jumpOp, tableOp, retOp, stopOp, exitOp:
				return false
			}
		}
	}
}

// arrive takes the edge to the block that starts at the note k. Control can
// pass a block that has no text on an edge that goes to a later block.
func (w *walk) arrive(k int32, s *state) {
	w.at = k
	w.define(s)
	why := w.edge(s, w.f.starts[k])
	s.seg = -1
	if why == "" {
		w.merge(k+1, s)
		return
	}
	for k++; ; k++ {
		l := w.p.lines[k]
		if l.kind == labelLine {
			w.enter(k, s)
			return
		}
		if _, ok := w.f.starts[k]; ok {
			w.arrive(k, s)
			return
		}
		if l.kind == instLine {
			if name, ok := strings.CutPrefix(l.text, w.p.isa.jump+" "); ok {
				if to, ok := w.p.target(name, k); ok && to > w.f.entry && to <= w.f.hi {
					w.enter(to, s)
					return
				}
			}
			fail("%s", why)
		}
	}
}

func (w *walk) merge(at int32, s *state) {
	old := w.in[at]
	if old == nil {
		w.in[at] = s.clone()
		w.work = append(w.work, at)
		return
	}
	if w.join(old, s, at) {
		w.work = append(w.work, at)
	}
}

func (w *walk) join(old, s *state, at int32) bool {
	changed := false
	if old.seg != s.seg || old.block != s.block {
		fail("two places in the function reach one label")
	}
	meet := func(loc int64, a, b contents) contents {
		n := a.meets(b)
		if !w.usable(s, n) && w.usable(s, a) && w.usable(s, b) {
			n = n.with(content{int64(at)<<16 | loc&0xffff, s.seg, joined})
		}
		if len(n) != len(a) || !slices.Equal(n, a) {
			changed = true
		}
		return n
	}
	for i := range old.regs {
		old.regs[i] = meet(int64(i), old.regs[i], s.regs[i])
	}
	if w.f != nil && !old.regs[w.p.isa.sp].onStack() {
		fail("the stack pointer differs between two paths")
	}
	cells := old.cells[:0:0]
	for _, c := range old.cells {
		if n := meet(c.at+(1<<15), c.c, s.cell(c.at)); len(n) > 0 {
			cells = append(cells, cell{c.at, n})
		}
	}
	old.cells = cells
	return changed
}

func (c contents) onStack() bool { _, ok := c.stack(); return ok }

// usable says if an instruction at the point of s can read c.
func (w *walk) usable(s *state, c contents) bool {
	if w.f == nil || s.seg < 0 {
		return true
	}
	uses := w.f.points[s.seg].uses
	for _, x := range c {
		switch x.kind {
		case valueContent:
			if uses[int32(x.n)] {
				return true
			}
		case fresh, joined:
			if x.seg == s.seg {
				return true
			}
		}
	}
	return false
}

// define gives the results of the current point to the locations that hold
// them.
func (w *walk) define(s *state) {
	if s.seg < 0 {
		return
	}
	pt := w.f.points[s.seg]
	for _, d := range pt.defs {
		c := w.get(s, d.home)
		var made, used contents
		for _, x := range c {
			switch {
			case (x.kind == fresh || x.kind == joined) && x.seg == s.seg:
				made = append(made, x)
			case x.kind == later && len(pt.uses) == 0:
				made = append(made, x)
			case x.kind == valueContent && pt.uses[int32(x.n)]:
				used = append(used, x)
			}
		}
		if made == nil {
			made = used
		}
		if made == nil && c.has(content{seg: s.seg, kind: moved}) {
			fail("the result v%d in %s is %s, which its instruction cannot give", d.value, w.homeName(d.home), w.show(c))
		}
		w.spread(s, made, content{n: int64(d.value)})
	}
}

// edge moves the state to a block: each phi must be in its home. The walk can
// pass blocks that have no text. It returns the reason when it finds no edge.
func (w *walk) edge(s *state, to int32) string {
	from := s.block
	if from < 0 {
		s.block = to
		return ""
	}
	why := w.phis(s, from, to)
	if why == "" {
		return ""
	}
	type step struct {
		s    *state
		at   int32
		seen []int32
	}
	front := []step{{s, from, nil}}
	for len(front) > 0 {
		x := front[len(front)-1]
		front = front[:len(front)-1]
		for _, q := range w.f.succ[x.at] {
			b := w.f.blocks[q]
			if q != to && !b.empty || slices.Contains(x.seen, q) {
				continue
			}
			n := x.s.clone()
			if e := w.phis(n, x.at, q); e != "" {
				if q == to {
					why = e
				}
				continue
			}
			if q == to {
				*s = *n
				return ""
			}
			front = append(front, step{n, q, append(slices.Clone(x.seen), q)})
		}
	}
	return fmt.Sprintf("block %d: %s", to, why)
}

func (w *walk) phis(s *state, from, to int32) string {
	b := w.f.blocks[to]
	why := fmt.Sprintf("no edge from block %d", from)
	for k, q := range b.preds {
		if q != from {
			continue
		}
		why = ""
		for _, ph := range b.phis {
			if c := w.get(s, ph.home); !holds(c, ph.args[k]) {
				why = fmt.Sprintf("v%d in %s needs %s from block %d, and the location holds %s", ph.value, w.p.isa.show(ph.home), ph.args[k], from, w.show(c))
				break
			}
		}
		if why != "" {
			continue
		}
		s.each(func(c contents) contents {
			for _, ph := range b.phis {
				c = c.without(content{n: int64(ph.value)})
			}
			return c
		})
		for _, ph := range b.phis {
			w.set(s, ph.home, w.get(s, ph.home).with(content{n: int64(ph.value)}))
		}
		s.block = to
		return ""
	}
	return why
}

// holds says if c has the operand of a phi: a value, or `kN` for a constant.
func holds(c contents, arg string) bool {
	if k, ok := strings.CutPrefix(arg, "k"); ok {
		n, err := strconv.ParseInt(k, 10, 64)
		return err == nil && c.has(content{n: n, kind: constant})
	}
	v, err := strconv.ParseInt(arg, 10, 32)
	return err == nil && c.has(content{n: v})
}

func (w *walk) show(c contents) string {
	var out []string
	for _, x := range c {
		switch x.kind {
		case valueContent:
			out = append(out, fmt.Sprintf("v%d", x.n))
		case fresh, later:
			out = append(out, fmt.Sprintf("the result of line %d", w.p.lines[x.n>>8].no))
		case joined:
			out = append(out, fmt.Sprintf("a join at line %d", w.p.lines[x.n>>16].no))
		case constant:
			out = append(out, fmt.Sprintf("k%d", x.n))
		case entrySlot:
			out = append(out, fmt.Sprintf("argument %d on the stack", x.n))
		case entryReg:
			out = append(out, w.p.isa.regs[x.n]+" of the caller")
		case stackAddr:
			out = append(out, fmt.Sprintf("stack%+d", x.n))
		}
	}
	if out == nil {
		return "nothing"
	}
	return strings.Join(out, ", ")
}

// slot gives the offset of a place in the frame.
func (w *walk) slot(s *state, p place) (int64, bool) {
	if p.entry {
		return p.disp, true
	}
	base, ok := s.regs[w.p.isa.fp].stack()
	return base + p.disp, ok
}

func (w *walk) get(s *state, p place) contents {
	if p.reg >= 0 {
		return s.regs[p.reg]
	}
	at, ok := w.slot(s, p)
	if !ok {
		return nil
	}
	return s.cell(at)
}

func (w *walk) set(s *state, p place, c contents) {
	if p.reg >= 0 {
		s.regs[p.reg] = c
	} else if at, ok := w.slot(s, p); ok {
		s.setCell(at, c)
	} else {
		fail("%s is not in the frame here", w.p.isa.show(p))
	}
}

// step does one instruction. It returns false when control does not continue
// at the next line.
func (w *walk) step(at int32, text string, s *state) bool {
	in := w.decoded[text]
	if in == nil {
		var err error
		if in, err = w.p.isa.decode(text); err != nil {
			fail("%v", err)
		}
		w.decoded[text] = in
	}
	for i := range in.ops {
		if !w.op(at, text, s, &in.ops[i]) {
			return false
		}
	}
	return true
}

func (w *walk) op(at int32, text string, s *state, o *op) bool {
	switch o.kind {
	case readOp:
		w.read(s, o.from, text)
	case writeOp:
		w.write(s, o.to, contents{w.fresh(s, at, o.index)}, text)
	case copyOp:
		c, ok := w.load(s, o.from, text)
		if o.partial && ok {
			w.need(s, c, w.placeName(s, o.from), text)
		}
		if !ok || o.partial {
			c = c.withFresh(w.fresh(s, at, o.index))
		}
		if o.to.kind == memOperand && o.from.kind == regOperand {
			if _, ok := w.cellOf(s, o.to); !ok {
				w.read(s, o.from, text)
			}
		}
		if w.f == nil && o.to.kind == regOperand && o.to.reg == w.p.isa.sp && !c.onStack() {
			return false // the signal handler moves to another stack and does not return here
		}
		if !w.usable(s, c) && !c.onStack() {
			c = c.with(content{seg: s.seg, kind: moved})
		}
		if cell, ok := w.cellOf(s, o.to); ok && w.idle != nil {
			w.idle[at] = slices.ContainsFunc(s.cell(cell), c.has)
		}
		w.write(s, o.to, c, text)
	case constOp:
		w.write(s, o.to, contents{w.fresh(s, at, o.index), {n: o.n, kind: constant}}, text)
	case insertOp:
		c := contents{w.fresh(s, at, 0)}
		for _, x := range s.regs[o.to.reg] {
			if x.kind == constant {
				n := x.n&^(0xffff<<o.index) | o.n<<o.index
				c = c.with(content{n: n, kind: constant})
			}
		}
		w.read(s, o.to, text)
		w.write(s, o.to, c, text)
	case addressOp:
		c := contents{w.fresh(s, at, o.index)}
		if base, ok := w.stackBase(s, o.from); ok && o.from.index < 0 {
			c = c.with(content{n: base + o.from.disp, kind: stackAddr})
		} else {
			w.address(s, o.from, text)
		}
		if o.to.reg == w.p.isa.sp && w.f != nil && !c.onStack() {
			fail("`%s` loses the stack pointer", text)
		}
		w.write(s, o.to, c, text)
	case alignOp: // the offset is not known, and the release goes through a saved copy
		if n, ok := s.regs[o.to.reg].stack(); ok {
			s.regs[o.to.reg] = contents{{n: n - 16, kind: stackAddr}}
		}
	case swapOp:
		a, b := o.from.reg, o.to.reg
		s.regs[a], s.regs[b] = s.regs[b], s.regs[a]
	case branchOp:
		w.jump(at, o.target, s.clone(), text)
	case jumpOp:
		w.jump(at, o.target, s, text)
		return false
	case tableOp:
		w.table(at, s, o.from, text)
		return false
	case callOp:
		return w.call(at, o, s, text)
	case retOp:
		w.ret(s, text)
		return false
	case stopOp:
		return false
	case exitOp:
		for _, n := range w.p.isa.exits {
			if s.regs[o.from.reg].has(content{n: n, kind: constant}) {
				return false
			}
		}
	case forgetOp:
		s.regs[o.to.reg] = nil
	}
	return true
}

func (w *walk) fresh(s *state, at int32, index int8) content {
	x := content{int64(at)<<8 | int64(index), s.seg, fresh}
	s.each(func(c contents) contents { return c.without(x) })
	return x
}

func (c contents) withFresh(x content) contents {
	var out contents
	for _, y := range c {
		if y.kind != stackAddr {
			out = append(out, y)
		}
	}
	return append(out, x)
}

func (w *walk) stackBase(s *state, o operand) (int64, bool) {
	if o.kind != memOperand || o.base < 0 {
		return 0, false
	}
	return s.regs[o.base].stack()
}

// cellOf gives the offset of a memory operand in the frame. ok is false for
// an address that the walk does not know.
func (w *walk) cellOf(s *state, o operand) (int64, bool) {
	base, ok := w.stackBase(s, o)
	if !ok || o.index >= 0 {
		return 0, false
	}
	return (base + o.disp) &^ 7, true
}

// named says if the operand names a frame slot, and not memory through a
// pointer that the function made.
func (w *walk) named(o operand) bool {
	return o.kind == memOperand && o.base >= 0 && w.p.isa.bases&(1<<o.base) != 0
}

func (w *walk) read(s *state, o operand, text string) {
	if o.kind == regOperand {
		w.need(s, s.regs[o.reg], w.p.isa.regs[o.reg], text)
		return
	}
	if at, ok := w.cellOf(s, o); ok && w.named(o) {
		w.need(s, s.cell(at), w.slotName(s, o), text)
		return
	}
	w.address(s, o, text)
}

func (w *walk) placeName(s *state, o operand) string {
	if o.kind == regOperand {
		return w.p.isa.regs[o.reg]
	}
	return w.slotName(s, o)
}

func (w *walk) homeName(h place) string {
	if h.reg >= 0 {
		return w.p.isa.regs[h.reg]
	}
	return fmt.Sprintf("the slot at %d", h.disp)
}

func (w *walk) slotName(s *state, o operand) string {
	return fmt.Sprintf("%d(%s)", o.disp, w.p.isa.regs[o.base])
}

func (w *walk) need(s *state, c contents, where, text string) {
	if w.f == nil {
		for _, x := range c {
			switch x.kind {
			case entryReg:
				w.used |= 1 << x.n
			case entrySlot:
				w.slots |= 1 << x.n
			}
		}
		return
	}
	if !w.usable(s, c) && !c.onStack() {
		fail("`%s` reads %s, and that holds %s. It can read %s", text, where, w.show(c), w.reads(s))
	}
}

func (w *walk) reads(s *state) string {
	var out []int
	for v := range w.f.points[s.seg].uses {
		out = append(out, int(v))
	}
	sort.Ints(out)
	return fmt.Sprint(out)
}

func (w *walk) address(s *state, o operand, text string) {
	for _, r := range []int8{o.base, o.index} {
		if r >= 0 {
			w.need(s, s.regs[r], w.p.isa.regs[r], text)
		}
	}
}

// load gives the contents of a source. ok is false for memory that is not a
// frame slot.
func (w *walk) load(s *state, o operand, text string) (contents, bool) {
	if o.kind == regOperand {
		return s.regs[o.reg], true
	}
	if at, ok := w.cellOf(s, o); ok && w.named(o) {
		return s.cell(at), true
	}
	w.address(s, o, text)
	return nil, false
}

func (w *walk) write(s *state, o operand, c contents, text string) {
	if o.kind == regOperand {
		if o.reg == w.p.isa.sp && w.f != nil && !c.onStack() {
			fail("`%s` loses the stack pointer", text)
		}
		s.regs[o.reg] = c
		return
	}
	at, ok := w.cellOf(s, o)
	if !ok {
		w.address(s, o, text)
		return
	}
	for k := int64(0); k < max(int64(o.size), 8); k += 8 {
		s.setCell(at+k, c)
	}
}

func (w *walk) jump(at int32, target string, s *state, text string) {
	to, ok := w.p.target(target, at)
	if !ok {
		fail("`%s` has no target", text)
	}
	if w.f == nil {
		if w.p.byEntry[target] != nil {
			w.args(s, target, nil, 0, text)
			w.exit(s, w.p.isa.saved)
			return
		}
		w.enter(to, s)
		return
	}
	if to >= w.f.lo && to <= w.f.hi && to != w.f.entry {
		w.enter(to, s)
		return
	}
	sum := w.sums.of(target)
	if sum.fault != nil {
		fail("%s: %v", target, *sum.fault)
	}
	if sum.returns {
		w.args(s, target, sum, 0, text)
		w.leave(s, text)
	}
}

// args checks the arguments of a call or of a jump to another routine. `home`
// is the size of the return address when the call did not push it yet.
func (w *walk) args(s *state, target string, sum *summary, home int64, text string) {
	sp, _ := s.regs[w.p.isa.sp].stack()
	top := sp + w.p.isa.pushed - home
	callee := w.p.byEntry[target]
	if callee == nil {
		for m := sum.used; m != 0; m &= m - 1 {
			r := bits.TrailingZeros64(m)
			w.need(s, s.regs[r], w.p.isa.regs[r], text)
		}
		for m := sum.slots; m != 0; m &= m - 1 {
			i := bits.TrailingZeros64(m)
			w.need(s, s.cell(top+w.p.isa.argSize*int64(i)), fmt.Sprintf("argument %d on the stack", i), text)
		}
		return
	}
	var pt *point
	if w.f != nil && s.seg >= 0 {
		pt = w.f.points[s.seg]
	}
	same := pt != nil && strings.TrimSuffix(target, ".r") == pt.call && len(pt.args) == len(callee.params)
	for i, d := range callee.params {
		var c contents
		where := ""
		switch {
		case !strings.HasSuffix(target, ".r"):
			// The entry with no suffix takes each argument on the stack.
			c, where = s.cell(top+w.p.isa.argSize*int64(i)), fmt.Sprintf("argument %d on the stack", i)
		case d.home.reg >= 0:
			c, where = s.regs[d.home.reg], w.p.isa.regs[d.home.reg]
		default:
			c, where = s.cell(top-w.p.isa.pushed+d.home.disp), fmt.Sprintf("argument %d on the stack", i)
		}
		if !same {
			w.need(s, c, where, text)
		} else if !w.holdsArg(s, c, pt, pt.args[i]) {
			fail("`%s` needs v%d in %s, and that holds %s", text, pt.args[i], where, w.show(c))
		}
	}
}

// holdsArg says if c can be the argument v: the value, or a result of the same
// text that is no other argument.
func (w *walk) holdsArg(s *state, c contents, pt *point, v int32) bool {
	if c.has(content{n: int64(v)}) {
		return true
	}
	for _, x := range c {
		if x.kind == valueContent && slices.Contains(pt.args, int32(x.n)) {
			return false
		}
	}
	return w.usable(s, c)
}

func (w *walk) call(at int32, o *op, s *state, text string) bool {
	kept := w.p.isa.saved
	if k := w.p.isa.linkReg; k >= 0 {
		s.regs[k] = nil
	}
	if o.target == "" {
		w.read(s, o.from, text)
	} else {
		sum := w.callee(o.target)
		if sum.fault != nil {
			fail("%s: %v", o.target, *sum.fault)
		}
		if !sum.returns {
			return false
		}
		w.args(s, o.target, sum, w.p.isa.pushed, text)
		kept = sum.kept
	}
	if k := w.p.isa.linkReg; k >= 0 {
		kept &^= 1 << k
	}
	for r := range s.regs {
		if kept&(1<<r) == 0 && int8(r) != w.p.isa.sp {
			s.regs[r] = nil
		}
	}
	for i, r := range w.p.isa.results {
		if kept&(1<<r) == 0 {
			x := w.fresh(s, at, int8(i))
			if i > 0 {
				s.regs[r] = contents{x, {x.n, 0, later}}
			} else {
				s.regs[r] = contents{x}
			}
		}
	}
	if sp, ok := s.regs[w.p.isa.sp].stack(); ok {
		for len(s.cells) > 0 && s.cells[0].at < sp {
			s.cells = s.cells[1:]
		}
	}
	return true
}

func (w *walk) callee(name string) *summary {
	if w.f == nil {
		return w.sums.find(name)
	}
	return w.sums.of(name)
}

// table goes to each entry of the jump table that follows an indirect jump.
func (w *walk) table(at int32, s *state, from operand, text string) {
	w.read(s, from, text)
	n := 0
	for k := at + 2; w.p.lines[at+1].kind == labelLine; k++ {
		name, ok := strings.CutPrefix(w.p.lines[k].text, w.p.isa.jump+" ")
		if !ok || w.p.lines[k].kind != instLine {
			break
		}
		w.jump(k, name, s.clone(), w.p.lines[k].text)
		n++
	}
	if n == 0 {
		fail("`%s` has no jump table after it", text)
	}
}

func (w *walk) exit(s *state, kept uint64) {
	w.returns = true
	for r := range s.regs {
		if int8(r) != w.p.isa.sp && !s.regs[r].has(content{n: int64(r), kind: entryReg}) {
			kept &^= 1 << r
		}
	}
	w.kept &= kept
}

func (w *walk) ret(s *state, text string) {
	if w.f == nil {
		if sp, ok := s.regs[w.p.isa.sp].stack(); !ok || sp != 0 {
			fail("the stack pointer is %s at a return", w.show(s.regs[w.p.isa.sp]))
		}
		w.exit(s, ^uint64(0))
		return
	}
	w.leave(s, text)
	if s.seg < 0 {
		return
	}
	if pt := w.f.points[s.seg]; pt.end && len(pt.args) > 0 {
		for _, r := range w.p.isa.returned {
			if w.usable(s, s.regs[r]) {
				return
			}
		}
		fail("the return register holds %s, and the result is v%d", w.show(s.regs[w.p.isa.returned[0]]), pt.args[0])
	}
}

// leave checks that the function gives back the stack and the saved registers.
func (w *walk) leave(s *state, text string) {
	if sp, _ := s.regs[w.p.isa.sp].stack(); sp != 0 {
		fail("`%s` leaves with the stack pointer at %+d", text, sp)
	}
	for m := w.p.isa.restored; m != 0; m &= m - 1 {
		r := bits.TrailingZeros64(m)
		if !s.regs[r].has(content{n: int64(r), kind: entryReg}) {
			fail("`%s` leaves and %s holds %s", text, w.p.isa.regs[r], w.show(s.regs[r]))
		}
	}
}
