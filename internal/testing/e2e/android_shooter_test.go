package e2e

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const shooterApp = "examples/android/shooter"

// shooter_test.fern checks the rules of the game: the ship and its guns,
// each kind of foe, the waves and the boss, the chain and its multiplier,
// the drops, the shield, and the hits that end the game.
func TestAndroidShooterRules(t *testing.T) {
	runAppSuite(t, shooterApp, "shooter_test.fern")
}

// sound_test.fern checks the samples of each sound of the game.
func TestAndroidShooterSound(t *testing.T) {
	runAppSuite(t, shooterApp, "sound_test.fern")
}

// control_test.fern gives the app touches, keys and frames of the display
// through a fake device: a tap starts a game, a drag moves the ship, the
// back key pauses, and the end of a game writes the table of scores.
func TestAndroidShooterControl(t *testing.T) {
	runAppSuite(t, shooterApp, "control_test.fern")
}

// ui_test.fern draws each screen on a frame in memory and checks the
// colours of its parts. The launcher icon in the repository must be the
// icon that ui.icon draws.
func TestAndroidShooterUI(t *testing.T) {
	runAppIconSuite(t, shooterApp, "SHOOTER_ICON")
}

// fern -apk builds the app from its fern.toml. The APK has the library for
// each ABI and the icon, and its manifest asks for no permission: the game
// plays its sounds with none.
func TestAndroidShooterApk(t *testing.T) {
	out := filepath.Join(t.TempDir(), "shooter.apk")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out,
		e2eharness.RepoPath(shooterApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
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
	for _, s := range []string{"dev.fern.shooter", "Fern Shooter"} {
		if !bytes.Contains(man, utf16le(s)) {
			t.Errorf("the manifest has no string %q", s)
		}
	}
	if bytes.Contains(man, utf16le("android.permission.")) {
		t.Error("the manifest asks for a permission")
	}
}
