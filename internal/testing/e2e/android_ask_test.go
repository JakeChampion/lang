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

const askApp = "examples/android/ask"

// page_test.fern runs the page of the app on the simulator, with the small
// checkpoint as the model: no model, the copy and the load, an answer, a
// stop with a second prompt, a wrong file, the download button, the
// models of a phone, a delete of the model, a change of the model, a
// conversation of two turns, a conversation that is too long, a search of
// the web with a scripted model, a stop of a search, and a model that
// only searches.
func TestAndroidAskPage(t *testing.T) {
	out := askProgram(t, "page_test.fern", e2eharness.RepoPath("examples/ai", "testdata", "tiny"))
	if !bytes.Contains(out, []byte("# pass 57\n")) || !bytes.Contains(out, []byte("# fail 0\n")) {
		t.Fatalf("page_test:\n%s", out)
	}
}

// pictures_test.fern runs the screen for pictures with the small checkpoints
// of two models that read a picture.
func TestAndroidAskPictures(t *testing.T) {
	out := askProgram(t, "pictures_test.fern", e2eharness.RepoPath("examples/ai", "testdata", "tiny-viewer"), e2eharness.RepoPath("examples/ai", "checkpoints", "house.png"), e2eharness.RepoPath("examples/ai", "testdata", "tiny-scene"))
	if !bytes.Contains(out, []byte("# pass 10\n")) || !bytes.Contains(out, []byte("# fail 0\n")) {
		t.Fatalf("pictures_test:\n%s", out)
	}
}

// The tests of the modules of the app need no model and no network. Each
// has the number of its cases.
func TestAndroidAskModules(t *testing.T) {
	for _, m := range []struct {
		name string
		pass string
	}{
		{"actions_test.fern", "# pass 6\n"},
		{"agenda_test.fern", "# pass 5\n"},
		{"daily_test.fern", "# pass 3\n"},
		{"archive_test.fern", "# pass 5\n"},
		{"calc_test.fern", "# pass 3\n"},
		{"document_test.fern", "# pass 3\n"},
		{"ears_test.fern", "# pass 4\n"},
		{"markdown_test.fern", "# pass 7\n"},
		{"news_test.fern", "# pass 3\n"},
		{"passages_test.fern", "# pass 5\n"},
		{"score_test.fern", "# pass 3\n"},
		{"store_test.fern", "# pass 12\n"},
		{"tools_test.fern", "# pass 14\n"},
		{"weather_test.fern", "# pass 3\n"},
		{"websearch_test.fern", "# pass 6\n"},
	} {
		t.Run(m.name, func(t *testing.T) {
			out := askProgram(t, m.name)
			if !bytes.Contains(out, []byte(m.pass)) || !bytes.Contains(out, []byte("# fail 0\n")) {
				t.Fatalf("%s:\n%s", m.name, out)
			}
		})
	}
}

// talk_tool.fern runs the steps of the app on the host. With --plain, the
// small checkpoint answers two questions of one conversation.
func TestAndroidAskTool(t *testing.T) {
	out := askProgram(t, "talk_tool.fern", "--plain", e2eharness.RepoPath("examples/ai", "testdata", "tiny"), "What is a fern?", "Why?")
	if bytes.Count(out, []byte("\nanswer: ")) != 2 {
		t.Fatalf("talk_tool: want two answers\n%s", out)
	}
}

// measure.fern scores the answers of a model. The small checkpoint calls
// no function, and it does not write the fact of the second question.
func TestAndroidAskMeasure(t *testing.T) {
	out := askProgram(t, "measure.fern", "--plain", e2eharness.RepoPath("examples/ai", "testdata", "tiny"), "measure/small.tsv")
	if !bytes.HasSuffix(out, []byte("function: 2 of 2\nanswer: 0 of 1\n")) {
		t.Fatalf("measure: want the two scores\n%s", out)
	}
}

// askProgram builds the program `name` of the app for the host and runs
// it in the directory of the app. It returns the output of the run.
func askProgram(t *testing.T, name string, args ...string) []byte {
	t.Helper()
	host := e2eharness.HostSelfHostTarget()
	if host == "" {
		t.Skipf("no self-host target runs natively on %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	bin := filepath.Join(t.TempDir(), "program")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-target", host, "-o", bin, e2eharness.RepoPath(askApp, name), e2eharness.SelfHostStdlibRoot(t))
	cmd.Env = e2eharness.ChildEnv()
	if o, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fern: %v\n%s", err, o)
	}
	run := exec.Command(bin, args...)
	run.Dir = e2eharness.RepoPath(askApp)
	out, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v\n%s", name, err, out)
	}
	return out
}

// fern -apk builds the app from its fern.toml. Its permissions are the
// network, the microphone, and those of the foreground service and its
// notification. The APK has no weights.
func TestAndroidAskApk(t *testing.T) {
	out := filepath.Join(t.TempDir(), "ask.apk")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out,
		e2eharness.RepoPath(askApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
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
	for _, name := range []string{"AndroidManifest.xml", "lib/arm64-v8a/libapp.so", "lib/x86_64/libapp.so", "res/drawable/icon.png", "resources.arsc"} {
		if !have[name] {
			t.Errorf("the APK has no %s", name)
		}
	}
	if have["assets/model.safetensors"] || have["assets/model.gguf"] {
		t.Error("the APK has the weights of a model")
	}
	manifest := readZipEntry(t, zr, "AndroidManifest.xml")
	if !bytes.Contains(manifest, utf16le("android.permission.INTERNET")) {
		t.Error("the manifest does not ask for the network, which the download of the model needs")
	}
	if !bytes.Contains(manifest, utf16le("android.permission.RECORD_AUDIO")) {
		t.Error("the manifest does not ask for the microphone, which the speech of a person needs")
	}
	for _, name := range []string{"FOREGROUND_SERVICE", "FOREGROUND_SERVICE_DATA_SYNC", "WAKE_LOCK", "POST_NOTIFICATIONS"} {
		if !bytes.Contains(manifest, utf16le("android.permission."+name)) {
			t.Errorf("the manifest does not ask for %s, which an answer in the background needs", name)
		}
	}
	if !bytes.Contains(manifest, utf16le("android.permission.READ_CALENDAR")) {
		t.Error("the manifest does not ask for the calendar, which the model reads")
	}
	if !bytes.Contains(manifest, utf16le("com.android.alarm.permission.SET_ALARM")) {
		t.Error("the manifest does not ask for the permission to set an alarm, which a timer and an alarm need")
	}
	if !bytes.Contains(manifest, utf16le("android.permission.BIND_QUICK_SETTINGS_TILE")) {
		t.Error("the manifest lets each app bind the tile service, which only the system can do")
	}
	if n := bytes.Count(manifest, utf16le(".permission.")); n != 12 {
		t.Errorf("the manifest names %d permissions, want the ten of fern.toml and the guards of the tile and of the job", n)
	}
	for _, s := range []string{"android.intent.action.PROCESS_TEXT", "Ask Fern"} {
		if !bytes.Contains(manifest, utf16le(s)) {
			t.Errorf("the manifest has no %q, which the menu of a selected text needs", s)
		}
	}
	if !bytes.Contains(manifest, utf16le("dev.fern.ask.Answering")) {
		t.Error("the manifest has no foreground service for an answer")
	}
	for _, name := range []string{"dev.fern.ask.Main", "dev.fern.ask.Question", "android.service.quicksettings.action.QS_TILE", "dev.fern.ask.Widget", "android.appwidget.action.APPWIDGET_UPDATE"} {
		if !bytes.Contains(manifest, utf16le(name)) {
			t.Errorf("the manifest has no %s, which opens a new conversation", name)
		}
	}
	if !bytes.Contains(manifest, utf16le("android.speech.RecognitionService")) {
		t.Error("the manifest has no query for the recognition service")
	}
	if !bytes.Contains(manifest, utf16le("android.intent.action.TTS_SERVICE")) {
		t.Error("the manifest has no query for the speech engine")
	}
	dex := readZipEntry(t, zr, "classes.dex")
	for _, name := range []string{"Ldev/fern/android/Voice;", "Landroid/speech/tts/TextToSpeech$OnInitListener;", "onInit", "Ldev/fern/android/VoiceEnd;", "Landroid/speech/tts/UtteranceProgressListener;", "onDone", "Ldev/fern/ask/Answering;", "onStartCommand", "Ldev/fern/ask/Main;", "onNewIntent", "onActivityResult", "Ldev/fern/ask/Question;", "onClick", "Ldev/fern/ask/Widget;", "onReceive"} {
		if !bytes.Contains(dex, []byte(name)) {
			t.Errorf("classes.dex has no %s", name)
		}
	}
	if !bytes.Contains(manifest, utf16le("android.intent.action.SEND")) {
		t.Error("the manifest does not take a shared file")
	}
	for _, mime := range []string{"text/*", "application/pdf", "image/*"} {
		if !bytes.Contains(manifest, utf16le(mime)) {
			t.Errorf("the manifest does not take a file of the type %s", mime)
		}
	}
}
