package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const laneSplatWrapProg = `// The sum can pass the range of an i32. Each lane keeps its low bits.
@noinline function fill16(a: i32, b: i32): u16x8 { return __u16x8_splat(a + b); }
@noinline function fill8(a: i32, b: i32): u8x16 { return __u8x16_splat((a * b) as u8); }
@noinline function fill32(a: i32, b: i32): i32x4 { return __i32x4_splat(a - b); }
@noinline function put(v: i32x4, a: i32, b: i32): i32x4 { return __i32x4_of(__i32x4_lane(v, 0), a + b, __i32x4_lane(v, 2), a - b); }
// The sum is also a number of 64 bits, so it keeps its sign.
@noinline function both(a: i32, b: i32): i64 { let s = a + b; return __i32x4_lane(__i32x4_splat(s), 1) as i64 + s as i64; }
function main(): i32 {
  if (__u16x8_lane(fill16(2147483647, 5), 3) as i32 != 4 || __u16x8_lane(fill16(-70000, 1), 7) as i32 != 61073) { return 1; }
  if (__u8x16_lane(fill8(1000, 1000), 9) != 64 as u8) { return 2; }
  if (__i32x4_lane(fill32(-2147483647, 2), 2) != 2147483647) { return 3; }
  let p = put(__i32x4_splat(7), 2147483647, 1);
  if (__i32x4_lane(p, 0) != 7 || __i32x4_lane(p, 1) != -2147483647 - 1 || __i32x4_lane(p, 3) != 2147483646) { return 4; }
  if (both(2147483647, 1) != -4294967296i64) { return 5; }
  return 0;
}
`

// A splat and a lane replace read one lane of their number, so a number
// that only they read gets no sign extension. The sum of both is a number
// of 64 bits also, and it keeps its extension.
func TestSelfHostSplatOperandNeedsNoWrap(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(laneSplatWrapProg), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ target, wrap string }{{"x86-64-linux", "movslq"}, {"arm64-linux", "sxtw"}} {
		asm, err := os.ReadFile(cli.emit(t, src, tc.target))
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"fill16", "fill8", "fill32", "put"} {
			if body := tailCallBody(t, string(asm), name); strings.Contains(body, tc.wrap) {
				t.Errorf("%s: %s extends a number that a lane reads:\n%s", tc.target, name, body)
			}
		}
		if body := tailCallBody(t, string(asm), "both"); !strings.Contains(body, tc.wrap) {
			t.Errorf("%s: both does not extend its sum:\n%s", tc.target, body)
		}
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		if stderr, code := cli.exitOf(t, laneSplatWrapProg, target); code != 0 {
			t.Errorf("%s: exit %d, want 0\n%s", target, code, stderr)
		}
	}
}
