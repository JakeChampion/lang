package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// fill builds a 64-bit value in a loop, wraps it to u32 and stores it in a
// u32 array. The store reads only the low 32 bits.
const unsignedWrapStoreProg = `@noinline function fill(own out: u32[], input: u8[]): u32[] {
  for k in 0..out.len() {
    let v = 0i64;
    for i in 0..4 { v = v << 8i64 | input[k * 4 + i] as i64; }
    out = out.with(k, v as u32);
  }
  return out;
}
function main(): i32 {
  let input: u8[] = [1u8, 2u8, 3u8, 4u8, 255u8, 254u8, 253u8, 252u8];
  let out: u32[] = [0u32, 0u32];
  out = fill(out, input);
  if (out[0] != 16909060u32) { return 1; }
  if (out[1] != 4294901244u32) { return 2; }
  return 0;
}
`

var (
	wordStore       = regexp.MustCompile(`^str w(\d+), `)
	registerWrite   = regexp.MustCompile(`^[a-z]+ [xw](\d+), `)
	zeroExtendingMv = regexp.MustCompile(`^mov w\d+, w\d+$`)
)

// A wrap to u32 whose one reader is a store of 32 bits emits nothing. On
// arm64 the instruction that last wrote the stored register is then not a
// `mov w, w`.
func TestSelfHostUnsignedWrapBeforeAStoreIsDropped(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(unsignedWrapStoreProg), 0o644); err != nil {
		t.Fatal(err)
	}
	arm, err := os.ReadFile(cli.emit(t, src, "arm64-linux"))
	if err != nil {
		t.Fatal(err)
	}
	body := tailCallBody(t, string(arm), "fill")
	lastWrite := map[string]string{}
	stores := 0
	for _, line := range strings.Split(body, "\n") {
		text := strings.TrimSpace(line)
		if m := wordStore.FindStringSubmatch(text); m != nil {
			stores++
			if zeroExtendingMv.MatchString(lastWrite[m[1]]) {
				t.Errorf("arm64: fill wraps register %s with %q before it stores 32 bits of it:\n%s", m[1], lastWrite[m[1]], body)
			}
			continue
		}
		if m := registerWrite.FindStringSubmatch(text); m != nil {
			lastWrite[m[1]] = text
		}
	}
	if stores == 0 {
		t.Fatalf("arm64: fill has no store of a w register, so the test does not see the store:\n%s", body)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		if stderr, code := cli.exitOf(t, unsignedWrapStoreProg, target); code != 0 {
			t.Errorf("%s: exit %d, want 0\n%s", target, code, stderr)
		}
	}
}
