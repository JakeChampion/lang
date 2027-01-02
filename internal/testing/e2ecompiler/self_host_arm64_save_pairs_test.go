package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The loop has more live values than there are registers that a call keeps.
const savePairsProgram = `import "std/i64";
@noinline function fill(n: i64, a: i64, b: i64, c: i64, d: i64, e: i64, f: i64): i64 {
  let out: i64[] = [];
  let p = a; let q = b; let r = c; let s = d; let t = e; let u = f;
  for i in 0..n {
    out = out.append(p * 3 + q);
    p = q + c; q = r - a; r = s ^ d; s = t + b; t = u - e; u = i * f;
  }
  let sum: i64 = 0;
  for v in out { sum = (sum * 31 + v) % 65521; }
  return sum + p * 3 + q * 5 + r * 7 + s * 11 + t * 13 + u * 17 + a + b + c + d + e + f;
}
function main(): i32 {
  print(fill(100, 5, 7, 9, 12, 14, 3).to_string());
  return 0;
}
`

// The registers that a cold call saves go to the frame, and back, in pairs.
func TestSelfHostArm64SavesPairs(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(savePairsProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(cli.emit(t, src, "arm64-linux"))
	if err != nil {
		t.Fatal(err)
	}
	body := tailCallBody(t, string(raw), "fill")
	for _, op := range []string{"stp", "ldp"} {
		if !regexp.MustCompile(`(?m)^\s+` + op + ` x\d+, x\d+, \[sp, #\d+\]$`).MatchString(body) {
			t.Errorf("fill has no %s of two saved registers:\n%s", op, body)
		}
	}
	a, b, c, d, e, f := 5, 7, 9, 12, 14, 3
	p, q, r, s, u, w, sum := a, b, c, d, e, f, 0
	for i := 0; i < 100; i++ {
		sum = (sum*31 + p*3 + q) % 65521
		p, q, r, s, u, w = q+c, r-a, s^d, u+b, w-e, i*f
	}
	want := sum + p*3 + q*5 + r*7 + s*11 + u*13 + w*17 + a + b + c + d + e + f
	_, qemu := arm64Tooling(t)
	out, err := runArm64Bin(qemu, cli.arm64Binary(t, src)).CombinedOutput()
	if got := strings.TrimSpace(string(out)); err != nil || got != strconv.Itoa(want) {
		t.Fatalf("%v: got %s, want %d", err, got, want)
	}
}
