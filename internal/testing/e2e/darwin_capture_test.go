package e2e

import (
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// examples/remote/mac/one_frame.fern asks ScreenCaptureKit for one picture
// of the display. The completion handlers and the sample handler run on
// threads of the system. A Mac with no Screen Recording permission for the
// test gives the refusal of the system, which is a correct result here.
func TestArm64DarwinScreenCapture(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "one_frame")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-target", "arm64-darwin", "-o", bin,
		e2eharness.RepoPath("examples/remote/mac", "one_frame.fern"), e2eharness.SelfHostStdlibRoot(t))
	cmd.Env = e2eharness.ChildEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build one_frame.fern: %v\n%s", err, out)
	}
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Logf("build check only: %s/%s cannot run an arm64 Mach-O", runtime.GOOS, runtime.GOARCH)
		return
	}
	out, err := exec.Command(bin).CombinedOutput()
	text := string(out)
	t.Logf("one_frame: %v\n%s", err, text)
	if err == nil {
		m := regexp.MustCompile(`(?m)^picture (\d+) x (\d+), (\d+) pixels, sum (\d+)$`).FindStringSubmatch(text)
		if m == nil || m[1] == "0" || m[2] == "0" || m[3] == "0" {
			t.Fatalf("no picture in the output %q", text)
		}
		return
	}
	if !strings.HasPrefix(text, "capture: no list of displays: ") || strings.Count(text, "\n") != 1 {
		t.Fatalf("run: %v, output %q, want a picture or the refusal of the system", err, text)
	}
}
