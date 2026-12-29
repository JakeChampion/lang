package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

const floatPushProg = `import "std/f64";

trait Shape { function (self: Self) area(a: f64, b: f64): f64; function (self: Self) many(a: f64, b: f64, c: f64, d: f64, e: f64, f: f64, g: f64): f64; }
struct Box { k: f64 }
impl Shape for Box {
  function (self: Box) area(a: f64, b: f64): f64 { return self.k * a - b; }
  function (self: Box) many(a: f64, b: f64, c: f64, d: f64, e: f64, f: f64, g: f64): f64 { return self.k + a - b * 2.0 + c * 3.0 - d * 4.0 + e * 5.0 - f * 6.0 + g * 7.0; }
}

@noinline
function eight(a: f64, b: f64, c: f64, d: f64, e: f64, f: f64, g: f64, h: f64): f64 {
  return a + b * 2.0 + c * 3.0 + d * 4.0 + e * 5.0 + f * 6.0 + g * 7.0 + h * 8.0;
}

@noinline
function pushes(own xs: f64[], a: f64, n: i32): f64[] {
  let x = a;
  let y = a * 0.5;
  for i in 0..n {
    let z = x * y + 1.0;
    xs = xs.append(x).append(z).append(0.25);
    x = z / 3.0 + y;
    y = y + 1.0;
  }
  return xs.append(x + y);
}

// More float values live across the append than the float registers of either machine.
@noinline
function crowded(own xs: f64[], s: f64, n: i32): f64[] {
  let (a, b, c, d) = (s, s + 1.0, s + 2.0, s + 3.0);
  let (e, f, g, h) = (s * 2.0, s * 3.0, s * 4.0, s * 5.0);
  let (i, j, k, l) = (s * 0.5, s * 0.25, s - 1.0, s - 2.0);
  let (m, o, p, q) = (s + 0.5, s + 1.5, s + 2.5, s + 3.5);
  let (r, t, u, v) = (s - 0.5, s - 1.5, s - 2.5, s - 3.5);
  let (w, x, y, z) = (s * 7.0, s * 9.0, s * 11.0, s * 13.0);
  for step in 0..n {
    xs = xs.append(a - b + c - d + e - f + g - h + i - j + k - l + m - o + p - q + r - t + u - v + w - x + y - z);
    a += b; b -= c * 0.5; c += d * 0.25; d -= 1.0; e += f * 0.5; f -= g * 0.25; g += 1.0; h -= i;
    i += 0.5; j -= k * 0.5; k += 0.25; l -= m * 0.125; m += 1.0; o -= p * 0.5; p += 0.75; q -= 1.0;
    r += t * 0.5; t -= 0.5; u += v * 0.25; v -= 0.25; w += 1.5; x -= y * 0.0625; y += 2.0; z -= 1.0;
  }
  return xs;
}

@noinline
function lanes(own xs: f64[], s: f64, n: i32): (f64[], f64) {
  let a = __f64x2_of(s, s + 1.0);
  let b = __f64x2_of(s * 2.0, 0.5);
  for i in 0..n {
    a = a * b + __f64x2_splat(0.125);
    xs = xs.append(__f64x2_lane(a, 1));
    b = b - __f64x2_of(0.0625, 0.03125);
  }
  return (xs, __f64x2_lane(a, 0) + __f64x2_lane(a, 1) + __f64x2_lane(b, 0) + __f64x2_lane(b, 1));
}

@noinline
function stores(own xs: f64[], a: f64): f64[] {
  let x = a;
  for i in 0..xs.len() {
    xs = xs.with(i, x * 2.0);
    x = x + 1.5;
  }
  return xs;
}

@noinline
function boxed(a: f64, n: i32): f64 {
  let kept: Box[] = [];
  let x = a;
  for i in 0..n {
    kept = kept.append(Box { k: x });
    x = x * 0.75 + 1.0;
  }
  let sum = x;
  for b in kept { sum = sum + b.k; }
  return sum;
}

@noinline
function apply(f: (f64, f64) => f64, a: f64): f64 { return f(a * 2.0, a - 1.0); }

function total(xs: f64[]): string {
  let s = 0.0;
  for v in xs { s = s * 0.5 + v; }
  return xs.len().to_string() + " " + s.to_string();
}

function main(): i32 {
  let x = 1.5;
  let y = x * 2.0;
  eprint(eight(x, y, x + y, x - y, x * y, x / y, y + 1.0, y - 7.0).to_string());
  let shape: dyn Shape = Box { k: 2.5 };
  eprint(shape.area(x + y, x * y).to_string());
  eprint(shape.many(x + y, x * y, x - y, y / x, x + 9.0, y - 0.5, x * 8.0).to_string());
  eprint(total(pushes([], 1.25, 9)));
  eprint(total(crowded([], 1.25, 40)));
  let (ls, end) = lanes([], 1.25, 21);
  eprint(total(ls) + " " + end.to_string());
  eprint(total(stores(pushes([], 1.25, 3), 0.5)));
  eprint(boxed(3.0, 20).to_string());
  let c = x * 3.0;
  eprint(apply((p: f64, q: f64): f64 => p * c - q, y + 0.5).to_string());
  return 0;
}
`

const floatPushWant = `36.5
6.75
107
28 1482.8854741736104
40 5916.5625000000855
21 0.22843542575070325 463282.0051911463
10 50.009765625
80.0095136358168
29
`

// A float value that an append, a store or a call takes, or that lives across
// the growth of an array, stays in a float register.
func TestSelfHostSSAFloatStaysAcrossPush(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		if stderr, code := cli.exitOf(t, floatPushProg, target); code != 0 || stderr != floatPushWant {
			t.Errorf("%s: exit %d\n%s\nwant\n%s", target, code, stderr, floatPushWant)
		}
	}
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(floatPushProg), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		target string
		store  *regexp.Regexp
	}{
		{"x86-64-linux", regexp.MustCompile(`(?m)^\s+movsd %xmm\d+, \d+\(%r\w+(?:,%rdx,8)?\)$`)},
		{"arm64-linux", regexp.MustCompile(`(?m)^\s+str d\d+, \[x(?:\d|1\d|2[0-8]), (?:x\d+, lsl #3|#\d+)\]$`)},
	} {
		asm, err := os.ReadFile(cli.emit(t, src, c.target))
		if err != nil {
			t.Fatal(err)
		}
		fn := functionListing(string(asm), "__fn_pushes")
		if got := len(c.store.FindAllString(fn, -1)); got < 3 {
			t.Errorf("%s: pushes appends %d float(s) from a float register, want 3 or more:\n%s", c.target, got, fn)
		}
	}
}
