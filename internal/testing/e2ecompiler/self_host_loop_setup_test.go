package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Shifts of each lane width by counts below, at and above the width, steps
// that have room below a length and steps that wrap, zeros of two types, and
// reads of an array that can be None.
const loopSetupProg = `@noinline
function bytes(bs: u8[], n: i32, k: i32): i32 {
  let t = 0;
  for i in 0..n {
    let v = __u8x16_load(bs, i * 16);
    t = t * 31 + __u8x16_lane(__u8x16_shl(v, k), 9) as i32;
    t = t * 31 + __u8x16_lane(__u8x16_shr(v, k), 3) as i32;
  }
  return t;
}

@noinline
function halves(bs: u8[], n: i32, k: i32): i32 {
  let t = 0;
  for i in 0..n {
    let v = __u8x16_widen_lo(__u8x16_load(bs, i * 16)) * __u16x8_splat(257);
    t = t * 31 + __u16x8_lane(__u16x8_shl(v, k), 1) as i32;
    t = t * 31 + __u16x8_lane(__u16x8_shr(v, k), 5) as i32;
  }
  return t;
}

@noinline
function words(bs: u8[], n: i32, k: i32, j: i32): i32 {
  let t = 0;
  for i in 0..n {
    let v = __u32x4_load(bs, i * 16);
    t = t * 31 + __u32x4_lane(__u32x4_shl(v, k), 1) as i32;
    t = t * 31 + __u32x4_lane(__u32x4_shr(v, k), 2) as i32;
    t = t * 31 + __u32x4_lane(__u32x4_shr(v, j), 0) as i32;
    let s = __i32x4_load(bs, i * 16);
    t = t * 31 + __i32x4_lane(__i32x4_shr(s, k), 3);
    t = t * 31 + __i32x4_lane(__i32x4_shl(s, i), 3);
  }
  return t;
}

@noinline
function steps(bs: u8[], from: i32, by: i32): i32 {
  // The first step has room below the length, and the second does not.
  let t = 0;
  let c = from;
  while (c <= bs.len() - 16) {
    let near = c + 16;
    let far = c + 2147483647;
    t = t * 31 + (if (near > c) { 1 } else { 2 }) + (if (far > c) { 4 } else { 8 }) + far / 1000003;
    c += by;
  }
  return t;
}

@noinline
function short(bs: u8[], from: i32): i32 {
  // The length is less than the constant, so the difference is negative.
  let t = 0;
  let c = from;
  while (c <= bs.len() - 1000) {
    c += 1000;
    t += c;
  }
  return t;
}

@noinline
function zeros(bs: u8[], n: i32): i32 {
  let t = 0;
  for i in 0..n {
    let v = __u32x4_load(bs, i * 16);
    let less = __u32x4_splat(0u32) - v;
    let m = __u8x16_eq(__u8x16_load(bs, i * 16), __u8x16_splat(0u8));
    let f = __f32x4_to_bits(__f32x4_zip_lo(__f32x4_splat(0.0f32), __f32x4_from_bits(less)));
    let g = __f32x4_to_bits(__f32x4_splat(-0.0f32));
    t = t * 31 + __u32x4_lane(f, 1) as i32 + __u32x4_lane(f, 2) as i32 + __u32x4_lane(g, 1) as i32 + __u8x16_bitmask(m);
  }
  return t;
}

@noinline
function masked(o: Option[i32[]], n: i32): i32 {
  let t = 0;
  for i in 0..n {
    if let Some(a) = o {
      if (i <= a.len() - 4) {
        t += a[i + 3];
      }
      t += i & a.len() - 1;
    } else {
      t += 1;
    }
  }
  return t;
}

@noinline
function read(o: Option[i32[]], n: i32): i32 {
  let t = 0;
  for i in 0..n {
    if let Some(a) = o {
      t += a[i & 3] + a[i * 3 & 3];
    } else {
      t += 1;
    }
  }
  return t;
}

@noinline
function lanes(o: Option[u8[]], n: i32): i32 {
  let t = 0;
  for i in 0..n {
    if let Some(a) = o {
      t += __u8x16_lane(__u8x16_load(a, i & 7), 3) as i32;
    } else {
      t += 1;
    }
  }
  return t;
}

// No call is in the loop, and the length bounds the two reads of a step.
@noinline
function folded(bs: u8[], k: i32): i32 {
  let sum = __u32x4_splat(0u32);
  let odd = __f32x4_splat(0.0f32);
  let c = 0;
  while (c >= 0 && c <= bs.len() - 32) {
    sum = sum + __u32x4_shr(__u32x4_load(bs, c), k);
    let far = __f32x4_from_bits(__u32x4_shr(__u32x4_load(bs, c + 16), k));
    sum = sum + __f32x4_to_bits(__f32x4_zip_lo(__f32x4_splat(0.0f32), far));
    odd = __f32x4_from_bits(__u32x4_xor(__f32x4_to_bits(odd), __u32x4_splat(0u32) - sum));
    c += 32;
  }
  return __u32x4_lane(sum, 0) as i32 ^ __u32x4_lane(sum, 3) as i32 * 7 ^ __u32x4_lane(__f32x4_to_bits(odd), 2) as i32;
}

// The same steps with writes.
@noinline
function walk(bs: u8[], out: u8[], k: i32): u8[] {
  let c = 0;
  while (c >= 0 && c <= bs.len() - 32 && c <= out.len() - 32) {
    let near = __u32x4_shr(__u32x4_load(bs, c), k);
    let far = __u32x4_shr(__u32x4_load(bs, c + 16), k);
    out = __u32x4_with(out, c, __u32x4_splat(0u32) - near);
    out = __u32x4_with(out, c + 16, __f32x4_to_bits(__f32x4_zip_lo(__f32x4_splat(0.0f32), __f32x4_from_bits(far))));
    c += 32;
  }
  return out;
}

function main(): i32 {
  let bs = __alloc_u8(64);
  for i in 0..64 {
    bs = bs.with(i, (i * 37 + 11 & 255) as u8);
  }
  bs = bs.with(5, 0u8);
  for k in [0, 1, 5, 7, 8, 15, 16, 20, 31, 32, 33, 40, -1, -7] {
    eprint(bytes(bs, 4, k).to_string() + " " + halves(bs, 4, k).to_string() + " " + words(bs, 4, k, 31 - k).to_string());
  }
  eprint(steps(bs, 0, 7).to_string() + " " + steps(bs, -40, 9).to_string() + " " + short(bs, -5000).to_string() + " " + short(bs, 0).to_string());
  eprint(zeros(bs, 4).to_string());
  eprint(folded(bs, 9).to_string() + " " + folded(bs, 41).to_string() + " " + folded(bs, 0).to_string());
  let moved = 0;
  for v in walk(bs, __alloc_u8(64), 9) {
    moved = moved * 31 + v as i32;
  }
  eprint(moved.to_string());
  let a = [1, 2, 3, 4, 5, 6, 7, 8];
  eprint(masked(Some(a), 9).to_string() + " " + read(Some(a), 9).to_string() + " " + masked(None, 9).to_string() + " " + read(None, 9).to_string());
  eprint(lanes(Some(bs), 9).to_string() + " " + lanes(None, 9).to_string());
  return 0;
}
`

// The interpreter prints these lines.
const loopSetupWant = `358450312 1958159500 -802202940
-1809102108 -237891114 -1031862746
-1626915124 -1455175512 85914449
923521 -2082747303 -25462781
358450312 73772588 -1478891005
923521 1 216563972
358450312 1958159500 -60207613
1043446426 1643624146 1698903571
923521 1 -1807940062
358450312 1958159500 -802202940
-1809102108 -237891114 -1031862746
358450312 73772588 -1478891005
923521 1 -1807940062
-1809102108 -1172019434 -1058073723
-177444696 -1282948930 -10000 0
-1688436608
136035180 136035180 930536245
1434005222
58 42 9 9
914 9
`

// A loop with no call does not make the count of a lane shift again, load
// the length of an array again, or extend the sign of a step that the length
// bounds. The two zeros of folded are one register.
func TestSelfHostLoopKeepsCountsAndLengths(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(loopSetupProg), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		target       string
		branch, work *regexp.Regexp
	}{
		{"x86-64-linux", regexp.MustCompile(`^\s+j[a-z]+ (\.L\S+)$`), regexp.MustCompile(`(?m)^\s+(?:movd|movslq|subq|vpxor|vpbroadcast[bwd]|movq 0\().*`)},
		{"arm64-linux", regexp.MustCompile(`^\s+b\.[a-z]+ (\.L\S+)$`), regexp.MustCompile(`(?m)^\s+(?:dup|movi|sxtw|neg|sub x|ldr x).*`)},
	} {
		asm, err := os.ReadFile(cli.emit(t, src, tc.target))
		if err != nil {
			t.Fatal(err)
		}
		fn := functionListing(string(asm), "__fn_folded")
		body := loopBody(t, fn, tc.branch)
		if !strings.Contains(body, "zip1") && !strings.Contains(body, "vpunpckldq") {
			t.Fatalf("%s: the loop of folded has no lane work:\n%s", tc.target, fn)
		}
		if got := tc.work.FindAllString(body, -1); len(got) != 0 {
			t.Errorf("%s: the loop of folded has work that belongs in front of it %v:\n%s", tc.target, got, body)
		}
	}
}

func TestSelfHostLoopSetupKeepsResults(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		if out, code := cli.exitOf(t, loopSetupProg, target); code != 0 || out != loopSetupWant {
			t.Errorf("%s: exit %d, stderr\n%s\nwant\n%s", target, code, out, loopSetupWant)
		}
	}
}

// An array that a match gives, whose length the function reads before a loop,
// and a length that a block of an outer loop reads.
const movedLengthProg = `@noinline
function chosen(o: Option[u8[]], other: u8[], n: i32): i32 {
  let a = match (o) {
    Some(v) => v,
    None => other,
  };
  let t = a.len();
  for j in 0..n {
    if (a[j * 3 & 7] == a[j & 7]) {
      t += 1;
    }
  }
  return t;
}

@noinline
function nested(a: u8[], n: i32): i32 {
  let t = 0;
  for i in 0..n {
    if (i % 3 == 0) {
      t += (a.len() - n) * 5;
    }
    for j in 0..n {
      t += j ^ t;
    }
  }
  return t;
}

function main(): i32 {
  let a = [1u8, 2u8, 3u8, 4u8, 5u8, 6u8, 7u8, 8u8];
  eprint(chosen(Some(a), [], 9).to_string() + " " + chosen(None, a, 9).to_string() + " " + nested(a, 7).to_string());
  return 0;
}
`

func TestSelfHostLoopLengthNeedsNoNullAndNoInnerLoop(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(movedLengthProg), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		target         string
		branch, length *regexp.Regexp
	}{
		{"x86-64-linux", regexp.MustCompile(`(?m)^\s+j[a-z]+ \.L\S+$`), regexp.MustCompile(`(?m)^\s+movq 0\(%r[a-z0-9]+\), %r[a-z0-9]+$`)},
		{"arm64-linux", regexp.MustCompile(`(?m)^\s+b\.[a-z]+ \.L\S+$`), regexp.MustCompile(`(?m)^\s+ldr x\d+, \[x\d+(?:, #0)?\]$`)},
	} {
		if out, code := cli.exitOf(t, movedLengthProg, tc.target); code != 0 || out != "11 11 -551665928\n" {
			t.Errorf("%s: exit %d, stderr %q", tc.target, code, out)
		}
		asm, err := os.ReadFile(cli.emit(t, src, tc.target))
		if err != nil {
			t.Fatal(err)
		}
		chosen := functionListing(string(asm), "__fn_chosen")
		if at := tc.branch.FindStringIndex(chosen); at == nil || tc.length.MatchString(chosen[at[1]:]) {
			t.Errorf("%s: the loop of chosen loads the length again:\n%s", tc.target, chosen)
		}
		nested := functionListing(string(asm), "__fn_nested")
		if at := tc.branch.FindStringIndex(nested); at == nil || tc.length.MatchString(nested[:at[0]]) || !tc.length.MatchString(nested[at[1]:]) {
			t.Errorf("%s: the length of nested is in front of the outer loop:\n%s", tc.target, nested)
		}
	}
}
