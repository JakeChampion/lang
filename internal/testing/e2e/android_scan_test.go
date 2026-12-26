package e2e

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const scanApp = "examples/android/scan"

// rules_test.fern checks the rules of the app: the list of the messages,
// the rate of the detector, the size of the frames, and the place of the
// camera picture for each turn.
func TestAndroidScanRules(t *testing.T) {
	runAppSuite(t, scanApp, "rules_test.fern")
}

// picture_test.fern checks the camera picture: the colours of a frame, a
// frame after each turn, a smaller picture, a frame that is not whole, and
// the outline of a symbol.
func TestAndroidScanPicture(t *testing.T) {
	runAppSuite(t, scanApp, "picture_test.fern")
}

// document_test.fern checks the document: the corners of an upright page
// for each turn, the flat page, its small image, the PDF file and its title.
func TestAndroidScanDocument(t *testing.T) {
	runAppSuite(t, scanApp, "document_test.fern")
}

// scanner_test.fern runs the app on the simulator of std/android/ui, with
// a camera whose frames the test draws: the permission, a symbol in a
// frame, its outline, a slow detector, a pause, the clipboard and the list,
// and the pages and the PDF file of a document.
func TestAndroidScanApp(t *testing.T) {
	runAppSuite(t, scanApp, "scanner_test.fern")
}

// fern -apk builds the app from its fern.toml. The APK has the library for
// each ABI, and the camera is the only permission of its manifest.
func TestAndroidScanApk(t *testing.T) {
	out := filepath.Join(t.TempDir(), "scan.apk")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out,
		e2eharness.RepoPath(scanApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
	cmd.Env = e2eharness.ChildEnv()
	if o, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fern -apk: %v\n%s", err, o)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	zr := zipOf(t, raw)
	have := map[string]bool{}
	for _, f := range zr.File {
		have[f.Name] = true
	}
	for _, name := range []string{"AndroidManifest.xml", "lib/arm64-v8a/libapp.so", "lib/x86_64/libapp.so"} {
		if !have[name] {
			t.Errorf("the APK has no %s", name)
		}
	}
	man := readZipEntry(t, zr, "AndroidManifest.xml")
	for _, s := range []string{"dev.fern.scan", "Fern Scan", "android.permission.CAMERA"} {
		if !bytes.Contains(man, utf16le(s)) {
			t.Errorf("the manifest has no string %q", s)
		}
	}
	if n := bytes.Count(man, utf16le("android.permission.")); n != 1 {
		t.Errorf("the manifest names %d permissions, want 1", n)
	}
}
