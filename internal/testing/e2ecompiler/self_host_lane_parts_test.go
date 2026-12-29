package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

const lanePartsProg = `import "std/f64";

@noinline
function make(a: f64, b: f64): f64x2 { return __f64x2_of(a, b); }

@noinline
function flip(a: f64, b: f64): f64x2 { return __f64x2_of(b, a * 2.0); }

@noinline
function four(a: f32, b: f32, c: f32, d: f32): f32x4 { return __f32x4_of(d * 2.0f32, c, b, a); }

@noinline
function turn(v: f64x2, n: i32): f64x2 {
  for i in 0..n {
    let lo = __f64x2_lane(v, 0);
    let hi = __f64x2_lane(v, 1);
    v = __f64x2_of(hi * 0.5 + 1.0, lo - 0.25);
  }
  return v;
}

@noinline
function mixed(v: f32x4, n: i32): f32x4 {
  for i in 0..n {
    v = __f32x4_of(__f32x4_lane(v, 3) * 0.5f32, __f32x4_lane(v, 0) + 1.0f32, __f32x4_lane(v, 1) - 0.5f32, __f32x4_lane(v, 2) * 1.25f32);
  }
  return v;
}

@noinline
function packed(a: f64x2, b: f64x2, n: i32): f32x4 {
  let v = __f32x4_pack(b, a);
  for i in 0..n {
    b = b + a;
    v = v + __f32x4_pack(b, __f64x2_of(__f64x2_lane(a, 1), i as f64));
  }
  return v;
}

// More lane values than registers, so the parts of a lane come from the frame.
@noinline
function crowd(s: f64, n: i32): f64 {
  let a = __f64x2_of(s, 1.0);
  let b = __f64x2_of(2.0, s);
  let c = __f64x2_of(s, 3.0);
  let d = __f64x2_of(4.0, s);
  let e = __f64x2_of(s, 5.0);
  let f = __f64x2_of(6.0, s);
  let g = __f64x2_of(s, 7.0);
  let h = __f64x2_of(8.0, s);
  let i = __f64x2_of(s, 9.0);
  let j = __f64x2_of(10.0, s);
  let k = __f64x2_of(s, 11.0);
  let l = __f64x2_of(12.0, s);
  let m = __f64x2_of(s, 13.0);
  let o = __f64x2_of(14.0, s);
  let p = __f64x2_of(s, 15.0);
  let q = __f64x2_of(16.0, s);
  let (r, t, u, w) = (s * 2.0, s * 3.0, s * 5.0, s * 7.0);
  let (x, y, z) = (s * 11.0, s * 13.0, s * 17.0);
  for step in 0..n {
    a = __f64x2_of(__f64x2_lane(q, 1), r) + b;
    b = __f64x2_of(t, __f64x2_lane(p, 0)) - c;
    c = __f64x2_of(__f64x2_lane(o, 0), __f64x2_lane(m, 1)) + d;
    d = __f64x2_of(u, w) - e;
    e = e + __f64x2_of(x, __f64x2_lane(l, 1));
    f = __f64x2_of(__f64x2_lane(k, 1), y) - g;
    g = g + __f64x2_of(z, s);
    h = h - i;
    i = __f64x2_of(__f64x2_lane(j, 1), __f64x2_lane(h, 0));
    j = j + k;
    k = k - __f64x2_splat(0.5);
    l = l + __f64x2_of(r, t);
    m = m - __f64x2_of(u, __f64x2_lane(a, 1));
    o = o * __f64x2_splat(0.5);
    p = p - o;
    q = __f64x2_of(__f64x2_lane(f, 0), __f64x2_lane(b, 1)) * __f64x2_splat(0.125);
    r = r * 0.5 + 1.0;
    t = t - 0.5;
    u = u * 0.75;
    w = w + 0.25;
    x = x - 1.0;
    y = y * 0.5;
    z = z + 2.0;
  }
  let sum = a + b + c + d + e + f + g + h + i + j + k + l + m + o + p + q;
  return __f64x2_lane(sum, 0) * 3.0 + __f64x2_lane(sum, 1) + r + t + u + w + x + y + z;
}

function pair(v: f64x2): string { return __f64x2_lane(v, 0).to_string() + " " + __f64x2_lane(v, 1).to_string(); }

function lanes(v: f32x4): string {
  return (__f32x4_lane(v, 0) as f64).to_string() + " " + (__f32x4_lane(v, 1) as f64).to_string() + " " + (__f32x4_lane(v, 2) as f64).to_string() + " " + (__f32x4_lane(v, 3) as f64).to_string();
}

function main(): i32 {
  eprint(pair(make(1.25, -2.5)));
  eprint(pair(flip(1.25, -2.5)));
  eprint(lanes(four(1.0f32, 2.0f32, 3.0f32, 4.5f32)));
  eprint(pair(turn(make(3.0, 5.0), 9)));
  eprint(lanes(mixed(four(1.0f32, 2.0f32, 3.0f32, 4.5f32), 7)));
  eprint(lanes(packed(make(1.5, 2.5), make(-3.0, 0.75), 5)));
  eprint(crowd(1.5, 11).to_string());
  return 0;
}
`

const lanePartsWant = `1.25 -2.5
-2.5 2.5
9 3 2 1
1.859375 1.578125
1.2890625 2.09375 1.125 8.046875
4.5 42 14 12.5
577.1514650583267
`

// A lane value that a program makes from floats, or takes apart into floats,
// does not go through an integer register. A result goes to %rax or x0 as well
// as to a float register.
func TestSelfHostLanePartsStayInFloatRegisters(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		if stderr, code := cli.exitOf(t, lanePartsProg, target); code != 0 || stderr != lanePartsWant {
			t.Errorf("%s: exit %d\n%s\nwant\n%s", target, code, stderr, lanePartsWant)
		}
	}
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(lanePartsProg), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		target string
		moves  *regexp.Regexp
	}{
		{"x86-64-linux", regexp.MustCompile(`(?m)^\s+(?:pinsr[dq] |movq %xmm\d+, %r(?:[^a]|a[^x])|movd %xmm\d+, %e).*$`)},
		{"arm64-linux", regexp.MustCompile(`(?m)^\s+(?:umov |fmov [xw][1-9]\d*, |ins v\d+\.[sd]\[\d\], [xw]).*$`)},
	} {
		asm, err := os.ReadFile(cli.emit(t, src, c.target))
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"make", "flip", "four", "turn", "mixed", "packed", "crowd"} {
			fn := functionListing(string(asm), "__fn_"+name+".r")
			if fn == "" {
				t.Fatalf("%s: no %s in the listing", c.target, name)
			}
			if got := c.moves.FindAllString(fn, -1); len(got) != 0 {
				t.Errorf("%s: %s moves a lane through an integer register: %q\n%s", c.target, name, got, fn)
			}
		}
	}
}
