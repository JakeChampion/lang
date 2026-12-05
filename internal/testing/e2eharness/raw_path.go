package e2eharness

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func isWasiRunner(runner []string) bool {
	return len(runner) > 0 && filepath.Base(runner[0]) == "wasmtime"
}

func rawPathResult(t *testing.T, cmd *exec.Cmd) ([]byte, string, int) {
	t.Helper()
	var out, diagnostic bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &diagnostic
	if err := cmd.Run(); err != nil && (cmd.ProcessState == nil || cmd.ProcessState.ExitCode() < 0) {
		t.Fatalf("run: %v\n%s", err, diagnostic.String())
	}
	return out.Bytes(), diagnostic.String(), cmd.ProcessState.ExitCode()
}

func pathDiagnostic(stderr string) string {
	var out strings.Builder
	for _, line := range strings.SplitAfter(stderr, "\n") {
		if strings.HasPrefix(line, "leakcheck:") {
			continue
		}
		if _, message, ok := strings.Cut(line, ": "); ok {
			line = message
		}
		out.WriteString(line)
	}
	return out.String()
}
