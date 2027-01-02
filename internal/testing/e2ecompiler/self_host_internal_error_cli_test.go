package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

var internalErrorPathRe = regexp.MustCompile(`(?m)^fern: the report is in (.+)$`)

func internalErrorRun(t *testing.T, cli, dir, fault string, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(cli, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "TMPDIR="+dir, "FERN_DEBUG_INTERNAL_ERROR="+fault)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	_ = cmd.Run()
	if cmd.ProcessState == nil || !cmd.ProcessState.Exited() {
		t.Fatalf("fern %s did not exit normally\n%s", strings.Join(args, " "), stderr.String())
	}
	return stderr.String(), cmd.ProcessState.ExitCode()
}

func TestSelfHostInternalErrorReportCLI(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	for _, tc := range []struct {
		name, fault, pass, why string
		flags                  []string
	}{
		{"stop", "stop:emit", "link", "FERN_DEBUG_INTERNAL_ERROR=stop:emit", []string{"-O"}},
		{"stop in a child", "stop:emit", "link", "FERN_DEBUG_INTERNAL_ERROR=stop:emit", []string{"-O", "-crash-report"}},
		{"trap in a child", "trap:plan", "emit", "the compiler stopped with status 134", []string{"-O", "-crash-report"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			e2eharness.MustWrite(t, dir, "main.fern", "import \"./part\";\nfunction main(): i32 { part.two() }\n")
			e2eharness.MustWrite(t, dir, "part.fern", "pub function two(): i32 { 2 }\n")
			args := append(append([]string{}, tc.flags...), "-o", "out", "main.fern", stdlib)
			stderr, code := internalErrorRun(t, cli, dir, tc.fault, args...)
			if code != 70 {
				t.Errorf("exit %d, want 70\n%s", code, stderr)
			}
			if !strings.Contains(stderr, "fern: internal error: "+tc.why+"\n") {
				t.Errorf("stderr does not give the cause %q:\n%s", tc.why, stderr)
			}
			paths := internalErrorPathRe.FindAllStringSubmatch(stderr, -1)
			if len(paths) != 1 {
				t.Fatalf("stderr gives %d report paths, want 1:\n%s", len(paths), stderr)
			}
			raw, err := os.ReadFile(paths[0][1])
			if err != nil {
				t.Fatal(err)
			}
			report := string(raw)
			for _, want := range []string{
				"internal error: " + tc.why + "\n",
				"\npass: " + tc.pass + "\n",
				"\nversion: ",
				"\n  -O\n",
				"\n  FERN_DEBUG_INTERNAL_ERROR=" + tc.fault + "\n",
				"\n=== main.fern ===\nimport \"./part\";\nfunction main(): i32 { part.two() }\n",
				"\n=== part.fern ===\npub function two(): i32 { 2 }\n",
			} {
				if !strings.Contains(report, want) {
					t.Errorf("the report has no %q:\n%s", want, report)
				}
			}
			if left, _ := filepath.Glob(filepath.Join(dir, "fern-watch*")); len(left) != 0 {
				t.Errorf("the directory of the phase stays: %v", left)
			}
		})
	}
	t.Run("no crash", func(t *testing.T) {
		dir := t.TempDir()
		e2eharness.MustWrite(t, dir, "main.fern", "function main(): i32 { nope }\n")
		stderr, code := internalErrorRun(t, cli, dir, "", "-crash-report", "-o", "out", "main.fern", stdlib)
		if code != 1 || internalErrorPathRe.MatchString(stderr) {
			t.Errorf("a program with an error: exit %d, want 1 and no report\n%s", code, stderr)
		}
	})
	t.Run("trap of the program", func(t *testing.T) {
		dir := t.TempDir()
		e2eharness.MustWrite(t, dir, "main.fern", "import \"std/process\";\n\nfunction main(): i32 { let xs: i32[] = [1]; xs[process.arguments().len() + 7] }\n")
		stderr, code := internalErrorRun(t, cli, dir, "", "-crash-report", "-run", "main.fern", stdlib)
		if code != 134 || internalErrorPathRe.MatchString(stderr) {
			t.Errorf("-run of a program that traps: exit %d, want 134 and no report\n%s", code, stderr)
		}
	})
}
