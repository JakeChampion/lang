package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const inlineGenericMethodProgram = `import "std/result";
trait Num { function of(s: str, k: i32): Result[Self, i32]; }
function work(s: str, k: i32, signed: boolean, limit: i32): (i32, boolean) {
  let v = 0;
  let i = 0;
  if (s.len() == 0) { return (0, false); }
  if (s[0] == 45) {
    if (!signed) { return (0, false); }
    i = 1;
  }
  while (i < s.len()) {
    let d = s[i] as i32 - 48;
    if (d < 0 || d >= k) { return (i, false); }
    v = v * k + d;
    if (v > limit) { return (i, false); }
    i += 1;
  }
  if (s[0] == 45) { return (0 - v, true); }
  return (v, true);
}
impl Num for i32 { function of(s: str, k: i32): Result[Self, i32] { let (v, ok) = work(s, k, true, 100000); return if (ok) { Ok(v) } else { Err(v) }; } }
impl Num for i64 { function of(s: str, k: i32): Result[Self, i32] { let (v, ok) = work(s, k, true, 200000); return if (ok) { Ok(v as i64) } else { Err(v) }; } }
impl Num for u8 { function of(s: str, k: i32): Result[Self, i32] { let (v, ok) = work(s, k, false, 255); return if (ok) { Ok(v as u8) } else { Err(v) }; } }
impl Num for u16 { function of(s: str, k: i32): Result[Self, i32] { let (v, ok) = work(s, k, false, 65535); return if (ok) { Ok(v as u16) } else { Err(v) }; } }
function (s: str) read[T: Num](): Result[T, i32] { return T.of(s, 10); }
@noinline function (s: str) kept[T: Num](other: T): i32 { return s.len(); }
@inline function (xs: T[]) spread(k: i32): i32 {
  let n = 0;
  for i in 0..xs.len() { n = (n ^ i * k) * 31 + (n >> 3) - (i & 7) * 5 + (n & 255) * 3 - (n >> 7 ^ n << 2); n = n & 1023; }
  for i in 0..xs.len() { n = (n ^ i * k) * 31 + (n >> 3) - (i & 7) * 5 + (n & 255) * 3 - (n >> 7 ^ n << 2); n = n & 1023; }
  return n;
}
@noinline function exercise(xs: string[]): i32 {
  let sum = 0;
  for x in xs { sum += x.read[i32]().unwrap_or(7); }
  if (xs.spread(3) == xs.spread(4)) { return 1; }
  return sum + xs[0].kept(1);
}
function main(): i32 {
  return if (exercise(["12", "-3", "1x", "+1", "20"]) == 45) { 0 } else { 1 };
}
`

// A generic method with one call is spliced into its caller, and so is the
// function below it. The calls that the unused implementations of a trait make
// do not count. The attributes of a generic method stay on each instance.
func TestSelfHostInlineGenericMethod(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			out, code := cli.exitOf(t, inlineGenericMethodProgram, target)
			if code != 0 {
				t.Fatalf("exit %d, want 0:\n%s", code, out)
			}
		})
	}
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "inline_generic_method.fern")
	if err := os.WriteFile(src, []byte(inlineGenericMethodProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	for target, call := range map[string]string{"x86-64-linux": "call __fn_", "arm64-linux": "bl __fn_"} {
		path := filepath.Join(dir, target+".s")
		out, err := exec.Command(h.cli, "-target", target, "-emit", "asm", "-o", path, src, h.stdlib).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", target, err, out)
		}
		asm, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		body := condBranchBody(t, string(asm), "exercise")
		for _, name := range []string{"__smm_string_read", "work", "__arrm_spread"} {
			if strings.Contains(body, call+name) {
				t.Errorf("%s still calls %s", target, name)
			}
		}
		if !strings.Contains(body, call+"__smm_string_kept") {
			t.Errorf("%s spliced the @noinline method kept", target)
		}
	}
}
