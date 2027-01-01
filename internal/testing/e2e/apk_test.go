package e2e

import (
	"archive/zip"
	"bytes"
	"crypto/ecdsa"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/x509"
	"encoding/binary"
	"hash/adler32"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

func buildApk(t *testing.T, dir string, extra ...string) (string, []byte) {
	t.Helper()
	out := filepath.Join(dir, "app.apk")
	args := append([]string{"-apk", out}, extra...)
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
	return out, raw
}

// fern -apk writes a zip of stored, aligned entries with the manifest and a
// library for each ABI, and a v2 signature that verifies.
func TestApkWriter(t *testing.T) {
	dir := t.TempDir()
	path, raw := buildApk(t, dir, "-apk-label", "Fern Stopwatch", "-apk-package", "dev.fern.test", "-apk-min-sdk", "28", "-apk-permission", "RECORD_AUDIO,android.permission.INTERNET")
	if info, err := os.Stat(filepath.Join(dir, "app.key.pem")); err != nil {
		t.Fatalf("no new key next to the APK: %v", err)
	} else if info.Mode().Perm() != 0o600 {
		t.Errorf("the signing key has permissions %04o, want 0600", info.Mode().Perm())
	}
	if _, err := os.Stat(path + ".lib"); err == nil {
		t.Errorf("the build directory %s.lib is left behind", path)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(readZipEntry(t, zr, "AndroidManifest.xml"), utf16le("windowSoftInputMode")) {
		t.Error("the activity has no windowSoftInputMode, so the content rectangle does not leave out the keyboard")
	}
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
		if f.Method != zip.Store {
			t.Errorf("%s: method %d, want stored", f.Name, f.Method)
		}
		off, err := f.DataOffset()
		if err != nil {
			t.Fatal(err)
		}
		align := int64(4)
		if strings.HasSuffix(f.Name, ".so") {
			align = 16384
		}
		if off%align != 0 {
			t.Errorf("%s: data at %d, want a multiple of %d", f.Name, off, align)
		}
	}
	if got := strings.Join(names, " "); got != "AndroidManifest.xml classes.dex resources.arsc res/xml/data_extraction_rules.xml res/xml/full_backup_content.xml lib/arm64-v8a/libapp.so lib/x86_64/libapp.so" {
		t.Errorf("entries = %s", got)
	}
	man := readZipEntry(t, zr, "AndroidManifest.xml")
	for _, s := range []string{"dev.fern.test", "Fern Stopwatch", "android.app.NativeActivity", "android.app.lib_name", "app", "uses-permission", "android.permission.RECORD_AUDIO", "android.permission.INTERNET"} {
		if !bytes.Contains(man, utf16le(s)) {
			t.Errorf("the manifest has no string %q", s)
		}
	}
	if v, ok := applicationAttr(t, man, extractNativeLibsID); !ok || v != 0 {
		t.Errorf("android:extractNativeLibs = %#x (set %v), want false for stored libraries", v, ok)
	}
	// singleTask: a second start gives its intent to the activity that runs,
	// and does not put a second activity, with a second loop, on top of it.
	if v, ok := activityAttr(t, man, launchModeID); !ok || v != 2 {
		t.Errorf("android:launchMode = %#x (set %v), want 2 (singleTask)", v, ok)
	}
	verifyApkV2(t, raw)
	if apksigner, err := exec.LookPath("apksigner"); err == nil {
		if o, err := exec.Command(apksigner, "verify", "--min-sdk-version", "24", path).CombinedOutput(); err != nil {
			t.Errorf("apksigner verify: %v\n%s", err, o)
		}
	}
	if aapt, err := exec.LookPath("aapt"); err == nil {
		o, err := exec.Command(aapt, "dump", "badging", path).CombinedOutput()
		if err != nil || !strings.Contains(string(o), "package: name='dev.fern.test'") || !strings.Contains(string(o), "native-code: 'arm64-v8a' 'x86_64'") ||
			!strings.Contains(string(o), "sdkVersion:'28'") || !strings.Contains(string(o), "uses-permission: name='android.permission.RECORD_AUDIO'") {
			t.Errorf("aapt dump badging: %v\n%s", err, o)
		}
	}

	// The same key gives the same APK.
	_, again := buildApk(t, dir, "-apk-label", "Fern Stopwatch", "-apk-package", "dev.fern.test", "-apk-min-sdk", "28", "-apk-permission", "RECORD_AUDIO,android.permission.INTERNET")
	if !bytes.Equal(raw, again) {
		t.Error("two builds with the same key give different APKs")
	}
}

func writeApkFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// -apk-abi builds only the ABIs of its list. The DEX file is the same.
func TestApkAbi(t *testing.T) {
	dir := t.TempDir()
	app := filepath.Join(dir, "app.fern")
	writeApkFile(t, app, `import "std/jni";

pub function ANativeActivity_onCreate(a: usize, b: usize, c: usize): () {
}

@jni("dev.fern.app.Alarm extends android.content.BroadcastReceiver", "void onReceive(android.content.Context, android.content.Intent)")
pub function alarm(env: jni.Env, thiz: jni.Object, context: jni.Object, intent: jni.Object): () {
}
`)
	build := func(out string, flags ...string) (*zip.Reader, string) {
		args := append([]string{"-apk", out, "-apk-key", filepath.Join(dir, "key.pem")}, flags...)
		cmd := exec.Command(e2eharness.SelfHostCLI(t), append(args, app, e2eharness.SelfHostStdlibRoot(t))...)
		cmd.Env = e2eharness.ChildEnv()
		if o, err := cmd.CombinedOutput(); err != nil {
			return nil, string(o)
		}
		raw, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			t.Fatal(err)
		}
		return zr, ""
	}
	both, o := build(filepath.Join(dir, "both.apk"), "-apk-abi", "x86_64,arm64-v8a")
	one, o1 := build(filepath.Join(dir, "one.apk"), "-apk-abi=x86_64")
	if both == nil || one == nil {
		t.Fatalf("build: %s%s", o, o1)
	}
	if len(both.File) != len(one.File)+1 || !bytes.Equal(readZipEntry(t, both, "classes.dex"), readZipEntry(t, one, "classes.dex")) {
		t.Errorf("the APK of one ABI has %d entries, and the other one %d", len(one.File), len(both.File))
	}
	for _, f := range one.File {
		if strings.HasPrefix(f.Name, "lib/") && !strings.HasPrefix(f.Name, "lib/x86_64/") {
			t.Errorf("the APK for x86_64 has %s", f.Name)
		}
	}
	writeApkFile(t, filepath.Join(dir, "fern.toml"), "[package]\nname = \"app\"\n\n[android]\nabi = [\"x86_64\"]\n")
	manifest, o := build(filepath.Join(dir, "manifest.apk"))
	if manifest == nil || len(manifest.File) != len(one.File) {
		t.Errorf("the APK of a manifest with one ABI is not that of -apk-abi: %s", o)
	}
	if zr, o := build(filepath.Join(dir, "none.apk"), "-apk-abi", "x86_64,mips"); zr != nil || !strings.Contains(o, `-apk-abi takes arm64-v8a and x86_64 (got "mips")`) {
		t.Errorf("-apk-abi mips: want a refusal, got %s", o)
	}
}

// -apk-compress deflates the libraries, and the manifest tells Android to
// extract them. The other entries stay stored, and the signature verifies.
func TestApkCompress(t *testing.T) {
	dir := t.TempDir()
	_, stored := buildApk(t, dir)
	path, raw := buildApk(t, dir, "-apk-compress")
	if len(raw) >= len(stored) {
		t.Errorf("the compressed APK has %d bytes, and the stored one %d", len(raw), len(stored))
	}
	zs, err := zip.NewReader(bytes.NewReader(stored), int64(len(stored)))
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		want := zip.Store
		if strings.HasSuffix(f.Name, ".so") {
			want = zip.Deflate
			if !bytes.Equal(readZipEntry(t, zr, f.Name), readZipEntry(t, zs, f.Name)) {
				t.Errorf("%s inflates to other bytes than the stored library", f.Name)
			}
		}
		if f.Method != want {
			t.Errorf("%s: method %d, want %d", f.Name, f.Method, want)
		}
		if off, err := f.DataOffset(); err != nil || off%4 != 0 {
			t.Errorf("%s: data at %d, want a multiple of 4 (%v)", f.Name, off, err)
		}
	}
	if v, ok := applicationAttr(t, readZipEntry(t, zr, "AndroidManifest.xml"), extractNativeLibsID); !ok || v != 0xffffffff {
		t.Errorf("android:extractNativeLibs = %#x (set %v), want true for deflated libraries", v, ok)
	}
	verifyApkV2(t, raw)
	if apksigner, err := exec.LookPath("apksigner"); err == nil {
		if o, err := exec.Command(apksigner, "verify", "--min-sdk-version", "24", path).CombinedOutput(); err != nil {
			t.Errorf("apksigner verify: %v\n%s", err, o)
		}
	}
}

const extractNativeLibsID = 0x010104ea

const launchModeID = 0x0101001d

const usesCleartextTrafficID = 0x010104ec

const allowBackupID = 0x01010280

const debuggableID = 0x0101000f

const themeID = 0x01010000

// Theme.DeviceDefault.Wallpaper.NoTitleBar, the theme of a home screen, and
// Theme.NoTitleBar.Fullscreen, the theme of other apps.
const homeThemeID = 0x0103013d

const appThemeID = 0x0103000a

// TestApkCleartext checks that -apk-cleartext sets
// android:usesCleartextTraffic, so the Java networking of the app, such as
// a media player, can use http://, and that an APK without it leaves the
// attribute out.
func TestApkCleartext(t *testing.T) {
	dir := t.TempDir()
	_, plain := buildApk(t, dir)
	if v, ok := applicationAttr(t, readZipEntry(t, zipOf(t, plain), "AndroidManifest.xml"), usesCleartextTrafficID); ok {
		t.Errorf("android:usesCleartextTraffic = %#x with no -apk-cleartext, want no attribute", v)
	}
	_, raw := buildApk(t, dir, "-apk-cleartext")
	if v, ok := applicationAttr(t, readZipEntry(t, zipOf(t, raw), "AndroidManifest.xml"), usesCleartextTrafficID); !ok || v != 0xffffffff {
		t.Errorf("android:usesCleartextTraffic = %#x (set %v), want true", v, ok)
	}
	if v, ok := applicationAttr(t, readZipEntry(t, zipOf(t, raw), "AndroidManifest.xml"), extractNativeLibsID); !ok || v != 0 {
		t.Errorf("android:extractNativeLibs = %#x (set %v), want false beside the cleartext attribute", v, ok)
	}
	verifyApkV2(t, raw)
}

func TestApkBackupRules(t *testing.T) {
	dir := t.TempDir()
	_, plain := buildApk(t, dir)
	_, enabled := buildApk(t, dir, "-apk-backup")
	defaultZip, enabledZip := zipOf(t, plain), zipOf(t, enabled)
	manifest := readZipEntry(t, defaultZip, "AndroidManifest.xml")
	optIn := readZipEntry(t, enabledZip, "AndroidManifest.xml")
	for _, rules := range []struct {
		name           string
		attr, resource uint32
		elements       int
		tags           []string
	}{
		{"data_extraction_rules", 0x0101063e, 0x7f020000, 21, []string{"data-extraction-rules", "cloud-backup", "device-transfer"}},
		{"full_backup_content", 0x010104eb, 0x7f020001, 10, []string{"full-backup-content"}},
	} {
		if v, ok := applicationAttr(t, manifest, rules.attr); !ok || v != rules.resource {
			t.Errorf("%s manifest reference = %#x, want %#x", rules.name, v, rules.resource)
		}
		if _, ok := applicationAttr(t, optIn, rules.attr); ok {
			t.Errorf("-apk-backup retains %s", rules.name)
		}
		path := "res/xml/" + rules.name + ".xml"
		if f, err := enabledZip.Open(path); err == nil {
			f.Close()
			t.Errorf("-apk-backup includes %s", path)
		}
		xml := readZipEntry(t, defaultZip, path)
		if got := xmlElements(t, path, xml); got != rules.elements {
			t.Errorf("%s has %d elements, want %d", path, got, rules.elements)
		}
		for _, name := range append(rules.tags, "exclude", "domain", "path", ".", "root", "file", "database", "sharedpref", "external", "device_root", "device_file", "device_database", "device_sharedpref") {
			if !bytes.Contains(xml, utf16le(name)) {
				t.Errorf("%s lacks %q", path, name)
			}
		}
	}
}

// TestApkDebuggable checks that -apk-debuggable sets android:debuggable, so
// adb run-as can read the files of the app, and that an APK without it
// leaves the attribute out.
func TestApkDebuggable(t *testing.T) {
	dir := t.TempDir()
	_, plain := buildApk(t, dir)
	plainManifest := readZipEntry(t, zipOf(t, plain), "AndroidManifest.xml")
	if v, ok := applicationAttr(t, plainManifest, allowBackupID); !ok || v != 0 {
		t.Errorf("android:allowBackup = %#x (set %v), want false by default", v, ok)
	}
	if v, ok := applicationAttr(t, plainManifest, debuggableID); ok {
		t.Errorf("android:debuggable = %#x with no -apk-debuggable, want no attribute", v)
	}
	_, raw := buildApk(t, dir, "-apk-debuggable", "-apk-cleartext", "-apk-backup")
	man := readZipEntry(t, zipOf(t, raw), "AndroidManifest.xml")
	if v, ok := applicationAttr(t, man, allowBackupID); !ok || v != 0xffffffff {
		t.Errorf("android:allowBackup = %#x (set %v), want true with -apk-backup", v, ok)
	}
	if v, ok := applicationAttr(t, man, debuggableID); !ok || v != 0xffffffff {
		t.Errorf("android:debuggable = %#x (set %v), want true", v, ok)
	}
	if v, ok := applicationAttr(t, man, usesCleartextTrafficID); !ok || v != 0xffffffff {
		t.Errorf("android:usesCleartextTraffic = %#x (set %v), want true beside the debuggable attribute", v, ok)
	}
	if v, ok := applicationAttr(t, man, extractNativeLibsID); !ok || v != 0 {
		t.Errorf("android:extractNativeLibs = %#x (set %v), want false beside the debuggable attribute", v, ok)
	}
	verifyApkV2(t, raw)
}

func zipOf(t *testing.T, raw []byte) *zip.Reader {
	t.Helper()
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	return z
}

// The value of the attribute with the resource ID `id` on the application
// element of the binary manifest `man`. The application element is the one
// with android:hasCode.
func applicationAttr(t *testing.T, man []byte, id uint32) (uint32, bool) {
	t.Helper()
	return elementAttr(t, man, 0x0101000c, id)
}

// activityAttr is the attribute id of the activity, the element with
// android:configChanges.
func activityAttr(t *testing.T, man []byte, id uint32) (uint32, bool) {
	t.Helper()
	return elementAttr(t, man, 0x0101001f, id)
}

// elementAttr is the attribute id of the first element of the binary
// manifest man that has the attribute marker.
func elementAttr(t *testing.T, man []byte, marker uint32, id uint32) (uint32, bool) {
	t.Helper()
	le := binary.LittleEndian
	var resmap []uint32
	for off := 8; off+8 <= len(man); {
		typ := le.Uint16(man[off:])
		size := int(le.Uint32(man[off+4:]))
		if size < 8 || off+size > len(man) {
			t.Fatalf("the manifest has a bad chunk at %d", off)
		}
		switch typ {
		case 0x180:
			for p := off + 8; p+4 <= off+size; p += 4 {
				resmap = append(resmap, le.Uint32(man[p:]))
			}
		case 0x102:
			attrs := map[uint32]uint32{}
			var ids []uint32
			for k := 0; k < int(le.Uint16(man[off+28:])); k++ {
				a := off + 36 + 20*k
				if name := int(le.Uint32(man[a+4:])); name < len(resmap) {
					ids = append(ids, resmap[name])
					attrs[resmap[name]] = le.Uint32(man[a+16:])
				}
			}
			if _, ok := attrs[marker]; ok {
				// Android looks up framework attributes in resource ID order.
				if !slices.IsSorted(ids) {
					t.Fatalf("manifest attributes out of resource ID order: %#x", ids)
				}
				v, ok := attrs[id]
				return v, ok
			}
		}
		off += size
	}
	t.Fatalf("the manifest has no element with the attribute %#x", marker)
	return 0, false
}

func TestApkRefusals(t *testing.T) {
	dir := t.TempDir()
	for _, flag := range [][]string{{"-target", "arm64-android"}, {"-shared"}, {"-o", filepath.Join(dir, "x")}} {
		args := append([]string{"-apk", filepath.Join(dir, "x.apk")}, flag...)
		args = append(args, e2eharness.RepoPath(nativeApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
		cmd := exec.Command(e2eharness.SelfHostCLI(t), args...)
		cmd.Env = e2eharness.ChildEnv()
		o, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(o), "-apk builds the library for both Android ABIs itself, so it takes no "+flag[0]) {
			t.Errorf("%v: want a refusal, got %v\n%s", flag, err, o)
		}
	}
	for _, level := range []string{"9", "37", "x"} {
		args := []string{"-apk", filepath.Join(dir, "z.apk"), "-apk-min-sdk", level, e2eharness.RepoPath(nativeApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t)}
		cmd := exec.Command(e2eharness.SelfHostCLI(t), args...)
		cmd.Env = e2eharness.ChildEnv()
		if o, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(o), "-apk-min-sdk takes an API level from 24 to 36") {
			t.Errorf("-apk-min-sdk %s: want a refusal, got %v\n%s", level, err, o)
		}
	}
	notPng := filepath.Join(dir, "icon.txt")
	if err := os.WriteFile(notPng, []byte("not a picture"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, icon := range []string{notPng, filepath.Join(dir, "missing.png")} {
		args := []string{"-apk", filepath.Join(dir, "w.apk"), "-apk-icon", icon, e2eharness.RepoPath(nativeApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t)}
		cmd := exec.Command(e2eharness.SelfHostCLI(t), args...)
		cmd.Env = e2eharness.ChildEnv()
		if o, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(o), "-apk-icon") {
			t.Errorf("-apk-icon %s: want a refusal, got %v\n%s", icon, err, o)
		}
	}
	bad := filepath.Join(dir, "bad.pem")
	if err := os.WriteFile(bad, []byte("-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{"-apk", filepath.Join(dir, "y.apk"), "-apk-key", bad, e2eharness.RepoPath(nativeApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t)}
	cmd := exec.Command(e2eharness.SelfHostCLI(t), args...)
	cmd.Env = e2eharness.ChildEnv()
	if o, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(o), "is not a P-256 private key in PEM form") {
		t.Errorf("a bad key: want a refusal, got %v\n%s", err, o)
	}
	t.Run("existing-key-link", func(t *testing.T) {
		target := filepath.Join(dir, "missing-key.pem")
		key := filepath.Join(dir, "linked-key.pem")
		if err := os.Symlink(target, key); err != nil {
			t.Fatal(err)
		}
		args := []string{"-apk", filepath.Join(dir, "linked.apk"), "-apk-key", key,
			e2eharness.RepoPath(nativeApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t)}
		cmd := exec.Command(e2eharness.SelfHostCLI(t), args...)
		cmd.Env = e2eharness.ChildEnv()
		if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), "cannot write") {
			t.Errorf("an existing key link: want a refusal, got %v\n%s", err, out)
		}
		if _, err := os.Stat(target); !os.IsNotExist(err) {
			t.Errorf("the key link target changed: %v", err)
		}
	})
	t.Run("unreadable-key", func(t *testing.T) {
		key := filepath.Join(dir, "key-is-a-dir.pem")
		if err := os.Mkdir(key, 0o755); err != nil {
			t.Fatal(err)
		}
		args := []string{"-apk", filepath.Join(dir, "unreadable.apk"), "-apk-key", key,
			e2eharness.RepoPath(nativeApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t)}
		cmd := exec.Command(e2eharness.SelfHostCLI(t), args...)
		cmd.Env = e2eharness.ChildEnv()
		if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), "cannot read the signing key "+key) {
			t.Errorf("a key that cannot be read: want the read error, got %v\n%s", err, out)
		}
	})
}

// -apk-icon puts the PNG and a resource table that names it in the APK, and
// the application and the activity of the manifest refer to it.
func TestApkIcon(t *testing.T) {
	dir := t.TempDir()
	img := image.NewRGBA(image.Rect(0, 0, 48, 48))
	for y := 0; y < 48; y++ {
		for x := 0; x < 48; x++ {
			img.Set(x, y, color.RGBA{215, 25, 33, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	icon := filepath.Join(dir, "icon.png")
	if err := os.WriteFile(icon, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	path, raw := buildApk(t, dir, "-apk-icon", icon)
	zr, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
		if off, err := f.DataOffset(); err != nil || off%4 != 0 || f.Method != zip.Store {
			t.Errorf("%s: method %d at %d, want stored at a multiple of 4 (%v)", f.Name, f.Method, off, err)
		}
	}
	if got := strings.Join(names, " "); got != "AndroidManifest.xml classes.dex resources.arsc res/drawable/icon.png res/xml/data_extraction_rules.xml res/xml/full_backup_content.xml lib/arm64-v8a/libapp.so lib/x86_64/libapp.so" {
		t.Errorf("entries = %s", got)
	}
	if got := readZipEntry(t, zr, "res/drawable/icon.png"); !bytes.Equal(got, buf.Bytes()) {
		t.Error("the icon in the APK is not the PNG of -apk-icon")
	}
	table := readZipEntry(t, zr, "resources.arsc")
	if len(table)%4 != 0 || binary.LittleEndian.Uint32(table[4:]) != uint32(len(table)) {
		t.Errorf("the resource table has %d bytes and gives the size %d", len(table), binary.LittleEndian.Uint32(table[4:]))
	}
	for _, s := range []string{"res/drawable/icon.png", "drawable", "icon", "dev.fern.app"} {
		if !bytes.Contains(table, utf16le(s)) {
			t.Errorf("the resource table has no string %q", s)
		}
	}
	verifyApkV2(t, raw)
	aapt, err := exec.LookPath("aapt")
	if err != nil {
		t.Skip("aapt is not on PATH, so the resource table is not parsed")
	}
	o, err := exec.Command(aapt, "dump", "badging", path).CombinedOutput()
	if err != nil || !strings.Contains(string(o), "application: label='app' icon='res/drawable/icon.png'") ||
		!strings.Contains(string(o), "launchable-activity: name='android.app.NativeActivity'  label='app' icon='res/drawable/icon.png'") {
		t.Errorf("aapt dump badging: %v\n%s", err, o)
	}
}

// -apk-banner puts the banner of the launcher of Android TV beside the icon:
// a second drawable entry and android:banner on the application. Without an
// icon, the banner is the first drawable.
func TestApkBanner(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, w, h int) (string, []byte) {
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				img.Set(x, y, color.RGBA{215, 25, 33, 255})
			}
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		return path, buf.Bytes()
	}
	icon, _ := write("icon.png", 48, 48)
	banner, bannerPNG := write("banner.png", 320, 180)
	for _, tc := range []struct {
		name    string
		flags   []string
		entries string
		id      string
	}{
		{"with an icon", []string{"-apk-icon", icon, "-apk-banner", banner}, "AndroidManifest.xml classes.dex resources.arsc res/drawable/icon.png res/drawable/banner.png res/xml/data_extraction_rules.xml res/xml/full_backup_content.xml lib/arm64-v8a/libapp.so lib/x86_64/libapp.so", "0x7f010001"},
		{"alone", []string{"-apk-banner", banner}, "AndroidManifest.xml classes.dex resources.arsc res/drawable/banner.png res/xml/data_extraction_rules.xml res/xml/full_backup_content.xml lib/arm64-v8a/libapp.so lib/x86_64/libapp.so", "0x7f010000"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path, raw := buildApk(t, dir, tc.flags...)
			zr := zipOf(t, raw)
			var names []string
			for _, f := range zr.File {
				names = append(names, f.Name)
			}
			if got := strings.Join(names, " "); got != tc.entries {
				t.Errorf("entries = %s", got)
			}
			if got := readZipEntry(t, zr, "res/drawable/banner.png"); !bytes.Equal(got, bannerPNG) {
				t.Error("the banner in the APK is not the PNG of -apk-banner")
			}
			verifyApkV2(t, raw)
			aapt, err := exec.LookPath("aapt")
			if err != nil {
				t.Skip("aapt is not on PATH, so the manifest tree and the resource table are not parsed")
			}
			o, err := exec.Command(aapt, "dump", "xmltree", path, "AndroidManifest.xml").CombinedOutput()
			if err != nil || !strings.Contains(string(o), "A: android:banner(0x010103f2)=@"+tc.id) {
				t.Errorf("aapt dump xmltree: %v\n%s", err, o)
			}
			o, err = exec.Command(aapt, "dump", "resources", path).CombinedOutput()
			if err != nil || !strings.Contains(string(o), "resource "+tc.id+" dev.fern.app:drawable/banner") {
				t.Errorf("aapt dump resources: %v\n%s", err, o)
			}
		})
	}
}

func readZipEntry(t *testing.T, zr *zip.Reader, name string) []byte {
	t.Helper()
	f, err := zr.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var b bytes.Buffer
	if _, err := b.ReadFrom(f); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func utf16le(s string) []byte {
	var out []byte
	for _, r := range s {
		out = append(out, byte(r), byte(r>>8))
	}
	return out
}

// verifyApkV2 checks the APK Signature Scheme v2 block as Android does: the
// chunked digest of the entries, the central directory and the end record,
// and the ECDSA signature of the signed data with the certificate's key.
func verifyApkV2(t *testing.T, raw []byte) {
	t.Helper()
	eocd := len(raw) - 22
	if binary.LittleEndian.Uint32(raw[eocd:]) != 0x06054b50 {
		t.Fatal("no end of central directory record at the end")
	}
	cdOff := int(binary.LittleEndian.Uint32(raw[eocd+16:]))
	if string(raw[cdOff-16:cdOff]) != "APK Sig Block 42" {
		t.Fatal("no APK Signing Block before the central directory")
	}
	size := int(binary.LittleEndian.Uint64(raw[cdOff-24:]))
	start := cdOff - size - 8
	if int(binary.LittleEndian.Uint64(raw[start:])) != size {
		t.Fatal("the two sizes of the signing block differ")
	}
	pairs := raw[start+8 : cdOff-24]
	var v2 []byte
	for len(pairs) > 0 {
		n := int(binary.LittleEndian.Uint64(pairs))
		if binary.LittleEndian.Uint32(pairs[8:]) == 0x7109871a {
			v2 = pairs[12 : 8+n]
		}
		pairs = pairs[8+n:]
	}
	if v2 == nil {
		t.Fatal("no v2 block")
	}
	signers, _ := lp(t, v2)
	signer, _ := lp(t, signers)
	signed, rest := lp(t, signer)
	sigs, rest := lp(t, rest)
	pub, _ := lp(t, rest)
	digests, srest := lp(t, signed)
	certs, _ := lp(t, srest)
	cert, _ := lp(t, certs)
	c, err := x509.ParseCertificate(cert)
	if err != nil {
		t.Fatalf("certificate: %v", err)
	}
	key, ok := c.PublicKey.(*ecdsa.PublicKey)
	if !ok {
		t.Fatalf("the certificate key is %T", c.PublicKey)
	}
	spki, err := x509.MarshalPKIXPublicKey(key)
	if err != nil || !bytes.Equal(spki, pub) {
		t.Error("the signer's public key is not the certificate's")
	}
	if err := c.CheckSignature(x509.ECDSAWithSHA256, c.RawTBSCertificate, c.Signature); err != nil {
		t.Errorf("the certificate is not self-signed: %v", err)
	}
	sig, _ := lp(t, sigs)
	if binary.LittleEndian.Uint32(sig) != 0x0201 {
		t.Fatalf("signature algorithm %#x, want ECDSA with SHA-256", binary.LittleEndian.Uint32(sig))
	}
	sigBytes, _ := lp(t, sig[4:])
	h := sha256.Sum256(signed)
	if !ecdsa.VerifyASN1(key, h[:], sigBytes) {
		t.Error("the v2 signature does not verify")
	}
	dg, _ := lp(t, digests)
	want, _ := lp(t, dg[4:])
	end := append([]byte{}, raw[eocd:]...)
	binary.LittleEndian.PutUint32(end[16:], uint32(start))
	if got := v2Digest(raw[:start], raw[cdOff:eocd], end); !bytes.Equal(got, want) {
		t.Errorf("content digest %x, want %x", got, want)
	}
}

func lp(t *testing.T, b []byte) ([]byte, []byte) {
	t.Helper()
	if len(b) < 4 {
		t.Fatal("a length-prefixed field is cut short")
	}
	n := int(binary.LittleEndian.Uint32(b))
	if 4+n > len(b) {
		t.Fatalf("a field of %d bytes in %d", n, len(b)-4)
	}
	return b[4 : 4+n], b[4+n:]
}

func v2Digest(sections ...[]byte) []byte {
	var chunks []byte
	count := 0
	for _, s := range sections {
		for at := 0; at < len(s); at += 1 << 20 {
			end := min(at+1<<20, len(s))
			h := sha256.New()
			var head [5]byte
			head[0] = 0xa5
			binary.LittleEndian.PutUint32(head[1:], uint32(end-at))
			h.Write(head[:])
			h.Write(s[at:end])
			chunks = h.Sum(chunks)
			count++
		}
	}
	var head [5]byte
	head[0] = 0x5a
	binary.LittleEndian.PutUint32(head[1:], uint32(count))
	h := sha256.New()
	h.Write(head[:])
	h.Write(chunks)
	return h.Sum(nil)
}

// An app with @jni classes: fern -apk writes them to classes.dex, the
// manifest says hasCode, and the class that extends NativeActivity is the
// activity.
func TestApkJniClasses(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "dextest.apk")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out, "-apk-package", "dev.fern.dextest",
		e2eharness.RepoPath("tests/android/dex", "app.fern"), e2eharness.SelfHostStdlibRoot(t))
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
	classes := readZipEntry(t, zr, "classes.dex")
	checkDex(t, classes)
	for _, s := range []string{"Ldev/fern/dextest/Main;", "Landroid/app/NativeActivity;", "Ldev/fern/dextest/Ping;", "Ljava/lang/Runnable;", "loadLibrary", "app", "fern"} {
		if !bytes.Contains(classes, []byte(s)) {
			t.Errorf("classes.dex has no string %q", s)
		}
	}
	// Each constructor with parameters gives them to the constructor of the
	// superclass: invoke-direct with 2, 3 and 5 registers, and
	// invoke-direct/range with 6. The two bytes after each opcode are the
	// index of the method.
	for _, c := range []struct {
		name     string
		op, regs []byte
	}{
		{"Named(String) and Cond(outer)", []byte{0x70, 0x20}, []byte{0x10, 0x00, 0x0e, 0x00}},
		{"Stamp(long)", []byte{0x70, 0x30}, []byte{0x10, 0x02, 0x0e, 0x00}},
		{"Quiet(String, Throwable, bool, bool)", []byte{0x70, 0x54}, []byte{0x10, 0x32, 0x0e, 0x00}},
		{"Day(int, int, int, int, int)", []byte{0x76, 0x06}, []byte{0x00, 0x00, 0x0e, 0x00}},
	} {
		n := 0
		for at := 0; at+8 <= len(classes); at += 2 {
			if bytes.Equal(classes[at:at+2], c.op) && bytes.Equal(classes[at+4:at+8], c.regs) {
				n++
			}
		}
		want := 1
		if c.op[1] == 0x20 {
			want = 2
		}
		if n != want {
			t.Errorf("classes.dex has %d constructors of the shape of %s, want %d", n, c.name, want)
		}
	}
	for _, s := range []string{"Ljava/util/concurrent/locks/AbstractQueuedSynchronizer$ConditionObject;", "Ldev/fern/dextest/Cond;", "VIIIII", "VLLZZ", "Ldev/fern/dextest/Over;", "pick"} {
		if !bytes.Contains(classes, []byte(s)) {
			t.Errorf("classes.dex has no string %q", s)
		}
	}
	man := readZipEntry(t, zr, "AndroidManifest.xml")
	if !bytes.Contains(man, utf16le("dev.fern.dextest.Main")) {
		t.Error("the manifest does not name dev.fern.dextest.Main as the activity")
	}
	verifyApkV2(t, raw)
	if dx, err := filepath.Glob("/usr/lib/android-sdk/build-tools/*/lib/dx.jar"); err == nil && len(dx) > 0 {
		if java, err := exec.LookPath("java"); err == nil {
			dexFile := filepath.Join(dir, "classes.dex")
			if err := os.WriteFile(dexFile, classes, 0o644); err != nil {
				t.Fatal(err)
			}
			o, err := exec.Command(java, "-cp", dx[0], "com.android.dx.merge.DexMerger", filepath.Join(dir, "merged.dex"), dexFile).CombinedOutput()
			if err != nil {
				t.Errorf("DexMerger cannot read classes.dex: %v\n%s", err, o)
			}
		}
	}
	if aapt, err := exec.LookPath("aapt"); err == nil {
		o, _ := exec.Command(aapt, "dump", "badging", out).CombinedOutput()
		if !strings.Contains(string(o), "launchable-activity: name='dev.fern.dextest.Main'") {
			t.Errorf("aapt dump badging names another activity:\n%s", o)
		}
	}
}

// A @jni class can implement a nested interface: classes.dex names it with
// its "$" form, as Android declares it.
func TestApkNestedInterface(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "focustest.apk")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out, "-apk-package", "dev.fern.focustest", "-apk-min-sdk", "28",
		e2eharness.RepoPath("tests/android/focus", "app.fern"), e2eharness.SelfHostStdlibRoot(t))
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
	classes := readZipEntry(t, zr, "classes.dex")
	checkDex(t, classes)
	for _, s := range []string{"Ldev/fern/focustest/Listener;", "Landroid/media/AudioManager$OnAudioFocusChangeListener;", "onAudioFocusChange"} {
		if !bytes.Contains(classes, []byte(s)) {
			t.Errorf("classes.dex has no string %q", s)
		}
	}
}

// The test app of std/android/notify builds for both ABIs, and its
// manifest declares the permission that Android 13 needs to show a
// notification. The emulator lane runs it.
func TestApkNotify(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "notifytest.apk")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out, "-apk-package", "dev.fern.notifytest", "-apk-permission", "POST_NOTIFICATIONS",
		e2eharness.RepoPath("tests/android/notify", "app.fern"), e2eharness.SelfHostStdlibRoot(t))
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
	if !bytes.Contains(man, utf16le("android.permission.POST_NOTIFICATIONS")) {
		t.Error("the manifest has no permission POST_NOTIFICATIONS")
	}
	for _, abi := range []string{"arm64-v8a", "x86_64"} {
		if lib := readZipEntry(t, zr, "lib/"+abi+"/libapp.so"); !bytes.Contains(lib, []byte("areNotificationsEnabled")) {
			t.Errorf("the library of %s does not call areNotificationsEnabled", abi)
		}
	}
	verifyApkV2(t, raw)
}

// The test app of std/android/sensors builds for both ABIs, and its library
// imports the event queue of the sensor manager. The emulator lane runs it.
func TestApkSensors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "sensortest.apk")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out, "-apk-package", "dev.fern.sensortest",
		e2eharness.RepoPath("tests/android/sensors", "app.fern"), e2eharness.SelfHostStdlibRoot(t))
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
	for _, abi := range []string{"arm64-v8a", "x86_64"} {
		lib := readZipEntry(t, zr, "lib/"+abi+"/libapp.so")
		for _, sym := range []string{"ASensorManager_createEventQueue", "ASensorEventQueue_getEvents"} {
			if !bytes.Contains(lib, []byte(sym)) {
				t.Errorf("the library of %s does not import %s", abi, sym)
			}
		}
	}
	verifyApkV2(t, raw)
}

// The class of std/android/speech implements RecognitionListener, so the
// manifest of the test app has the query for the recognition service, which
// Android 11 and later need. An app with no such class has no query.
func TestApkSpeech(t *testing.T) {
	dir := t.TempDir()
	build := func(name, pkg, permissions string, app string) *zip.Reader {
		t.Helper()
		out := filepath.Join(dir, name)
		cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out, "-apk-package", pkg, "-apk-permission", permissions,
			app, e2eharness.SelfHostStdlibRoot(t))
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
		verifyApkV2(t, raw)
		return zr
	}
	zr := build("speechtest.apk", "dev.fern.speechtest", "RECORD_AUDIO", e2eharness.RepoPath("tests/android/speech", "app.fern"))
	man := readZipEntry(t, zr, "AndroidManifest.xml")
	for _, want := range []string{"android.permission.RECORD_AUDIO", "queries", "intent", "android.speech.RecognitionService"} {
		if !bytes.Contains(man, utf16le(want)) {
			t.Errorf("the manifest has no %s", want)
		}
	}
	dex := readZipEntry(t, zr, "classes.dex")
	for _, name := range []string{"Ldev/fern/android/Speech;", "Landroid/speech/RecognitionListener;", "Landroid/os/Handler$Callback;", "handleMessage", "onReadyForSpeech", "onBeginningOfSpeech", "onRmsChanged", "onBufferReceived", "onEndOfSpeech", "onError", "onResults", "onPartialResults", "onEvent"} {
		if !bytes.Contains(dex, []byte(name)) {
			t.Errorf("classes.dex has no %s", name)
		}
	}
	if bytes.Contains(man, utf16le("android.intent.action.TTS_SERVICE")) {
		t.Error("the manifest of an app with no OnInitListener of TextToSpeech has the query for the speech engine")
	}
	for _, abi := range []string{"arm64-v8a", "x86_64"} {
		if lib := readZipEntry(t, zr, "lib/"+abi+"/libapp.so"); !bytes.Contains(lib, []byte("createSpeechRecognizer")) {
			t.Errorf("the library of %s does not call createSpeechRecognizer", abi)
		}
	}
	other := build("locationtest.apk", "dev.fern.locationtest", "ACCESS_FINE_LOCATION", e2eharness.RepoPath("tests/android/location", "app.fern"))
	if man := readZipEntry(t, other, "AndroidManifest.xml"); bytes.Contains(man, utf16le("queries")) {
		t.Error("the manifest of an app with no RecognitionListener has a query")
	}
}

// The test app of std/android/location declares both permissions, and its
// @jni class implements each method of LocationListener, as Android below
// API level 30 calls each one.
func TestApkLocation(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "locationtest.apk")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out, "-apk-package", "dev.fern.locationtest",
		"-apk-permission", "ACCESS_FINE_LOCATION,ACCESS_COARSE_LOCATION",
		e2eharness.RepoPath("tests/android/location", "app.fern"), e2eharness.SelfHostStdlibRoot(t))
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
	for _, p := range []string{"ACCESS_FINE_LOCATION", "ACCESS_COARSE_LOCATION"} {
		if !bytes.Contains(man, utf16le("android.permission."+p)) {
			t.Errorf("the manifest has no permission %s", p)
		}
	}
	dex := readZipEntry(t, zr, "classes.dex")
	for _, name := range []string{"Landroid/location/LocationListener;", "onLocationChanged", "onProviderEnabled", "onProviderDisabled", "onStatusChanged"} {
		if !bytes.Contains(dex, []byte(name)) {
			t.Errorf("classes.dex has no %s", name)
		}
	}
	for _, abi := range []string{"arm64-v8a", "x86_64"} {
		if lib := readZipEntry(t, zr, "lib/"+abi+"/libapp.so"); !bytes.Contains(lib, []byte("requestLocationUpdates")) {
			t.Errorf("the library of %s does not call requestLocationUpdates", abi)
		}
	}
	verifyApkV2(t, raw)
}

// The test app of std/android/camera declares the permission, and its
// library imports the camera and the image reader of the NDK.
func TestApkCamera(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "cameratest.apk")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out, "-apk-package", "dev.fern.cameratest", "-apk-permission", "CAMERA",
		e2eharness.RepoPath("tests/android/camera", "app.fern"), e2eharness.SelfHostStdlibRoot(t))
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
	if man := readZipEntry(t, zr, "AndroidManifest.xml"); !bytes.Contains(man, utf16le("android.permission.CAMERA")) {
		t.Error("the manifest has no permission CAMERA")
	}
	for _, abi := range []string{"arm64-v8a", "x86_64"} {
		lib := readZipEntry(t, zr, "lib/"+abi+"/libapp.so")
		for _, sym := range []string{"libcamera2ndk.so", "ACameraManager_openCamera", "AImageReader_setImageListener", "ACaptureRequest_setEntry_u8", "ACameraCaptureSession_capture"} {
			if !bytes.Contains(lib, []byte(sym)) {
				t.Errorf("the library of %s does not import %s", abi, sym)
			}
		}
	}
	verifyApkV2(t, raw)
}

// A @jni class that extends Service is a service in the manifest. It is not
// exported, and its foreground service types are those of the
// FOREGROUND_SERVICE_<TYPE> permissions: MICROPHONE and CONNECTED_DEVICE
// give 0x80 | 0x10.
func TestApkService(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "servicetest.apk")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out, "-apk-package", "dev.fern.servicetest",
		"-apk-permission", "RECORD_AUDIO,FOREGROUND_SERVICE,FOREGROUND_SERVICE_MICROPHONE,FOREGROUND_SERVICE_CONNECTED_DEVICE",
		e2eharness.RepoPath("tests/android/service", "app.fern"), e2eharness.SelfHostStdlibRoot(t))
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
	classes := readZipEntry(t, zr, "classes.dex")
	checkDex(t, classes)
	for _, s := range []string{"Ldev/fern/servicetest/Talk;", "Landroid/app/Service;", "onStartCommand", "onBind"} {
		if !bytes.Contains(classes, []byte(s)) {
			t.Errorf("classes.dex has no string %q", s)
		}
	}
	man := readZipEntry(t, zr, "AndroidManifest.xml")
	for _, s := range []string{"service", "dev.fern.servicetest.Talk", "foregroundServiceType", "android.app.NativeActivity"} {
		if !bytes.Contains(man, utf16le(s)) {
			t.Errorf("the manifest has no string %q", s)
		}
	}
	verifyApkV2(t, raw)
	aapt, err := exec.LookPath("aapt")
	if err != nil {
		t.Skip("aapt is not on PATH, so the manifest tree is not checked")
	}
	o, err := exec.Command(aapt, "dump", "xmltree", out, "AndroidManifest.xml").CombinedOutput()
	if err != nil {
		t.Fatalf("aapt dump xmltree: %v\n%s", err, o)
	}
	tree := string(o)
	service := strings.Index(tree, "E: service")
	if service < 0 {
		t.Fatalf("the manifest has no service element:\n%s", tree)
	}
	for _, want := range []string{
		`A: android:name(0x01010003)="dev.fern.servicetest.Talk"`,
		"A: android:exported(0x01010010)=(type 0x12)0x0",
		"A: android:foregroundServiceType(0x01010599)=(type 0x11)0x90",
	} {
		if !strings.Contains(tree[service:], want) {
			t.Errorf("the service element has no %s:\n%s", want, tree[service:])
		}
	}
	if strings.Index(tree, "E: activity") > service {
		t.Errorf("the service comes before the activity:\n%s", tree)
	}
}

// checkDex checks the header of a DEX file: the magic, the size, the
// SHA-1 signature and the Adler-32 checksum.
func checkDex(t *testing.T, b []byte) {
	t.Helper()
	if len(b) < 0x70 || string(b[:8]) != "dex\n035\x00" {
		t.Fatalf("classes.dex has no DEX 035 magic")
	}
	if got := binary.LittleEndian.Uint32(b[32:]); int(got) != len(b) {
		t.Errorf("the header gives the size %d, and the file has %d bytes", got, len(b))
	}
	if sum := sha1.Sum(b[32:]); !bytes.Equal(sum[:], b[12:32]) {
		t.Error("the SHA-1 signature does not match")
	}
	if got := binary.LittleEndian.Uint32(b[8:]); got != adler32.Checksum(b[12:]) {
		t.Error("the Adler-32 checksum does not match")
	}
}

// -apk-home makes the activity a home screen: the home categories beside
// the launcher category, one task, and the wallpaper theme, which keeps the
// status bar. An APK without it keeps the fullscreen theme and no home
// category.
func TestApkHome(t *testing.T) {
	dir := t.TempDir()
	_, plain := buildApk(t, dir)
	man := readZipEntry(t, zipOf(t, plain), "AndroidManifest.xml")
	if v, ok := applicationAttr(t, man, themeID); !ok || v != appThemeID {
		t.Errorf("android:theme = %#x (set %v) with no -apk-home, want %#x", v, ok, appThemeID)
	}
	if bytes.Contains(man, utf16le("android.intent.category.HOME")) {
		t.Error("an APK with no -apk-home has the home category")
	}
	path, raw := buildApk(t, dir, "-apk-home")
	man = readZipEntry(t, zipOf(t, raw), "AndroidManifest.xml")
	if v, ok := applicationAttr(t, man, themeID); !ok || v != homeThemeID {
		t.Errorf("android:theme = %#x (set %v), want %#x", v, ok, homeThemeID)
	}
	for _, s := range []string{"android.intent.category.HOME", "android.intent.category.DEFAULT", "android.intent.category.LAUNCHER"} {
		if !bytes.Contains(man, utf16le(s)) {
			t.Errorf("the manifest has no string %q", s)
		}
	}
	verifyApkV2(t, raw)
	aapt, err := exec.LookPath("aapt")
	if err != nil {
		t.Skip("aapt is not on PATH, so the manifest tree is not checked")
	}
	o, err := exec.Command(aapt, "dump", "xmltree", path, "AndroidManifest.xml").CombinedOutput()
	if err != nil {
		t.Fatalf("aapt dump xmltree: %v\n%s", err, o)
	}
	tree := string(o)
	for _, want := range []string{
		`A: android:taskAffinity(0x01010012)="" (Raw: "")`,
		"A: android:clearTaskOnLaunch(0x01010015)=(type 0x12)0xffffffff",
		"A: android:stateNotNeeded(0x01010016)=(type 0x12)0xffffffff",
		"A: android:excludeFromRecents(0x01010017)=(type 0x12)0xffffffff",
		"A: android:launchMode(0x0101001d)=(type 0x10)0x2",
		"A: android:windowSoftInputMode(0x0101022b)=(type 0x11)0x10",
		"A: android:resumeWhilePausing(0x010104b2)=(type 0x12)0xffffffff",
		`A: android:name(0x01010003)="android.intent.category.HOME"`,
	} {
		if !strings.Contains(tree, want) {
			t.Errorf("the manifest has no %s:\n%s", want, tree)
		}
	}
}

// -apk-tv puts the app on the launcher of Android TV: the leanback launcher
// category beside the launcher category, and the leanback and touch screen
// features, neither of them required. An APK without it has none of them.
func TestApkTv(t *testing.T) {
	dir := t.TempDir()
	_, plain := buildApk(t, dir)
	man := readZipEntry(t, zipOf(t, plain), "AndroidManifest.xml")
	for _, s := range []string{"android.intent.category.LEANBACK_LAUNCHER", "android.software.leanback", "uses-feature"} {
		if bytes.Contains(man, utf16le(s)) {
			t.Errorf("an APK with no -apk-tv has the string %q", s)
		}
	}
	path, raw := buildApk(t, dir, "-apk-tv")
	man = readZipEntry(t, zipOf(t, raw), "AndroidManifest.xml")
	for _, s := range []string{"android.intent.category.LEANBACK_LAUNCHER", "android.intent.category.LAUNCHER", "android.software.leanback", "android.hardware.touchscreen"} {
		if !bytes.Contains(man, utf16le(s)) {
			t.Errorf("the manifest has no string %q", s)
		}
	}
	verifyApkV2(t, raw)
	aapt, err := exec.LookPath("aapt")
	if err != nil {
		t.Skip("aapt is not on PATH, so the manifest tree is not checked")
	}
	o, err := exec.Command(aapt, "dump", "xmltree", path, "AndroidManifest.xml").CombinedOutput()
	if err != nil {
		t.Fatalf("aapt dump xmltree: %v\n%s", err, o)
	}
	tree := string(o)
	for _, want := range []string{
		`A: android:name(0x01010003)="android.software.leanback"`,
		`A: android:name(0x01010003)="android.hardware.touchscreen"`,
		"A: android:required(0x0101028e)=(type 0x12)0x0",
		`A: android:name(0x01010003)="android.intent.category.LEANBACK_LAUNCHER"`,
	} {
		if !strings.Contains(tree, want) {
			t.Errorf("the manifest has no %s:\n%s", want, tree)
		}
	}
}

// -apk-pip lets the activity show in a picture-in-picture window: the
// activity is resizeable, supports picture-in-picture, and keeps itself
// when the size or the layout of its window changes.
func TestApkPip(t *testing.T) {
	dir := t.TempDir()
	path, raw := buildApk(t, dir, "-apk-pip")
	verifyApkV2(t, raw)
	plain, _ := buildApk(t, t.TempDir())
	aapt, err := exec.LookPath("aapt")
	if err != nil {
		t.Skip("aapt is not on PATH, so the manifest tree is not checked")
	}
	tree := func(apk string) string {
		o, err := exec.Command(aapt, "dump", "xmltree", apk, "AndroidManifest.xml").CombinedOutput()
		if err != nil {
			t.Fatalf("aapt dump xmltree: %v\n%s", err, o)
		}
		return string(o)
	}
	pip := tree(path)
	for _, want := range []string{
		"A: android:resizeableActivity(0x010104f6)=(type 0x12)0xffffffff",
		"A: android:supportsPictureInPicture(0x010104f7)=(type 0x12)0xffffffff",
		"A: android:configChanges(0x0101001f)=(type 0x11)0xda0",
	} {
		if !strings.Contains(pip, want) {
			t.Errorf("the manifest has no %s:\n%s", want, pip)
		}
	}
	none := tree(plain)
	if strings.Contains(none, "supportsPictureInPicture") || !strings.Contains(none, "A: android:configChanges(0x0101001f)=(type 0x11)0x4a0") {
		t.Errorf("an APK with no -apk-pip changed its activity:\n%s", none)
	}
}

// -apk-asset puts each file under assets/ with its own name, stored, and
// refuses a file it cannot read and two files with one name.
func TestApkAsset(t *testing.T) {
	dir := t.TempDir()
	one := filepath.Join(dir, "one.txt")
	sub := filepath.Join(dir, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	two := filepath.Join(sub, "two.bin")
	if err := os.WriteFile(one, []byte("first asset"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(two, []byte{0, 1, 2, 255}, 0o644); err != nil {
		t.Fatal(err)
	}
	_, raw := buildApk(t, dir, "-apk-asset", one+","+two)
	zr := zipOf(t, raw)
	if got := string(readZipEntry(t, zr, "assets/one.txt")); got != "first asset" {
		t.Errorf("assets/one.txt = %q", got)
	}
	if got := readZipEntry(t, zr, "assets/two.bin"); !bytes.Equal(got, []byte{0, 1, 2, 255}) {
		t.Errorf("assets/two.bin = %v", got)
	}
	for _, f := range zr.File {
		if strings.HasPrefix(f.Name, "assets/") && f.Method != zip.Store {
			t.Errorf("%s: method %d, want stored", f.Name, f.Method)
		}
	}
	verifyApkV2(t, raw)
	again := filepath.Join(dir, "again")
	if err := os.MkdirAll(again, 0o755); err != nil {
		t.Fatal(err)
	}
	same := filepath.Join(again, "one.txt")
	if err := os.WriteFile(same, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, list := range []string{one + "," + same, filepath.Join(dir, "missing.png")} {
		cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", filepath.Join(dir, "bad.apk"), "-apk-asset", list,
			e2eharness.RepoPath(nativeApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
		cmd.Env = e2eharness.ChildEnv()
		o, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(o), "-apk-asset") {
			t.Errorf("-apk-asset %s: %v\n%s, want a refusal that names -apk-asset", list, err, o)
		}
	}
}

// -apk-dex puts each DEX file after the DEX file of the @jni classes, as
// classes2.dex, classes3.dex and so on, stored. A file that is not a DEX
// file, or that is not there, is refused.
func TestApkDex(t *testing.T) {
	dir := t.TempDir()
	one := filepath.Join(dir, "one.dex")
	two := filepath.Join(dir, "two.dex")
	oneDex := append([]byte("dex\n035\x00"), 1, 2, 3)
	twoDex := append([]byte("dex\n039\x00"), 4, 5)
	for path, data := range map[string][]byte{one: oneDex, two: twoDex} {
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_, raw := buildApk(t, dir, "-apk-dex", one+","+two)
	zr := zipOf(t, raw)
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
		if strings.HasSuffix(f.Name, ".dex") && f.Method != zip.Store {
			t.Errorf("%s: method %d, want stored", f.Name, f.Method)
		}
	}
	if got, want := strings.Join(names, " "), "AndroidManifest.xml classes.dex classes2.dex classes3.dex"; !strings.HasPrefix(got, want) {
		t.Errorf("entries = %s, want them to start with %s", got, want)
	}
	if got := readZipEntry(t, zr, "classes2.dex"); !bytes.Equal(got, oneDex) {
		t.Error("classes2.dex is not the first -apk-dex file")
	}
	if got := readZipEntry(t, zr, "classes3.dex"); !bytes.Equal(got, twoDex) {
		t.Error("classes3.dex is not the second -apk-dex file")
	}
	verifyApkV2(t, raw)
	text := filepath.Join(dir, "text.dex")
	if err := os.WriteFile(text, []byte("not a dex file"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, list := range []string{text, filepath.Join(dir, "missing.dex")} {
		cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", filepath.Join(dir, "bad.apk"), "-apk-dex", list,
			e2eharness.RepoPath(nativeApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
		cmd.Env = e2eharness.ChildEnv()
		o, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(o), "-apk-dex") {
			t.Errorf("-apk-dex %s: %v\n%s, want a refusal that names -apk-dex", list, err, o)
		}
	}
	bundle := filepath.Join(dir, "app.aab")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", bundle, "-apk-dex", one, e2eharness.RepoPath(nativeApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
	cmd.Env = e2eharness.ChildEnv()
	if o, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fern -apk %s: %v\n%s", bundle, err, o)
	}
	braw, err := os.ReadFile(bundle)
	if err != nil {
		t.Fatal(err)
	}
	if got := readZipEntry(t, zipOf(t, braw), "base/dex/classes2.dex"); !bytes.Equal(got, oneDex) {
		t.Error("the bundle has no base/dex/classes2.dex with the -apk-dex file")
	}
}

// fern -apk takes the settings that no flag gives from the [android] table
// of the fern.toml of the app, with each path relative to that file. A
// flag takes priority over the table, and a bad table is refused.
func TestApkManifest(t *testing.T) {
	dir := t.TempDir()
	src, err := os.ReadFile(e2eharness.RepoPath(nativeApp, "app.fern"))
	if err != nil {
		t.Fatal(err)
	}
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	face, err := os.ReadFile(e2eharness.RepoPath(nativeApp, "face.fern"))
	if err != nil {
		t.Fatal(err)
	}
	write("app.fern", string(src))
	write("face.fern", string(face))
	write("data.txt", "fern")
	write("lib.dex", "dex\n035\x00fern")
	write("fern.toml", "[package]\nname = \"native\"\nlib = \"app.fern\"\n\n[android]\npackage = \"dev.fern.fromfile\"\nhome = true\nbackup = true\nassets = [\"data.txt\"]\ndex = [\"lib.dex\"]\nversion_code = 7\nversion_name = \"2.1\"\n")
	build := func(extra ...string) ([]byte, error) {
		out := filepath.Join(dir, "app.apk")
		args := append([]string{"-apk", out}, extra...)
		args = append(args, filepath.Join(dir, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
		cmd := exec.Command(e2eharness.SelfHostCLI(t), args...)
		cmd.Env = e2eharness.ChildEnv()
		if o, err := cmd.CombinedOutput(); err != nil {
			return o, err
		}
		return os.ReadFile(out)
	}
	raw, err := build("-apk-package", "dev.fern.flag")
	if err != nil {
		t.Fatalf("fern -apk: %v\n%s", err, raw)
	}
	zr := zipOf(t, raw)
	man := readZipEntry(t, zr, "AndroidManifest.xml")
	if v, ok := applicationAttr(t, man, allowBackupID); !ok || v != 0xffffffff {
		t.Errorf("android:allowBackup = %#x (set %v), want true from fern.toml", v, ok)
	}
	if !bytes.Contains(man, utf16le("dev.fern.flag")) || bytes.Contains(man, utf16le("dev.fern.fromfile")) {
		t.Error("the -apk-package flag did not take priority over the package of fern.toml")
	}
	if !bytes.Contains(man, utf16le("android.intent.category.HOME")) {
		t.Error("home = true in fern.toml did not make a home screen")
	}
	if got := string(readZipEntry(t, zr, "assets/data.txt")); got != "fern" {
		t.Errorf("assets/data.txt = %q, want the file next to fern.toml", got)
	}
	if got := string(readZipEntry(t, zr, "classes2.dex")); got != "dex\n035\x00fern" {
		t.Errorf("classes2.dex = %q, want the dex file next to fern.toml", got)
	}
	if got := versionCode(t, man); got != 7 || !bytes.Contains(man, utf16le("2.1")) {
		t.Errorf("version_code and version_name of fern.toml: versionCode %d, want 7 and the name 2.1", got)
	}
	raw, err = build("-apk-version-code", "9", "-apk-version-name", "3.0", "-apk-backup=false")
	if err != nil {
		t.Fatalf("fern -apk -apk-version-code: %v\n%s", err, raw)
	}
	man = readZipEntry(t, zipOf(t, raw), "AndroidManifest.xml")
	if v, ok := applicationAttr(t, man, allowBackupID); !ok || v != 0 {
		t.Errorf("android:allowBackup = %#x (set %v), want -apk-backup=false to override fern.toml", v, ok)
	}
	if got := versionCode(t, man); got != 9 || !bytes.Contains(man, utf16le("3.0")) || bytes.Contains(man, utf16le("2.1")) {
		t.Errorf("the version flags did not take priority over fern.toml: versionCode %d", got)
	}
	for _, bad := range []string{"0", "5K"} {
		o, err := build("-apk-version-code", bad)
		if err == nil || !strings.Contains(string(o), "-apk-version-code takes a whole number") {
			t.Errorf("-apk-version-code %s: err = %v, output:\n%s", bad, err, o)
		}
	}
	write("fern.toml", "[package]\nname = \"native\"\n\n[android]\nhome = \"yes\"\n")
	o, err := build()
	if err == nil || !strings.Contains(string(o), "error[E088]: [android] home: expected true or false") {
		t.Errorf("a bad [android] table: err = %v, output:\n%s", err, o)
	}
}

// versionCode is the android:versionCode of a binary manifest, or -1.
func versionCode(t *testing.T, man []byte) int {
	v, ok := elementAttr(t, man, versionCodeID, versionCodeID)
	if !ok {
		return -1
	}
	return int(v)
}

const versionCodeID = 0x0101021b

// fakeAdb records each call in $FAKE_ADB_LOG and answers as a device with
// the ABI x86_64 and an app with the process 4242.
const fakeAdb = `#!/bin/sh
echo "$@" >> "$FAKE_ADB_LOG"
case "$*" in
  "shell getprop ro.product.cpu.abi") echo x86_64 ;;
  install*) echo Success ;;
  "shell am start"*) echo "Status: ok" ;;
  "shell pidof"*) echo 4242 ;;
  "shell logcat"*) echo "I/fern    ( 4242): hello from the app" ;;
esac
`

// fern -apk -apk-run builds the library for the ABI of the device only,
// installs the APK, starts its activity, and shows the log of its process
// through the shell of the device.
func TestApkRun(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "adb"), []byte(fakeAdb), 0o755); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(dir, "adb.log")
	out := filepath.Join(dir, "app.apk")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out, "-apk-run", "-apk-package", "dev.fern.runtest",
		e2eharness.RepoPath(nativeApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
	cmd.Env = e2eharness.ChildEnv("PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "FAKE_ADB_LOG="+logPath)
	o, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("fern -apk -apk-run: %v\n%s", err, o)
	}
	if !strings.Contains(string(o), "hello from the app") {
		t.Errorf("the output has no log line of the app:\n%s", o)
	}
	calls, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(calls)), "\n")
	want := []string{
		"shell getprop ro.product.cpu.abi",
		"install -r " + out,
		"shell am start -W -n dev.fern.runtest/android.app.NativeActivity",
		"shell pidof dev.fern.runtest",
		"shell logcat -v brief --pid=4242 & L=$!; while [ -d /proc/4242 ]; do sleep 1; done; kill $L",
	}
	if strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Errorf("adb calls:\n%s\nwant:\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var libs []string
	for _, f := range zipOf(t, raw).File {
		if strings.HasPrefix(f.Name, "lib/") {
			libs = append(libs, f.Name)
		}
	}
	if strings.Join(libs, " ") != "lib/x86_64/libapp.so" {
		t.Errorf("libraries = %v, want only the one of the device ABI", libs)
	}
}
