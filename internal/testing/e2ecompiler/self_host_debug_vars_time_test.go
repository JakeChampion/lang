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

// assignmentsProgram has one function that assigns one variable n times, so
// the variable has n values and each one gets a row of debug information.
func assignmentsProgram(n int) string {
	var b strings.Builder
	b.WriteString("function f(x: i32): i32 {\n  let t = x;\n")
	for i := range n {
		fmt.Fprintf(&b, "  t = (t * 31 + %d) %% 65521;\n", i)
	}
	b.WriteString("  return t;\n}\n")
	b.WriteString("import \"std/process\";\n\nfunction main(): i32 { return f(process.arguments().len()) % 256; }\n")
	return b.String()
}

// The time to write the variable rows of a -g build must grow with the count
// of values of a variable, not with its square (#14578).
func TestSelfHostDebugVarsInLinearTime(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	dir := t.TempDir()
	var paths []string
	for i, n := range []int{0, 4000, 16000} {
		path := filepath.Join(dir, fmt.Sprintf("vars%d.fern", i))
		if err := os.WriteFile(path, []byte(assignmentsProgram(n)), 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	// The time above a program with no assignments, so the start of the
	// compiler does not hide a square law.
	base, short, long, over := growthTimes(8, func(i int) time.Duration {
		return compilerTime(t, cli, "-g", "-o", filepath.Join(dir, "vars"), paths[i], stdlib)
	})
	t.Logf("no assignments: %v, 4000 assignments: +%v, 16000 assignments: +%v", base, short, long)
	// Four times the assignments gives 4 for a linear time, 8 for the power
	// 1.5 and 16 for a square law.
	if over {
		t.Errorf("4000 assignments take %v and 16000 assignments take %v: the time grows faster than the count of assignments", short, long)
	}
}
