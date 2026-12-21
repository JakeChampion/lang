package e2e

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const counterApp = "examples/android/counter"

// counter_test.fern runs the counter on the simulator of std/android/ui:
// its first screen, its two buttons, what an accessibility service reads,
// and the back key.
func TestAndroidCounterProgram(t *testing.T) {
	runAppSuite(t, counterApp, "counter_test.fern")
}

// buildWebApp compiles the web.fern of the example `app`: the app as a
// WASI command for a web page, which std/android/ui/web runs. It returns
// the module, and the lines of stdin that give the app its font files, as
// web/app.html gives them.
func buildWebApp(t *testing.T, app string) (wasm, fonts string) {
	t.Helper()
	skipIfPreview2Missing(t)
	wasm = filepath.Join(t.TempDir(), "app.wasm")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-target", "wasm32-wasi", "-emit", "core-module", "-o", wasm,
		e2eharness.RepoPath(app, "web.fern"), e2eharness.SelfHostStdlibRoot(t))
	cmd.Env = e2eharness.ChildEnv()
	if o, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build web.fern: %v\n%s", err, o)
	}
	for weight, file := range map[string]string{"400": "Roboto-Regular.ttf", "500": "Roboto-Medium.ttf", "700": "Roboto-Bold.ttf"} {
		raw, err := os.ReadFile(e2eharness.RepoPath("examples/android/paper/testfonts", file))
		if err != nil {
			t.Fatal(err)
		}
		fonts += "font " + weight + " " + base64.StdEncoding.EncodeToString(raw) + "\n"
	}
	return wasm, fonts
}

// runWebApp gives the lines of `stdin`, then a `frame` line, to the module
// of buildWebApp. It returns the pixels of each frame that the lines asked
// for, and what the program asked of the device.
func runWebApp(t *testing.T, wasm, stdin string) (frames, notes string) {
	t.Helper()
	// wasmtime runs _start. With --invoke main it writes the result of
	// main to stdout after the frame.
	cmd := exec.Command("wasmtime", "run", wasm)
	cmd.Stdin = strings.NewReader(stdin + "frame\n")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("wasmtime: %v\n%s", err, stderr.String())
	}
	return stdout.String(), stderr.String()
}

// lastSpoken gives the last "spoken" line of the notes of runWebApp: what
// an accessibility service reads on the last frame.
func lastSpoken(notes string) string {
	last := ""
	for _, line := range strings.Split(notes, "\n") {
		if strings.HasPrefix(line, "spoken ") {
			last = line
		}
	}
	return last
}

// web.fern is the counter for a web page: it replays the events of stdin,
// writes the pixels of the last frame to stdout, and writes what the
// program asks of the device to stderr.
func TestAndroidCounterWeb(t *testing.T) {
	wasm, fonts := buildWebApp(t, counterApp)
	// The place of "Add one" on a window of 720 by 1280 at 2 pixels to the dp.
	const tap = "touch 0 455 833\nafter 50\ntouch 1 455 833\n"
	run := func(stdin string) (string, string) {
		t.Helper()
		return runWebApp(t, wasm, stdin)
	}

	light, stderr := run("window 720 1280 2\n" + fonts)
	if len(light) != 720*1280*4 {
		t.Fatalf("the frame has %d bytes, want %d", len(light), 720*1280*4)
	}
	if got, want := lastSpoken(stderr), "spoken Reset\tAdd one\tYou pressed the button\t0\ttimes"; got != want {
		t.Errorf("first screen: %q, want %q", got, want)
	}

	_, stderr = run("window 720 1280 2\n" + fonts + tap)
	if got, want := lastSpoken(stderr), "spoken Reset\tAdd one\tYou pressed the button\t1\ttime"; got != want {
		t.Errorf("after one tap: %q, want %q", got, want)
	}

	// Each frame line gives the screen at that time.
	both, _ := run("window 720 1280 2\n" + fonts + "frame\n" + tap)
	if len(both) != 2*len(light) {
		t.Fatalf("two frame lines gave %d bytes, want %d", len(both), 2*len(light))
	}
	if both[:len(light)] != light {
		t.Error("the frame before the tap is not the first screen")
	}
	if both[len(light):] == light {
		t.Error("the frame after the tap is the first screen")
	}

	// With no window line, the window has the same size.
	plain, _ := run(fonts)
	if plain != light {
		t.Error("the frame with no window line is not the frame of 720 by 1280")
	}
	small, _ := run("window 360 640 1\n" + fonts)
	if len(small) != 360*640*4 {
		t.Errorf("the frame of 360 by 640 has %d bytes, want %d", len(small), 360*640*4)
	}

	dark, stderr := run("window 720 1280 2\n" + fonts + "dark 1\nback\n")
	if dark[:4] == light[:4] {
		t.Errorf("the first pixel of the dark theme is the pixel of the light theme: % x", dark[:4])
	}
	if dark[3] != 0xff {
		t.Errorf("the alpha of the first pixel is %#x, want 0xff", dark[3])
	}
	if !strings.Contains(stderr, "calls finish\n") {
		t.Errorf("the back key wrote no \"calls finish\" line:\n%s", stderr)
	}
}

// fern -apk builds the counter from its fern.toml: a library for each ABI,
// and the classes.dex of the accessibility classes of std/android/access and
// of the back callback and the insets listener of std/android. The app
// targets API 36 and takes the back key through the callback.
func TestAndroidCounterApk(t *testing.T) {
	out := filepath.Join(t.TempDir(), "counter.apk")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out,
		e2eharness.RepoPath(counterApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
	cmd.Env = e2eharness.ChildEnv()
	if o, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fern -apk: %v\n%s", err, o)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, f := range zr.File {
		have[f.Name] = true
	}
	for _, name := range []string{"AndroidManifest.xml", "classes.dex", "lib/arm64-v8a/libapp.so", "lib/x86_64/libapp.so"} {
		if !have[name] {
			t.Errorf("the APK has no %s", name)
		}
	}
	classes := readZipEntry(t, zr, "classes.dex")
	for _, c := range []string{"Ldev/fern/android/Back;", "Ldev/fern/android/Insets;", "Ldev/fern/android/Memory;", "onBackInvoked", "onApplyWindowInsets", "onTrimMemory", "onLowMemory", "onConfigurationChanged"} {
		if !bytes.Contains(classes, []byte(c)) {
			t.Errorf("classes.dex has no %s", c)
		}
	}
	man := readZipEntry(t, zr, "AndroidManifest.xml")
	if v, ok := applicationAttr(t, man, enableOnBackInvokedCallbackID); !ok || v != 0xffffffff {
		t.Errorf("android:enableOnBackInvokedCallback = %#x (set %v), want true", v, ok)
	}
	if v, ok := elementAttr(t, man, minSdkVersionID, targetSdkVersionID); !ok || v != 36 {
		t.Errorf("android:targetSdkVersion = %d (set %v), want 36", v, ok)
	}
}

const (
	enableOnBackInvokedCallbackID = 0x0101066c
	minSdkVersionID               = 0x0101020c
	targetSdkVersionID            = 0x01010270
)
