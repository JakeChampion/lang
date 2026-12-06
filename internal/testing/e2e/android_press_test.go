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

const pressApp = "examples/android/press"

// press_test.fern runs the image compressor on the simulator of
// std/android/ui: it opens a photo, encodes it as JPEG, PNG and WebP in
// workers, moves the quality, the size and the split of the comparison,
// and saves and shares the file through a fake device.
func TestAndroidPressProgram(t *testing.T) {
	runAppSuite(t, pressApp, "press_test.fern")
}

// web.fern is Press for a web page. The page gives it the pixels of the
// image that the person chose. Press encodes them as JPEG after two ticks,
// and Save gives the page the file.
func TestAndroidPressWeb(t *testing.T) {
	wasm, fonts := buildWebApp(t, pressApp)
	head := "window 360 640 1\n" + fonts

	// "Open an image" on a window of 360 by 640 at 1 pixel to the dp.
	_, notes := runWebApp(t, wasm, head+"touch 0 95 236\nafter 50\ntouch 1 95 236\n")
	if !strings.Contains(notes, "calls pick image\n") {
		t.Errorf("a tap on the button wrote no \"calls pick image\" line:\n%s", notes)
	}

	const w, h = 64, 48
	px := make([]byte, 0, w*h*4)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			px = append(px, byte(x*4), byte(y*5), byte(x+y), 255)
		}
	}
	picked := "picked 9000 64 48 " + base64.StdEncoding.EncodeToString(px) + " my photo.png\n"
	_, notes = runWebApp(t, wasm, head+picked)
	if got := lastSpoken(notes); !strings.Contains(got, "my photo.png\tCompressing…") {
		t.Errorf("after the image: %q, want the name and \"Compressing…\"", got)
	}
	if !strings.Contains(notes, "waits ") {
		t.Errorf("Press waits for a tick, and the notes have no \"waits\" line:\n%s", notes)
	}

	// Save, at the bottom right.
	_, notes = runWebApp(t, wasm, head+picked+"after 300\nafter 300\ntouch 0 304 607\nafter 50\ntouch 1 304 607\n")
	if got := lastSpoken(notes); !strings.Contains(got, "JPEG: ") || !strings.Contains(got, "Saved my photo.jpg") {
		t.Errorf("after Save: %q, want the size of the JPEG file and \"Saved my photo.jpg\"", got)
	}
	file := ""
	for _, line := range strings.Split(notes, "\n") {
		if strings.HasPrefix(line, "calls file image/jpeg ") && strings.HasSuffix(line, " my photo.jpg") {
			file = strings.TrimSuffix(strings.TrimPrefix(line, "calls file image/jpeg "), " my photo.jpg")
		}
	}
	jpeg, err := base64.StdEncoding.DecodeString(file)
	if err != nil || len(jpeg) < 4 || jpeg[0] != 0xff || jpeg[1] != 0xd8 {
		t.Errorf("Save wrote no JPEG file in a \"calls file\" line:\n%s", notes)
	}

	// A line with no pixels is an image that the browser cannot read.
	_, notes = runWebApp(t, wasm, head+"picked 12 0 0 - notes.txt\n")
	if got := lastSpoken(notes); !strings.Contains(got, "The browser cannot read notes.txt as an image.") {
		t.Errorf("after a file that is not an image: %q", got)
	}
}

// fern -apk builds Press from its fern.toml, with the activity class that
// takes the result of the document picker in classes.dex.
func TestAndroidPressApk(t *testing.T) {
	out := filepath.Join(t.TempDir(), "press.apk")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out,
		e2eharness.RepoPath(pressApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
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
	if !bytes.Contains(readZipEntry(t, zr, "classes.dex"), []byte("dev/fern/press/MainActivity")) {
		t.Error("classes.dex has no activity class of Press")
	}
}
