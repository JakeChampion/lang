package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Each lane of the index of column is below 16. An index of loose can be
// 16, and a lane of 16 bits of bytes can be above 15 where its two bytes
// are not.
const laneSmallIndexProg = `@noinline function column(t: u8x16, v: u16x8): u8x16 {
  let col = __u16x8_shr(v, 12);
  return __u8x16_swizzle(t, __u16x8_narrow(col, __u16x8_min(col + __u16x8_splat(1), __u16x8_splat(15))));
}
@noinline function loose(t: u8x16, v: u16x8): u8x16 {
  let col = __u16x8_shr(v, 12);
  return __u8x16_swizzle(t, __u16x8_narrow(col, col + __u16x8_splat(1)));
}
@noinline function bytes(t: u8x16, v: u16x8): u8x16 {
  return __u8x16_swizzle(t, __u16x8_narrow(__u16x8_and(v, __u16x8_splat(3855)), __u16x8_shr(v, 11)));
}
function main(): i32 {
  let t = __u8x16_of(100 as u8, 101 as u8, 102 as u8, 103 as u8, 104 as u8, 105 as u8, 106 as u8, 107 as u8, 108 as u8, 109 as u8, 110 as u8, 111 as u8, 112 as u8, 113 as u8, 114 as u8, 115 as u8);
  let v = __u16x8_of(0, 4096, 8191, 61439, 61440, 65535, 3855, 32768);
  let c = column(t, v);
  if (__u8x16_lane(c, 0) != 100 as u8 || __u8x16_lane(c, 2) != 101 as u8 || __u8x16_lane(c, 3) != 114 as u8 || __u8x16_lane(c, 5) != 115 as u8 || __u8x16_lane(c, 8) != 101 as u8 || __u8x16_lane(c, 11) != 115 as u8 || __u8x16_lane(c, 13) != 115 as u8 || __u8x16_lane(c, 15) != 109 as u8) { return 1; }
  let l = loose(t, v);
  if (__u8x16_lane(l, 5) != 115 as u8 || __u8x16_lane(l, 11) != 115 as u8 || __u8x16_lane(l, 12) != 0 as u8 || __u8x16_lane(l, 13) != 0 as u8 || __u8x16_lane(l, 15) != 109 as u8) { return 2; }
  let b = bytes(t, v);
  if (__u8x16_lane(b, 0) != 100 as u8 || __u8x16_lane(b, 1) != 100 as u8 || __u8x16_lane(b, 2) != 0 as u8 || __u8x16_lane(b, 6) != 0 as u8 || __u8x16_lane(b, 8) != 100 as u8 || __u8x16_lane(b, 9) != 102 as u8 || __u8x16_lane(b, 13) != 0 as u8 || __u8x16_lane(b, 15) != 0 as u8) { return 3; }
  return 0;
}
`

// On x86-64 a swizzle adds no clamp to an index that a narrow makes from
// lanes of 16 bits that are each below 16.
func TestSelfHostSwizzleIndexFromSmallWideLanes(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(laneSmallIndexProg), 0o644); err != nil {
		t.Fatal(err)
	}
	asm, err := os.ReadFile(cli.emit(t, src, "x86-64-linux"))
	if err != nil {
		t.Fatal(err)
	}
	for name, clamp := range map[string]bool{"column": false, "loose": true, "bytes": true} {
		body := tailCallBody(t, string(asm), name)
		if got := strings.Contains(body, "vpaddusb .L"); got != clamp {
			t.Errorf("%s: clamp is %v, want %v:\n%s", name, got, clamp, body)
		}
		if got := strings.Count(body, "vpminuw"); got != 1 {
			t.Errorf("%s has %d vpminuw, want 1:\n%s", name, got, body)
		}
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		if stderr, code := cli.exitOf(t, laneSmallIndexProg, target); code != 0 {
			t.Errorf("%s: exit %d, want 0\n%s", target, code, stderr)
		}
	}
}
