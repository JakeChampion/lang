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

// defaultArgsProgram has n functions with a default parameter. Each calls
// the one before it and leaves the default out, so the fill of default
// arguments looks up one callee for each function.
func defaultArgsProgram(n int) string {
	var b strings.Builder
	b.WriteString("function h0(x: i32, d: i32 = 1): i32 { return x + d; }\n")
	for i := 1; i < n; i++ {
		fmt.Fprintf(&b, "function h%d(x: i32, d: i32 = 2): i32 { return h%d(x) + d; }\n", i, i-1)
	}
	fmt.Fprintf(&b, "function main(): i32 { return h%d(1) %% 256; }\n", n-1)
	return b.String()
}

// The time to fill default arguments must grow with the count of calls, not
// with the count of calls times the count of functions (#14578).
func TestSelfHostDefaultArgsFillInLinearTime(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	fastest := func(t *testing.T, src string) time.Duration {
		t.Helper()
		path := filepath.Join(t.TempDir(), "defaults.fern")
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		best := time.Duration(0)
		for range 3 {
			if took := compilerTime(t, cli, "-check", path, stdlib); best == 0 || took < best {
				best = took
			}
		}
		return best
	}
	// The time above a program with no functions, so the start of the
	// compiler does not hide a square law.
	base := fastest(t, "function main(): i32 { return 0; }\n")
	short := max(fastest(t, defaultArgsProgram(1000))-base, time.Millisecond)
	long := fastest(t, defaultArgsProgram(32000)) - base
	t.Logf("no functions: %v, 1000 functions: +%v, 32000 functions: +%v", base, short, long)
	// 32 times the functions gives 32 for a linear time, 181 for the power
	// 1.5 and 1024 for a square law. The long program does not fit in the
	// caches of the processor, so the linear compiler gives 34 to 63.
	if long > 181*short {
		t.Errorf("1000 functions take %v and 32000 functions take %v: the time grows faster than the count of functions", short, long)
	}
}
