package interp

import (
	"fmt"
	"testing"
)

// A write to an array that an owned struct holds does not copy the array
// (#21921).
func TestArrayWithThroughAnOwnedStructIsLinear(t *testing.T) {
	const decl = "struct C { a: i32[], n: i32 }\n"
	for _, tc := range []struct{ name, put, call string }{
		{"a record pattern", `function (own c: C) put(k: i32, v: i32): C {
			let C { a, n } = c;
			return C { a: a.with(k, v), n: n + 1 };
		}`, "c = c.put(j, j);"},
		{"a record pattern of a parameter of a function", `function put(own c: C, k: i32, v: i32): C {
			let C { a, n } = c;
			return C { a: a.with(k, v), n: n + 1 };
		}`, "c = put(c, j, j);"},
		{"a field in a local", `function (own c: C) put(k: i32, v: i32): C {
			let a = c.a;
			let n = c.n;
			return C { a: a.with(k, v), n: n + 1 };
		}`, "c = c.put(j, j);"},
		{"a field read in the literal", `function (own c: C) put(k: i32, v: i32): C {
			return C { a: c.a.with(k, v), n: c.n + 1 };
		}`, "c = c.put(j, j);"},
		{"a literal with a base", `function (own c: C) put(k: i32, v: i32): C {
			return C { ...c, a: c.a.with(k, v) };
		}`, "c = c.put(j, j);"},
		{"a literal with the target as base", "", "c = C { ...c, a: c.a.with(j, j) };"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, n := range []int{1000, 4000} {
				src := fmt.Sprintf(decl+tc.put+`
				function main(): i32 {
					let a: i32[] = [];
					let i: i32 = 0;
					while (i < %d) { a = a.append(0); i = i + 1; }
					let c = C { a: a, n: 0 };
					let j: i32 = 0;
					while (j < %d) { `+tc.call+` j = j + 1; }
					return c.a[%d - 1];
				}`, n, n, n)
				v, ip := evalProgram(t, src)
				if v != Number(n-1) {
					t.Fatalf("last element %v, want %d", v, n-1)
				}
				if ip.arraySetCopies > n {
					t.Errorf("%d writes copied %d elements, want at most %d", n, ip.arraySetCopies, n)
				}
			}
		})
	}
}

// A struct that moves at its last use does not give its arrays to a write
// while another holder can read them.
func TestAMovedStructKeepsItsAliases(t *testing.T) {
	const decl = "struct C { a: i32[], n: i32 }\nstruct Outer { inner: C, k: i32 }\n"
	for _, tc := range []struct {
		name, body string
		want       Number
	}{
		{"a second local holds the struct", `let c = C { a: [1, 2], n: 0 };
			let d = c;
			let C { a, n } = c;
			let b = a.with(0, 9);
			return d.a[0] * 10 + b[0] + n;`, 19},
		{"an element of an array holds the struct", `let xs: C[] = [C { a: [1, 2], n: 0 }];
			let t = xs[0];
			let C { a, n } = t;
			let b = a.with(0, 9);
			return xs[0].a[0] * 10 + b[0] + n;`, 19},
		{"a field of a struct holds the struct", `let o = Outer { inner: C { a: [1, 2], n: 0 }, k: 1 };
			let C { a, n } = o.inner;
			let b = a.with(0, 9);
			return o.inner.a[0] * 10 + b[0] + n;`, 19},
		{"a literal with a base keeps the base", `let c = C { a: [1, 2], n: 0 };
			let d = C { ...c, n: 5 };
			let b = d.a.with(0, 9);
			return c.a[0] * 10 + b[0];`, 19},
		{"a literal with a base that writes the array", `let c = C { a: [1, 2], n: 3 };
			let keep = c.a;
			let d = C { ...c, a: c.a.with(0, 9) };
			return keep[0] * 100 + d.a[0] * 10 + d.n;`, 193},
		{"the struct in a loop", `let c = C { a: [1, 2], n: 0 };
			let sum = 0;
			for i in 0..3 {
				let C { a, n } = c;
				sum += a.with(0, 9)[0] + n;
			}
			return c.a[0] * 100 + sum;`, 127},
		{"a closure reads the struct", `let c = C { a: [1, 2], n: 0 };
			let read = () => c.a[0];
			let C { a, n } = c;
			let b = a.with(0, 9);
			return read() * 10 + b[0] + n;`, 19},
		{"a pattern with a rest", `let c = C { a: [1, 2], n: 4 };
			let d = c;
			let C { a, .. } = c;
			let b = a.with(0, 9);
			return d.a[0] * 100 + b[0] * 10 + d.n;`, 194},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := evalProgramValue(t, decl+"function main(): i32 {\n"+tc.body+"\n}"); got != tc.want {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}
