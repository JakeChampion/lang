package interp

import "fmt"

func registerAttend(i *Interp) {
	i.Builtins["__attend_dots"] = &Builtin{Fn: builtinAttendDots}
	i.Builtins["__attend_sums"] = &Builtin{Fn: builtinAttendSums}
}

// attendShape gives the numbers of a head and the heads of the keys, for
// `heads` query heads and a cache `k` with `span` places for each head of
// the keys. A query head reads the head of the keys with the number
// head / (heads / kvHeads). The result is 0, 0 when the lengths do not agree.
func attendShape(k, heads, span, dim int) (int, int) {
	if heads <= 0 || span <= 0 || dim <= 0 || k%(span*dim) != 0 {
		return 0, 0
	}
	kv := k / (span * dim)
	if kv == 0 || heads%kv != 0 {
		return 0, 0
	}
	return dim, kv
}

// AttendDots is the contract of __attend_dots: for each of the `heads` heads
// of the row q, the sum of the products with each of the first `count` keys
// of its head of k. The key n of the head h of k starts at (h*span + n)*dim.
// The result has `count` sums for each head of q. Each sum has 16 parts, one
// for each place in a run of 16 numbers, and each product and each step
// rounds once. The numbers after the last full run are added in sequence.
// The result is nil when the lengths do not agree.
func AttendDots(q, k []float32, heads, span, count int) []float32 {
	if heads <= 0 || len(q)%heads != 0 {
		return nil
	}
	dim, kv := attendShape(len(k), heads, span, len(q)/heads)
	if dim == 0 || count <= 0 || count > span {
		return nil
	}
	out := make([]float32, 0, heads*count)
	for h := range heads {
		a := q[h*dim:][:dim]
		for n := range count {
			out = append(out, attendDot(a, k[(h/(heads/kv)*span+n)*dim:][:dim]))
		}
	}
	return out
}

func attendDot(a, b []float32) float32 {
	var l [16]float32
	full := len(a) &^ 15
	for i := 0; i < full; i++ {
		// The conversion keeps the product and the sum as two operations.
		p := float32(a[i] * b[i])
		l[i&15] += p
	}
	var d [4]float32
	for j := range 4 {
		lo, hi := l[j]+l[j+8], l[j+4]+l[j+12]
		d[j] = lo + hi
	}
	lo, hi := d[0]+d[1], d[2]+d[3]
	r := lo + hi
	for i := full; i < len(a); i++ {
		// The conversion keeps the product and the sum as two operations.
		p := float32(a[i] * b[i])
		r += p
	}
	return r
}

// AttendSums is the contract of __attend_sums: for each of the `heads` heads,
// the sum of the values of its head of v, each times its weight. w has the
// weights of each head together, and the value n of the head h of v starts
// at (h*span + n)*dim. The result has `dim` numbers for each head. Each
// number starts at 0 and gets the products in the sequence of the values,
// and each product and each step rounds once. The result is nil when the
// lengths do not agree.
func AttendSums(w, v []float32, heads, span, dim int) []float32 {
	if heads <= 0 || len(w)%heads != 0 {
		return nil
	}
	dim, kv := attendShape(len(v), heads, span, dim)
	count := len(w) / heads
	if dim == 0 || count <= 0 || count > span {
		return nil
	}
	out := make([]float32, heads*dim)
	for h := range heads {
		from := h / (heads / kv) * span * dim
		for i := range dim {
			var s float32
			for n := range count {
				p := float32(w[h*count+n] * v[from+n*dim+i])
				s += p
			}
			out[h*dim+i] = s
		}
	}
	return out
}

func builtinAttendDots(_ *Interp, args []Value) (Value, error) {
	return attendRows("__attend_dots", AttendDots, args)
}

func builtinAttendSums(_ *Interp, args []Value) (Value, error) {
	return attendRows("__attend_sums", AttendSums, args)
}

func floatView(name string, v Value) ([]float32, error) {
	a, ok := v.(Array)
	if !ok {
		return nil, fmt.Errorf("%s: expected an [f32], got %T", name, v)
	}
	x := make([]float32, len(a.Elems()))
	for at, e := range a.Elems() {
		f, ok := e.(Float)
		if !ok {
			return nil, fmt.Errorf("%s: element %d is not f32", name, at)
		}
		x[at] = float32(f.V)
	}
	return x, nil
}

// attendRows runs a kernel that takes two f32 arrays and three counts.
func attendRows(name string, kernel func(a, b []float32, heads, span, n int) []float32, args []Value) (Value, error) {
	if len(args) != 5 {
		return nil, fmt.Errorf("%s: expected two arrays and three counts, got %d args", name, len(args))
	}
	a, err := floatView(name, args[0])
	if err != nil {
		return nil, err
	}
	b, err := floatView(name, args[1])
	if err != nil {
		return nil, err
	}
	var n [3]int
	for at := range n {
		c, ok := args[2+at].(Number)
		if !ok {
			return nil, fmt.Errorf("%s: a count is not i32", name)
		}
		n[at] = int(c)
	}
	t := kernel(a, b, n[0], n[1], n[2])
	if t == nil {
		return nil, fmt.Errorf("%s: the lengths of the arrays do not agree with the counts", name)
	}
	out := newArray(len(t))
	for at, v := range t {
		out.Elems()[at] = Float{V: float64(v), Width: 32}
	}
	return out, nil
}
