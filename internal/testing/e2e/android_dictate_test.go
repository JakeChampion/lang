package e2e

import (
	"archive/zip"
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const dictateApp = "examples/android/dictate"

// transcript_test.fern checks the text of a dictation: a partial result
// replaces the provisional text, a final result commits one time, and a
// cancel discards the provisional text.
func TestAndroidDictateTranscript(t *testing.T) {
	runAppSuite(t, dictateApp, "transcript_test.fern")
}

// board_test.fern checks the states of the keyboard: a key gives text, the
// microphone key starts a dictation after the text before the cursor
// arrives, and a hidden keyboard cancels the dictation.
func TestAndroidDictateBoard(t *testing.T) {
	runAppSuite(t, dictateApp, "board_test.fern")
}

// spoken_test.fern checks the words that a dictation writes as marks.
func TestAndroidDictateSpoken(t *testing.T) {
	runAppSuite(t, dictateApp, "spoken_test.fern")
}

// models_test.fern checks the taps and the lines of the page of the
// speech models.
func TestAndroidDictateModels(t *testing.T) {
	runAppSuite(t, dictateApp, "models_test.fern")
}

// settings_test.fern checks the settings and the text of their file.
func TestAndroidDictateSettings(t *testing.T) {
	runAppSuite(t, dictateApp, "settings_test.fern")
}

// predict_test.fern checks the prediction of words: the list of words, the
// words that the keyboard learns, and the path of a finger over the keys.
func TestAndroidDictatePredict(t *testing.T) {
	runAppSuite(t, dictateApp, "predict_test.fern")
}

// maths_test.fern checks the result of an expression that the person
// types.
func TestAndroidDictateMaths(t *testing.T) {
	runAppSuite(t, dictateApp, "maths_test.fern")
}

// keys_test.fern checks where the keys are, and the stub recognizer.
func TestAndroidDictateKeys(t *testing.T) {
	runAppSuite(t, dictateApp, "keys_test.fern")
}

// endpoint_test.fern checks the detector of the end of speech: a pause
// between two phrases is not the end, and a click or steady noise is not
// speech.
func TestAndroidDictateEndpoint(t *testing.T) {
	runAppSuite(t, dictateApp, "endpoint_test.fern")
}

// screen_test.fern checks the picture of the keys on a frame in memory.
func TestAndroidDictateScreen(t *testing.T) {
	runAppSuite(t, dictateApp, "screen_test.fern")
}

// moonshine_test.fern checks the Moonshine speech model in Fern against
// the reference implementation: the values of the encoder, the scores of
// the decoder, and the tokens, for a small model with random weights.
func TestAndroidDictateMoonshine(t *testing.T) {
	runAppSuite(t, dictateApp, "moonshine_test.fern")
}

// parakeet_test.fern checks the Parakeet speech model in Fern against the
// reference implementation: the rows of the sound, the rows of the encoder
// and the tokens, for a small model with random weights.
func TestAndroidDictateParakeet(t *testing.T) {
	runAppSuite(t, dictateApp, "parakeet_test.fern")
}

// moonshine_tool.fern runs the model on a file of audio. With no
// arguments it tells how to call it.
func TestAndroidDictateMoonshineTool(t *testing.T) {
	host := e2eharness.HostSelfHostTarget()
	if host == "" {
		t.Skipf("no self-host target runs natively on %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	bin := filepath.Join(t.TempDir(), "moonshine_tool")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-target", host, "-o", bin, e2eharness.RepoPath(dictateApp, "moonshine_tool.fern"), e2eharness.SelfHostStdlibRoot(t))
	cmd.Env = e2eharness.ChildEnv()
	if o, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fern: %v\n%s", err, o)
	}
	out, err := exec.Command(bin).CombinedOutput()
	if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 2 || !bytes.Contains(out, []byte("usage: moonshine_tool [--tokens] WEIGHTS TOKENIZER AUDIO")) {
		t.Fatalf("moonshine_tool with no arguments: %v\n%s", err, out)
	}
	// The tool reads the audio first, so a bad file costs no load of a model.
	junk := filepath.Join(t.TempDir(), "junk.flac")
	if err := os.WriteFile(junk, []byte("not audio"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err = exec.Command(bin, "--tokens", "none.safetensors", "none.json", junk).CombinedOutput()
	if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 1 || !bytes.Contains(out, []byte("the audio is not a FLAC file that the tool supports")) {
		t.Fatalf("moonshine_tool with a bad FLAC file: %v\n%s", err, out)
	}
}

// fern -apk builds the keyboard from its fern.toml. The manifest declares
// the input method. The app has the permissions for the microphone and for
// the contacts only, so it cannot reach the network.
func TestAndroidDictateApk(t *testing.T) {
	out := filepath.Join(t.TempDir(), "dictate.apk")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out,
		e2eharness.RepoPath(dictateApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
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
	for _, name := range []string{"AndroidManifest.xml", "classes.dex", "res/xml/method.xml", "lib/arm64-v8a/libapp.so", "lib/x86_64/libapp.so"} {
		if !have[name] {
			t.Errorf("the APK has no %s", name)
		}
	}
	dex := readZipEntry(t, zr, "classes.dex")
	for _, class := range []string{"dev/fern/dictate/Keys", "dev/fern/dictate/Board", "dev/fern/android/Speech", "dev/fern/android/TextField"} {
		if !bytes.Contains(dex, []byte(class)) {
			t.Errorf("classes.dex has no class %s", class)
		}
	}
	manifest := readZipEntry(t, zr, "AndroidManifest.xml")
	if !bytes.Contains(manifest, utf16le("android.permission.BIND_INPUT_METHOD")) {
		t.Error("the manifest does not declare the input method")
	}
	if !bytes.Contains(manifest, utf16le("android.permission.RECORD_AUDIO")) {
		t.Error("the manifest does not ask for the microphone")
	}
	if !bytes.Contains(manifest, utf16le("android.permission.READ_CONTACTS")) {
		t.Error("the manifest does not ask for the contacts")
	}
	if n := bytes.Count(manifest, utf16le("android.permission.")); n != 3 {
		t.Errorf("the manifest names %d permissions, want the microphone, the contacts and the bind permission only", n)
	}
}

// reader_test.fern checks what a screen reader finds on the keyboard: the
// name, the place and the actions of each item, and the contrast of the
// colors of the two themes.
func TestAndroidDictateReader(t *testing.T) {
	runAppSuite(t, dictateApp, "reader_test.fern")
}
