package e2ecompiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const lentByteViewProgram = `import "std/string";
struct Held { bytes: [u8] }
@noinline function byte_of(b: [u8], i: i32): i32 { return b[i] as i32; }
@noinline function text(n: i32): string { return "fern" + n.to_string(); }
@noinline function keep(b: [u8]): i32 { let h = [b, b]; return h[0][0] as i32 + h[1].len(); }
@noinline function same(b: [u8]): [u8] { return b; }
@noinline function calls(s: string): i32 {
  let sum = 0;
  for i in 0..s.len() { sum += byte_of(s.as_bytes(), i); }
  return sum;
}
@noinline function last_read(n: i32): i32 {
  let s = text(n);
  let b = s.as_bytes();
  let first = byte_of(b, 0);
  return first + byte_of(b, b.len() - 1) + b[1] as i32;
}
@noinline function temporary(n: i32): i32 { return byte_of(text(n).as_bytes(), 3); }
@noinline function stored(n: i32): i32 {
  let s = text(n);
  let h = Held { bytes: s.as_bytes() };
  return byte_of(h.bytes, 2) + keep(s.as_bytes());
}
@noinline function handed(n: i32): i32 {
  let s = text(n);
  return byte_of(same(s.as_bytes()), 0);
}
@noinline function chosen(n: i32, left: boolean): i32 {
  let a = text(n);
  let c = text(n * 10);
  let b = if (left) { a.as_bytes() } else { c.as_bytes() };
  return b.len() + byte_of(b, 4);
}
function main(): i32 {
  for n in 0..9 {
    if (calls(text(n)) != 102 + 101 + 114 + 110 + 48 + n) { return 1; }
    if (last_read(n) != 102 + 48 + n + 101) { return 2; }
    if (temporary(n) != 110) { return 3; }
    if (stored(n) != 114 + 102 + 5) { return 4; }
    if (handed(n) != 102) { return 5; }
    if (chosen(n + 1, true) != 5 + 49 + n || chosen(n + 1, false) != 6 + 49 + n) { return 6; }
  }
  return 0;
}
`

// A byte view that each use reads in one instruction borrows its string: no
// count goes up for it, and no release follows. A view that a value holds, a
// function takes or a join selects keeps its count.
func TestSelfHostLentByteView(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOf(t, lentByteViewProgram, target, "FERN_SANITIZE=1", "FERN_LEAKCHECK=1")
			if code != 0 {
				t.Fatalf("exit %d, want 0:\n%s", code, stderr)
			}
			assertBalancedCensus(t, stderr)
		})
	}
	src := filepath.Join(t.TempDir(), "lent_byte_view.fern")
	if err := os.WriteFile(src, []byte(lentByteViewProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		asm, err := os.ReadFile(cli.emit(t, src, target))
		if err != nil {
			t.Fatal(err)
		}
		body := condBranchBody(t, string(asm), "calls")
		for _, op := range []string{"__sem_view_release", "__fern_rc_inc"} {
			if strings.Contains(body, op) {
				t.Errorf("%s: calls counts the view through %s:\n%s", target, op, body)
			}
		}
	}
}
