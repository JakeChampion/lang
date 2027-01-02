package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// scripts/phase-bench counts the instructions of a phase from compiles that
// end after it.
func TestSelfHostLastPhaseEndsTheCompile(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	phases := []string{"load", "check", "prepare", "plan", "emit", "link", "write"}
	for i, last := range phases {
		t.Run(last, func(t *testing.T) {
			dir := t.TempDir()
			e2eharness.MustWrite(t, dir, "main.fern", "function main(): i32 { 0 }\n")
			trail := filepath.Join(dir, "trail")
			if err := os.Mkdir(trail, 0o755); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(cli, "-phase-report", "-jobs", "1", "-o", "out", "main.fern", stdlib)
			cmd.Dir = dir
			cmd.Env = append(os.Environ(), "FERN_DEBUG_LAST_PHASE="+last)
			stderr, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("%v\n%s", err, stderr)
			}
			var got []string
			for _, line := range strings.Split(string(stderr), "\n") {
				if name, _, _ := strings.Cut(line, " "); slices.Contains(phases, name) {
					got = append(got, name)
				}
			}
			// A phase ends the compile before the clock makes its row.
			if want := phases[:i]; !slices.Equal(got, want) {
				t.Errorf("the phases before the last one are %v, want %v\n%s", got, want, stderr)
			}
			_, err = os.Stat(filepath.Join(dir, "out"))
			if wrote := err == nil; wrote != (last == "write") {
				t.Errorf("an output file exists: %v", wrote)
			}
		})
	}
}
