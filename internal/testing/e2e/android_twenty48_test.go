package e2e

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const twenty48App = "examples/android/twenty48"

// board_test.fern checks the rules of the game: the moves in each direction,
// the merges, the score, the new tiles, the tile 2048, the end of a game,
// undo, the sizes of a board, and the file of a game.
func TestAndroidTwenty48Rules(t *testing.T) {
	runAppSuite(t, twenty48App, "board_test.fern")
}

// stats_test.fern checks the record of the games, the settings, the board of
// the day, and the write of a file.
func TestAndroidTwenty48Stats(t *testing.T) {
	runAppSuite(t, twenty48App, "stats_test.fern")
}

// sound_test.fern checks the samples of each sound of the game.
func TestAndroidTwenty48Sound(t *testing.T) {
	runAppSuite(t, twenty48App, "sound_test.fern")
}

// control_test.fern gives the app touches, keys and frames of the display
// through a fake device: a swipe moves the tiles, a saved game continues,
// UNDO and NEW do their work, the end of a game writes the table of scores,
// each board keeps its game, a new day ends the board of the day, and an
// accessibility service plays the game.
func TestAndroidTwenty48Control(t *testing.T) {
	runAppSuite(t, twenty48App, "control_test.fern")
}

// ui_test.fern draws each screen on a frame in memory and checks the
// colors of its parts. The launcher icon in the repository must be the
// icon that ui.icon draws.
func TestAndroidTwenty48UI(t *testing.T) {
	runAppIconSuite(t, twenty48App, "TWENTY48_ICON")
}

// fern -apk builds the app from its fern.toml. The APK has the library for
// each ABI and the icon, and its manifest asks for no permission: the game
// plays its sounds with none.
func TestAndroidTwenty48Apk(t *testing.T) {
	out := filepath.Join(t.TempDir(), "twenty48.apk")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out,
		e2eharness.RepoPath(twenty48App, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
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
	for _, s := range []string{"dev.fern.twenty48", "Fern 2048"} {
		if !bytes.Contains(man, utf16le(s)) {
			t.Errorf("the manifest has no string %q", s)
		}
	}
	if bytes.Contains(man, utf16le("android.permission.")) {
		t.Error("the manifest asks for a permission")
	}
}
