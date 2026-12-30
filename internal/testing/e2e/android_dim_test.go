package e2e

import (
	"archive/zip"
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const dimApp = "examples/android/dim"

// dim_test.fern checks the colour of the overlay, the schedule, the filter
// of the light sensor and the file of the settings.
func TestAndroidDimRules(t *testing.T) {
	runAppSuite(t, dimApp, "dim_test.fern")
}

// page_test.fern runs the pages on the simulator of std/android/ui with a
// phone that writes down what the app asks of it.
func TestAndroidDimPages(t *testing.T) {
	runAppSuite(t, dimApp, "page_test.fern")
}

// fern -apk builds Fern Dim from its fern.toml: the accessibility service,
// the Quick Settings tile and the service of the notification buttons. The
// accessibility service cannot read the windows, and the app has no
// permission but the one for notifications.
func TestAndroidDimApk(t *testing.T) {
	out := filepath.Join(t.TempDir(), "dim.apk")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out,
		e2eharness.RepoPath(dimApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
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
	man := readZipEntry(t, zr, "AndroidManifest.xml")
	for _, s := range []string{"dev.fern.dim.Screen", "android.permission.BIND_ACCESSIBILITY_SERVICE", "dev.fern.dim.Switch",
		"android.permission.BIND_QUICK_SETTINGS_TILE", "dev.fern.dim.Buttons", "android.permission.POST_NOTIFICATIONS"} {
		if !bytes.Contains(man, utf16le(s)) {
			t.Errorf("the manifest has no string %q", s)
		}
	}
	if bytes.Contains(man, utf16le("android.permission.INTERNET")) {
		t.Error("the app has the INTERNET permission")
	}
	access := readZipEntry(t, zr, "res/xml/accessibility.xml")
	if !bytes.Contains(access, utf16le("accessibilityFeedbackType")) {
		t.Error("the file of the accessibility service has no feedback type")
	}
	if bytes.Contains(access, utf16le("canRetrieveWindowContent")) {
		t.Error("the accessibility service can read the windows with no window_content")
	}
	if bytes.Contains(access, utf16le("accessibilityEventTypes")) {
		t.Error("the accessibility service gets the events of the windows with no window_content")
	}
	classes := readZipEntry(t, zr, "classes.dex")
	checkDex(t, classes)
	if !bytes.Contains(classes, []byte("Ldev/fern/android/Overlay;")) {
		t.Error("classes.dex has no dev.fern.android.Overlay")
	}
}
