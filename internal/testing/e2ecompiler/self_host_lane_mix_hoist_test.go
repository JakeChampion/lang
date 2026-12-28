package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The step of mix_row in std/android/draw. The narrow holds each half to 255
// with a splat, two times in the step, and the loop has no call.
const laneMixHoistProg = `@noinline function mix(to: usize, from: usize, n: i32, w: i32): void {
  let opaque = __u16x8_of(0, 0, 0, 255, 0, 0, 0, 255);
  let k = __u16x8_splat(w);
  let keep = __u16x8_splat(256 - w);
  unsafe {
    for i in 0..n / 4 {
      let at = (i * 16) as usize;
      let s = __u8x16_load_ptr(from + at);
      let d = __u8x16_load_ptr(to + at);
      let lo = __u16x8_or(__u8x16_widen_lo(s), opaque) * k + __u8x16_widen_lo(d) * keep;
      let hi = __u16x8_or(__u8x16_widen_hi(s), opaque) * k + __u8x16_widen_hi(d) * keep;
      __u8x16_store(to + at, __u16x8_narrow(__u16x8_shr(lo, 8), __u16x8_shr(hi, 8)));
    }
  }
}

function main(): i32 {
  let a: usize = 0 as usize;
  let b: usize = 0 as usize;
  let t: i32 = 0;
  unsafe {
    a = __alloc(256);
    b = __alloc(256);
    for i in 0..64 {
      __store_i32(a + (i * 4) as usize, i * 16843009);
      __store_i32(b + (i * 4) as usize, 66051 + i * 7);
    }
  }
  for r in 0..3 {
    mix(a, b, 64, 100 + r * 50);
  }
  unsafe {
    for i in 0..64 {
      t = t * 31 + __load_i32(a + (i * 4) as usize);
    }
  }
  // The checksum from the compiler before lane values were merged and hoisted.
  if (t != -701197466) {
    return 1;
  }
  return 0;
}
`

// loopBody is the text from the label that the last backward branch of a
// function goes to, up to that branch.
func loopBody(t *testing.T, fn string, branch *regexp.Regexp) string {
	t.Helper()
	lines := strings.Split(fn, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		m := branch.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}
		for j := i - 1; j >= 0; j-- {
			if lines[j] == m[1]+":" {
				return strings.Join(lines[j:i+1], "\n")
			}
		}
	}
	t.Fatalf("no backward branch in:\n%s", fn)
	return ""
}

func TestSelfHostLaneSplatLeavesTheLoop(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(laneMixHoistProg), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		target  string
		branch  *regexp.Regexp
		splat   *regexp.Regexp
		comment string
	}{
		// A u16 splat is movd and vpbroadcastw. A widen made a zero register with vpxor.
		{"x86-64-linux", regexp.MustCompile(`^\s+j[a-z]+ (\.L\S+)$`), regexp.MustCompile(`(?m)^\s+(vpbroadcast[bwd]|vpxor) `), "splat or zero register"},
		{"arm64-linux", regexp.MustCompile(`^\s+b\.[a-z]+ (\.L\S+)$`), regexp.MustCompile(`(?m)^\s+dup v`), "splat"},
	} {
		asm, err := os.ReadFile(cli.emit(t, src, tc.target))
		if err != nil {
			t.Fatal(err)
		}
		fn := functionListing(string(asm), "__fn_mix")
		if fn == "" {
			t.Fatalf("%s: no __fn_mix in the listing", tc.target)
		}
		body := loopBody(t, fn, tc.branch)
		if got := tc.splat.FindAllString(body, -1); len(got) != 0 {
			t.Errorf("%s: the loop of mix builds a %s on each pass %v:\n%s", tc.target, tc.comment, got, body)
		}
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		if stderr, code := cli.exitOf(t, laneMixHoistProg, target); code != 0 {
			t.Errorf("%s: exit %d, want 0 (the checksum of the buffer)\n%s", target, code, stderr)
		}
	}
}

// A loop over f32x4 lanes with the constants of a polynomial, one of them in
// two places, and a loop with a call that the lanes do not cross.
const laneFloatHoistProg = `@noinline function poly(x: [f32]): f32[] {
  let out = __alloc_f32(x.len());
  let i = 0;
  while (i + 4 <= x.len()) {
    let v = __f32x4_load_view(x, i);
    let e = __f32x4_mul_add(v, __f32x4_splat(0.3f32), __f32x4_splat(0.7f32));
    e = __f32x4_mul_add(e, v, __f32x4_splat(0.1f32));
    out = __f32x4_with(out, i, e * __f32x4_splat(0.3f32));
    i += 4;
  }
  return out;
}

// The lanes of poly for the 4 values from the index i, with no loop.
@noinline function apart(x: [f32], i: i32): f32x4 {
  let v = __f32x4_load_view(x, i);
  let e = __f32x4_mul_add(v, __f32x4_splat(0.3f32), __f32x4_splat(0.7f32));
  return __f32x4_mul_add(e, v, __f32x4_splat(0.1f32)) * __f32x4_splat(0.3f32);
}

@noinline function step(n: i32): i32 {
  return n + 4;
}

@noinline function called(x: [f32]): f32[] {
  let out = __alloc_f32(x.len());
  let i = 0;
  while (i + 4 <= x.len()) {
    let k = __f32x4_splat(0.1f32);
    out = __f32x4_with(out, i, __f32x4_load_view(x, i) * k);
    i = step(i);
  }
  return out;
}

function main(): i32 {
  let x: f32[] = [];
  for i in 0..32 {
    x = x.append(i as f32 * 0.37f32 - 5.0f32);
  }
  let a = poly(x);
  let b = called(x);
  for i in 0..32 {
    let four = __f32x4_with([0.0f32, 0.0f32, 0.0f32, 0.0f32], 0, apart(x, i / 4 * 4));
    if (f32_bits(a[i]) != f32_bits(four[i % 4]) || f32_bits(b[i]) != f32_bits(x[i] * 0.1f32)) {
      return i + 1;
    }
  }
  return 0;
}
`

func TestSelfHostFloatSplatLeavesTheLoop(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(laneFloatHoistProg), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		target string
		branch *regexp.Regexp
		splat  *regexp.Regexp
	}{
		{"x86-64-linux", regexp.MustCompile(`^\s+j[a-z]+ (\.L\S+)$`), regexp.MustCompile(`(?m)^\s+(cvtsd2ss|shufps) `)},
		{"arm64-linux", regexp.MustCompile(`^\s+b(?:\.[a-z]+)? (\.L\S+)$`), regexp.MustCompile(`(?m)^\s+(fcvt|dup) `)},
	} {
		asm, err := os.ReadFile(cli.emit(t, src, tc.target))
		if err != nil {
			t.Fatal(err)
		}
		fn := functionListing(string(asm), "__fn_poly")
		if fn == "" {
			t.Fatalf("%s: no __fn_poly in the listing", tc.target)
		}
		body := loopBody(t, fn, tc.branch)
		if got := tc.splat.FindAllString(body, -1); len(got) != 0 {
			t.Errorf("%s: the loop of poly builds a splat on each pass %v:\n%s", tc.target, got, body)
		}
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		if stderr, code := cli.exitOf(t, laneFloatHoistProg, target); code != 0 {
			t.Errorf("%s: exit %d, want 0 (the loop agrees with the lanes outside it)\n%s", target, code, stderr)
		}
	}
}

// A swizzle with an index vector of constants, as in the colour conversion
// of std/jpeg, and float lanes of constants. Each loop has no call.
const laneConstantHoistProg = `@noinline function turned(src: [u8]): u8[] {
  let out = __alloc_u8(src.len());
  let i = 0;
  while (i + 16 <= src.len()) {
    let v = __u8x16_load_view(src, i);
    out = __u8x16_with(out, i, __u8x16_swizzle(v, __u8x16_of(15, 14, 13, 12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1, 0)));
    i += 16;
  }
  return out;
}

@noinline function weighted(x: [f32]): f32[] {
  let out = __alloc_f32(x.len());
  let i = 0;
  while (i + 4 <= x.len()) {
    out = __f32x4_with(out, i, __f32x4_load_view(x, i) * __f32x4_of(1.0f32, 2.0f32, 3.0f32, 4.0f32));
    i += 4;
  }
  return out;
}

function main(): i32 {
  let src = __alloc_u8(64);
  let x = __alloc_f32(16);
  for i in 0..64 {
    src = src.with(i, (i * 7 + 3) as u8);
  }
  for i in 0..16 {
    x = x.with(i, (i + 1) as f32);
  }
  let t = 0;
  for b in turned(src) {
    t = t * 31 + b as i32;
  }
  let sum = 0.0f32;
  for v in weighted(x) {
    sum += v;
  }
  // The checksum from the compiler before a lane replace left a loop.
  if (t != -921014240) {
    return 1;
  }
  if (sum != 360.0f32) {
    return 2;
  }
  return 0;
}
`

// A lane value of constants is a splat and a replace for each other word.
// Each of them moves in front of the loop.
func TestSelfHostConstantLaneValueLeavesTheLoop(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(laneConstantHoistProg), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		target  string
		branch  *regexp.Regexp
		replace *regexp.Regexp
	}{
		{"x86-64-linux", regexp.MustCompile(`^\s+j[a-z]+ (\.L\S+)$`), regexp.MustCompile(`(?m)^\s+v?(pinsr[bwdq]|insertps) `)},
		{"arm64-linux", regexp.MustCompile(`^\s+b(?:\.[a-z]+)? (\.L\S+)$`), regexp.MustCompile(`(?m)^\s+ins `)},
	} {
		asm, err := os.ReadFile(cli.emit(t, src, tc.target))
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"turned", "weighted"} {
			fn := functionListing(string(asm), "__fn_"+name)
			if fn == "" {
				t.Fatalf("%s: no __fn_%s in the listing", tc.target, name)
			}
			body := loopBody(t, fn, tc.branch)
			if got := tc.replace.FindAllString(body, -1); len(got) != 0 {
				t.Errorf("%s: the loop of %s replaces a lane on each pass %v:\n%s", tc.target, name, got, body)
			}
		}
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		if stderr, code := cli.exitOf(t, laneConstantHoistProg, target); code != 0 {
			t.Errorf("%s: exit %d, want 0 (the checksums)\n%s", target, code, stderr)
		}
	}
}
