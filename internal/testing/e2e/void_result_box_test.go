package e2e

import (
	"fmt"
	"testing"
)

func voidResultLoopSrc(rounds int) string {
	return fmt.Sprintf(`import "std/filesystem";
function main(): i32 {
    let i: i32 = 0;
    while (i < %d) {
        match (filesystem.write("/tmp/fern_void_result_probe.txt", "x")) { Ok(_) => { }, Err(_) => { return 1; } }
        match (filesystem.remove("/tmp/fern_void_result_probe.txt")) { Ok(_) => { }, Err(_) => { return 2; } }
        i = i + 1;
    }
    return 0;
}`, rounds)
}

func checkVoidResultCensus(t *testing.T, target string, rounds int, stderr string, exit int) {
	t.Helper()
	if exit != 0 {
		t.Fatalf("%s %d rounds: exit %d, want 0; stderr: %s", target, rounds, exit, stderr)
	}
	a, f, live := parseLeakCheckLine(t, stderr)
	t.Logf("%s %d rounds: allocs=%d frees=%d live_bytes=%d", target, rounds, a, f, live)
	if a != f || live != 0 {
		t.Errorf("%s %d rounds: allocs=%d frees=%d live_bytes=%d, want a balanced census with 0 live: "+
			"the Ok box is freed at a different size than it was allocated, or a path copy is stranded", target, rounds, a, f, live)
	}
}

func TestX86_64VoidResultBoxIsFreedAtItsSize(t *testing.T) {
	for _, rounds := range []int{100, 200} {
		_, stderr, exit := runLeakCheckX86_64(t, voidResultLoopSrc(rounds))
		checkVoidResultCensus(t, "x86-64", rounds, stderr, exit)
	}
}

func TestArm64VoidResultBoxIsFreedAtItsSize(t *testing.T) {
	for _, rounds := range []int{100, 200} {
		_, stderr, exit := runLeakCheckArm64(t, voidResultLoopSrc(rounds))
		checkVoidResultCensus(t, "arm64", rounds, stderr, exit)
	}
}
