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

// activityApp copies the app of `from` to a new directory with the
// fern.toml `toml`, and gives the directory.
func activityApp(t *testing.T, from string, files []string, toml string) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range files {
		src, err := os.ReadFile(e2eharness.RepoPath(from, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), src, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "fern.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// fernApk runs fern -apk for the app.fern of dir, and gives the path of the
// package, the output of the compiler and its error.
func fernApk(t *testing.T, dir, name string) (string, string, error) {
	t.Helper()
	out := filepath.Join(dir, name)
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out, filepath.Join(dir, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
	cmd.Env = e2eharness.ChildEnv()
	o, err := cmd.CombinedOutput()
	return out, string(o), err
}

const activitiesToml = `[package]
name = "native"
lib = "app.fern"

[android]
package = "dev.fern.two"

[[android.activity]]
name = "dev.fern.two.Settings"
label = "Two settings"

[[android.activity]]
name = "dev.fern.two.Share"
exported = true
actions = ["android.intent.action.SEND", "android.intent.action.SENDTO"]
categories = ["android.intent.category.DEFAULT"]
`

// Each [[android.activity]] table of fern.toml gives the manifest one more
// activity element after the first one, with the library of the app, its
// own label, and an intent filter when it has actions. Each activity has a
// class that extends NativeActivity, in a DEX file that fern -apk writes.
func TestApkActivities(t *testing.T) {
	dir := activityApp(t, nativeApp, []string{"app.fern", "face.fern"}, activitiesToml)
	path, o, err := fernApk(t, dir, "two.apk")
	if err != nil {
		t.Fatalf("fern -apk: %v\n%s", err, o)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	zr := zipOf(t, raw)
	man := readZipEntry(t, zr, "AndroidManifest.xml")
	// The elements of the app with one activity, then two activities, each
	// with the meta-data of its library, and the intent filter of the second
	// one with two actions and one category.
	_, plain := buildApk(t, t.TempDir())
	before := xmlElements(t, "AndroidManifest.xml", readZipEntry(t, zipOf(t, plain), "AndroidManifest.xml"))
	if n := xmlElements(t, "AndroidManifest.xml", man); n != before+8 {
		t.Errorf("the manifest has %d elements, want %d", n, before+8)
	}
	for _, s := range []string{"android.app.NativeActivity", "dev.fern.two.Settings", "Two settings", "dev.fern.two.Share", "android.intent.action.SEND", "android.intent.action.SENDTO", "android.intent.category.DEFAULT", "android.intent.category.LAUNCHER"} {
		if !bytes.Contains(man, utf16le(s)) {
			t.Errorf("the manifest has no string %q", s)
		}
	}
	if tree, ok := aaptTree(t, path, "AndroidManifest.xml"); ok {
		activities := strings.Split(tree, "E: activity ")
		if len(activities) != 4 {
			t.Fatalf("the manifest has %d activity elements, want 3 in\n%s", len(activities)-1, tree)
		}
		for i, want := range [][]string{
			{`"android.app.NativeActivity"`, "android:launchMode(0x0101001d)=(type 0x10)0x2", "android.intent.action.MAIN"},
			{`"dev.fern.two.Settings"`, `"Two settings"`, "android:exported(0x01010010)=(type 0x12)0x0", "android.app.lib_name"},
			{`"dev.fern.two.Share"`, "android:exported(0x01010010)=(type 0x12)0xffffffff", "android.app.lib_name", "E: intent-filter", "android.intent.action.SENDTO", "android.intent.category.DEFAULT"},
		} {
			for _, w := range want {
				if !strings.Contains(activities[i+1], w) {
					t.Errorf("the activity %d has no %s in\n%s", i, w, activities[i+1])
				}
			}
		}
		for _, not := range []string{"android:launchMode", "E: intent-filter"} {
			if strings.Contains(activities[2], not) {
				t.Errorf("the activity with no actions has %s in\n%s", not, activities[2])
			}
		}
	}
	classes := readZipEntry(t, zr, "classes2.dex")
	checkDex(t, classes)
	for _, s := range []string{"Ldev/fern/two/Settings;", "Ldev/fern/two/Share;", "Landroid/app/NativeActivity;"} {
		if !bytes.Contains(classes, []byte(s)) {
			t.Errorf("classes2.dex has no string %q", s)
		}
	}
	if first := readZipEntry(t, zr, "classes.dex"); bytes.Contains(first, []byte("Ldev/fern/two/Share;")) {
		t.Error("classes.dex, the file of the @jni classes, has a class of an activity table")
	}
	verifyApkV2(t, raw)

	// An Android App Bundle has the same activities and the same DEX file.
	path, o, err = fernApk(t, dir, "two.aab")
	if err != nil {
		t.Fatalf("fern -apk for a bundle: %v\n%s", err, o)
	}
	raw, err = os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	zr = zipOf(t, raw)
	man = readZipEntry(t, zr, "base/manifest/AndroidManifest.xml")
	if !wellFormedProto(man) {
		t.Error("the manifest of the bundle is not a well-formed protocol buffer")
	}
	for _, s := range []string{"dev.fern.two.Settings", "Two settings", "dev.fern.two.Share", "android.intent.action.SENDTO", "android.intent.category.DEFAULT"} {
		if !bytes.Contains(man, []byte(s)) {
			t.Errorf("the manifest of the bundle has no %q", s)
		}
	}
	// An attribute of the protocol buffer has its text two times: as the
	// value, and as the compiled item.
	if n := bytes.Count(man, []byte("android.app.lib_name")); n != 6 {
		t.Errorf("the manifest of the bundle has the meta-data of the library %d times, want 6 for 3 activities", n)
	}
	if classes := readZipEntry(t, zr, "base/dex/classes2.dex"); !bytes.Contains(classes, []byte("Ldev/fern/two/Share;")) {
		t.Error("base/dex/classes2.dex has no class of an activity table")
	}
}

// A @jni class that extends NativeActivity and that an activity table names
// is the class of that activity: the first activity stays NativeActivity,
// and fern -apk writes no second DEX file.
func TestApkActivityJniClass(t *testing.T) {
	toml := "[package]\nname = \"dextest\"\nlib = \"app.fern\"\n\n[android]\npackage = \"dev.fern.dextest\"\n\n[[android.activity]]\nname = \"dev.fern.dextest.Main\"\n"
	dir := activityApp(t, "tests/android/dex", []string{"app.fern"}, toml)
	path, o, err := fernApk(t, dir, "dex.apk")
	if err != nil {
		t.Fatalf("fern -apk: %v\n%s", err, o)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	zr := zipOf(t, raw)
	man := readZipEntry(t, zr, "AndroidManifest.xml")
	for _, s := range []string{"android.app.NativeActivity", "dev.fern.dextest.Main"} {
		if !bytes.Contains(man, utf16le(s)) {
			t.Errorf("the manifest has no string %q", s)
		}
	}
	for _, f := range zr.File {
		if f.Name == "classes2.dex" {
			t.Error("the APK has a second DEX file for a class that the app declares")
		}
	}
}

// The activity table with wallpaper_settings is the settings activity of
// the live wallpaper: the XML resource of the wallpaper names its class.
func TestApkWallpaperSettings(t *testing.T) {
	toml := "[package]\nname = \"papertest\"\nlib = \"app.fern\"\n\n[android]\npackage = \"dev.fern.papertest\"\n\n[[android.activity]]\nname = \"dev.fern.papertest.Settings\"\nexported = true\nwallpaper_settings = true\n"
	dir := activityApp(t, "tests/android/wallpaper", []string{"app.fern"}, toml)
	path, o, err := fernApk(t, dir, "paper.apk")
	if err != nil {
		t.Fatalf("fern -apk: %v\n%s", err, o)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	zr := zipOf(t, raw)
	file := readZipEntry(t, zr, "res/xml/wallpaper.xml")
	if n := xmlElements(t, "res/xml/wallpaper.xml", file); n != 1 {
		t.Errorf("the file of the wallpaper has %d elements, want 1", n)
	}
	for _, s := range []string{"settingsActivity", "dev.fern.papertest.Settings"} {
		if !bytes.Contains(file, utf16le(s)) {
			t.Errorf("the file of the wallpaper has no string %q", s)
		}
	}
	if tree, ok := aaptTree(t, path, "res/xml/wallpaper.xml"); ok && !strings.Contains(tree, `A: android:settingsActivity(0x01010225)="dev.fern.papertest.Settings"`) {
		t.Errorf("the file of the wallpaper has no settingsActivity attribute in\n%s", tree)
	}
	if man := readZipEntry(t, zr, "AndroidManifest.xml"); !bytes.Contains(man, utf16le("dev.fern.papertest.Settings")) {
		t.Error("the manifest has no settings activity")
	}
	verifyApkV2(t, raw)
}

// fern -apk refuses an activity table with a key that it does not have, or
// with values that do not make a valid activity, and writes no APK.
func TestApkActivityRefusals(t *testing.T) {
	for _, tc := range []struct{ table, want string }{
		{"name = \"dev.fern.two.More\"\ntheme = \"dark\"\n", "error[E088]: [[android.activity]] theme: unknown key (supported: name, label, exported, wallpaper_settings, actions, categories, data)"},
		{"name = \"dev.fern.two.More\"\nexported = 1\n", "[[android.activity]] exported: expected true or false"},
		{"name = \"dev.fern.two.More\"\nname = \"dev.fern.two.Other\"\n", `duplicate key "name" in [[android.activity]]`},
		{"label = \"More\"\n", `[[android.activity]] name takes the full name of a Java class, such as dev.fern.app.Settings (got "")`},
		{"name = \"More\"\n", `[[android.activity]] name takes the full name of a Java class, such as dev.fern.app.Settings (got "More")`},
		{"name = \"dev.fern.2.More\"\n", `(got "dev.fern.2.More")`},
		{"name = \"android.app.NativeActivity\"\n", "[[android.activity]] name: android.app.NativeActivity is the class of another activity of the app"},
		{"name = \"dev.fern.two.More\"\n\n[[android.activity]]\nname = \"dev.fern.two.More\"\n", "[[android.activity]] name: dev.fern.two.More is the class of another activity of the app"},
		{"name = \"dev.fern.two.More\"\nexported = true\ncategories = [\"android.intent.category.DEFAULT\"]\n", "[[android.activity]] categories: an intent filter needs an action, and dev.fern.two.More has no actions"},
		{"name = \"dev.fern.two.More\"\nactions = [\"android.intent.action.SEND\"]\n", "[[android.activity]] actions: other apps send the intents of an intent filter, and dev.fern.two.More does not have exported = true"},
		{"name = \"dev.fern.two.More\"\nwallpaper_settings = true\n\n[[android.activity]]\nname = \"dev.fern.two.Other\"\nwallpaper_settings = true\n", "[[android.activity]] wallpaper_settings: a live wallpaper has one settings activity, and dev.fern.two.Other is a second one"},
		{"name = \"dev.fern.two.More\"\nwallpaper_settings = true\n", "[[android.activity]] wallpaper_settings needs a @jni class that extends android.service.wallpaper.WallpaperService, and the app has none"},
		{"name = \"dev.fern.android.Back\"\n", "[[android.activity]] name: the @jni class dev.fern.android.Back does not extend android.app.NativeActivity"},
	} {
		toml := "[package]\nname = \"native\"\nlib = \"app.fern\"\n\n[[android.activity]]\n" + tc.table
		dir := activityApp(t, nativeApp, []string{"app.fern", "face.fern"}, toml)
		path, o, err := fernApk(t, dir, "x.apk")
		if err == nil || !strings.Contains(o, tc.want) {
			t.Errorf("%q: want a refusal with %q, got %v\n%s", tc.table, tc.want, err, o)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("%q: the refusal left an APK: %v", tc.table, err)
		}
	}
}
