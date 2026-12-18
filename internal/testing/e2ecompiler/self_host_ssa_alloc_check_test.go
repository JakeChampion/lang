package e2ecompiler

import (
	"os/exec"
	"testing"
)

// The driver gives the allocation checker correct allocations and wrong
// ones. The checker must accept each correct one and refuse each wrong one.
func TestSelfHostSSAAllocCheck(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	const driver = "drivers/ssa_alloc_check_run.fern"
	copySelfHostDriver(t, dir, driver)
	bin := buildSelfHostBin(t, gcc, dir, driver, "ssa_alloc_check")
	cmd := exec.Command(bin)
	if len(runner) != 0 {
		cmd = exec.Command(runner[0], append(runner[1:], bin)...)
	}
	out, err := cmd.CombinedOutput()
	if err != nil || string(out) != "failures=0\n" {
		t.Fatalf("SSA allocation check: %v\n%s", err, out)
	}
}
