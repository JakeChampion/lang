package e2ecompiler

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// loopNestProgram has 24 functions with n ranges each, one in the other. One
// function compiles in too short a time to measure.
func loopNestProgram(n int) string {
	var b strings.Builder
	for f := range 24 {
		fmt.Fprintf(&b, "function f%d(t: i32): i32 {\n%s}\n", f, loopNest(n))
	}
	b.WriteString("function main(): i32 {\n  let t = (args().len() as i32);\n")
	for f := range 24 {
		fmt.Fprintf(&b, "  t += f%d(t);\n", f)
	}
	b.WriteString("  return t & 1;\n}\n")
	return b.String()
}

func loopNest(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "  for k%d in 0..t {\n", i)
	}
	if n > 0 {
		b.WriteString("  t ^= k0;\n")
	}
	b.WriteString(strings.Repeat("  }\n", n))
	b.WriteString("  return t & 1;\n")
	return b.String()
}

// A pass that reads the body of each loop on its own reads the innermost
// statement one time for each loop around it (#22815).
func TestSelfHostLoopNestCompileTime(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	dir := t.TempDir()
	var paths []string
	for _, n := range []int{0, 60, 240} {
		path := filepath.Join(dir, fmt.Sprintf("nest%d.fern", n))
		if err := os.WriteFile(path, []byte(loopNestProgram(n)), 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		base, short, long, over := growthTimes(10, func(i int) time.Duration {
			return compilerTime(t, cli, "-target", target, "-o", filepath.Join(dir, "nest"), paths[i], stdlib)
		})
		t.Logf("%s: no loops: %v, 60 levels: +%v, 240 levels: +%v (%.1f times)", target, base, short, long, float64(long)/float64(short))
		// Four times the depth gives 5 to 7, and 11 to 16 when many
		// passes read each body on its own.
		if over {
			t.Errorf("%s: 60 levels take %v and 240 levels take %v: the time grows faster than the depth", target, short, long)
		}
	}
}
