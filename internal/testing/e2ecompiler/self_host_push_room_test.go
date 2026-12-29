package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

const pushRoomProg = `struct Pair { a: i32, b: string }
@noinline
function floats(own xs: f64[], a: f64, b: f64): f64[] {
  return xs.append(a).append(b).append(a + b).append(a - b).append(0.5).append(a * b);
}
@noinline
function longs(own xs: i64[], n: i64): i64[] {
  return xs.append(n).append(n + 1i64).append(3i64).append(n).append(n).append(n).append(n).append(n).append(9i64).append(n * 2i64);
}
@noinline
function strings(own xs: string[], s: string): string[] {
  return xs.append(s).append(s + "!").append("lit").append(s + "?");
}
@noinline
function pairs(own xs: Pair[], n: i32): Pair[] {
  return xs.append(Pair { a: n, b: n.to_string() }).append(Pair { a: n + 1, b: "x" }).append(Pair { a: n + 2, b: "y" });
}
@noinline
function reads(own xs: i64[], n: i64): (i64[], i64) {
  let at = xs.len();
  xs = xs.append(n).append(n + 1i64);
  let v = xs[at] + xs[at + 1];
  xs = xs.append(v).append(v);
  return (xs, v);
}
@noinline
function self_len(own xs: i64[]): i64[] {
  return xs.append(xs.len() as i64).append(1i64).append(2i64);
}
function sum(xs: i64[]): i64 {
  let t = 0i64;
  for x in xs { t = t * 31i64 + x; }
  return t;
}
function main(): i32 {
  let f: f64[] = [];
  let l: i64[] = [];
  let s: string[] = [];
  let p: Pair[] = [];
  let r: i64[] = [];
  let n: i64[] = [];
  for i in 0..40 {
    f = floats(f, i as f64, 2.0);
    let held = l;
    l = longs(l, i as i64);
    if (i % 7 == 3) { eprint(held.len().to_string() + " " + sum(held).to_string()); }
    let kept = s;
    s = strings(s, i.to_string());
    if (i == 20) { eprint(kept.len().to_string() + kept[kept.len() - 1]); }
    p = pairs(p, i);
    let (r2, v) = reads(r, i as i64);
    r = r2;
    n = self_len(n);
    if (i == 9) { eprint(v.to_string()); }
  }
  let t = 0.0;
  for x in f { t = t * 0.5 + x; }
  eprint(t.to_string() + " " + f.len().to_string());
  eprint(sum(l).to_string() + " " + sum(r).to_string() + " " + sum(n).to_string());
  let c = 0;
  for x in s { c = c * 7 + x.len(); }
  for q in p { c = c * 7 + q.a + q.b.len(); }
  eprint(c.to_string() + " " + s.len().to_string() + " " + p.len().to_string());
  let lit = [1i64, 2i64];
  eprint(sum(longs(lit, 4i64)).to_string());
  return 0;
}
`

const pushRoomWant = `30 -6173996119358835576
19
100 -4843309313506610311
170 -1294767649240831843
8019?
240 -5372750669990934092
310 7026384121091374206
380 -8338408129254615365
95.42151675485009 240
-5290307361282409492 -4409442485537523288 -6019847576450588484
1523635210 160 120
27157842620387362
`

// Word appends in a chain check the room of the array one time, and each word
// is one store from the register that has it.
func TestSelfHostWordAppendsShareOneRoom(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(pushRoomProg), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		target, stores string
	}{
		{"x86-64-linux", `(?m)^\s+movsd %xmm\d+, \d+\(%r\w+\)$`},
		{"arm64-linux", `(?m)^\s+(?:str|stur) d\d+, \[x(?:\d|1\d|2[0-8]), #\d+\]`},
	} {
		asm, err := os.ReadFile(cli.emit(t, src, tc.target))
		if err != nil {
			t.Fatal(err)
		}
		body := functionListing(string(asm), "__fn_floats")
		if n := len(regexp.MustCompile(`(?m)^\s+(?:call|bl) \S*__fern_arr_push_room`).FindAllString(body, -1)); n != 1 {
			t.Errorf("%s: a chain of appends asks for room %d times, want 1:\n%s", tc.target, n, body)
		}
		if n := len(regexp.MustCompile(tc.stores).FindAllString(body, -1)); n != 4 {
			t.Errorf("%s: %d words of the chain are stores from a float register, want 4:\n%s", tc.target, n, body)
		}
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		if out, code := cli.exitOf(t, pushRoomProg, target); code != 0 || out != pushRoomWant {
			t.Errorf("%s: exit %d, stderr\n%s\nwant\n%s", target, code, out, pushRoomWant)
		}
	}
}

const floatSignProg = `import "std/f32";
import "std/f64";

@noinline
function sized(a: f64, b: f64): f64 {
  return (a * b).abs() + 1.0;
}

@noinline
function negative(a: f64, b: f64): f64 {
  return -(a * b);
}

@noinline
function singles(a: f32, b: f32): f32 {
  return -(a * b) + (a - b).abs();
}

function main(): i32 {
  if (sized(-2.0, 3.0) != 7.0 || sized(2.0, 3.0) != 7.0) {
    return 1;
  }
  if (negative(-2.0, 3.0) != 6.0 || 1.0 / negative(0.0, 3.0) > 0.0 || 1.0 / negative(-0.0, 3.0) < 0.0) {
    return 2;
  }
  if (singles(2.0f32, 3.0f32) != -5.0f32) {
    return 3;
  }
  return 0;
}
`

// The size and the negative of a float do not go through a general register.
func TestSelfHostFloatSignStaysInFloatRegisters(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(floatSignProg), 0o644); err != nil {
		t.Fatal(err)
	}
	asm, err := os.ReadFile(cli.emit(t, src, "x86-64-linux"))
	if err != nil {
		t.Fatal(err)
	}
	mask := regexp.MustCompile(`(?m)^\s+(?:andq|xorq|btrl|btcl) `)
	for _, fn := range []string{"sized", "negative", "singles"} {
		if body := functionListing(string(asm), "__fn_"+fn); body == "" || mask.MatchString(body) {
			t.Errorf("%s has a mask in a general register:\n%s", fn, body)
		}
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		if out, code := cli.exitOf(t, floatSignProg, target); code != 0 {
			t.Errorf("%s: exit %d, stderr\n%s", target, code, out)
		}
	}
}
