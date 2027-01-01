package interp

import (
	"errors"

	"github.com/jakechampion/lang/internal/syntax/ast"
)

// finalized registers a new struct or enum value whose type has an impl of
// core/mem.Drop, and gives the value back. The list is a holder of the value,
// so no operation moves a part out of it or writes a part in place.
func (i *Interp) finalized(typeName string, v Value) Value {
	if fn := i.Funcs[i.finalizers[typeName]]; fn != nil {
		i.unfinalized = append(i.unfinalized, finalizable{v, fn})
		retain(v)
		arrOwn(v)
	}
	return v
}

type finalizable struct {
	value Value
	fn    *ast.FuncDecl
}

// endScope runs the finalizer of each value that the scope made and that
// nothing holds any more. mark is the length of unfinalized when the scope
// began, outer is the scope around it, and result and err are what the scope
// gives. A value that is still held waits for the end of outer.
func (i *Interp) endScope(mark int, outer *env, result Value, err error) error {
	if len(i.unfinalized) <= mark {
		return nil
	}
	held := []Value{result}
	if err != nil {
		var early *tryOpEarlyReturn
		var flow *controlFlowSignal
		switch {
		case errors.As(err, &early):
			held = append(held, early.val)
		case errors.As(err, &flow):
			held = append(held, flow.r.val)
		default:
			return nil
		}
	}
	i.callers = append(i.callers, outer)
	kept := len(i.results)
	i.results = append(i.results, held...)
	defer func() {
		i.callers = i.callers[:len(i.callers)-1]
		i.results = i.results[:kept]
	}()
	// A finalizer can store its value, so each round finds the held values
	// again. A value that another dead value holds waits for a later round.
	for len(i.unfinalized) > mark {
		live := newReach()
		for _, f := range i.unfinalized[mark:] {
			live.want[f.value] = true
		}
		i.reachRoots(live)
		live.run()
		if len(live.want) == 0 {
			return nil
		}
		own := append([]finalizable(nil), i.unfinalized[mark:]...)
		inner := newReach()
		for _, f := range i.unfinalized {
			if !live.seen[f.value] {
				inner.parts(f.value)
			}
		}
		inner.run()
		i.unfinalized = i.unfinalized[:mark]
		var dead []finalizable
		for _, f := range own {
			if live.seen[f.value] || inner.seen[f.value] {
				i.unfinalized = append(i.unfinalized, f)
			} else {
				dead = append(dead, f)
			}
		}
		if len(dead) == 0 {
			return nil
		}
		for _, f := range dead {
			i.results = append(i.results, f.value)
		}
		for k := len(dead) - 1; k >= 0; k-- {
			v := dead[k].value
			began := len(i.unfinalized)
			if _, err := i.callFunc(dead[k].fn, []Value{v}); err != nil {
				return err
			}
			if err := i.endScope(began, outer, v, nil); err != nil {
				return err
			}
			i.results = i.results[:kept+len(held)+k]
			release(v)
			arrDisown(v)
		}
	}
	return nil
}

// reachRoots starts a walk at each value that the program can still read.
func (i *Interp) reachRoots(r *reach) {
	r.env(i.Global)
	for _, e := range i.callers {
		r.env(e)
	}
	for _, defers := range i.deferStack {
		for _, d := range defers {
			r.env(d.env)
		}
	}
	r.values(i.results)
	r.values(i.moving)
	r.values(i.sendRoots)
}

// reach is a walk over the values that other values hold. seen has the boxes
// and scopes that it found, and want the values that it looks for.
type reach struct {
	seen map[any]bool
	want map[any]bool
	open []holder
}

// holder has the values of a box or a scope that the walk has still to read.
type holder struct {
	vals []Value
	vars *env
	next int
}

func newReach() *reach {
	return &reach{seen: map[any]bool{}, want: map[any]bool{}}
}

// run walks until it found each value of want or read every holder. It reads
// one value of each open holder in turn, the last one first, so that a large
// array does not hide a new value in a small one.
func (r *reach) run() {
	looks := len(r.want) > 0
	for len(r.open) > 0 {
		round := r.open
		r.open = nil
		for _, h := range round {
			if looks && len(r.want) == 0 {
				return
			}
			h.next--
			if h.vars != nil {
				r.value(h.vars.vars[h.next].value)
			} else {
				r.value(h.vals[h.next])
			}
			if h.next > 0 {
				r.open = append(r.open, h)
			}
		}
	}
}

func (r *reach) first(k any) bool {
	if r.seen[k] {
		return false
	}
	r.seen[k] = true
	delete(r.want, k)
	return true
}

func (r *reach) env(e *env) {
	for ; e != nil && r.first(e); e = e.parent {
		if n := len(e.vars); n > 0 {
			r.open = append(r.open, holder{vars: e, next: n})
		}
	}
}

func (r *reach) values(vs []Value) {
	if len(vs) > 0 {
		r.open = append(r.open, holder{vals: vs, next: len(vs)})
	}
}

// elements opens the values of an array or a map, which have one type. The
// first one shows that values such as numbers and strings hold nothing, so a
// large array of them costs one look.
func (r *reach) elements(vs []Value) {
	if len(vs) > 0 && !holdsNothing(vs[0]) {
		r.values(vs)
	}
}

func holdsNothing(v Value) bool {
	switch v.(type) {
	case nil, *binding, *Struct, *Enum, *Map, *Cell, *Closure, Array, DynBox:
		return false
	}
	return true
}

func (r *reach) value(v Value) {
	switch x := v.(type) {
	case *binding, *Struct, *Enum, *Map, *Cell, *Closure:
		if r.first(x) {
			r.parts(v)
		}
	case Array:
		if x.b.bytes == nil && r.first(x.b) {
			r.elements(x.b.e[:x.b.held])
		}
	case DynBox:
		r.value(x.V)
	}
}

// parts opens what v holds, without v.
func (r *reach) parts(v Value) {
	switch x := v.(type) {
	case *binding:
		r.value(x.value)
	case *Struct:
		for _, f := range x.Fields {
			r.value(f)
		}
	case *Enum:
		r.values(x.Payloads)
	case *Map:
		r.elements(x.keys)
		r.elements(x.vals)
	case *Cell:
		r.value(x.V)
	case *Closure:
		r.env(x.Env)
	}
}
