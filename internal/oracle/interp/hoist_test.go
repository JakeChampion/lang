package interp

import (
	"fmt"
	"testing"
)

// Each step writes one pixel or one block of an array of n elements. A copy for
// each step is n*n elements.
var hoistSteps = []struct{ name, src string }{
	{"a later argument reads the array", `function step(own a: u8[], i: i32): u8[] {
		return a.with(i, 1u8).with(i + 1, mixed(a[i + 1], a[i]));
	}`},
	{"the same in an assignment", `function step(own a: u8[], i: i32): u8[] {
		a = a.with(i, 1u8).with(i + 1, mixed(a[i + 1], a[i]));
		return a;
	}`},
	{"a lane store reads the array", `function step(own a: u8[], i: i32): u8[] {
		if (i + 16 <= a.len()) {
			a = __u8x16_with(a, i, __u8x16_or(__u8x16_load_view(a, i), __u8x16_splat(1u8)));
		}
		return a;
	}`},
}

func TestAnArgumentThatReadsTheArrayIsLinear(t *testing.T) {
	const n = 2000
	for _, tc := range hoistSteps {
		t.Run(tc.name, func(t *testing.T) {
			v, ip := evalProgram(t, fmt.Sprintf(`function mixed(x: u8, y: u8): u8 {
				let sum = x as i32 + y as i32;
				if (sum > 255) { return 255u8; }
				return (sum + 1) as u8;
			}
			%s
			function main(): i32 {
				let a: u8[] = [];
				let i = 0;
				while (i < %d) { a = a.append(0u8); i = i + 1; }
				i = 0;
				while (i < %d) { a = step(a, i); i = i + 2; }
				return a[0] as i32 * 10 + a[1] as i32;
			}`, tc.src, n, n))
			if v != Number(11) {
				t.Errorf("got %v, want 11", v)
			}
			if ip.arraySetCopies != 0 {
				t.Errorf("copied %d elements, want 0", ip.arraySetCopies)
			}
		})
	}
}

// A chain gives the values that its arguments have before its writes, also
// where an argument has an effect or gets the array itself.
func TestAChainReadsTheArrayBeforeItsWrites(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      Number
	}{
		{"pure", `function main(): i32 {
			let a = [5, 6, 7];
			a = a.with(2, 1).with(0, a[2]).with(1, a[0]);
			return a[0] * 100 + a[1] * 10 + a[2];
		}`, 751},
		{"another holder", `function main(): i32 {
			let a = [5, 6, 7];
			let b = a;
			a = a.with(2, 1).with(0, a[2]);
			return b[0] * 1000 + b[2] * 100 + a[0] * 10 + a[2];
		}`, 5771},
		{"a function that writes its parameter", `function f(p: i32[]): i32 { p = p.with(1, 9); return p[1]; }
		function main(): i32 {
			let a = [5, 6, 7];
			a = a.with(2, 1).with(0, f(a));
			return a[0] * 100 + a[1] * 10 + a[2];
		}`, 961},
		{"a local that hides a function", `function g(x: i32): i32 { return x; }
		function main(): i32 {
			let g = (x: i32): i32 => { return x + 1; };
			let a = [5, 6, 7];
			a = a.with(2, 1).with(0, g(a[2]));
			return a[0] * 100 + a[1] * 10 + a[2];
		}`, 861},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if v, _ := evalProgram(t, tc.src); v != tc.want {
				t.Errorf("got %v, want %v", v, tc.want)
			}
		})
	}
}
