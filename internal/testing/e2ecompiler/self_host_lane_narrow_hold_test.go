package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// high, wide and the first lane value of masked are not above 255 in a
// lane, and the two values of free and of words are each one side of the
// limit. near has two values that can be 256 or more.
const laneNarrowHoldProg = `import "std/simd";

@noinline function high(a: u16x8, b: u16x8): u8x16 { return simd.narrow_u16x8(simd.shr_u16x8(a, 8), simd.shr_u16x8(b, 9)); }
@noinline function masked(a: u16x8, b: u16x8): u8x16 { return simd.narrow_u16x8(simd.and_u16x8(a, simd.splat_u16x8(255)), simd.min_u16x8(simd.splat_u16x8(200), b)); }
@noinline function wide(a: u8x16): u8x16 { return simd.narrow_u16x8(simd.widen_lo_u8x16(a), simd.widen_hi_u8x16(a)); }
@noinline function near(a: u16x8, b: u16x8): u8x16 { return simd.narrow_u16x8(simd.shr_u16x8(a, 7), simd.and_u16x8(b, simd.splat_u16x8(256))); }
@noinline function free(a: u16x8, b: u16x8): u8x16 { return simd.narrow_u16x8(a, simd.shr_u16x8(b, 24)); }
@noinline function words(a: u32x4, b: u32x4): u16x8 { return simd.narrow_u32x4(simd.shr_u32x4(a, 16), simd.shr_u32x4(b, 15)); }

function main(): i32 {
  let a = __u16x8_of(0, 255, 256, 257, 4660, 32767, 32768, 65535);
  let b = __u16x8_of(65535, 511, 512, 300, 200, 199, 1, 0);
  let h = high(a, b);
  if (__u8x16_lane(h, 0) != 0 as u8 || __u8x16_lane(h, 2) != 1 as u8 || __u8x16_lane(h, 4) != 18 as u8 || __u8x16_lane(h, 7) != 255 as u8 || __u8x16_lane(h, 8) != 127 as u8 || __u8x16_lane(h, 10) != 1 as u8) { return 1; }
  let m = masked(a, b);
  if (__u8x16_lane(m, 1) != 255 as u8 || __u8x16_lane(m, 2) != 0 as u8 || __u8x16_lane(m, 3) != 1 as u8 || __u8x16_lane(m, 7) != 255 as u8 || __u8x16_lane(m, 8) != 200 as u8 || __u8x16_lane(m, 13) != 199 as u8 || __u8x16_lane(m, 14) != 1 as u8) { return 2; }
  let w = wide(m);
  for k in 0..16 {
    if (simd.bitmask_u8x16(simd.eq_u8x16(w, m)) != 65535) { return 3; }
  }
  let n = near(a, b);
  if (__u8x16_lane(n, 4) != 36 as u8 || __u8x16_lane(n, 6) != 255 as u8 || __u8x16_lane(n, 7) != 255 as u8 || __u8x16_lane(n, 8) != 255 as u8 || __u8x16_lane(n, 9) != 255 as u8 || __u8x16_lane(n, 10) != 0 as u8 || __u8x16_lane(n, 11) != 255 as u8) { return 4; }
  let f = free(a, b);
  if (__u8x16_lane(f, 1) != 255 as u8 || __u8x16_lane(f, 2) != 255 as u8 || __u8x16_lane(f, 7) != 255 as u8 || __u8x16_lane(f, 8) != 255 as u8 || __u8x16_lane(f, 9) != 1 as u8 || __u8x16_lane(f, 12) != 0 as u8) { return 5; }
  let x = words(__u32x4_of(4294967295u32, 65536u32, 65535u32, 2147483648u32), __u32x4_of(4294967295u32, 32768u32, 2147483648u32, 0u32));
  if (__u16x8_lane(x, 0) as i32 != 65535 || __u16x8_lane(x, 1) as i32 != 1 || __u16x8_lane(x, 2) as i32 != 0 || __u16x8_lane(x, 3) as i32 != 32768 || __u16x8_lane(x, 4) as i32 != 65535 || __u16x8_lane(x, 5) as i32 != 1 || __u16x8_lane(x, 6) as i32 != 65535 || __u16x8_lane(x, 7) as i32 != 0) { return 6; }
  return 0;
}
`

// An unsigned narrow holds each lane to the largest number of the narrow
// lane. A value whose lanes are not above that number gets no hold: the
// result of a shift, of an and or of a min with a small constant, and of a
// widen. masked has a min of its own.
func TestSelfHostUnsignedNarrowHoldsOnlyAHighLane(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(laneNarrowHoldProg), 0o644); err != nil {
		t.Fatal(err)
	}
	holds := map[string]int{"high": 0, "masked": 1, "wide": 0, "near": 2, "free": 1, "words": 1}
	for _, tc := range []struct{ target, min string }{{"x86-64-linux", "vpminu"}, {"arm64-linux", "umin"}} {
		asm, err := os.ReadFile(cli.emit(t, src, tc.target))
		if err != nil {
			t.Fatal(err)
		}
		for name, want := range holds {
			body := tailCallBody(t, string(asm), name)
			if got := strings.Count(body, tc.min); got != want {
				t.Errorf("%s: %s has %d %s, want %d:\n%s", tc.target, name, got, tc.min, want, body)
			}
		}
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		if stderr, code := cli.exitOf(t, laneNarrowHoldProg, target); code != 0 {
			t.Errorf("%s: exit %d, want 0\n%s", target, code, stderr)
		}
	}
}
