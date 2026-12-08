package e2e

import (
	"bufio"
	"bytes"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// buildRemoteForDarwin builds one program of examples/remote for Apple
// Silicon.
func buildRemoteForDarwin(t *testing.T, elem ...string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "out")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-target", "arm64-darwin", "-o", bin,
		e2eharness.RepoPath(append([]string{"examples/remote"}, elem...)...), e2eharness.SelfHostStdlibRoot(t))
	cmd.Env = e2eharness.ChildEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build %v: %v\n%s", elem, err, out)
	}
	return bin
}

// examples/remote/mac/one_frame.fern asks ScreenCaptureKit for one picture
// of the display. The completion handlers and the sample handler run on
// threads of the system. A Mac with no Screen Recording permission for the
// test gives the refusal of the system, which is a correct result here.
func TestArm64DarwinScreenCapture(t *testing.T) {
	bin := buildRemoteForDarwin(t, "mac", "one_frame.fern")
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

// The host for macOS sends the pictures of the display to a client with no
// screen, as two processes with a pairing. A Mac with no Screen Recording
// permission for the test gives the refusal of the system.
func TestArm64DarwinRemoteHost(t *testing.T) {
	hostBin := buildRemoteForDarwin(t, "mac", "remote_host.fern")
	viewBin := buildRemoteForDarwin(t, "remote_view.fern")
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Logf("build check only: %s/%s cannot run an arm64 Mach-O", runtime.GOOS, runtime.GOARCH)
		return
	}
	clientKey, hostKey, secret := strings.Repeat("01", 32), strings.Repeat("02", 32), strings.Repeat("ab", 32)
	host := exec.Command(hostBin, "127.0.0.1", "0", hostKey, secret, "1")
	out, err := host.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var hostErr bytes.Buffer
	host.Stderr = &hostErr
	if err := host.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = host.Process.Kill()
	})
	lines := bufio.NewScanner(out)
	if !lines.Scan() {
		_ = host.Wait()
		if !strings.HasPrefix(hostErr.String(), "remote_host: no list of displays: ") {
			t.Fatalf("the host printed no port: %q", hostErr.String())
		}
		t.Logf("the system refused the capture: %s", hostErr.String())
		return
	}
	port, ok := strings.CutPrefix(lines.Text(), "listening ")
	if !ok {
		t.Fatalf("the host printed %q, want its port", lines.Text())
	}
	view := exec.Command(viewBin, "127.0.0.1", port, clientKey, "pair", secret, "3", "screen")
	viewOut, err := view.CombinedOutput()
	t.Logf("remote_view: %v\n%s", err, viewOut)
	if err != nil || !regexp.MustCompile(`(?m)^picture [1-9]\d* x [1-9]\d*$`).Match(viewOut) || !strings.Contains(string(viewOut), "shown 3") {
		t.Fatalf("the client: %v\n%s%s", err, viewOut, hostErr.String())
	}
	var rest []string
	for lines.Scan() {
		rest = append(rest, lines.Text())
	}
	if err := host.Wait(); err != nil || !strings.Contains(strings.Join(rest, "\n"), "\nended ") {
		t.Fatalf("the host: %v\n%s\n%s", err, strings.Join(rest, "\n"), hostErr.String())
	}
}

// examples/remote/mac/move_pointer.fern moves the pointer with CoreGraphics
// events and reads the position back from the system. A Mac with no
// Accessibility permission for the test refuses, and the program says so.
func TestArm64DarwinPointerInjection(t *testing.T) {
	bin := buildRemoteForDarwin(t, "mac", "move_pointer.fern")
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Logf("build check only: %s/%s cannot run an arm64 Mach-O", runtime.GOOS, runtime.GOARCH)
		return
	}
	out, err := exec.Command(bin).CombinedOutput()
	text := string(out)
	t.Logf("move_pointer: %v\n%s", err, text)
	if err == nil && strings.HasPrefix(text, "pointer at ") || text == "input: no permission\n" {
		return
	}
	t.Fatalf("run: %v, output %q, want the two positions or the refusal", err, text)
}
