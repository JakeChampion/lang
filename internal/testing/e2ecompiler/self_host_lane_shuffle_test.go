package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

const laneShuffleProg = `@noinline
function last(v: f32x4): f32x4 {
  let h = __f32x4_zip_hi(v, v);
  return __f32x4_zip_hi(h, h);
}

@noinline
function second(v: f32x4): f32x4 {
  let l = __f32x4_zip_lo(v, v);
  return __f32x4_zip_hi(l, l);
}

@noinline
function up(v: f32x4): f32x4 {
  return __f32x4_zip_lo(__f32x4_splat(0.0f32), __f32x4_zip_lo(v, __f32x4_swap_halves(v)));
}

@noinline
function down(v: f32x4): f32x4 {
  return __f32x4_zip_hi(__f32x4_zip_lo(v, __f32x4_swap_halves(v)), __f32x4_splat(0.0f32));
}

// The minus zero is not zero, so no shift gives these lanes.
@noinline
function signed_zero(v: f32x4): f32x4 {
  return __f32x4_zip_lo(__f32x4_splat(-0.0f32), __f32x4_zip_lo(v, __f32x4_swap_halves(v)));
}

function shows(v: f32x4, a: u32, b: u32, c: u32, d: u32): boolean {
  let x = __f32x4_to_bits(v);
  return __u32x4_lane(x, 0) == a && __u32x4_lane(x, 1) == b && __u32x4_lane(x, 2) == c && __u32x4_lane(x, 3) == d;
}

function main(): i32 {
  let v = __f32x4_from_bits(__u32x4_of(1u32, 2u32, 3u32, 4u32));
  if (!shows(last(v), 4u32, 4u32, 4u32, 4u32)) {
    return 1;
  }
  if (!shows(second(v), 2u32, 2u32, 2u32, 2u32)) {
    return 2;
  }
  if (!shows(up(v), 0u32, 1u32, 0u32, 3u32)) {
    return 3;
  }
  if (!shows(down(v), 2u32, 0u32, 4u32, 0u32)) {
    return 4;
  }
  if (!shows(signed_zero(v), 2147483648u32, 1u32, 2147483648u32, 3u32)) {
    return 5;
  }
  return 0;
}
`

// Permutes of permutes that give one lane in each place, or the half of each
// 64-bit lane beside a zero, are one instruction.
func TestSelfHostLaneShufflesJoin(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(laneShuffleProg), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		target, moves string
		want          map[string]string
	}{
		{"x86-64-linux", `(?m)^\s+(vpunpck\w+|vshufps|pshufd|vpsllq|vpsrlq) (?:(\$\d+), )?`, map[string]string{
			"last": "pshufd $255", "second": "pshufd $85", "up": "vpsllq $32", "down": "vpsrlq $32"}},
		{"arm64-linux", `(?m)^\s+(zip\d|ext|rev64|shl|ushr|dup) v\d+\.\w+, v\d+\.(?:s|\w+, )(\[\d\]|#32)?`, map[string]string{
			"last": "dup [3]", "second": "dup [1]", "up": "shl #32", "down": "ushr #32"}},
	} {
		asm, err := os.ReadFile(cli.emit(t, src, tc.target))
		if err != nil {
			t.Fatal(err)
		}
		re := regexp.MustCompile(tc.moves)
		for fn, want := range tc.want {
			body := functionListing(string(asm), "__fn_"+fn)
			got := re.FindAllStringSubmatch(body, -1)
			if len(got) != 1 || got[0][1]+" "+got[0][2] != want {
				t.Errorf("%s: %s permutes with %v, want one %q:\n%s", tc.target, fn, got, want, body)
			}
		}
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		if stderr, code := cli.exitOf(t, laneShuffleProg, target); code != 0 {
			t.Errorf("%s: exit %d, want 0\n%s", target, code, stderr)
		}
	}
}
