package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const laneIndexProg = `@noinline function wide(v: i32x4): i64 { __i32x4_lane(v, 1) as i64 }
@noinline function half(v: i16x8): i64 { __i16x8_lane(v, 3) as i64 }
@noinline function pick(xs: i32[], k: i32x4): i32 { xs[__i32x4_lane(k, 0)] - xs[__i32x4_lane(k, 3)] }
function main(): i32 {
  if wide(__i32x4_of(1, -2147483647, 3, 4)) != -2147483647i64 {
    return 1;
  }
  if half(__i16x8_splat(-300 as i16)) != -300i64 {
    return 2;
  }
  if pick([5, 6, 7, 9], __i32x4_of(3, 0, 0, 1)) != 3 {
    return 3;
  }
  0
}
`

// A read of a signed lane fills its register with one instruction, not with
// two shifts.
func TestSelfHostSignedLaneReadHasOneExtension(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(laneIndexProg), 0o644); err != nil {
		t.Fatal(err)
	}
	asm, err := os.ReadFile(cli.emit(t, src, "x86-64-linux"))
	if err != nil {
		t.Fatal(err)
	}
	for name, move := range map[string]string{"wide": "movslq", "half": "movswq", "pick": "movslq"} {
		body := tailCallBody(t, string(asm), name)
		if strings.Contains(body, "sarq") || !strings.Contains(body, move) {
			t.Errorf("%s does not use %s:\n%s", name, move, body)
		}
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		if stderr, code := cli.exitOf(t, laneIndexProg, target); code != 0 {
			t.Errorf("%s: exit %d, want 0\n%s", target, code, stderr)
		}
	}
}
