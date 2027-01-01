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

// blockReadsProgram has one function that reads n different elements of an
// array in one block, so the merge of equal reads keeps n reads for that block.
func blockReadsProgram(n int) string {
	var b strings.Builder
	b.WriteString("function f(a: i32[]): i32 {\n  let s = 0;\n")
	for i := range n {
		fmt.Fprintf(&b, "  s = s ^ a[%d];\n", i)
	}
	b.WriteString("  return s;\n}\n")
	fmt.Fprintf(&b, "function main(): i32 { return f(__alloc_i32(%d)) %% 256; }\n", max(n, 1))
	return b.String()
}

// The time to merge the equal reads of a block must grow with the count of
// reads, not with its square (#14578).
func TestSelfHostBlockReadsMergeInLinearTime(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	dir := t.TempDir()
	var paths []string
	for i, n := range []int{0, 8000, 32000} {
		path := filepath.Join(dir, fmt.Sprintf("reads%d.fern", i))
		if err := os.WriteFile(path, []byte(blockReadsProgram(n)), 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	// The time above a program with no reads, so the start of the compiler
	// does not hide a square law.
	base, short, long, over := growthTimes(8, func(i int) time.Duration {
		return compilerTime(t, cli, "-o", filepath.Join(dir, "reads"), paths[i], stdlib)
	})
	t.Logf("no reads: %v, 8000 reads: +%v, 32000 reads: +%v", base, short, long)
	// Four times the reads gives 4 for a linear time, 8 for the power 1.5
	// and 16 for a square law.
	if over {
		t.Errorf("8000 reads take %v and 32000 reads take %v: the time grows faster than the count of reads", short, long)
	}
}
