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

// fern -apk gives an app with a class that extends HostApduService an
// exported service that the NFC service binds: the permission
// BIND_NFC_SERVICE, the intent filter HOST_APDU_SERVICE, and the meta-data
// host_apdu_service. The meta-data names an XML resource with one
// aid-filter element for each application identifier of the app. The
// identifiers come from -apk-aid, or from the aids of fern.toml. The
// callbacks of the class are the functions of std/android/hce.
func TestApkHostCardEmulation(t *testing.T) {
	dir := t.TempDir()
	app := filepath.Join(dir, "app")
	if err := os.MkdirAll(app, 0o755); err != nil {
		t.Fatal(err)
	}
	src, err := os.ReadFile(e2eharness.RepoPath("tests/android/hce", "app.fern"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(app, "app.fern"), src, 0o644); err != nil {
		t.Fatal(err)
	}
	build := func(name string, args ...string) (string, []byte, error) {
		out := filepath.Join(dir, name)
		all := append([]string{"-apk", out, "-apk-package", "dev.fern.hcetest", "-apk-label", "Fern card"}, args...)
		all = append(all, filepath.Join(app, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
		cmd := exec.Command(e2eharness.SelfHostCLI(t), all...)
		cmd.Env = e2eharness.ChildEnv()
		o, err := cmd.CombinedOutput()
		return out, o, err
	}

	// The service needs an identifier.
	out, o, err := build("none.apk")
	if want := "a @jni class that extends android.nfc.cardemulation.HostApduService needs an application identifier, and -apk-aid gives none"; err == nil || !strings.Contains(string(o), want) {
		t.Errorf("no identifier: want a refusal with %q, got %v\n%s", want, err, o)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Errorf("the refusal left an APK: %v", err)
	}

	out, o, err = build("hcetest.apk", "-apk-aid", "f04645524e01,F04645524E02")
	if err != nil {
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
	if got := strings.Join(names, " "); got != "AndroidManifest.xml classes.dex resources.arsc res/xml/data_extraction_rules.xml res/xml/full_backup_content.xml res/xml/apduservice.xml lib/arm64-v8a/libapp.so lib/x86_64/libapp.so" {
		t.Errorf("entries = %s", got)
	}
	man := readZipEntry(t, zr, "AndroidManifest.xml")
	// The manifest, the application, the uses-sdk, the activity with its
	// meta-data, intent filter, action and category, and then the service
	// with its intent filter, action and meta-data.
	if n := xmlElements(t, "AndroidManifest.xml", man); n != 12 {
		t.Errorf("the manifest has %d elements, want 12", n)
	}
	for _, s := range []string{"dev.fern.hcetest.Card", "android.permission.BIND_NFC_SERVICE", "android.nfc.cardemulation.action.HOST_APDU_SERVICE", "android.nfc.cardemulation.host_apdu_service"} {
		if !bytes.Contains(man, utf16le(s)) {
			t.Errorf("the manifest has no string %q", s)
		}
	}
	// The meta-data names the file of the service, 0x7f020002: it comes
	// after the two files of the backup rules in the xml type.
	if n := bytes.Count(man, []byte{8, 0, 0, 1, 2, 0, 2, 0x7f}); n != 1 {
		t.Errorf("the manifest has %d references to the file of the service, want 1", n)
	}
	table := readZipEntry(t, zr, "resources.arsc")
	for _, s := range []string{"res/xml/apduservice.xml", "xml", "apduservice", "dev.fern.hcetest"} {
		if !bytes.Contains(table, utf16le(s)) {
			t.Errorf("the resource table has no string %q", s)
		}
	}
	file := readZipEntry(t, zr, "res/xml/apduservice.xml")
	// The root, the group, and one filter for each identifier.
	if n := xmlElements(t, "res/xml/apduservice.xml", file); n != 4 {
		t.Errorf("the file of the service has %d elements, want 4", n)
	}
	// An identifier is in upper case, as the NFC service compares it.
	for _, s := range []string{"host-apdu-service", "aid-group", "aid-filter", "other", "Fern card", "F04645524E01", "F04645524E02"} {
		if !bytes.Contains(file, utf16le(s)) {
			t.Errorf("the file of the service has no string %q", s)
		}
	}
	if bytes.Contains(file, utf16le("f04645524e01")) {
		t.Error("the file of the service has an identifier in lower case")
	}
	verifyApkV2(t, raw)

	// The aids of fern.toml give the identifiers, and the flag takes
	// priority over them.
	toml := "[package]\nname = \"hcetest\"\nversion = \"0.1.0\"\n\n[android]\naids = [\"F04645524E03\"]\n"
	if err := os.WriteFile(filepath.Join(app, "fern.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	fromToml, o, err := build("toml.apk")
	if err != nil {
		t.Fatalf("fern -apk with the aids of fern.toml: %v\n%s", err, o)
	}
	raw, err = os.ReadFile(fromToml)
	if err != nil {
		t.Fatal(err)
	}
	file = readZipEntry(t, zipOf(t, raw), "res/xml/apduservice.xml")
	if !bytes.Contains(file, utf16le("F04645524E03")) || bytes.Contains(file, utf16le("F04645524E01")) {
		t.Error("the file of the service does not have the identifier of fern.toml")
	}
	withFlag, o, err := build("flag.apk", "-apk-aid", "F04645524E01")
	if err != nil {
		t.Fatalf("fern -apk with the flag and the aids of fern.toml: %v\n%s", err, o)
	}
	raw, err = os.ReadFile(withFlag)
	if err != nil {
		t.Fatal(err)
	}
	file = readZipEntry(t, zipOf(t, raw), "res/xml/apduservice.xml")
	if !bytes.Contains(file, utf16le("F04645524E01")) || bytes.Contains(file, utf16le("F04645524E03")) {
		t.Error("-apk-aid did not take priority over the aids of fern.toml")
	}

	if tree, ok := aaptTree(t, out, "res/xml/apduservice.xml"); ok {
		for _, want := range []string{
			"E: host-apdu-service",
			`A: android:description(0x01010020)="Fern card"`,
			"A: android:requireDeviceUnlock(0x010103ec)=(type 0x12)0x0",
			"E: aid-group",
			`A: android:category(0x010103e8)="other"`,
			`A: android:name(0x01010003)="F04645524E01"`,
			`A: android:name(0x01010003)="F04645524E02"`,
		} {
			if !strings.Contains(tree, want) {
				t.Errorf("the file of the service has no %s:\n%s", want, tree)
			}
		}
	}
	tree, ok := aaptTree(t, out, "AndroidManifest.xml")
	if !ok {
		return
	}
	at := strings.Index(tree, "E: service")
	if at < 0 {
		t.Fatalf("the manifest has no service:\n%s", tree)
	}
	for _, want := range []string{`"android.permission.BIND_NFC_SERVICE"`, `"android.nfc.cardemulation.action.HOST_APDU_SERVICE"`, `"android.nfc.cardemulation.host_apdu_service"`, "@0x7f020002"} {
		if !strings.Contains(tree[at:], want) {
			t.Errorf("the service of the card has no %s:\n%s", want, tree[at:])
		}
	}
}
