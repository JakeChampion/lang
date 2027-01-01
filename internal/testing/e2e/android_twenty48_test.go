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
// UNDO, NEW and PEEK do their work, the end of a game writes the table of scores,
// each board keeps its game, a new day ends the board of the day, and an
// accessibility service plays the game. A game also starts from a position of
// the film of a game, from a link, as a puzzle, with two players, and as a duel
// of two apps.
func TestAndroidTwenty48Control(t *testing.T) {
	runAppSuite(t, twenty48App, "control_test.fern")
}

// ui_test.fern draws each screen on a frame in memory and checks the
// colors of its parts. The launcher icon in the repository must be the
// icon that ui.icon draws.
func TestAndroidTwenty48UI(t *testing.T) {
	runAppIconSuite(t, twenty48App, "TWENTY48_ICON")
}

// run_test.fern checks the record of a game and its link, and that each puzzle
// has an answer.
func TestAndroidTwenty48Run(t *testing.T) {
	runAppSuite(t, twenty48App, "run_test.fern")
}

// phone_test.fern checks the moves from a tilt, the chords of the music, and
// the bytes of a duel.
func TestAndroidTwenty48Phone(t *testing.T) {
	runAppSuite(t, twenty48App, "phone_test.fern")
}

// fern -apk builds the app from its fern.toml. The APK has the library for
// each ABI and the icon. Its manifest has the services of the wallpaper and of
// the NFC card, and it asks for the permission NFC and no other.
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
	for _, s := range []string{"dev.fern.twenty48", "Fern 2048", "dev.fern.twenty48.Wallpaper", "dev.fern.twenty48.Card", "fern2048"} {
		if !bytes.Contains(man, utf16le(s)) {
			t.Errorf("the manifest has no string %q", s)
		}
	}
	// The services name the two permissions that only the system has.
	rest := man
	for _, s := range []string{"NFC", "BIND_WALLPAPER", "BIND_NFC_SERVICE"} {
		rest = bytes.ReplaceAll(rest, utf16le("android.permission."+s), nil)
	}
	if bytes.Contains(rest, utf16le("android.permission.")) {
		t.Error("the manifest asks for a permission other than NFC")
	}
}
