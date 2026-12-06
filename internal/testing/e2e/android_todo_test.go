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

const todoApp = "examples/android/todo"

// todo_test.fern runs the list of things to do on the simulator of
// std/android/ui: it types into the field, adds items with the button and
// with the action key, marks one done, removes one, and scrolls a long
// list.
func TestAndroidTodoProgram(t *testing.T) {
	runAppSuite(t, todoApp, "todo_test.fern")
}

// web.fern is the list for a web page. A tap on the field shows the
// keyboard, the keyboard gives the field its text, and the action key adds
// the item and hides the keyboard.
func TestAndroidTodoWeb(t *testing.T) {
	wasm, fonts := buildWebApp(t, todoApp)
	// The middle of the field on a window of 360 by 640 at 1 pixel to the dp.
	const field = "touch 0 126 115\nafter 50\ntouch 1 126 115\n"
	head := "window 360 640 1\n" + fonts

	_, notes := runWebApp(t, wasm, head)
	if got, want := lastSpoken(notes), "spoken What is next?\tAdd\tTo do\tNothing to do"; got != want {
		t.Errorf("first screen: %q, want %q", got, want)
	}

	_, notes = runWebApp(t, wasm, head+field+"text Water\n")
	if !strings.Contains(notes, "calls keyboard \n") {
		t.Errorf("a tap on the field wrote no \"calls keyboard\" line:\n%s", notes)
	}
	if got, want := lastSpoken(notes), "spoken What is next?, Water\tAdd\tTo do\tNothing to do"; got != want {
		t.Errorf("after the text: %q, want %q", got, want)
	}

	_, notes = runWebApp(t, wasm, head+field+"text Water the fern\nenter\n")
	if !strings.Contains(notes, "calls no keyboard\n") {
		t.Errorf("the action key wrote no \"calls no keyboard\" line:\n%s", notes)
	}
	if got, want := lastSpoken(notes), "spoken What is next?\tAdd\tWater the fern, off\tRemove\tTo do\t1 of 1 left\tWater the fern"; got != want {
		t.Errorf("after the action key: %q, want %q", got, want)
	}
}

// fern -apk builds the app from its fern.toml, with the classes.dex of
// the accessibility classes and of the text field of the keyboard.
func TestAndroidTodoApk(t *testing.T) {
	out := filepath.Join(t.TempDir(), "todo.apk")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out,
		e2eharness.RepoPath(todoApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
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
	if !bytes.Contains(readZipEntry(t, zr, "classes.dex"), []byte("dev/fern/android/TextField")) {
		t.Error("classes.dex has no class of the text field of the keyboard")
	}
}
