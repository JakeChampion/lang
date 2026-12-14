package e2e

import (
	"bufio"
	"bytes"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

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
// screen, as two processes. The first run is a pairing with the secret of
// the invite. The second run of the host has the same key and accepts the
// client with no secret: the Keychain kept the two keys. Before each
// session, a third process finds the host by its announcement. A Mac with no
// Screen Recording permission for the test gives the refusal of the system.
func TestArm64DarwinRemoteHost(t *testing.T) {
	hostBin := buildRemoteForDarwin(t, "mac", "remote_host.fern")
	viewBin := buildRemoteForDarwin(t, "remote_view.fern")
	findBin := buildRemoteForDarwin(t, "remote_find.fern")
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Logf("build check only: %s/%s cannot run an arm64 Mach-O", runtime.GOOS, runtime.GOARCH)
		return
	}
	const store = "fern-remote-e2e"
	// The index of lo0. The runner has no default route for the multicast
	// group, so the kernel cannot select the interface.
	const loopback = "1"
	forget := func() {
		if out, err := exec.Command(hostBin, "forget", store).CombinedOutput(); err != nil {
			t.Errorf("forget: %v\n%s", err, out)
		}
	}
	forget()
	t.Cleanup(forget)
	clientKey := strings.Repeat("01", 32)

	// session runs the host for one session and the client against it. It
	// gives the public key of the host. `other` makes the last two words
	// of the client: the mode, and the secret or the host key.
	session := func(pictures int, other func(key, secret string) (string, string)) (string, bool) {
		host := exec.Command(hostBin, "127.0.0.1", "0", store, "1", loopback)
		out, err := host.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		var hostErr bytes.Buffer
		host.Stderr = &hostErr
		if err := host.Start(); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = host.Process.Kill() }()
		lines := bufio.NewScanner(out)
		field := func(name string) string {
			if !lines.Scan() || !strings.HasPrefix(lines.Text(), name+" ") {
				t.Fatalf("the host did not print %q: %q %s", name, lines.Text(), hostErr.String())
			}
			return strings.TrimPrefix(lines.Text(), name+" ")
		}
		if !lines.Scan() {
			_ = host.Wait()
			if !strings.HasPrefix(hostErr.String(), "remote_host: no list of displays: ") {
				t.Fatalf("the host printed no port: %q", hostErr.String())
			}
			t.Logf("the system refused the capture: %s", hostErr.String())
			return "", false
		}
		port, ok := strings.CutPrefix(lines.Text(), "listening ")
		if !ok {
			t.Fatalf("the host printed %q, want its port", lines.Text())
		}
		key, invite := field("key"), field("invite")
		m := regexp.MustCompile(`^fern-remote:1\?host=127\.0\.0\.1&port=(\d+)&key=([0-9a-f]{64})&secret=([0-9a-f]{64})$`).FindStringSubmatch(invite)
		if m == nil || m[1] != port || m[2] != key {
			t.Fatalf("the invite %q does not have the port %s and the key %s", invite, port, key)
		}
		// The host opens its beacon after it shows the invite, and the
		// finder asks one time only.
		announced := make(chan bool, 1)
		go func() {
			for lines.Scan() {
				if strings.HasPrefix(lines.Text(), "announced ") {
					announced <- true
					return
				}
			}
			announced <- false
		}()
		select {
		case ok := <-announced:
			if !ok {
				t.Fatalf("the host stopped before it announced itself: %s", hostErr.String())
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("the host did not announce itself in 10 seconds: %s", hostErr.String())
		}
		findOut, err := exec.Command(findBin, "1500", loopback).CombinedOutput()
		t.Logf("remote_find: %v\n%s", err, findOut)
		if err != nil || !regexp.MustCompile(`(?m)^found .+ 127\.0\.0\.1 `+port+" "+key+"$").Match(findOut) {
			t.Fatalf("remote_find did not show the host at port %s with the key %s: %v\n%s%s", port, key, err, findOut, hostErr.String())
		}
		mode, word := other(key, m[3])
		viewOut, err := exec.Command(viewBin, "127.0.0.1", port, clientKey, mode, word, strconv.Itoa(pictures), "screen").CombinedOutput()
		t.Logf("remote_view %s: %v\n%s", mode, err, viewOut)
		// Two pictures can arrive in one step, so the client can show more
		// than it asked for.
		shown := 0
		if m := regexp.MustCompile(`(?m)^shown (\d+) `).FindSubmatch(viewOut); m != nil {
			shown, _ = strconv.Atoi(string(m[1]))
		}
		if err != nil || !regexp.MustCompile(`(?m)^picture [1-9]\d* x [1-9]\d*$`).Match(viewOut) || shown < pictures {
			t.Fatalf("the client: %v\n%s%s", err, viewOut, hostErr.String())
		}
		var rest []string
		ended := false
		for lines.Scan() {
			rest = append(rest, lines.Text())
			ended = ended || strings.HasPrefix(lines.Text(), "ended ")
		}
		if err := host.Wait(); err != nil || !ended {
			t.Fatalf("the host: %v\n%s\n%s", err, strings.Join(rest, "\n"), hostErr.String())
		}
		return key, true
	}

	first, ok := session(3, func(_, secret string) (string, string) { return "pair", secret })
	if !ok {
		return
	}
	second, _ := session(2, func(key, _ string) (string, string) { return "known", key })
	if second != first {
		t.Fatalf("the second run has the key %s, want the kept key %s", second, first)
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
