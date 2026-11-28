package e2ecompiler

import (
	"os/exec"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

func writeSelfHostConstfoldProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/constfold_check_run.fern")
	return dir
}

func TestSelfHostConstfoldX86_64(t *testing.T) {
	runner := x86_64Runner(t)
	dir := writeSelfHostConstfoldProject(t)
	binPath := buildSelfHostBinFor(t, dir, "drivers/constfold_check_run.fern", "prog", e2eharness.TargetX86_64Linux)
	cmd := runX86_64Bin(runner, binPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("constfold self-checks: %v\n%s", err, out)
	}
}

func TestSelfHostConstfoldArm64(t *testing.T) {
	qemu := arm64Runner(t)
	dir := writeSelfHostConstfoldProject(t)
	binPath := buildSelfHostBinFor(t, dir, "drivers/constfold_check_run.fern", "prog", e2eharness.TargetArm64Linux)
	cmd := runArm64Bin(qemu, binPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("constfold self-checks: %v\n%s", err, out)
	}
}

func TestSelfHostConstfoldWasm(t *testing.T) {
	wasmtime, err := exec.LookPath("wasmtime")
	if err != nil {
		t.Skip("wasmtime not on PATH")
	}
	dir := writeSelfHostConstfoldProject(t)
	bin := buildSelfHostBinFor(t, dir, "drivers/constfold_check_run.fern", "constfold.wasm", e2eharness.TargetWasm32Wasi)
	if out, err := exec.Command(wasmtime, "run", bin).CombinedOutput(); err != nil {
		t.Fatalf("constfold self-checks: %v\n%s", err, out)
	}
}
