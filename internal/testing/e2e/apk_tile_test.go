package e2e

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// fern -apk gives the service of a Quick Settings tile the icon of
// -apk-tile-icon, or of tile_icon in fern.toml: a drawable entry after the
// icon of the app, and android:icon on the service. With no tile icon, the
// service has no android:icon. The flag is refused for a file that is not
// a PNG, and for an app with no tile.
func TestApkTile(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, shade uint8) (string, []byte) {
		img := image.NewRGBA(image.Rect(0, 0, 24, 24))
		for y := 0; y < 24; y++ {
			for x := 0; x < 24; x++ {
				img.Set(x, y, color.RGBA{shade, shade, shade, 255})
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
	icon, _ := write("icon.png", 90)
	tile, tilePNG := write("tile.png", 255)
	src, err := os.ReadFile(e2eharness.RepoPath("tests/android/tile", "app.fern"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "app.fern"), src, 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "tiletest.apk")
	build := func(app string, extra ...string) ([]byte, error) {
		args := append([]string{"-apk", out, "-apk-package", "dev.fern.tiletest"}, extra...)
		cmd := exec.Command(e2eharness.SelfHostCLI(t), append(args, app, e2eharness.SelfHostStdlibRoot(t))...)
		cmd.Env = e2eharness.ChildEnv()
		return cmd.CombinedOutput()
	}
	const files = " res/xml/data_extraction_rules.xml res/xml/full_backup_content.xml lib/arm64-v8a/libapp.so lib/x86_64/libapp.so"
	// A reference to the drawable 0x7f010000 or 0x7f010001.
	first, second := []byte{8, 0, 0, 1, 0, 0, 1, 0x7f}, []byte{8, 0, 0, 1, 1, 0, 1, 0x7f}
	for _, tc := range []struct {
		name    string
		toml    string
		flags   []string
		entries string
		// The number of references to the first and to the second
		// drawable in the manifest.
		firsts, seconds int
		serviceIcon     string
	}{
		{"alone", "", []string{"-apk-tile-icon", tile}, "AndroidManifest.xml classes.dex resources.arsc res/drawable/tile.png" + files, 1, 0, "@0x7f010000"},
		{"after the icon of the app", "", []string{"-apk-icon", icon, "-apk-tile-icon", tile}, "AndroidManifest.xml classes.dex resources.arsc res/drawable/icon.png res/drawable/tile.png" + files, 2, 1, "@0x7f010001"},
		{"from fern.toml", "[package]\nname = \"tiletest\"\n\n[android]\ntile_icon = \"tile.png\"\n", nil, "AndroidManifest.xml classes.dex resources.arsc res/drawable/tile.png" + files, 1, 0, "@0x7f010000"},
		{"no tile icon", "", []string{"-apk-icon", icon}, "AndroidManifest.xml classes.dex resources.arsc res/drawable/icon.png" + files, 2, 0, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			toml := filepath.Join(dir, "fern.toml")
			if tc.toml == "" {
				os.Remove(toml)
			} else if err := os.WriteFile(toml, []byte(tc.toml), 0o644); err != nil {
				t.Fatal(err)
			}
			if o, err := build(filepath.Join(dir, "app.fern"), tc.flags...); err != nil {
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
			if got := strings.Join(names, " "); got != tc.entries {
				t.Errorf("entries = %s", got)
			}
			man := readZipEntry(t, zr, "AndroidManifest.xml")
			// The manifest, the application, the uses-sdk, the activity with
			// its meta-data, intent filter, action and category, and then the
			// service with its intent filter and action.
			if n := xmlElements(t, "AndroidManifest.xml", man); n != 11 {
				t.Errorf("the manifest has %d elements, want 11", n)
			}
			for _, s := range []string{"dev.fern.tiletest.Palette", "android.permission.BIND_QUICK_SETTINGS_TILE", "android.service.quicksettings.action.QS_TILE"} {
				if !bytes.Contains(man, utf16le(s)) {
					t.Errorf("the manifest has no string %q", s)
				}
			}
			if a, b := bytes.Count(man, first), bytes.Count(man, second); a != tc.firsts || b != tc.seconds {
				t.Errorf("the manifest has %d and %d references to the two drawables, want %d and %d", a, b, tc.firsts, tc.seconds)
			}
			if tc.serviceIcon != "" {
				if got := readZipEntry(t, zr, "res/drawable/tile.png"); !bytes.Equal(got, tilePNG) {
					t.Error("the icon of the tile in the APK is not the PNG of -apk-tile-icon")
				}
				table := readZipEntry(t, zr, "resources.arsc")
				for _, s := range []string{"res/drawable/tile.png", "drawable", "tile", "dev.fern.tiletest"} {
					if !bytes.Contains(table, utf16le(s)) {
						t.Errorf("the resource table has no string %q", s)
					}
				}
			}
			verifyApkV2(t, raw)
			aapt, err := exec.LookPath("aapt")
			if err != nil {
				return
			}
			o, err := exec.Command(aapt, "dump", "xmltree", out, "AndroidManifest.xml").CombinedOutput()
			if err != nil {
				t.Fatalf("aapt dump xmltree: %v\n%s", err, o)
			}
			tree := string(o)
			at := strings.Index(tree, "E: service")
			if at < 0 {
				t.Fatalf("the manifest has no service:\n%s", tree)
			}
			service := tree[at:]
			if has := strings.Contains(service, "android:icon"); has != (tc.serviceIcon != "") {
				t.Errorf("the service has android:icon: %v\n%s", has, service)
			}
			if tc.serviceIcon != "" && !strings.Contains(service, "android:icon(0x01010002)="+tc.serviceIcon) {
				t.Errorf("the icon of the service is not %s:\n%s", tc.serviceIcon, service)
			}
			if tc.serviceIcon == "" {
				return
			}
			o, err = exec.Command(aapt, "dump", "resources", out).CombinedOutput()
			if err != nil || !strings.Contains(string(o), "dev.fern.tiletest:drawable/tile") {
				t.Errorf("aapt dump resources: %v\n%s", err, o)
			}
		})
	}
	os.Remove(filepath.Join(dir, "fern.toml"))
	// A bundle has the icon of the tile in its base module.
	bundle := filepath.Join(dir, "tiletest.aab")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", bundle, "-apk-tile-icon", tile, filepath.Join(dir, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
	cmd.Env = e2eharness.ChildEnv()
	if o, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fern -apk of a bundle: %v\n%s", err, o)
	}
	raw, err := os.ReadFile(bundle)
	if err != nil {
		t.Fatal(err)
	}
	zr := zipOf(t, raw)
	if got := readZipEntry(t, zr, "base/res/drawable/tile.png"); !bytes.Equal(got, tilePNG) {
		t.Error("the icon of the tile in the bundle is not the PNG of -apk-tile-icon")
	}
	if !bytes.Contains(readZipEntry(t, zr, "base/resources.pb"), []byte("res/drawable/tile.png")) {
		t.Error("the resource table of the bundle does not name the icon of the tile")
	}
	notPng := filepath.Join(dir, "tile.txt")
	if err := os.WriteFile(notPng, []byte("not a picture"), 0o644); err != nil {
		t.Fatal(err)
	}
	if o, err := build(filepath.Join(dir, "app.fern"), "-apk-tile-icon", notPng); err == nil || !strings.Contains(string(o), "-apk-tile-icon takes a PNG file") {
		t.Errorf("-apk-tile-icon with a text file: want a refusal, got %v\n%s", err, o)
	}
	if o, err := build(e2eharness.RepoPath("tests/android/car", "app.fern"), "-apk-tile-icon", tile); err == nil || !strings.Contains(string(o), "-apk-tile-icon needs a @jni class that extends android.service.quicksettings.TileService") {
		t.Errorf("-apk-tile-icon for an app with no tile: want a refusal, got %v\n%s", err, o)
	}
}
