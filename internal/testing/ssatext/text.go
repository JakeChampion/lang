// Package ssatext checks the assembly text of the SSA emitters against the SSA
// instructions that the text comes from.
//
// The compiler puts a note before the text of each SSA instruction when
// FERN_DEBUG_SSA_NOTES is set (compiler/ssanotes.fern). Check walks the text of
// each function and keeps the values that each register and each frame slot
// holds. An instruction that reads a location must find there an operand of its
// note, or a result of the text of the same note. At the start of a block, the
// home of each phi must hold the operand of the edge.
//
// The walk reads only the text and the notes. It does not use the clobber
// masks or the rules of the allocator.
package ssatext

import (
	"fmt"
	"strconv"
	"strings"
)

type lineKind uint8

const (
	instLine lineKind = iota
	labelLine
	noteLine
	endLine // .cfi_endproc
)

type line struct {
	text string
	no   int32 // the line number in the source
	kind lineKind
}

// program is the text of one module, without comments and directives.
type program struct {
	isa     *ISA
	lines   []line
	labels  map[string]int32
	numbers map[string][]int32 // the positions of each numeric label
	funcs   []*function
	byEntry map[string]*function
}

// place is a location that a note names.
type place struct {
	reg   int8 // -1 for a slot
	entry bool // disp is from the stack pointer at the entry, and not from the frame pointer
	valid bool
	disp  int64
}

type def struct {
	value int32
	home  place
}

// point is the work of one run of notes with one piece of text: the values
// that the text defines and the values that it can read.
type point struct {
	defs []def
	uses map[int32]bool
	args []int32 // the operands in order, for a call
	call string  // the function that the SSA instruction calls
	end  bool
}

type phi struct {
	value int32
	home  place
	args  []string
}

type block struct {
	preds []int32
	phis  []phi
	empty bool // no instruction of the block has text
}

type function struct {
	name   string
	lo, hi int32
	entry  int32
	params []def
	points map[int32]*point
	blocks map[int32]*block
	defs   map[int32]noted // each instruction note that has a result
	starts map[int32]int32 // the block note at a line
	succ   map[int32][]int32
}

func parse(text string, m *ISA) (*program, error) {
	p := &program{isa: m, labels: map[string]int32{}, numbers: map[string][]int32{}, byEntry: map[string]*function{}}
	p.lines = make([]line, 0, strings.Count(text, "\n"))
	no := int32(0)
	for raw := range strings.Lines(text) {
		no++
		s := strings.TrimSpace(raw)
		if note, ok := strings.CutPrefix(s, m.note); ok {
			p.lines = append(p.lines, line{note, no, noteLine})
			continue
		}
		if s == "" || strings.HasPrefix(s, m.comment) {
			continue
		}
		if name, rest, ok := cutLabel(s); ok {
			at := int32(len(p.lines))
			if name[0] >= '0' && name[0] <= '9' {
				p.numbers[name] = append(p.numbers[name], at)
			} else {
				p.labels[name] = at
			}
			p.lines = append(p.lines, line{name, no, labelLine})
			if s = rest; s == "" {
				continue
			}
		}
		if s == ".cfi_endproc" {
			p.lines = append(p.lines, line{s, no, endLine})
		} else if s[0] != '.' {
			p.lines = append(p.lines, line{s, no, instLine})
		}
	}
	return p, p.functions()
}

func cutLabel(s string) (string, string, bool) {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == ':' && i > 0 {
			return s[:i], strings.TrimSpace(s[i+1:]), true
		}
		if c != '_' && c != '.' && c != '$' && (c < '0' || c > '9') && (c < 'A' || c > 'Z') && (c < 'a' || c > 'z') {
			break
		}
	}
	return "", "", false
}

// functions finds each function that has notes and reads the notes.
func (p *program) functions() error {
	entry := int32(-1)
	for i := int32(0); i < int32(len(p.lines)); i++ {
		l := p.lines[i]
		if l.kind == labelLine && strings.HasPrefix(l.text, "__fn_") && !strings.HasSuffix(l.text, ".r") && !strings.HasSuffix(l.text, ".k") {
			entry = i
		}
		if l.kind != noteLine || !strings.HasPrefix(l.text, "func") {
			continue
		}
		if entry < 0 {
			return fmt.Errorf("line %d: a function note comes before each function label", l.no)
		}
		f := &function{name: p.lines[entry].text, lo: entry, points: map[int32]*point{}, defs: map[int32]noted{}, blocks: map[int32]*block{}, starts: map[int32]int32{}, succ: map[int32][]int32{}}
		f.hi = i
		for f.hi < int32(len(p.lines)) && p.lines[f.hi].kind != endLine {
			f.hi++
		}
		at, ok := p.labels[f.name+".r"]
		if !ok || at < f.lo || at > f.hi {
			return fmt.Errorf("line %d: %s has no register entry", l.no, f.name)
		}
		f.entry = at
		if err := p.notes(f, i); err != nil {
			return err
		}
		p.funcs = append(p.funcs, f)
		p.byEntry[f.name], p.byEntry[f.name+".r"] = f, f
		i = f.hi
	}
	return nil
}

// notes reads the notes of f from line `from`. An instruction with no text of
// its own gives its operands to each later reader of its result.
func (p *program) notes(f *function, from int32) error {
	silent := map[int32][]int32{}
	var run []noted
	cur := int32(-1)
	for i := from; i < f.hi; i++ {
		l := p.lines[i]
		if l.kind != noteLine {
			continue
		}
		words := strings.Fields(l.text)
		bad := fmt.Errorf("line %d: bad note %q", l.no, l.text)
		switch words[0] {
		case "func":
			for _, w := range words[1:] {
				d, _, ok := p.def(w)
				if !ok {
					return bad
				}
				f.params = append(f.params, d)
			}
		case "block", "skip":
			if len(words) < 3 {
				return bad
			}
			id, b, ok := p.block(words[1:])
			if !ok {
				return bad
			}
			if f.blocks[id] == nil {
				f.blocks[id] = b
				for _, q := range b.preds {
					f.succ[q] = append(f.succ[q], id)
				}
			}
			cur = id
			if words[0] == "block" {
				f.starts[i] = id
			}
		case "at", "call", "end":
			n, ok := p.noted(words)
			if !ok || f.blocks[cur] == nil {
				return bad
			}
			run = append(run, n)
			if n.def != nil {
				f.defs[i] = n
			}
			next := p.lines[p.pastPool(i+1)]
			if next.kind == noteLine && !strings.HasPrefix(next.text, "block") && !strings.HasPrefix(next.text, "skip") {
				if n.def != nil {
					silent[n.def.value] = n.args
				}
				continue
			}
			f.points[i] = pointOf(run, silent)
			if words[0] != "end" {
				f.blocks[cur].empty = false
			}
			run = nil
		default:
			return bad
		}
	}
	return nil
}

// pastPool returns the line after a jump over a constant pool at i, or i.
func (p *program) pastPool(i int32) int32 {
	if l := p.lines[i]; l.kind == instLine && p.lines[i+1].kind == labelLine && l.text == p.isa.jump+" "+p.lines[i+1].text {
		return i + 2
	}
	return i
}

// noted is one instruction note.
type noted struct {
	def  *def
	args []int32
	call string
	end  bool
}

func pointOf(run []noted, silent map[int32][]int32) *point {
	last := run[len(run)-1]
	out := &point{uses: map[int32]bool{}, call: last.call, end: last.end, args: last.args}
	var work []int32
	for _, n := range run {
		work = append(work, n.args...)
		if n.def == nil {
			continue
		}
		if n.def.home.valid {
			out.defs = append(out.defs, *n.def)
		} else {
			silent[n.def.value] = n.args
		}
	}
	for len(work) > 0 {
		v := work[len(work)-1]
		work = work[:len(work)-1]
		if !out.uses[v] {
			out.uses[v] = true
			work = append(work, silent[v]...)
		}
	}
	return out
}

func (p *program) noted(words []string) (noted, bool) {
	n := noted{end: words[0] == "end"}
	k := 1
	if words[0] == "call" && len(words) > 1 {
		n.call = "__fn_" + words[1]
		k++
	}
	if k < len(words) && words[k] != ":" {
		d, _, ok := p.def(words[k])
		if !ok {
			return n, false
		}
		n.def = &d
		k++
	}
	if k >= len(words) || words[k] != ":" {
		return n, false
	}
	for _, w := range words[k+1:] {
		v, err := strconv.ParseInt(w, 10, 32)
		if err != nil {
			return n, false
		}
		n.args = append(n.args, int32(v))
	}
	return n, true
}

// def reads `v@place`, and returns the text after `=` when there is one.
func (p *program) def(w string) (def, string, bool) {
	value, rest, ok := strings.Cut(w, "@")
	v, err := strconv.ParseInt(value, 10, 32)
	if !ok || err != nil {
		return def{}, "", false
	}
	home, args, _ := strings.Cut(rest, "=")
	d := def{value: int32(v)}
	if home != "-" {
		d.home, ok = p.isa.place(home)
	}
	return d, args, ok
}

func (p *program) block(words []string) (int32, *block, bool) {
	id, err := strconv.ParseInt(words[0], 10, 32)
	if err != nil {
		return 0, nil, false
	}
	b := &block{empty: true}
	if words[1] != "-" {
		for _, w := range strings.Split(words[1], ",") {
			v, err := strconv.ParseInt(w, 10, 32)
			if err != nil {
				return 0, nil, false
			}
			b.preds = append(b.preds, int32(v))
		}
	}
	for _, w := range words[2:] {
		d, args, ok := p.def(w)
		ph := phi{d.value, d.home, strings.Split(args, ",")}
		if !ok || len(ph.args) != len(b.preds) {
			return 0, nil, false
		}
		b.phis = append(b.phis, ph)
	}
	return int32(id), b, true
}

// target finds the line of a label that the instruction at `at` names.
func (p *program) target(name string, at int32) (int32, bool) {
	if n := len(name) - 1; n > 0 && name[0] >= '0' && name[0] <= '9' {
		list := p.numbers[name[:n]]
		found := int32(-1)
		for _, x := range list {
			if name[n] == 'f' && x > at {
				return x, true
			}
			if name[n] == 'b' && x < at {
				found = x
			}
		}
		return found, found >= 0
	}
	x, ok := p.labels[name]
	return x, ok
}
