package e2ecompiler

import (
	"github.com/jakechampion/lang/internal/testing/e2eharness"
	"testing"
)

func writeSelfHostCheckerProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/checker_check_run.fern")
	return dir
}

func TestSelfHostCheckerX86_64(t *testing.T) {
	runner := x86_64Runner(t)
	dir := writeSelfHostCheckerProject(t)
	binPath := buildSelfHostBinFor(t, dir, "drivers/checker_check_run.fern", "prog", e2eharness.TargetX86_64Linux)
	cmd := runX86_64Bin(runner, binPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("checker self-checks: %v\n%s", err, out)
	}
}

func TestSelfHostCheckerArm64(t *testing.T) {
	qemu := arm64Runner(t)
	dir := writeSelfHostCheckerProject(t)
	binPath := buildSelfHostBinFor(t, dir, "drivers/checker_check_run.fern", "prog", e2eharness.TargetArm64Linux)
	cmd := runArm64Bin(qemu, binPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("checker self-checks: %v\n%s", err, out)
	}
}
