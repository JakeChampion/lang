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

const plexMusicApp = "examples/android/plexmusic"

// music_test.fern builds the requests of the music API of a Plex server,
// and reads its replies.
func TestAndroidPlexMusicAPI(t *testing.T) {
	runAppSuite(t, plexMusicApp, "music_test.fern")
}

// jukebox_test.fern runs the music player on the simulator of
// std/android/ui. A function of the test answers the requests as a server
// does. The workers of the player get the files of the tracks, and a
// device that takes the samples of 20 ms at each write plays them.
func TestAndroidPlexMusicProgram(t *testing.T) {
	runAppSuite(t, plexMusicApp, "jukebox_test.fern")
}

// fern -apk builds the player from its fern.toml for both ABIs.
func TestAndroidPlexMusicApk(t *testing.T) {
	out := filepath.Join(t.TempDir(), "plexmusic.apk")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out,
		e2eharness.RepoPath(plexMusicApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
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
}
