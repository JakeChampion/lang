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

// loopNestProgram has one function with n ranges, each in the one before.
func loopNestProgram(n int) string {
	var b strings.Builder
	b.WriteString("function main(): i32 {\n  let t = (args().len() as i32);\n")
	for i := range n {
		fmt.Fprintf(&b, "  for k%d in 0..t {\n", i)
	}
	if n > 0 {
		b.WriteString("  t ^= k0;\n")
	}
	b.WriteString(strings.Repeat("  }\n", n))
	b.WriteString("  return t & 1;\n}\n")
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
		base, short, long, over := growthTimes(9, func(i int) time.Duration {
			return compilerTime(t, cli, "-target", target, "-o", filepath.Join(dir, "nest"), paths[i], stdlib)
		})
		t.Logf("%s: no loops: %v, 60 levels: +%v, 240 levels: +%v (%.1f times)", target, base, short, long, float64(long)/float64(short))
		// Four times the depth gives about 6.6, and 12 or more when many
		// passes read each body on its own.
		if over {
			t.Errorf("%s: 60 levels take %v and 240 levels take %v: the time grows faster than the depth", target, short, long)
		}
	}
}
