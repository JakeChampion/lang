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

// The time to compile closures of one function type must grow with their
// count, not with the square of the count. Each closure has its own
// environment type, and each function that takes the function type reads the
// row of each closure. Four times the closures may take eight times the time.
func TestSelfHostClosuresOfOneTypeCompileInLinearTime(t *testing.T) {
	const takers = 400
	program := func(closures int) string {
		var b strings.Builder
		for j := range takers {
			fmt.Fprintf(&b, "function g%d(f: (i32) => i32): i32 { return f(%d); }\n", j, j)
		}
		b.WriteString("function main(): i32 {\n  let t = 0;\n")
		for i := range closures {
			fmt.Fprintf(&b, "  let k%d = %d; t = t + g%d((x: i32): i32 => x + k%d);\n", i, i, i%takers, i)
		}
		b.WriteString("  return t % 7;\n}\n")
		return b.String()
	}
	const closures = 400
	short, long := compileGrowth(t, program, closures)
	// Four times the count gives 4 for a linear time and 16 for a square law.
	if long > 8*short {
		t.Errorf("%d closures take %v and %d closures take %v: the time grows faster than the count", closures, short, 4*closures, long)
	}
}

// The same law holds when each closure captures an array, so each environment
// has a child to drop. The drop of a function value of a type that has many
// such environments calls one helper. The tests of the environments are not
// written at each drop site.
func TestSelfHostClosuresWithDroppedCapturesCompileInLinearTime(t *testing.T) {
	const takers = 400
	program := func(closures int) string {
		var b strings.Builder
		for j := range takers {
			fmt.Fprintf(&b, "function g%d(f: (i32) => i32): i32 { return f(%d); }\n", j, j)
		}
		b.WriteString("function main(): i32 {\n  let t = 0;\n")
		for i := range closures {
			fmt.Fprintf(&b, "  let k%d = args(); t = t + g%d((x: i32): i32 => x + k%d.len());\n", i, i%takers, i)
		}
		b.WriteString("  return t % 7;\n}\n")
		return b.String()
	}
	const closures = 400
	short, long := compileGrowth(t, program, closures)
	if long > 8*short {
		t.Errorf("%d closures take %v and %d closures take %v: the time grows faster than the count", closures, short, 4*closures, long)
	}
}

// The time to compile a function that calls different functions must grow
// with the count of the callees, not with the square of the count. Four
// times the callees may take eight times the time.
func TestSelfHostDifferentCalleesCompileInLinearTime(t *testing.T) {
	program := func(callees int) string {
		var b strings.Builder
		for j := range callees {
			fmt.Fprintf(&b, "function h%d(x: i32, y: i32): i32 { return x * 2 + y + %d; }\n", j, j)
		}
		b.WriteString("function main(): i32 {\n  let t = args().len();\n")
		for j := range callees {
			fmt.Fprintf(&b, "  t = h%d(t, %d) %% 1000003;\n", j, j)
		}
		b.WriteString("  print(t);\n  return 0;\n}\n")
		return b.String()
	}
	const callees = 1500
	short, long := compileGrowth(t, program, callees)
	if long > 8*short {
		t.Errorf("%d callees take %v and %d callees take %v: the time grows faster than the count", callees, short, 4*callees, long)
	}
}

// compileGrowth compiles the programs of no items, of n items and of 4*n
// items. It gives the time that n items add and the time that 4*n items add.
func compileGrowth(t *testing.T, program func(int) string, n int) (time.Duration, time.Duration) {
	t.Helper()
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	dir := t.TempDir()
	out := filepath.Join(dir, "out")
	var paths []string
	for i, count := range []int{0, n, 4 * n} {
		path := filepath.Join(dir, fmt.Sprintf("program%d.fern", i))
		if err := os.WriteFile(path, []byte(program(count)), 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	// Each round compiles the three programs in turn, so a period of load on
	// the machine slows each of them and not only one.
	best := make([]time.Duration, len(paths))
	for range 3 {
		for i, path := range paths {
			if took := cpuTime(t, cli, "-target", "x86-64-linux", "-o", out, path, stdlib); best[i] == 0 || took < best[i] {
				best[i] = took
			}
		}
	}
	short := max(best[1]-best[0], time.Millisecond)
	long := best[2] - best[0]
	t.Logf("no items: %v, %d items: +%v, %d items: +%v", best[0], n, short, 4*n, long)
	return short, long
}
