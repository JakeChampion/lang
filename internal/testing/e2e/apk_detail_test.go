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

var detailFlags = []string{
	"-apk-permission", "BLUETOOTH_SCAN:neverForLocation,BLUETOOTH:maxSdkVersion=30,BLUETOOTH_CONNECT",
	"-apk-feature", "android.hardware.usb.host:optional,android.software.midi,android.hardware.vulkan.version:version=0x401000",
	"-apk-category", "game",
	"-apk-usb", "class=1:subclass=3,vendor=0x1234:product=22136",
}

// aaptTree is the tree that aapt prints for the binary XML file name of the
// APK at path. The second value is false when aapt is not on PATH.
func aaptTree(t *testing.T, path, name string) (string, bool) {
	t.Helper()
	aapt, err := exec.LookPath("aapt")
	if err != nil {
		return "", false
	}
	o, err := exec.Command(aapt, "dump", "xmltree", path, name).CombinedOutput()
	if err != nil {
		t.Fatalf("aapt dump xmltree %s: %v\n%s", name, err, o)
	}
	return string(o), true
}

// fern -apk writes the options of a permission as attributes of its
// uses-permission element, a uses-feature element for each feature, the
// category of the application, and, for the USB devices, an intent filter
// and a meta-data element of the activity with the file of the filters.
func TestApkManifestDetail(t *testing.T) {
	dir := t.TempDir()
	path, raw := buildApk(t, dir, detailFlags...)
	zr := zipOf(t, raw)
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	if got := strings.Join(names, " "); got != "AndroidManifest.xml classes.dex resources.arsc res/xml/data_extraction_rules.xml res/xml/full_backup_content.xml res/xml/device_filter.xml lib/arm64-v8a/libapp.so lib/x86_64/libapp.so" {
		t.Errorf("entries = %s", got)
	}
	man := readZipEntry(t, zr, "AndroidManifest.xml")
	// The elements of an app with no detail, then three permissions, three
	// features, and the intent filter, the action and the meta-data of USB.
	_, plain := buildApk(t, t.TempDir())
	before := xmlElements(t, "AndroidManifest.xml", readZipEntry(t, zipOf(t, plain), "AndroidManifest.xml"))
	if n := xmlElements(t, "AndroidManifest.xml", man); n != before+9 {
		t.Errorf("the manifest has %d elements, want %d", n, before+9)
	}
	if v, ok := applicationAttr(t, man, 0x01010545); !ok || v != 0 {
		t.Errorf("android:appCategory = %d (set %v), want 0, which is game", v, ok)
	}
	// The meta-data names the file of the filters, 0x7f020002: it comes
	// after the two files of the backup rules in the xml type.
	if n := bytes.Count(man, []byte{8, 0, 0, 1, 2, 0, 2, 0x7f}); n != 1 {
		t.Errorf("the manifest has %d references to the resource 0x7f020002, want 1", n)
	}
	table := readZipEntry(t, zr, "resources.arsc")
	for _, s := range []string{"res/xml/device_filter.xml", "device_filter"} {
		if !bytes.Contains(table, utf16le(s)) {
			t.Errorf("the resource table has no string %q", s)
		}
	}
	file := readZipEntry(t, zr, "res/xml/device_filter.xml")
	if n := xmlElements(t, "res/xml/device_filter.xml", file); n != 3 {
		t.Errorf("the file of the USB devices has %d elements, want 3", n)
	}
	verifyApkV2(t, raw)

	for _, a := range []struct {
		name      string
		id, value uint32
	}{{"usesPermissionFlags", 0x01010644, 0x10000}, {"maxSdkVersion", 0x01010271, 30}, {"version", 0x01010519, 0x401000}} {
		if v, ok := elementAttr(t, man, a.id, a.id); !ok || v != a.value {
			t.Errorf("android:%s = %#x (set %v), want %#x", a.name, v, ok, a.value)
		}
	}

	tree, ok := aaptTree(t, path, "AndroidManifest.xml")
	if !ok {
		t.Skip("aapt is not on PATH, so the manifest tree is not checked")
	}
	for _, want := range []string{
		`E: uses-permission (line=4)
      A: android:name(0x01010003)="android.permission.BLUETOOTH_SCAN" (Raw: "android.permission.BLUETOOTH_SCAN")
      A: android:usesPermissionFlags(0x01010644)=(type 0x11)0x10000
`,
		`E: uses-permission (line=6)
      A: android:name(0x01010003)="android.permission.BLUETOOTH" (Raw: "android.permission.BLUETOOTH")
      A: android:maxSdkVersion(0x01010271)=(type 0x10)0x1e
`,
		`E: uses-permission (line=8)
      A: android:name(0x01010003)="android.permission.BLUETOOTH_CONNECT" (Raw: "android.permission.BLUETOOTH_CONNECT")
    E: uses-feature (line=10)
      A: android:name(0x01010003)="android.hardware.usb.host" (Raw: "android.hardware.usb.host")
      A: android:required(0x0101028e)=(type 0x12)0x0
    E: uses-feature (line=12)
      A: android:name(0x01010003)="android.software.midi" (Raw: "android.software.midi")
      A: android:required(0x0101028e)=(type 0x12)0xffffffff
    E: uses-feature (line=14)
      A: android:name(0x01010003)="android.hardware.vulkan.version" (Raw: "android.hardware.vulkan.version")
      A: android:required(0x0101028e)=(type 0x12)0xffffffff
      A: android:version(0x01010519)=(type 0x10)0x401000
    E: application`,
		"A: android:appCategory(0x01010545)=(type 0x10)0x0\n",
		`        E: intent-filter (line=26)
          E: action (line=27)
            A: android:name(0x01010003)="android.hardware.usb.action.USB_DEVICE_ATTACHED" (Raw: "android.hardware.usb.action.USB_DEVICE_ATTACHED")
        E: meta-data (line=30)
          A: android:name(0x01010003)="android.hardware.usb.action.USB_DEVICE_ATTACHED" (Raw: "android.hardware.usb.action.USB_DEVICE_ATTACHED")
          A: android:resource(0x01010025)=@0x7f020002
`,
	} {
		if !strings.Contains(tree, want) {
			t.Errorf("the manifest has no\n%s\nin\n%s", want, tree)
		}
	}
	filters, _ := aaptTree(t, path, "res/xml/device_filter.xml")
	want := `  E: resources (line=1)
    E: usb-device (line=2)
      A: class="1" (Raw: "1")
      A: subclass="3" (Raw: "3")
    E: usb-device (line=4)
      A: vendor-id="4660" (Raw: "4660")
      A: product-id="22136" (Raw: "22136")
`
	if !strings.HasSuffix(filters, want) {
		t.Errorf("the file of the USB devices is\n%s\nwant it to end with\n%s", filters, want)
	}
}

// A feature of -apk-feature replaces the feature that -apk-tv gives with
// the same name, and the other feature of a TV stays.
func TestApkFeatureWithTv(t *testing.T) {
	_, tv := buildApk(t, t.TempDir(), "-apk-tv")
	before := xmlElements(t, "AndroidManifest.xml", readZipEntry(t, zipOf(t, tv), "AndroidManifest.xml"))
	path, raw := buildApk(t, t.TempDir(), "-apk-tv", "-apk-feature", "android.hardware.touchscreen,android.hardware.gamepad:optional")
	man := readZipEntry(t, zipOf(t, raw), "AndroidManifest.xml")
	if n := xmlElements(t, "AndroidManifest.xml", man); n != before+1 {
		t.Errorf("the manifest has %d elements, want %d: the two features of a TV and the gamepad", n, before+1)
	}
	for _, s := range []string{"android.software.leanback", "android.hardware.touchscreen", "android.hardware.gamepad"} {
		if !bytes.Contains(man, utf16le(s)) {
			t.Errorf("the manifest has no string %q", s)
		}
	}
	tree, ok := aaptTree(t, path, "AndroidManifest.xml")
	if !ok {
		t.Skip("aapt is not on PATH, so the manifest tree is not checked")
	}
	want := `    E: uses-feature (line=4)
      A: android:name(0x01010003)="android.software.leanback" (Raw: "android.software.leanback")
      A: android:required(0x0101028e)=(type 0x12)0x0
    E: uses-feature (line=6)
      A: android:name(0x01010003)="android.hardware.touchscreen" (Raw: "android.hardware.touchscreen")
      A: android:required(0x0101028e)=(type 0x12)0xffffffff
    E: uses-feature (line=8)
      A: android:name(0x01010003)="android.hardware.gamepad" (Raw: "android.hardware.gamepad")
      A: android:required(0x0101028e)=(type 0x12)0x0
    E: application`
	if !strings.Contains(tree, want) {
		t.Errorf("the manifest has no\n%s\nin\n%s", want, tree)
	}
}

// The [android] table of fern.toml gives the permissions with their
// options, the features, the category and the USB devices, and a flag
// takes priority over the table.
func TestApkManifestDetailToml(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"app.fern", "face.fern"} {
		src, err := os.ReadFile(e2eharness.RepoPath(nativeApp, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), src, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	toml := `[package]
name = "native"
lib = "app.fern"

[android]
permissions = ["BLUETOOTH_SCAN:neverForLocation", "BLUETOOTH:maxSdkVersion=30"]
features = ["android.hardware.usb.host:optional", "android.software.midi"]
category = "audio"
usb = ["class=1:subclass=3"]
queries = ["android.intent.action.MAIN", "android.intent.action.SEND"]
`
	if err := os.WriteFile(filepath.Join(dir, "fern.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	build := func(extra ...string) (string, []byte) {
		t.Helper()
		out := filepath.Join(dir, "app.apk")
		args := append([]string{"-apk", out}, extra...)
		args = append(args, filepath.Join(dir, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
		cmd := exec.Command(e2eharness.SelfHostCLI(t), args...)
		cmd.Env = e2eharness.ChildEnv()
		if o, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("fern -apk: %v\n%s", err, o)
		}
		raw, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		return out, raw
	}
	path, raw := build()
	zr := zipOf(t, raw)
	man := readZipEntry(t, zr, "AndroidManifest.xml")
	if v, ok := applicationAttr(t, man, 0x01010545); !ok || v != 1 {
		t.Errorf("android:appCategory = %d (set %v), want 1, which is audio", v, ok)
	}
	for _, s := range []string{"android.permission.BLUETOOTH_SCAN", "android.permission.BLUETOOTH", "usesPermissionFlags", "maxSdkVersion", "android.hardware.usb.host", "android.software.midi", "android.hardware.usb.action.USB_DEVICE_ATTACHED"} {
		if !bytes.Contains(man, utf16le(s)) {
			t.Errorf("the manifest has no string %q", s)
		}
	}
	if n := xmlElements(t, "res/xml/device_filter.xml", readZipEntry(t, zr, "res/xml/device_filter.xml")); n != 2 {
		t.Errorf("the file of the USB devices has %d elements, want 2", n)
	}
	for _, s := range []string{"queries", "android.intent.action.SEND"} {
		if !bytes.Contains(man, utf16le(s)) {
			t.Errorf("the manifest has no string %q of the queries", s)
		}
	}
	if tree, ok := aaptTree(t, path, "AndroidManifest.xml"); ok {
		for _, want := range []string{
			`E: queries (line=`,
			`A: android:name(0x01010003)="android.intent.action.SEND" (Raw: "android.intent.action.SEND")`,
			"A: android:usesPermissionFlags(0x01010644)=(type 0x11)0x10000\n",
			"A: android:maxSdkVersion(0x01010271)=(type 0x10)0x1e\n",
			"A: android:appCategory(0x01010545)=(type 0x10)0x1\n",
		} {
			if !strings.Contains(tree, want) {
				t.Errorf("the manifest has no %s in\n%s", want, tree)
			}
		}
	}
	_, raw = build("-apk-category", "game", "-apk-permission", "INTERNET", "-apk-feature", "android.hardware.gamepad", "-apk-usb", "vendor=1", "-apk-query", "android.intent.action.VIEW")
	zr = zipOf(t, raw)
	man = readZipEntry(t, zr, "AndroidManifest.xml")
	if v, ok := applicationAttr(t, man, 0x01010545); !ok || v != 0 {
		t.Errorf("android:appCategory = %d (set %v), want -apk-category to take priority over fern.toml", v, ok)
	}
	for _, s := range []string{"android.permission.BLUETOOTH", "usesPermissionFlags", "maxSdkVersion", "android.software.midi"} {
		if bytes.Contains(man, utf16le(s)) {
			t.Errorf("the manifest has the string %q of fern.toml, and the flags did not take priority", s)
		}
	}
	if !bytes.Contains(man, utf16le("android.intent.action.VIEW")) || bytes.Contains(man, utf16le("android.intent.action.SEND")) {
		t.Error("-apk-query did not take priority over the queries of fern.toml")
	}
	file := readZipEntry(t, zr, "res/xml/device_filter.xml")
	if !bytes.Contains(file, utf16le("vendor-id")) || bytes.Contains(file, utf16le("subclass")) {
		t.Error("-apk-usb did not take priority over the usb of fern.toml")
	}
}

// An Android App Bundle has the same detail: the attributes in the manifest
// and the file of the USB devices, each as a protocol buffer.
func TestApkManifestDetailBundle(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "app.aab")
	args := append([]string{"-apk", out}, detailFlags...)
	args = append(args, e2eharness.RepoPath(nativeApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
	cmd := exec.Command(e2eharness.SelfHostCLI(t), args...)
	cmd.Env = e2eharness.ChildEnv()
	if o, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fern -apk: %v\n%s", err, o)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	zr := zipOf(t, raw)
	man := readZipEntry(t, zr, "base/manifest/AndroidManifest.xml")
	if !wellFormedProto(man) {
		t.Error("the manifest is not a well-formed protocol buffer")
	}
	for _, s := range []string{"usesPermissionFlags", "maxSdkVersion", "appCategory", "android.hardware.vulkan.version", "android.hardware.usb.action.USB_DEVICE_ATTACHED"} {
		if !bytes.Contains(man, []byte(s)) {
			t.Errorf("the manifest has no %q", s)
		}
	}
	file := readZipEntry(t, zr, "base/res/xml/device_filter.xml")
	if !wellFormedProto(file) {
		t.Error("the file of the USB devices is not a well-formed protocol buffer")
	}
	for _, s := range []string{"usb-device", "vendor-id", "4660", "subclass"} {
		if !bytes.Contains(file, []byte(s)) {
			t.Errorf("the file of the USB devices has no %q", s)
		}
	}
	if res := readZipEntry(t, zr, "base/resources.pb"); !wellFormedProto(res) || !bytes.Contains(res, []byte("res/xml/device_filter.xml")) {
		t.Error("resources.pb is not a resource table with the file of the USB devices")
	}
}

// fern -apk refuses a permission, a feature, a category, a USB device or
// an application identifier that is not valid, and writes no APK.
func TestApkManifestDetailRefusals(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct{ flag, value, want string }{
		{"-apk-permission", "BLUETOOTH_SCAN:neverforlocation", `the options of a permission are neverForLocation and maxSdkVersion=LEVEL, and "neverforlocation" of BLUETOOTH_SCAN is not one`},
		{"-apk-permission", "BLUETOOTH:maxSdkVersion=x", `"maxSdkVersion=x" of BLUETOOTH is not one`},
		{"-apk-permission", "BLUETOOTH:maxSdkVersion=0", `"maxSdkVersion=0" of BLUETOOTH is not one`},
		{"-apk-permission", "BLUETOOTH:maxSdkVersion", `"maxSdkVersion" of BLUETOOTH is not one`},
		{"-apk-permission", "INTERNET,:neverForLocation", `-apk-permission takes permissions such as RECORD_AUDIO, and ":neverForLocation" has no name`},
		{"-apk-permission", "INTERNET,", `-apk-permission takes permissions such as RECORD_AUDIO, and "" has no name`},
		{"-apk-feature", "midi", `-apk-feature takes the full names of features, such as android.hardware.usb.host, and "midi" has none`},
		{"-apk-feature", "android.software.midi:required", `the options of a feature are optional and version=N, and "required" of android.software.midi is not one`},
		{"-apk-feature", "android.hardware.vulkan.version:version=1.1", `"version=1.1" of android.hardware.vulkan.version is not one`},
		{"-apk-feature", "android.hardware.vulkan.version:version=0x100000000", `"version=0x100000000" of android.hardware.vulkan.version is not one`},
		{"-apk-feature", "android.software.midi,android.software.midi:optional", "the feature android.software.midi is there two times"},
		{"-apk-category", "games", `-apk-category takes one of game, audio, video, image, social, news, maps, productivity, accessibility (got "games")`},
		{"-apk-query", "MAIN", `-apk-query takes the full names of intent actions, such as android.intent.action.MAIN, and "MAIN" is not one`},
		{"-apk-query", "android.intent.action.MAIN,", `and "" is not one`},
		{"-apk-query", "android..MAIN", `and "android..MAIN" is not one`},
		{"-apk-query", "android.intent.action.MAIN,android.intent.action.MAIN", "the action android.intent.action.MAIN is there two times"},
		{"-apk-usb", "midi", `-apk-usb takes devices such as vendor=0x1234:product=0x5678 or class=1:subclass=3, each key one time, and "midi" is not one`},
		{"-apk-usb", "class=1:class=2", `each key one time, and "class=1:class=2" is not one`},
		{"-apk-usb", "class=1,", `each key one time, and "" is not one`},
		{"-apk-usb", "class=256", `-apk-usb: class takes a whole number from 0 to 255 (got "256")`},
		{"-apk-usb", "vendor=0x10000", `-apk-usb: vendor takes a whole number from 0 to 65535 (got "0x10000")`},
		{"-apk-usb", "product=-1", `-apk-usb: product takes a whole number from 0 to 65535 (got "-1")`},
		{"-apk-aid", "F0464552", `-apk-aid takes application identifiers of 5 to 16 bytes as hex digits, such as F0010203040506, and "F0464552" is not one`},
		{"-apk-aid", "F04645524E0", `and "F04645524E0" is not one`},
		{"-apk-aid", "F04645524E01F04645524E01F04645524E", `and "F04645524E01F04645524E01F04645524E" is not one`},
		{"-apk-aid", "F04645524G01", `and "F04645524G01" is not one`},
		{"-apk-aid", "F04645524E01,", `and "" is not one`},
		{"-apk-aid", "F04645524E01,f04645524e01", "the application identifier F04645524E01 is there two times"},
		{"-apk-aid", "F04645524E01", "-apk-aid needs a @jni class that extends android.nfc.cardemulation.HostApduService, and the app has none"},
	} {
		out := filepath.Join(dir, "x.apk")
		cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out, tc.flag, tc.value, e2eharness.RepoPath(nativeApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
		cmd.Env = e2eharness.ChildEnv()
		o, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(o), tc.want) {
			t.Errorf("%s %s: want a refusal with %q, got %v\n%s", tc.flag, tc.value, tc.want, err, o)
		}
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Errorf("%s %s: the refusal left an APK: %v", tc.flag, tc.value, err)
		}
	}
}
