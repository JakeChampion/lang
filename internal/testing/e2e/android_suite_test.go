package e2e

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

var leakCensus = regexp.MustCompile(`leakcheck: allocs=(\d+) frees=(\d+) live_bytes=(\d+)`)

// runAppSuite builds one std/test suite of the app in the directory app
// for the host, runs it from that directory with args, and requires that it
// passes and that it frees each block that it allocates. It returns the
// output of the run.
func runAppSuite(t *testing.T, app, file string, args ...string) []byte {
	t.Helper()
	return runAppSuiteEnv(t, app, file, nil, args...)
}

// runAppSuiteEnv is runAppSuite with the variables env in the environment of
// the run.
func runAppSuiteEnv(t *testing.T, app, file string, env []string, args ...string) []byte {
	t.Helper()
	host := e2eharness.HostSelfHostTarget()
	if host == "" {
		t.Skipf("no self-host target runs natively on %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	bin := filepath.Join(t.TempDir(), strings.TrimSuffix(file, ".fern"))
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-target", host, "-o", bin,
		e2eharness.RepoPath(app, file), e2eharness.SelfHostStdlibRoot(t))
	cmd.Env = e2eharness.ChildEnv("FERN_LEAKCHECK=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build %s: %v\n%s", file, err, out)
	}
	run := exec.Command(bin, args...)
	run.Dir = e2eharness.RepoPath(app)
	run.Env = append(os.Environ(), env...)
	out, err := run.CombinedOutput()
	if err != nil || !bytes.Contains(out, []byte("# fail 0")) {
		t.Fatalf("%s: %v\n%s", file, err, out)
	}
	census := leakCensus.FindSubmatch(out)
	if census == nil {
		t.Fatalf("%s: no leak census\n%s", file, out)
	}
	if !bytes.Equal(census[1], census[2]) || string(census[3]) != "0" {
		t.Fatalf("%s leaves memory live: %s", file, census[0])
	}
	return out
}

// runAppUISuite runs the ui_test.fern of the app. That suite writes the
// launcher icon to the path in the variable <APP>_ICON, and the icon.png in
// the repository must be that icon.
func runAppUISuite(t *testing.T, app string) {
	t.Helper()
	variable := strings.ToUpper(filepath.Base(app)) + "_ICON"
	drawn := filepath.Join(t.TempDir(), "icon.png")
	runAppSuiteEnv(t, app, "ui_test.fern", []string{variable + "=" + drawn})
	got, err := os.ReadFile(drawn)
	if err != nil {
		t.Fatal(err)
	}
	kept := e2eharness.RepoPath(app, "icon.png")
	want, err := os.ReadFile(kept)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("icon.png is not the icon that ui.icon draws; write it again with %s=%s", variable, kept)
	}
}
