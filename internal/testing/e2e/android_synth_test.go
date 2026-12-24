package e2e

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const synthApp = "examples/android/synth"

// keys_test.fern checks the keyboard on the screen: the note of each key,
// the key at a place, and the keys of a width.
func TestAndroidSynthKeys(t *testing.T) {
	runAppSuite(t, synthApp, "keys_test.fern")
}

// synth_test.fern runs the screen of the app on the simulator of
// std/android/ui, with the engine and no audio stream: a key, a chord, a
// finger that moves from key to key, the filter pad, the sounds, a pause,
// and a new stream.
func TestAndroidSynthScreen(t *testing.T) {
	runAppSuite(t, synthApp, "synth_test.fern")
}

// fern -apk builds the app from its fern.toml. The APK has the library for
// each ABI, and its manifest asks for no permission: AAudio plays with none.
func TestAndroidSynthApk(t *testing.T) {
	out := filepath.Join(t.TempDir(), "synth.apk")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out,
		e2eharness.RepoPath(synthApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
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
	for _, s := range []string{"dev.fern.synth", "Fern Synth"} {
		if !bytes.Contains(man, utf16le(s)) {
			t.Errorf("the manifest has no string %q", s)
		}
	}
	if bytes.Contains(man, utf16le("android.permission.")) {
		t.Error("the manifest asks for a permission")
	}
}

// engine_test.fern runs the engine of the synthesizer with no audio
// device: the waves, the pitch of a note, the envelopes, the filter, the
// voices, the ring of events, and a fingerprint of each preset.
func TestAndroidSynthEngine(t *testing.T) {
	runAppSuite(t, synthApp, "engine_test.fern")
}

// midi_test.fern checks the MIDI stream: each message, running status,
// real-time bytes in a message, system exclusive messages, and random
// bytes.
func TestAndroidSynthMidi(t *testing.T) {
	runAppSuite(t, synthApp, "midi_test.fern")
}

// patch_test.fern checks the parameters that a patch gives the engine at
// each sample rate, and an engine that a stream of MIDI bytes plays.
func TestAndroidSynthPatch(t *testing.T) {
	runAppSuite(t, synthApp, "patch_test.fern")
}
