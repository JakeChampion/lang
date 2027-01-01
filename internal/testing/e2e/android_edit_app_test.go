package e2e

import (
	"os/exec"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const editApp = "examples/android/edit"

// The text, its colors, its rows and the files have no compiler.
func TestAndroidEditAppText(t *testing.T) {
	for _, file := range []string{"document_test.fern", "colors_test.fern", "wrap_test.fern", "projects_test.fern"} {
		runAppSuite(t, editApp, file)
	}
}

// page_test.fern runs the screens on the simulator of std/android/ui with a
// phone that writes down what the editor asks of it.
func TestAndroidEditAppPages(t *testing.T) {
	runAppSuite(t, editApp, "page_test.fern")
}

// These suites start the compiler, which must have its standard library in
// it: the language server, a build and a run on a terminal, and then the
// whole editor.
func TestAndroidEditAppCompiler(t *testing.T) {
	fern := "FERN=" + e2eharness.ShippedFern(t)
	for _, file := range []string{"server_test.fern", "tools_test.fern", "whole_test.fern"} {
		runAppSuite(t, editApp, file, fern)
	}
}

// The Android lane builds the APK, which has the compiler for two ABIs. This
// test only checks the activity.
func TestAndroidEditAppChecks(t *testing.T) {
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-target", "arm64-android", "-check",
		e2eharness.RepoPath(editApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
	cmd.Env = e2eharness.ChildEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fern -check: %v\n%s", err, out)
	}
}
