package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const laneSelectSplatProg = `@noinline function pick8(a: u8x16, b: u8x16, m: u8x16): u8x16 { return __u8x16_select(a, b, m); }
@noinline function pick32(a: i32x4, b: i32x4, m: i32x4): i32x4 { return __i32x4_select(a, b, m); }
@noinline function all8(x: u8): u8x16 { return __u8x16_splat(x); }
@noinline function all16(x: i32): u16x8 { return __u16x8_splat(x); }
@noinline function all32(x: i32): i32x4 { return __i32x4_splat(x); }
function main(): i32 {
  let a = all8(200 as u8);
  let b = all8(7 as u8);
  let m = __u8x16_of(255 as u8, 0 as u8, 15 as u8, 240 as u8, 255 as u8, 0 as u8, 255 as u8, 0 as u8, 255 as u8, 0 as u8, 255 as u8, 0 as u8, 255 as u8, 0 as u8, 1 as u8, 254 as u8);
  let p = pick8(a, b, m);
  if (__u8x16_lane(p, 0) != 200 as u8 || __u8x16_lane(p, 1) != 7 as u8 || __u8x16_lane(p, 2) != 8 as u8 || __u8x16_lane(p, 3) != 199 as u8) { return 1; }
  if (__u8x16_lane(p, 14) != 6 as u8 || __u8x16_lane(p, 15) != 201 as u8) { return 2; }
  if (__u8x16_lane(pick8(m, m, a), 2) != 15 as u8 || __u8x16_lane(pick8(a, a, a), 9) != 200 as u8) { return 3; }
  let q = pick32(all32(-5), all32(1000000), __i32x4_of(-1, 0, 65535, -65536));
  if (__i32x4_lane(q, 0) != -5 || __i32x4_lane(q, 1) != 1000000 || __i32x4_lane(q, 2) != 1048571 || __i32x4_lane(q, 3) != -48576) { return 4; }
  let w = all16(65535 + 300);
  if (__u16x8_lane(w, 0) as i32 != 299 || __u16x8_lane(w, 7) as i32 != 299) { return 5; }
  if (__u8x16_lane(a, 0) != 200 as u8 || __u8x16_lane(a, 15) != 200 as u8 || __i32x4_lane(all32(-7), 3) != -7) { return 6; }
  return 0;
}
`

// On x86-64 a lane select is three instructions with three operands, and it
// copies no operand. A splat of a value that is not a constant is a move and
// one broadcast.
func TestSelfHostLaneSelectAndSplatShape(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(laneSelectSplatProg), 0o644); err != nil {
		t.Fatal(err)
	}
	asm, err := os.ReadFile(cli.emit(t, src, "x86-64-linux"))
	if err != nil {
		t.Fatal(err)
	}
	for name, suffix := range map[string]string{"pick8": "pd", "pick32": "ps"} {
		body := tailCallBody(t, string(asm), name)
		want := regexp.MustCompile(`vand` + suffix + ` %xmm\d+, %xmm\d+, %xmm2\n\s+vandn` + suffix + ` %xmm\d+, %xmm\d+, (%xmm\d+)\n\s+vor` + suffix + ` %xmm2, (%xmm\d+), (%xmm\d+)\n`)
		got := want.FindStringSubmatch(body)
		if got == nil || got[1] != got[2] || got[2] != got[3] {
			t.Errorf("%s is not the three instructions of a select:\n%s", name, body)
		}
		if strings.Contains(body, " %xmm1\n") {
			t.Errorf("%s copies an operand to %%xmm1:\n%s", name, body)
		}
	}
	for name, lanes := range map[string]string{"all8": "b", "all16": "w", "all32": "d"} {
		body := tailCallBody(t, string(asm), name)
		if !regexp.MustCompile(`movd %e\w+, (%xmm\d+)\n\s+vpbroadcast` + lanes + ` (%xmm\d+), (%xmm\d+)\n`).MatchString(body) {
			t.Errorf("%s is not a move and a broadcast:\n%s", name, body)
		}
		if strings.Contains(body, "pshuf") || strings.Contains(body, "punpck") {
			t.Errorf("%s has a shuffle:\n%s", name, body)
		}
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		if stderr, code := cli.exitOf(t, laneSelectSplatProg, target); code != 0 {
			t.Errorf("%s: exit %d, want 0\n%s", target, code, stderr)
		}
	}
}
