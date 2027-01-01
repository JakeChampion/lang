package e2eharness

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// InterpExit runs a program that a driver with no module loader takes on the
// oracle, and returns its exit status.
func InterpExit(t *testing.T, interpBin, src string) int {
	t.Helper()
	f := filepath.Join(t.TempDir(), "oracle.fern")
	if err := os.WriteFile(f, []byte(ImportStdlibCalls(src)), 0o644); err != nil {
		t.Fatalf("write oracle src: %v", err)
	}
	cmd := exec.Command(interpBin, "-interp", f)
	_ = cmd.Run()
	return cmd.ProcessState.ExitCode()
}
