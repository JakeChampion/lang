package e2e

import (
	"github.com/jakechampion/lang/internal/testing/e2eharness"
	"strconv"
	"strings"
	"testing"
)

func heapBumpGrowthSrc(n string) string {
	return `function main(): i32 {
    let before: i32 = (__heap_bump_bytes() as i32);
    let i: i32 = 0;
    let sum: i32 = 0;
    while (i < ` + n + `) {
        let row: i32[] = [i, i + 1, i + 2];
        sum = sum + row[0];
        i = i + 1;
    }
    print(((__heap_bump_bytes() as i32) - before).to_string());
    return 0;
}`
}

const heapBumpZeroSrc = `function main(): i32 {
    print((__heap_bump_bytes() as i32).to_string());
    return 0;
}`

func TestX86_64HeapBumpBounded(t *testing.T) {
	e2eharness.HeapBoxes(t)
	if got := heapWorkingSet(t, compileAndRunX86_64FreeOn, heapBumpZeroSrc); got != 0 {
		t.Errorf("no-alloc program should report 0 bump bytes, got %d", got)
	}
	small := heapWorkingSet(t, compileAndRunX86_64FreeOn, heapBumpGrowthSrc("50"))
	large := heapWorkingSet(t, compileAndRunX86_64FreeOn, heapBumpGrowthSrc("5000"))
	if small != large {
		t.Errorf("bump growth should be bounded (reclaim): N=50 -> %d, N=5000 -> %d (a leak would grow with N)", small, large)
	}
	if small == 0 {
		t.Errorf("expected a non-zero bounded high-water (one block), got 0")
	}
}

func TestArm64HeapBumpBounded(t *testing.T) {
	e2eharness.HeapBoxes(t)
	if got := heapWorkingSet(t, compileAndRunArm64FreeOn, heapBumpZeroSrc); got != 0 {
		t.Errorf("no-alloc program should report 0 bump bytes, got %d", got)
	}
	small := heapWorkingSet(t, compileAndRunArm64FreeOn, heapBumpGrowthSrc("50"))
	large := heapWorkingSet(t, compileAndRunArm64FreeOn, heapBumpGrowthSrc("5000"))
	if small != large {
		t.Errorf("bump growth should be bounded (reclaim): N=50 -> %d, N=5000 -> %d", small, large)
	}
	if small == 0 {
		t.Errorf("expected a non-zero bounded high-water (one block), got 0")
	}
}

func TestWASMHeapBumpBounded(t *testing.T) {
	e2eharness.HeapBoxes(t)
	if got := heapWorkingSet(t, runWasmOutput, heapBumpZeroSrc); got != 0 {
		t.Errorf("no-alloc program should report 0 bump bytes, got %d", got)
	}
	small := heapWorkingSet(t, runWasmOutput, heapBumpGrowthSrc("50"))
	large := heapWorkingSet(t, runWasmOutput, heapBumpGrowthSrc("5000"))
	if small != large {
		t.Errorf("bump growth should be bounded (reclaim): N=50 -> %d, N=5000 -> %d", small, large)
	}
	if small == 0 {
		t.Errorf("expected a non-zero bounded high-water (one block), got 0")
	}
}

func mustRunX86_64FreeOn(t *testing.T, src string) int {
	t.Helper()
	_, code := compileAndRunX86_64FreeOn(t, src)
	return code
}

func mustRunArm64FreeOn(t *testing.T, src string) int {
	t.Helper()
	_, code := compileAndRunArm64FreeOn(t, src)
	return code
}

// heapWorkingSet runs src, which prints its heap working set in bytes and
// returns 0. An exit status keeps only 8 bits, so the count goes to stdout.
func heapWorkingSet(t *testing.T, run func(*testing.T, string) (string, int), src string) int {
	t.Helper()
	out, code := run(t, src)
	if code != 0 {
		t.Fatalf("exit %d, want 0\n%s", code, out)
	}
	fields := strings.Fields(out)
	if len(fields) == 0 {
		t.Fatalf("no working set on stdout")
	}
	n, err := strconv.Atoi(fields[0])
	if err != nil {
		t.Fatalf("working set %q: %v", fields[0], err)
	}
	return n
}

func runWasmOutput(t *testing.T, src string) (string, int) {
	t.Helper()
	stdout, _, code := runWasmStdinEnv(t, src, "", nil)
	return stdout, code
}
