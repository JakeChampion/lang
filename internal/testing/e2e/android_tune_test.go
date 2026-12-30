package e2e

import (
	"archive/zip"
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const tuneApp = "examples/android/tune"

// engine_test.fern reads a WAV file and a FLAC file of one tune a part at a
// time, and requires each sample of the tune. It also starts a deck at a
// part of its file.
func TestAndroidTuneEngine(t *testing.T) {
	runAppSuite(t, tuneApp, "engine_test.fern")
}

// library_test.fern finds the files of sound below a directory, and gives a
// file with no tags its artist and its album from its path.
func TestAndroidTuneLibrary(t *testing.T) {
	runAppSuite(t, tuneApp, "library_test.fern")
}

// tune_test.fern runs the music player on the simulator of std/android/ui,
// with a device whose stream takes samples as the clock of the test moves. It plays a
// track in time, stops it, moves the slider, plays the next track at the
// end, and stops at a file that is not sound. It reads the tags of its
// files, and shows the artists and the albums.
func TestAndroidTuneProgram(t *testing.T) {
	runAppSuite(t, tuneApp, "tune_test.fern")
}

// web.fern is the player for a web page. Its device has no music, so the
// player makes its three tunes. A tap on a tune opens the stream of the
// page, starts it, and writes samples to it.
func TestAndroidTuneWeb(t *testing.T) {
	wasm, fonts := buildWebApp(t, tuneApp)
	wait := strings.Repeat("after 300\n", 6)
	head := "window 360 640 1\n" + fonts + wait

	_, notes := runWebApp(t, wasm, head)
	if got := lastSpoken(notes); !strings.Contains(got, "Morning Fern, Fern · First Light") || !strings.Contains(got, "3 songs") {
		t.Fatalf("after the start: %q, want the three tunes of the player", got)
	}

	// The row of "Morning Fern" on a window of 360 by 640 at 1 pixel to the dp.
	_, notes = runWebApp(t, wasm, head+"touch 0 150 194\nafter 50\ntouch 1 150 194\n"+wait)
	if got := lastSpoken(notes); !strings.Contains(got, "Now playing, Morning Fern") {
		t.Errorf("after the tap: %q, want \"Now playing, Morning Fern\"", got)
	}
	at := 0
	for _, line := range []string{"sound open 44100 2\n", "sound start\n", "sound write "} {
		next := strings.Index(notes[at:], line)
		if next < 0 {
			t.Fatalf("the notes have no %q line after the line before it:\n%.2000s", line, notes)
		}
		at += next
	}
}

// fern -apk builds the player from its fern.toml for both ABIs.
func TestAndroidTuneApk(t *testing.T) {
	out := filepath.Join(t.TempDir(), "tune.apk")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out,
		e2eharness.RepoPath(tuneApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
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
