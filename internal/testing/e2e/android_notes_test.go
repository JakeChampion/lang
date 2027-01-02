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

const notesApp = "examples/android/notes"

// ink_test.fern checks the pixels of a stroke, the eraser, the steps back and
// forward of a page, and the file of a note.
func TestAndroidNotesInk(t *testing.T) {
	runAppSuite(t, notesApp, "ink_test.fern")
}

// ahead_test.fern checks the guess of the next place of the finger.
func TestAndroidNotesAhead(t *testing.T) {
	runAppSuite(t, notesApp, "ahead_test.fern")
}

// pace_test.fern checks the delay of the line from the times of the frames.
func TestAndroidNotesPace(t *testing.T) {
	runAppSuite(t, notesApp, "pace_test.fern")
}

// hand_test.fern checks what a finger, two fingers, a pen, its eraser end and
// the palm of a hand do on a page.
func TestAndroidNotesHand(t *testing.T) {
	runAppSuite(t, notesApp, "hand_test.fern")
}

// gpu_test.fern draws a page in tiles with Mesa, and compares it with the same
// page that the CPU draws in one piece: a line that grows, the eraser, a move,
// a zoom, the dark theme and a new context.
func TestAndroidNotesGPU(t *testing.T) {
	runGLCheck(t, "examples/android/notes/gpu_test.fern", "1111111111")
}

// send_test.fern reads the picture and the PDF file of a note back.
func TestAndroidNotesSend(t *testing.T) {
	runAppSuite(t, notesApp, "send_test.fern")
}

// notes_test.fern runs the pages on the simulator of std/android/ui with the
// files of the notes in a directory of the test.
func TestAndroidNotesPages(t *testing.T) {
	runAppSuite(t, notesApp, "notes_test.fern")
}

// fern -apk builds Fern Notes from its fern.toml. The app has no permission.
func TestAndroidNotesApk(t *testing.T) {
	out := filepath.Join(t.TempDir(), "notes.apk")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out,
		e2eharness.RepoPath(notesApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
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
	man := readZipEntry(t, zr, "AndroidManifest.xml")
	if !bytes.Contains(man, utf16le("dev.fern.notes")) {
		t.Error("the manifest has no package dev.fern.notes")
	}
	if bytes.Contains(man, utf16le("android.permission.")) {
		t.Error("the app asks for a permission")
	}
}
