package e2ecompiler

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// A function with 16,000 if statements has about 48,000 blocks. The compiler
// must hold no table of block by block for it.
func TestSelfHostFunctionOfManyBlocksCompiles(t *testing.T) {
	_, runner := x86_64Tooling(t)
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	const arms = 16000
	var b strings.Builder
	b.WriteString("@noinline\nfunction pick(k: i32): i32 {\n")
	for i := range arms {
		fmt.Fprintf(&b, "  if (k == %d) { return %d; }\n", i, i*7%1000)
	}
	b.WriteString("  return -1;\n}\n")
	fmt.Fprintf(&b, "import \"std/process\";\n\nfunction main(): i32 {\n  print(pick(%d + process.arguments().len() * 0).to_string() + \" \" + pick(-5).to_string());\n  return 0;\n}\n", arms-2)
	dir := t.TempDir()
	path := filepath.Join(dir, "arms.fern")
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "arms")
	cmd := exec.Command(cli, "-target", "x86-64-linux", "-o", bin, path, stdlib)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compile: %v\n%s", err, out)
	}
	// Linux gives the peak in kilobytes. A table of block by block has more
	// than 2 GB.
	if peak := cmd.ProcessState.SysUsage().(*syscall.Rusage).Maxrss; peak > 1<<20 {
		t.Errorf("the compiler used %d MB", peak>>10)
	}
	out, err := runX86_64Bin(runner, bin).CombinedOutput()
	if err != nil {
		t.Fatalf("run: %v\n%s", err, out)
	}
	if want := fmt.Sprintf("%d -1\n", (arms-2)*7%1000); string(out) != want {
		t.Errorf("got %q, want %q", out, want)
	}
}
