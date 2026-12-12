package e2ecompiler

import (
	"os/exec"
	"testing"
)

// The helpers of ssa.fern that list the edges of a terminator, on a jump, a
// branch, a branch with one target, two switches, a return and an
// unreachable end.
func TestSelfHostSSAEdges(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	const driver = "drivers/ssa_edges_run.fern"
	copySelfHostDriver(t, dir, driver)
	bin := buildSelfHostBin(t, gcc, dir, driver, "ssa_edges")
	cmd := exec.Command(bin)
	if len(runner) != 0 {
		cmd = exec.Command(runner[0], append(runner[1:], bin)...)
	}
	out, err := cmd.CombinedOutput()
	if err != nil || string(out) != "failures=0\n" {
		t.Fatalf("SSA edges: %v\n%s", err, out)
	}
}
