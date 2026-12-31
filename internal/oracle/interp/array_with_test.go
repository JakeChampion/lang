package interp

import (
	"errors"
	"fmt"
	"testing"
)

var withAliasingCases = []struct {
	name string
	src  string
	want Number
}{
	{
		name: "alias through a second local",
		src: `function main(): i32 {
			let a: i32[] = [1, 2, 3];
			let b: i32[] = a;
			a = a.with(0, 9);
			return b[0] * 10 + a[0];
		}`,
		want: 19,
	},
	{
		name: "receiver still live after the call",
		src: `function main(): i32 {
			let a: i32[] = [1, 2, 3];
			let b: i32[] = a.with(0, 9);
			return a[0] * 10 + b[0];
		}`,
		want: 19,
	},
	{
		name: "alias through an array element",
		src: `function main(): i32 {
			let a: i32[] = [1, 2, 3];
			let rows: i32[][] = [a];
			a = a.with(0, 9);
			return rows[0][0] * 10 + a[0];
		}`,
		want: 19,
	},
	{
		name: "one array twice in a container",
		src: `function main(): i32 {
			let inner: i32[] = [1, 2, 3];
			let rows: i32[][] = [inner, inner];
			inner = inner.with(0, 9);
			return rows[0][0] * 100 + rows[1][0] * 10 + inner[0];
		}`,
		want: 119,
	},
	{
		name: "alias through a struct field",
		src: `struct Box { items: i32[] }
		function main(): i32 {
			let a: i32[] = [1, 2, 3];
			let b: Box = Box { items: a };
			a = a.with(0, 9);
			return b.items[0] * 10 + a[0];
		}`,
		want: 19,
	},
	{
		name: "alias through a map value",
		src: `function main(): i32 {
			let a: i32[] = [1, 2, 3];
			let m: Map[i32, i32[]] = map_new(8);
			m = m.insert(1, a);
			a = a.with(0, 9);
			let got: i32[] = m.get_or(1, []);
			return got[0] * 10 + a[0];
		}`,
		want: 19,
	},
	{
		name: "alias through an enum payload",
		src: `enum Holder { Wrap(i32[]), Empty }
		function main(): i32 {
			let a: i32[] = [1, 2, 3];
			let h: Holder = Holder.Wrap(a);
			a = a.with(0, 9);
			let seen: i32 = 0;
			match (h) {
				Wrap(inner) => { seen = inner[0]; },
				Empty => { seen = -1; },
			}
			return seen * 10 + a[0];
		}`,
		want: 19,
	},
	{
		name: "alias through a tuple element",
		src: `function main(): i32 {
			let a: i32[] = [1, 2, 3];
			let t: (i32[], i32) = (a, 5);
			a = a.with(0, 9);
			return t.0[0] * 10 + a[0];
		}`,
		want: 19,
	},
	{
		name: "write through a parameter",
		src: `function f(p: i32[]): i32 {
			p = p.with(0, 9);
			return p[0];
		}
		function main(): i32 {
			let a: i32[] = [1, 2, 3];
			let r: i32 = f(a);
			return a[0] * 10 + r;
		}`,
		want: 19,
	},
	{
		name: "write through a closure parameter",
		src: `function main(): i32 {
			let f: (i32[]) => i32 = (p: i32[]): i32 => { p = p.with(0, 9); return p[0]; };
			let a: i32[] = [1, 2, 3];
			let r: i32 = f(a);
			return a[0] * 10 + r;
		}`,
		want: 19,
	},
	{
		name: "captured by a closure",
		src: `function main(): i32 {
			let a: i32[] = [1, 2, 3];
			let g: () => i32 = (): i32 => { return a[0]; };
			let b: i32[] = a;
			a = a.with(0, 9);
			return b[0] * 10 + g();
		}`,
		want: 19,
	},
	{
		name: "alias of a returned array",
		src: `function make3(): i32[] {
			let a: i32[] = [1, 2, 3];
			return a;
		}
		function main(): i32 {
			let x: i32[] = make3();
			let y: i32[] = x;
			x = x.with(0, 9);
			return y[0] * 10 + x[0];
		}`,
		want: 19,
	},
	{
		name: "two withs off one array",
		src: `function main(): i32 {
			let a: i32[] = [1, 2, 3];
			let x: i32[] = a.with(0, 7);
			let y: i32[] = a.with(0, 8);
			return x[0] * 100 + y[0] * 10 + a[0];
		}`,
		want: 781,
	},
	{
		name: "with after an append off the same buffer",
		src: `function main(): i32 {
			let a: i32[] = [1, 2, 3];
			let b: i32[] = a.append(4);
			a = a.with(0, 9);
			return b[0] * 100 + b[3] * 10 + a[0];
		}`,
		want: 149,
	},
	{
		name: "slice view of the receiver",
		src: `function main(): i32 {
			let a: i32[] = [1, 2, 3, 4];
			let s: [i32] = a[1:3];
			a = a.with(1, 9);
			return s[0] * 10 + a[1];
		}`,
		want: 29,
	},
	{
		name: "alias then scope exit",
		src: `function main(): i32 {
			let a: i32[] = [1, 2, 3];
			if (true) {
				let b: i32[] = a;
				a = a.with(0, 7);
				if (b[0] != 1) { return 90; }
			}
			a = a.with(1, 8);
			return a[0] * 10 + a[1];
		}`,
		want: 78,
	},
	{
		name: "argument evaluated before a block that reassigns it",
		src: `function h(p: i32[], q: i32): i32 { return p[0] * 10 + q; }
		function main(): i32 {
			let a: i32[] = [1, 2, 3];
			let r: i32 = h(a, { a = a.with(0, 9); 1 });
			return r * 10 + a[0];
		}`,
		want: 119,
	},
	{
		name: "self-reassign loop reads back what it wrote",
		src: `function main(): i32 {
			let a: i32[] = [];
			let i: i32 = 0;
			while (i < 32) { a = a.append(0); i = i + 1; }
			let j: i32 = 0;
			while (j < 32) { a = a.with(j, j * 2); j = j + 1; }
			let sum: i32 = 0;
			let k: i32 = 0;
			while (k < 32) { sum = sum + a[k]; k = k + 1; }
			return sum;
		}`,
		want: 992,
	},
	{
		name: "map stored by an in-place element write",
		src: `function main(): i32 {
			let a: Map[i32, i32][] = [map_new(8), map_new(8)];
			let m: Map[i32, i32] = map_new(8);
			m = m.insert(1, 5);
			a = a.with(0, m);
			m = m.insert(1, 9);
			return a[0].get_or(1, -1) * 10 + m.get_or(1, -1);
		}`,
		want: 59,
	},
	{
		name: "return writes into an owned local",
		src: `function put(own w: i32[], i: i32, v: i32): i32[] { return w.with(i, v); }
		function main(): i32 {
			let a: i32[] = [1, 2, 3];
			a = put(a, 0, 9);
			return a[0] * 10 + a[2];
		}`,
		want: 93,
	},
	{
		name: "return from a borrowed parameter",
		src: `function put(w: i32[]): i32[] { return w.with(0, 9); }
		function main(): i32 {
			let a: i32[] = [1, 2, 3];
			let b: i32[] = put(a);
			return a[0] * 10 + b[0];
		}`,
		want: 19,
	},
	{
		name: "return beside a closure that reads the local",
		src: `function put(own w: i32[]): i32 {
			let g: () => i32 = (): i32 => { return w[0]; };
			return w.with(0, 9)[0] * 10 + g();
		}
		function main(): i32 {
			let a: i32[] = [1, 2, 3];
			return put(a);
		}`,
		want: 91,
	},
	{
		name: "reassign through a callee",
		src: `function setz(w: i32[], i: i32, v: i32): i32[] { w = w.with(i, v); return w; }
		function main(): i32 {
			let a: i32[] = [1, 2, 3];
			a = setz(a, 0, 9);
			return a[0] * 10 + a[2];
		}`,
		want: 93,
	},
}

func TestArrayWithValueSemantics(t *testing.T) {
	for _, mode := range []string{"", "copy", "verify"} {
		name := mode
		if name == "" {
			name = "counted"
		}
		t.Run(name, func(t *testing.T) {
			t.Setenv("FERN_INTERP_ARRAY_COW", mode)
			for _, tc := range withAliasingCases {
				t.Run(tc.name, func(t *testing.T) {
					if got := evalProgramValue(t, tc.src); got != tc.want {
						t.Errorf("got %v, want %v", got, tc.want)
					}
				})
			}
		})
	}
}

func TestArrayWithIsLinear(t *testing.T) {
	fill := func(n int) int {
		t.Helper()
		src := fmt.Sprintf(`function main(): i32 {
			let a: i32[] = [];
			let i: i32 = 0;
			while (i < %d) { a = a.append(0); i = i + 1; }
			let j: i32 = 0;
			while (j < %d) { a = a.with(j, j); j = j + 1; }
			return a[%d - 1];
		}`, n, n, n)
		v, ip := evalProgram(t, src)
		if v != Number(n-1) {
			t.Fatalf("last element %v, want %d", v, n-1)
		}
		return ip.arraySetCopies
	}
	const small, large = 1000, 4000
	smallCopies, largeCopies := fill(small), fill(large)
	if smallCopies > small {
		t.Errorf("%d writes copied %d elements, want at most %d", small, smallCopies, small)
	}
	if largeCopies > large {
		t.Errorf("%d writes copied %d elements, want at most %d", large, largeCopies, large)
	}
}

// An assignment in a loop has its right side walked one time, not one time for
// each run. The use of a constant table puts its literal in the right side.
func TestAssignmentWalksItsRightSideOnce(t *testing.T) {
	src := `function main(): i32 {
		let a: i32[] = [0, 0, 0, 0];
		let sum: i32 = 0;
		let i: i32 = 0;
		while (i < 400) {
			a = a.with(i % 4, [7, 5, 3, 1][i % 4] + i);
			sum = sum + a[i % 4];
			i = i + 1;
		}
		return sum;
	}`
	v, ip := evalProgram(t, src)
	if v != Number(81400) {
		t.Fatalf("sum %v, want 81400", v)
	}
	// The three assignments of the loop.
	if ip.assignWalks != 3 {
		t.Errorf("walked the right side of an assignment %d times, want 3", ip.assignWalks)
	}
	if ip.arraySetCopies != 0 {
		t.Errorf("copied %d elements, want 0", ip.arraySetCopies)
	}
}

func TestArrayWithInAReturnIsLinear(t *testing.T) {
	fill := func(n int) int {
		t.Helper()
		src := fmt.Sprintf(`function put(own w: i32[], i: i32, v: i32): i32[] { return w.with(i, v); }
		function main(): i32 {
			let a: i32[] = [];
			let i: i32 = 0;
			while (i < %d) { a = a.append(0); i = i + 1; }
			let j: i32 = 0;
			while (j < %d) { a = put(a, j, j); j = j + 1; }
			return a[%d - 1];
		}`, n, n, n)
		v, ip := evalProgram(t, src)
		if v != Number(n-1) {
			t.Fatalf("last element %v, want %d", v, n-1)
		}
		return ip.arraySetCopies
	}
	for _, n := range []int{1000, 4000} {
		if copies := fill(n); copies > n {
			t.Errorf("%d writes copied %d elements, want at most %d", n, copies, n)
		}
	}
}

func TestArrayWithModesDiffer(t *testing.T) {
	src := `function main(): i32 {
		let a: i32[] = [];
		let i: i32 = 0;
		while (i < 64) { a = a.append(0); i = i + 1; }
		let j: i32 = 0;
		while (j < 64) { a = a.with(j, j); j = j + 1; }
		return a[63];
	}`
	t.Run("counted writes in place", func(t *testing.T) {
		t.Setenv("FERN_INTERP_ARRAY_COW", "")
		if _, ip := evalProgram(t, src); ip.arraySetCopies != 0 {
			t.Errorf("copied %d elements, want 0", ip.arraySetCopies)
		}
	})
	t.Run("copy mode always copies", func(t *testing.T) {
		t.Setenv("FERN_INTERP_ARRAY_COW", "copy")
		if _, ip := evalProgram(t, src); ip.arraySetCopies != 64*64 {
			t.Errorf("copied %d elements, want %d", ip.arraySetCopies, 64*64)
		}
	})
}

func TestArrayWithChainOuterReadSeesTheOldValue(t *testing.T) {
	for _, tc := range []struct {
		name string
		src  string
		want Number
	}{
		{"array", `function main(): i32 {
			let b: i32[] = [7, 8, 9, 10];
			b = b.with(0, 3).with(1, b[0]);
			return b[0] * 10 + b[1];
		}`, 37},
		{"map", `import "core/map";
		function main(): i32 {
			let m: Map[i32, i32] = map_new(4);
			m = m.insert(1, 5);
			m = m.insert(1, 3).insert(2, m.get_or(1, 0));
			return m.get_or(1, 0) * 10 + m.get_or(2, 0);
		}`, 35},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := evalProgramValue(t, tc.src)
			if got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

// A lane store into an array that owns its storage alone writes in place, as
// a.with does, so a loop of stores is linear.
func TestLaneWithWritesInPlace(t *testing.T) {
	ip := New()
	call := func(name string, args ...Value) Value {
		t.Helper()
		v, err := ip.Builtins[name].Fn(ip, args)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return v
	}
	bytes := func(n int) Array {
		a := newArray(n)
		for k := range a.Elems() {
			a.Elems()[k] = Number(0)
		}
		return a
	}
	floats := newArray(8)
	for k := range floats.Elems() {
		floats.Elems()[k] = Float{V: 0, Width: 32}
	}
	u8 := call("__u8x16_splat", Number(7))
	words := newArray(8)
	for k := range words.Elems() {
		words.Elems()[k] = Number(0)
	}
	i32 := call("__i32x4_splat", Number(-9))
	f32 := call("__f32x4_splat", Float{V: 1, Width: 32})
	for _, tc := range []struct {
		name string
		arr  Array
		lane Value
		want Value
	}{
		{"__u8x16_with", bytes(32), u8, Number(7)},
		{"__f32x4_with", floats, f32, Float{V: 1, Width: 32}},
		{"__f32x4_with_bytes", bytes(32), f32, Number(0x3f)},
		{"__i32x4_with_elems", words, i32, Number(-9)},
	} {
		out, ok := call(tc.name, tc.arr, Number(4), tc.lane).(Array)
		if !ok {
			t.Fatalf("%s: not an array", tc.name)
		}
		if out.b != tc.arr.b {
			t.Errorf("%s copied an array that it owns alone", tc.name)
		}
		if got := out.Elems()[7]; got != tc.want {
			t.Errorf("%s: element 7 is %v, want %v", tc.name, got, tc.want)
		}
	}
}

// A lane store into an array that another binding holds writes a copy, so
// the other binding keeps the old elements.
func TestLaneWithKeepsASharedArray(t *testing.T) {
	v, _ := evalProgram(t, `function main(): i32 {
		let a: u8[] = [];
		let i: i32 = 0;
		while (i < 16) { a = a.append(0 as u8); i = i + 1; }
		let b = a;
		a = __u8x16_with(a, 0, __u8x16_splat(7 as u8));
		return a[15] as i32 * 10 + b[15] as i32;
	}`)
	if v != Number(70) {
		t.Errorf("got %v, want 70", v)
	}
}

// A return expression moves an array of a local each time it runs, and
// not only the first time.
func TestReturnMovesEachCall(t *testing.T) {
	const n = 1000
	src := fmt.Sprintf(`function put(own w: i32[], i: i32): i32[] { return w.with(i, i); }
	function main(): i32 {
		let a: i32[] = [];
		let i: i32 = 0;
		while (i < %d) { a = a.append(0); i = i + 1; }
		let j: i32 = 0;
		while (j < %d) { a = put(a, j); j = j + 1; }
		return a[%d - 1];
	}`, n, n, n)
	v, ip := evalProgram(t, src)
	if v != Number(n-1) {
		t.Fatalf("last element %v, want %d", v, n-1)
	}
	if ip.arraySetCopies != 0 {
		t.Errorf("copied %d elements, want 0", ip.arraySetCopies)
	}
	if len(ip.analysed) != 2 {
		t.Errorf("analysed %d functions, want 2", len(ip.analysed))
	}
}

// An append keeps the answer of holdsMap that its receiver has, so a loop of
// appends does not scan the elements again after each one.
func TestArrayPushKeepsHoldsMap(t *testing.T) {
	ip := New()
	push := func(a Array, v Value) Array {
		t.Helper()
		out, err := builtinArrayPush(ip, []Value{a, v})
		if err != nil {
			t.Fatal(err)
		}
		return out.(Array)
	}
	a := arrayOf(Number(1))
	if holdsMap(a) {
		t.Fatal("an array of numbers holds a map")
	}
	for k := range 20 {
		a = push(a, Number(k))
		if a.b.maps != mapsNone {
			t.Fatalf("after %d appends the array does not know that it holds no map", k+1)
		}
	}
	m := push(a, &Map{})
	if m.b.maps != mapsSome || !holdsMap(m) {
		t.Errorf("an append of a map does not mark the array")
	}
	if unknown := push(arrayOf(Number(1)), Number(2)); unknown.b.maps != 0 || holdsMap(unknown) {
		t.Errorf("an append to an unscanned array of numbers gives maps %d", unknown.b.maps)
	}
}

func TestArraySwap(t *testing.T) {
	cases := []struct {
		name, src string
		want      Number
	}{
		{"numbers", `function main(): i32 {
			let a: i32[] = [1, 2, 3];
			a = a.swap(0, 2);
			return a[0] * 100 + a[1] * 10 + a[2];
		}`, 321},
		{"same index", `function main(): i32 {
			let a: i32[] = [1, 2, 3];
			a = a.swap(1, 1);
			return a[0] * 100 + a[1] * 10 + a[2];
		}`, 123},
		{"a shared receiver keeps its elements", `function main(): i32 {
			let a: string[] = ["x", "yy", "zzz"];
			let b: string[] = a.swap(0, 2);
			return a[0].len() * 1000 + a[2].len() * 100 + b[0].len() * 10 + b[2].len();
		}`, 1331},
		{"bytes", `function main(): i32 {
			let a: u8[] = __alloc_u8(3).with(0, 7u8);
			a = a.swap(0, 2);
			return a[0] * 10 + a[2];
		}`, 7},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := evalProgramValue(t, tc.src); got != tc.want {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestArraySwapInALoopIsInPlace(t *testing.T) {
	_, ip := evalProgram(t, `function main(): i32 {
		let a: i32[] = [];
		let i: i32 = 0;
		while (i < 1000) { a = a.append(i); i = i + 1; }
		let j: i32 = 0;
		while (j < a.len() - 1 - j) { a = a.swap(j, a.len() - 1 - j); j = j + 1; }
		return a[0];
	}`)
	if ip.arraySetCopies != 0 {
		t.Errorf("copied %d elements, want 0", ip.arraySetCopies)
	}
}

func TestArraySwapPastTheEndAborts(t *testing.T) {
	_, ip := evalProgram(t, `function past(): i32 {
		let a: i32[] = [1, 2];
		return a.swap(0, 2)[0];
	}
	function main(): i32 { return 0; }`)
	_, err := ip.CallByName("past", nil)
	var ab *Abort
	if !errors.As(err, &ab) || ab.Cause != CauseArrOOB {
		t.Errorf("got %v, want the array bounds abort", err)
	}
}
