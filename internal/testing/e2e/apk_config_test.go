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

// configChangesValue is the typed value of android:configChanges in a
// binary manifest: a Res_value of the type 0x11 with the bits.
func configChangesValue(bits uint32) []byte {
	return []byte{8, 0, 0, 0x11, byte(bits), byte(bits >> 8), byte(bits >> 16), byte(bits >> 24)}
}

// -apk-config-changes adds the bit of each name to android:configChanges
// of the activity, after keyboardHidden, orientation and screenSize. An
// APK with no flag keeps those three.
func TestApkConfigChanges(t *testing.T) {
	_, raw := buildApk(t, t.TempDir(), "-apk-config-changes", "uiMode,locale,fontScale,density")
	verifyApkV2(t, raw)
	man := readZipEntry(t, zipOf(t, raw), "AndroidManifest.xml")
	// keyboardHidden 0x20, orientation 0x80 and screenSize 0x400, then
	// locale 0x4, uiMode 0x200, density 0x1000 and fontScale 0x40000000.
	if v, ok := activityAttr(t, man, 0x0101001f); !ok || v != 0x400016a4 {
		t.Errorf("android:configChanges = %#x (set %v), want 0x400016a4", v, ok)
	}
	_, plain := buildApk(t, t.TempDir())
	if v, ok := activityAttr(t, readZipEntry(t, zipOf(t, plain), "AndroidManifest.xml"), 0x0101001f); !ok || v != 0x4a0 {
		t.Errorf("android:configChanges of an APK with no flag = %#x (set %v), want 0x4a0", v, ok)
	}
	_, each := buildApk(t, t.TempDir(), "-apk-config-changes", "mcc,mnc,locale,touchscreen,keyboard,keyboardHidden,navigation,orientation,screenLayout,uiMode,screenSize,smallestScreenSize,density,layoutDirection,colorMode,grammaticalGender,fontWeightAdjustment,fontScale")
	if v, ok := activityAttr(t, readZipEntry(t, zipOf(t, each), "AndroidManifest.xml"), 0x0101001f); !ok || v != 0x5000ffff {
		t.Errorf("android:configChanges with each name = %#x (set %v), want 0x5000ffff", v, ok)
	}
}

// The config_changes key of fern.toml gives the same bits, to the first
// activity and to each [[android.activity]] table.
func TestApkConfigChangesToml(t *testing.T) {
	dir := activityApp(t, nativeApp, []string{"app.fern", "face.fern"}, `[package]
name = "native"
lib = "app.fern"

[android]
package = "dev.fern.two"
config_changes = ["uiMode", "screenLayout", "smallestScreenSize"]

[[android.activity]]
name = "dev.fern.two.Settings"
`)
	path, o, err := fernApk(t, dir, "two.apk")
	if err != nil {
		t.Fatalf("fern -apk: %v\n%s", err, o)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	man := readZipEntry(t, zipOf(t, raw), "AndroidManifest.xml")
	if n := bytes.Count(man, configChangesValue(0xfa0)); n != 2 {
		t.Errorf("the manifest has %d values 0xfa0 of android:configChanges, want one for each of the 2 activities", n)
	}
	if n := bytes.Count(man, configChangesValue(0x4a0)); n != 0 {
		t.Errorf("the manifest has %d activities with only the 3 changes of each app, want 0", n)
	}
	tree, ok := aaptTree(t, path, "AndroidManifest.xml")
	if !ok {
		t.Skip("aapt is not on PATH, so the manifest tree is not checked")
	}
	if n := strings.Count(tree, "A: android:configChanges(0x0101001f)=(type 0x11)0xfa0\n"); n != 2 {
		t.Errorf("the manifest has %d activities with android:configChanges 0xfa0, want 2:\n%s", n, tree)
	}
}

// fern -apk refuses a name that is not one of android:configChanges, and
// writes no APK.
func TestApkConfigChangesRefusals(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct{ value, want string }{
		{"night", `-apk-config-changes takes names of android:configChanges, which are mcc, mnc, locale, touchscreen, keyboard, keyboardHidden, navigation, orientation, screenLayout, uiMode, screenSize, smallestScreenSize, density, layoutDirection, colorMode, grammaticalGender, fontWeightAdjustment, fontScale (got "night")`},
		{"uiMode,UIMODE", `(got "UIMODE")`},
		{"uiMode,", `(got "")`},
	} {
		out := filepath.Join(dir, "x.apk")
		cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out, "-apk-config-changes", tc.value, e2eharness.RepoPath(nativeApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
		cmd.Env = e2eharness.ChildEnv()
		o, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(o), tc.want) {
			t.Errorf("-apk-config-changes %s: want a refusal with %q, got %v\n%s", tc.value, tc.want, err, o)
		}
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Errorf("-apk-config-changes %s: the refusal left an APK: %v", tc.value, err)
		}
	}
}
