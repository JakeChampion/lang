package e2e

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const readApp = "examples/android/read"

// book_test.fern checks the reader of a book: the pages of each document
// of the spine, a new size of the page, the table of contents, the links,
// a saved place, the pictures, the hyphens, the passages of a page, the
// fonts of a book, a search for a text, the word at a place of a page,
// the sentences of a page for a voice, and bytes that are not a book.
func TestAndroidReadBook(t *testing.T) {
	runAppSuite(t, readApp, "book_test.fern")
}

// shelf_test.fern checks the text that the app saves: the place, the
// bookmarks, the highlights and the notes of each document. It checks also a text
// that the module did not write, the order of the bookmarks, and the
// most documents.
func TestAndroidReadShelf(t *testing.T) {
	runAppSuite(t, readApp, "shelf_test.fern")
}

// paint_test.fern checks the painter of a page: the glyphs of the text at
// two scales, the colours of the two themes, the lines of a link, a rule
// and a picture.
func TestAndroidReadPaint(t *testing.T) {
	runAppSuite(t, readApp, "paint_test.fern")
}

// world_test.fern checks a page of a book in English, in Arabic, in
// Hebrew, in Hindi, and in Japanese with vertical lines. It compares a
// picture of each page, as text, with the correct one.
func TestAndroidReadWorld(t *testing.T) {
	runAppSuite(t, readApp, "world_test.fern")
}

// pdfbook_test.fern checks the reader of a PDF file: the picture of each
// page for the size of the column, the turns of a page that is longer
// than the column, a page that is wider than the column, a page with a
// unit of two points, the links of a page, the lines of the passages of
// a page, and the words of a page. It checks also the outline, the next
// page for a voice, a search for a text, a file with a password, and
// bytes that are not a PDF file. It checks the worker of the reader also: a page with much work,
// and a worker that ended.
func TestAndroidReadPdfBook(t *testing.T) {
	runAppSuite(t, readApp, "pdfbook_test.fern")
}

// control_test.fern runs the app on a device with a frame in memory: the
// touches and the keys that turn a page, the bar, the size of the text,
// the table of contents, the saved place, a book from a different app, a
// new size of the window, the links, the night theme, the items for an
// accessibility service, the voice that reads the book, the bookmarks,
// and the bar of a search with the keyboard of the system. It checks
// also the selection of text with a long touch in a book and in a PDF
// file, the highlights and their notes. It runs the app on a PDF file
// also: its pages, its links, its outline, a page that is larger than
// the column, its saved page, the voice, a search, and the field for
// the password of an encrypted file. A page with much
// work does not stop the app, and the voice waits for the text of such a
// page.
func TestAndroidReadControl(t *testing.T) {
	runAppSuite(t, readApp, "control_test.fern")
}

// fern -apk builds the app from its fern.toml. The APK has the library for
// each ABI and the class of the activity. The manifest has the filter for
// an EPUB file and for a PDF file, and no permission.
func TestAndroidReadApk(t *testing.T) {
	out := filepath.Join(t.TempDir(), "read.apk")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out,
		e2eharness.RepoPath(readApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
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
	for _, name := range []string{"AndroidManifest.xml", "classes.dex", "lib/arm64-v8a/libapp.so", "lib/x86_64/libapp.so"} {
		if !have[name] {
			t.Errorf("the APK has no %s", name)
		}
	}
	man := readZipEntry(t, zr, "AndroidManifest.xml")
	for _, s := range []string{"dev.fern.read", "Fern Read", "dev.fern.read.Main", "android.intent.action.VIEW", "application/epub+zip", "application/pdf"} {
		if !bytes.Contains(man, utf16le(s)) {
			t.Errorf("the manifest has no string %q", s)
		}
	}
	if n := bytes.Count(man, utf16le("android.permission.")); n != 0 {
		t.Errorf("the manifest names %d permissions, want 0", n)
	}
}
