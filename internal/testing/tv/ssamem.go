package tv

import "slices"

// A load gives the memory as it is after the last effect that can change the
// location. That effect can be in an earlier block, so a pass can move a load
// to each place that no such effect separates from the old one. The rules for
// what an effect can change are the memory model, and
// docs/TRANSLATION-VALIDATION.md has them in words.

// location is the memory that a load reads: `size` bytes from the offset `off`
// of the box `base`. When `known` is false, each store can change it.
type location struct {
	base, off, size int
	known           bool
	// field is a field of a record or a tuple, and length is the length of an
	// array or a string that an access checks.
	field, length bool
}

// locationOf is the location that the load `d` reads.
func (g *graph) locationOf(d *SSAInst) location {
	if d.Kind != "ld_at" || len(d.Args) != 1 || !g.box(d.Args[0], map[int]bool{}) {
		return location{}
	}
	return location{
		base: d.Args[0], off: int(d.Imm), size: elementBits(d.Text) / 8, known: true,
		field: d.Op == "struct_get" || d.Op == "tuple_get",
	}
}

// checksApart makes each checked access a check and an access without one, and
// each access that only checks (2) a check. A pass can move or share the length
// that the check reads.
func (f SSAFunc) checksApart() SSAFunc {
	f = f.clone()
	for i := range f.Blocks {
		b := &f.Blocks[i]
		insts := make([]SSAInst, 0, len(b.Insts))
		for _, d := range b.Insts {
			if (d.Kind == "arr_at" || d.Kind == "arr_st" || d.Kind == "str_at") && (d.Imm == 0 || d.Imm == 2) && len(d.Args) >= 2 {
				c := SSAInst{Kind: "check", Result: -1, Args: []int{d.Args[1], d.Args[0]}}
				if d.Kind == "str_at" {
					c.Imm = 1
				}
				insts = append(insts, c)
				if d.Imm == 2 {
					continue
				}
				d.Imm = 1
			}
			insts = append(insts, d)
		}
		b.Insts = insts
	}
	return f
}

// box is whether the value is the start of a box. An address that comes from
// arithmetic can be inside one.
func (g *graph) box(v int, seen map[int]bool) bool {
	d := g.def[v]
	if d == nil || seen[v] {
		return true
	}
	seen[v] = true
	switch d.Kind {
	case "binary", "ternary", "unary", "sym_addr", "frame_cell", "frame_area", "carry":
		return false
	case "phi", "copy":
		return !slices.ContainsFunc(d.Args, func(a int) bool { return !g.box(a, seen) })
	case "select":
		return len(d.Args) >= 2 && g.box(d.Args[len(d.Args)-1], seen) && g.box(d.Args[len(d.Args)-2], seen)
	}
	return true
}

// changes is whether the effect can change the location. `old` is whether the
// box of the location is there before the effect.
func (g *graph) changes(e *SSAInst, l location, old bool) bool {
	switch e.Kind {
	case "bound", "check", "arr_at", "str_at", "agg_lit", "lit_eq", "still":
		return false
	case "arr_st":
		// An element starts at the offset 8 of its array.
		return !l.known || !l.field && !l.length && l.off+l.size > 8
	case "st_at":
		if !l.known || len(e.Args) == 0 || !g.box(e.Args[0], map[int]bool{}) {
			return true
		}
		from := int(e.Imm)
		return from < l.off+l.size && l.off < from+elementBits(e.Text)/8
	case "call", "call_ind", "str_call", "rt_call", "flat_op", "arr_box":
		return !l.field || !old
	}
	return true
}

// since is the place after the last effect that can change the location before
// the place `at`. The place is in a block that is on each path to `at`.
func (g *graph) since(l location, at place) place {
	if g.fixed {
		return at
	}
	var from place
	if l.field {
		from = g.at[l.base]
		if d := g.def[l.base]; d != nil && classOf(*d) == effect {
			from.epoch++
		}
	}
	for {
		effects := g.acts.effects[at.block]
		for k := min(at.epoch, len(effects)); k > 0; k-- {
			old := from.block == at.block && from.epoch < k || from.block != at.block && g.dominates(from.block, at.block)
			if g.acts.changes(effects[k-1], l, old) {
				return place{at.block, k}
			}
		}
		up := g.idom[at.block]
		if up < 0 {
			return place{at.block, 0}
		}
		old := g.dominates(from.block, up)
		for _, b := range g.between(up, at.block) {
			if slices.ContainsFunc(g.acts.effects[b], func(e *SSAInst) bool { return g.acts.changes(e, l, old) }) {
				return place{at.block, 0}
			}
		}
		at = place{up, len(g.effects[up])}
	}
}

// between is the blocks on the paths from `up`, the immediate dominator of
// `block`, to the start of `block`.
func (g *graph) between(up, block int) []int {
	if out, ok := g.middle[block]; ok {
		return out
	}
	out := []int{}
	for work := []int{block}; len(work) > 0; {
		b := work[len(work)-1]
		work = work[:len(work)-1]
		for _, id := range g.f.Blocks[b].Preds {
			if p, ok := g.index[id]; ok && p != up && g.reached(p) && !slices.Contains(out, p) {
				out = append(out, p)
				work = append(work, p)
			}
		}
	}
	g.middle[block] = out
	return out
}

// meeting is the last place that is before the two places on each path.
func (g *graph) meeting(x, y place) place {
	if x.block == y.block {
		return place{x.block, min(x.epoch, y.epoch)}
	}
	if g.dominates(x.block, y.block) {
		return x
	}
	if g.dominates(y.block, x.block) {
		return y
	}
	b := g.idom[x.block]
	for b >= 0 && !g.dominates(b, y.block) {
		b = g.idom[b]
	}
	if b < 0 {
		return place{g.index[g.f.Entry], 0}
	}
	return place{b, len(g.effects[b])}
}

// The limit of the checks that one claim uses, the nearest first.
const checksUsed = 8

// checked adds what the checks before the place `at` of the first graph show.
// It uses only a check of an index that shares a value with `reads`.
func (q *query) checked(at place, reads []int) {
	g := q.p.b
	near := map[int]bool{}
	for _, v := range reads {
		g.sources(v, 6, near)
		if d := g.def[v]; d != nil && d.Kind != "phi" {
			for _, a := range d.Args {
				g.sources(a, 6, near)
			}
		}
	}
	used := 0
	for b, n := at.block, at.epoch; b >= 0 && used < checksUsed; {
		for k := min(n, len(g.effects[b])); k > 0 && used < checksUsed; k-- {
			e := g.effects[b][k-1]
			index := 1
			switch {
			case e.Kind == "bound" || e.Kind == "check":
				index = 0
			case indexed(e):
			case (e.Kind == "arr_at" || e.Kind == "str_at") && e.Imm == 3:
			default:
				continue
			}
			from := map[int]bool{}
			g.sources(e.Args[index], 6, from)
			if !shares(near, from) {
				continue
			}
			used++
			i := q.value(g, e.Args[index])
			switch {
			case index == 0:
				q.assert(q.passes(g, e, place{b, k - 1}))
			case e.Imm == 3:
				q.assert("(= ((_ extract 31 31) " + i + ") #b0)")
			default:
				q.assert("(bvult " + i + " " + q.length(g, e.Args[0], e.Kind == "str_at", place{b, k - 1}) + ")")
			}
		}
		if b = g.idom[b]; b >= 0 {
			n = len(g.effects[b])
		}
	}
}

func shares(x, y map[int]bool) bool {
	for v := range x {
		if y[v] {
			return true
		}
	}
	return false
}

// sources adds the values that `v` comes from by arithmetic, but no constant.
func (g *graph) sources(v, depth int, out map[int]bool) {
	d := g.def[v]
	if d == nil || out[v] {
		return
	}
	if _, ok := constant(d); ok {
		return
	}
	out[v] = true
	if depth > 0 && (d.Kind == "binary" || d.Kind == "unary" || d.Kind == "copy") {
		for _, a := range d.Args {
			g.sources(a, depth-1, out)
		}
	}
}
