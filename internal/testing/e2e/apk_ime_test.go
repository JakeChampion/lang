package e2e

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// fern -apk gives an app with a class that extends InputMethodService an
// exported service that the system binds as an input method: the
// permission BIND_INPUT_METHOD, the intent filter android.view.InputMethod,
// and the meta-data android.view.im, which names an XML resource with the
// root element input-method.
func TestApkInputMethod(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "imetest.apk")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out, "-apk-package", "dev.fern.imetest", e2eharness.RepoPath("tests/android/ime", "app.fern"), e2eharness.SelfHostStdlibRoot(t))
	cmd.Env = e2eharness.ChildEnv()
	if o, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fern -apk: %v\n%s", err, o)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	zr := zipOf(t, raw)
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	if got := strings.Join(names, " "); got != "AndroidManifest.xml classes.dex resources.arsc res/xml/data_extraction_rules.xml res/xml/full_backup_content.xml res/xml/method.xml lib/arm64-v8a/libapp.so lib/x86_64/libapp.so" {
		t.Errorf("entries = %s", got)
	}
	man := readZipEntry(t, zr, "AndroidManifest.xml")
	// The manifest, the application, the uses-sdk, the activity with its
	// meta-data, intent filter, action and category, and then the service
	// with its intent filter, action and meta-data.
	if n := xmlElements(t, "AndroidManifest.xml", man); n != 12 {
		t.Errorf("the manifest has %d elements, want 12", n)
	}
	for _, s := range []string{"dev.fern.imetest.Keys", "android.permission.BIND_INPUT_METHOD", "android.view.InputMethod", "android.view.im"} {
		if !bytes.Contains(man, utf16le(s)) {
			t.Errorf("the manifest has no string %q", s)
		}
	}
	// The meta-data names the file of the input method, 0x7f020002: it
	// comes after the two files of the backup rules in the xml type.
	if n := bytes.Count(man, []byte{8, 0, 0, 1, 2, 0, 2, 0x7f}); n != 1 {
		t.Errorf("the manifest has %d references to the file of the input method, want 1", n)
	}
	table := readZipEntry(t, zr, "resources.arsc")
	for _, s := range []string{"res/xml/method.xml", "xml", "method", "dev.fern.imetest"} {
		if !bytes.Contains(table, utf16le(s)) {
			t.Errorf("the resource table has no string %q", s)
		}
	}
	file := readZipEntry(t, zr, "res/xml/method.xml")
	if n := xmlElements(t, "res/xml/method.xml", file); n != 1 {
		t.Errorf("the file of the input method has %d elements, want 1", n)
	}
	if !bytes.Contains(file, utf16le("input-method")) {
		t.Error("the file of the input method has no input-method element")
	}
	// configChanges, 0x0101001f, as a hexadecimal number: the view stays at
	// each change of the size, the density or the devices of the screen.
	if !bytes.Contains(file, []byte{0x1f, 0, 1, 1}) || !bytes.Contains(file, []byte{8, 0, 0, 0x11, 0xf8, 0x5f, 0, 0}) {
		t.Error("the input method does not handle a new size of the screen")
	}
	verifyApkV2(t, raw)
	tree, ok := aaptTree(t, out, "AndroidManifest.xml")
	if !ok {
		return
	}
	at := strings.Index(tree, "E: service")
	if at < 0 {
		t.Fatalf("the manifest has no service:\n%s", tree)
	}
	for _, want := range []string{`"android.permission.BIND_INPUT_METHOD"`, `"android.view.InputMethod"`, `"android.view.im"`, "@0x7f020002"} {
		if !strings.Contains(tree[at:], want) {
			t.Errorf("the service of the input method has no %s:\n%s", want, tree[at:])
		}
	}
}
