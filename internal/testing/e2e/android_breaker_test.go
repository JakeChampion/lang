package e2e

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const breakerApp = "examples/android/breaker"

// breaker_test.fern checks the rules of the game: the walls, the paddle,
// each kind of brick, the chain and its multiplier, each item, the lives,
// the levels, and the table of the best scores.
func TestAndroidBreakerRules(t *testing.T) {
	runAppSuite(t, breakerApp, "breaker_test.fern")
}

// sound_test.fern checks the samples of each sound of the game.
func TestAndroidBreakerSound(t *testing.T) {
	runAppSuite(t, breakerApp, "sound_test.fern")
}

// control_test.fern gives the app touches, keys and frames of the display
// through a fake device: a tap starts a game, the finger moves the paddle,
// the back key pauses, and the end of a game writes the table of scores.
func TestAndroidBreakerControl(t *testing.T) {
	runAppSuite(t, breakerApp, "control_test.fern")
}

// ui_test.fern draws each screen on a frame in memory and checks the
// colours of its parts. The launcher icon in the repository must be the
// icon that ui.icon draws.
func TestAndroidBreakerUI(t *testing.T) {
	runAppIconSuite(t, breakerApp, "BREAKER_ICON")
}

// fern -apk builds the app from its fern.toml. The APK has the library for
// each ABI and the icon, and its manifest asks for no permission: the game
// plays its sounds with none.
func TestAndroidBreakerApk(t *testing.T) {
	out := filepath.Join(t.TempDir(), "breaker.apk")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out,
		e2eharness.RepoPath(breakerApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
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
	for _, s := range []string{"dev.fern.breaker", "Fern Breaker"} {
		if !bytes.Contains(man, utf16le(s)) {
			t.Errorf("the manifest has no string %q", s)
		}
	}
	if bytes.Contains(man, utf16le("android.permission.")) {
		t.Error("the manifest asks for a permission")
	}
}
