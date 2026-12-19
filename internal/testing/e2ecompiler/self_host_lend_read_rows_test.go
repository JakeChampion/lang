package e2ecompiler

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Each function lends r to functions that read other slots of it, and the
// calls make cycles. The slots that one function reads come from its callees
// in a different sequence on each pass.
const lendReadRowsProg = `struct R { s0: i32[], s1: i32[], s2: i32[], s3: i32[], s4: i32[] }
function f0(r: R, n: i32): i32 {
  if (n <= 0) { return 0; }
  return r.s3.len() + f1(r, n - 1) + f3(r, n - 1) + f4(r, n - 1);
}
function f1(r: R, n: i32): i32 {
  if (n <= 0) { return 0; }
  return f2(r, n - 1) + f4(r, n - 1);
}
function f2(r: R, n: i32): i32 {
  if (n <= 0) { return 0; }
  return r.s2.len() + f0(r, n - 1) + f3(r, n - 1);
}
function f3(r: R, n: i32): i32 {
  if (n <= 0) { return 0; }
  return r.s4.len() + r.s1.len() + f0(r, n - 1) + f0(r, n - 1) + f2(r, n - 1);
}
function f4(r: R, n: i32): i32 {
  if (n <= 0) { return 0; }
  return r.s1.len() + r.s2.len() + f1(r, n - 1) + f3(r, n - 1);
}
function main(): i32 {
  let r = R { s0: [1], s1: [2], s2: [3], s3: [4], s4: [5] };
  print(f0(r, 3).to_string());
  return 0;
}
`

func TestSelfHostLendReadRowsConverge(t *testing.T) {
	h := selfHostCLIForHost(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "lend_read_rows.fern")
	if err := os.WriteFile(src, []byte(lendReadRowsProg), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tg := range h.targets {
		bin := filepath.Join(dir, tg.target+".bin")
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		combined, err := exec.CommandContext(ctx, h.cli, "-target", tg.target, "-o", bin, src, h.stdlib).CombinedOutput()
		cancel()
		if err != nil {
			t.Fatalf("%s: compiling: %v\n%s", tg.target, err, combined)
		}
		cmd := exec.Command(bin)
		if len(tg.runner) > 0 {
			cmd = exec.Command(tg.runner[0], append(tg.runner[1:], bin)...)
		}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: running: %v\n%s", tg.target, err, out)
		}
		if got := strings.TrimSpace(string(out)); got != "13" {
			t.Errorf("%s: printed %q, want 13", tg.target, got)
		}
	}
}
