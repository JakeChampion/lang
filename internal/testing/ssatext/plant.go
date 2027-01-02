package ssatext

import (
	"fmt"
	"strings"
)

// Kind is a kind of error that Plant puts in correct text.
type Kind int

const (
	// SwapMoves exchanges the targets of two moves of an edge.
	SwapMoves Kind = iota
	// LoseSave removes the store of a register before a call that changes the
	// register, when a load after the call restores it.
	LoseSave
	// Clobber changes the home of an operand before the instruction reads it.
	Clobber
)

// plant is one error. clobber is a register that changes at the line `at`.
type plant struct {
	at      int32
	clobber int8
}

// Planted is the result of Plant.
type Planted struct {
	Count  int
	Missed []string // the errors that the walk did not find
}

// Plant puts errors of one kind in text, one at a time, and walks the function
// of each. It takes every step-th place.
func Plant(text string, m *ISA, kind Kind, step int) (Planted, error) {
	p, err := parse(text, m)
	if err != nil {
		return Planted{}, err
	}
	sums := newSummaries(p)
	decoded := map[string]*inst{}
	out := Planted{}
	places := 0
	try := func(f *function, x *plant, edit map[int32]string, what string) {
		if kind == LoseSave {
			// A register that nothing reads later needs no save.
			w := &walk{p: p, f: f, sums: sums, decoded: decoded, plant: x}
			if x = nil; w.run(f.entry) == nil {
				return
			}
		}
		places++
		if places%step != 0 {
			return
		}
		old := map[int32]string{}
		for k, v := range edit {
			old[k], p.lines[k].text = p.lines[k].text, v
		}
		w := &walk{p: p, f: f, sums: sums, decoded: decoded, plant: x}
		out.Count++
		if w.run(f.entry) == nil {
			out.Missed = append(out.Missed, f.name+": "+what)
		}
		for k, v := range old {
			p.lines[k].text = v
		}
	}
	for _, f := range p.funcs {
		base := &walk{p: p, f: f, sums: sums, decoded: decoded, idle: map[int32]bool{}}
		if kind == LoseSave {
			if x := base.run(f.entry); x != nil {
				return Planted{}, fmt.Errorf("the text has a fault before the change: %v", *x)
			}
		}
		end := false
		home := map[int32]int8{}
		for i := f.entry; i < f.hi; i++ {
			switch p.lines[i].kind {
			case labelLine:
				end = false
			case noteLine:
				end = strings.HasPrefix(p.lines[i].text, "end")
				if kind == Clobber && f.points[i] != nil {
					p.clobbers(f, i, home, try)
				}
			case instLine:
				if kind == SwapMoves && end {
					p.swap(f, i, try)
				}
				if idle, ok := base.idle[i]; kind == LoseSave && ok && !idle {
					p.save(f, i, sums, try)
				}
			}
		}
	}
	return out, nil
}

type tryPlant func(f *function, x *plant, edit map[int32]string, what string)

// move splits a move of a whole register or slot into its parts.
func (p *program) move(i int32) (name, from, to string, ok bool) {
	l := p.lines[i]
	if l.kind != instLine {
		return "", "", "", false
	}
	in, err := p.isa.decode(l.text)
	if err != nil || len(in.ops) != 1 || in.ops[0].kind != copyOp || in.ops[0].partial {
		return "", "", "", false
	}
	name, rest, _ := strings.Cut(l.text, " ")
	o := splitOperands(rest)
	if len(o) != 2 {
		return "", "", "", false
	}
	if p.isa.targetFirst && !strings.HasPrefix(name, "st") {
		return name, o[1], o[0], true
	}
	return name, o[0], o[1], true
}

func (p *program) swap(f *function, i int32, try tryPlant) {
	n1, from1, to1, ok1 := p.move(i)
	n2, from2, to2, ok2 := p.move(i + 1)
	if !ok1 || !ok2 || n1 != n2 || from1 == from2 || to1 == to2 || from1 == to2 || to1 == from2 {
		return
	}
	a, b := p.lines[i].text, p.lines[i+1].text
	edit := map[int32]string{i: strings.Replace(a, to1, to2, 1), i + 1: strings.Replace(b, to2, to1, 1)}
	try(f, nil, edit, fmt.Sprintf("line %d: `%s` and `%s` with the targets exchanged", p.lines[i].no, a, b))
}

func (p *program) save(f *function, i int32, sums *summaries, try tryPlant) {
	_, reg, slot, ok := p.move(i)
	if !ok {
		return
	}
	r, isReg := p.isa.place(reg)
	if !isReg || r.reg < 0 || !strings.ContainsAny(slot, "([") {
		return
	}
	call := i + 1
	for ; p.lines[call].kind == instLine; call++ {
		if in, err := p.isa.decode(p.lines[call].text); err == nil && len(in.ops) == 1 && in.ops[0].kind == callOp {
			target := in.ops[0].target
			if target == "" {
				return
			}
			if s := sums.of(target); !s.returns || s.kept&(1<<r.reg) != 0 {
				return
			}
			break
		}
	}
	for k := call + 1; p.lines[k].kind == instLine; k++ {
		if _, from, to, ok := p.move(k); ok && from == slot && to == reg {
			try(f, &plant{at: k + 1, clobber: r.reg}, map[int32]string{i: "nop"}, fmt.Sprintf("line %d: no `%s`", p.lines[i].no, p.lines[i].text))
			return
		}
	}
}

// clobbers changes the register of each operand of the point at line i. home
// has the register of each value that the block defined before.
func (p *program) clobbers(f *function, i int32, home map[int32]int8, try tryPlant) {
	pt := f.points[i]
	for _, v := range pt.args {
		if r, ok := home[v]; ok && !pt.end {
			try(f, &plant{at: i, clobber: r}, nil, fmt.Sprintf("line %d: %s changes before `%s`", p.lines[i].no, p.isa.regs[r], p.lines[i].text))
		}
	}
	for _, d := range pt.defs {
		for v, r := range home {
			if r == d.home.reg {
				delete(home, v)
			}
		}
		if d.home.reg >= 0 {
			home[d.value] = d.home.reg
		}
	}
}
