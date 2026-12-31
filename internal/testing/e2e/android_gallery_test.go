package e2e

import (
	"archive/zip"
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"unicode/utf16"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const galleryApp = "examples/android/photos"

// gallery_test.fern runs the photo gallery on the simulator of
// std/android/ui: the days, the albums, one photo with zoom, the selection,
// the trash, the map, the search and the levels of access, with real JPEG and PNG files.
func TestAndroidGalleryProgram(t *testing.T) {
	runAppSuite(t, galleryApp, "gallery_test.fern")
}

// fern -apk builds the gallery from its fern.toml, with its icon and the
// permissions of Android 12, 13 and 14, and with no internet permission.
func TestAndroidGalleryApk(t *testing.T) {
	out := filepath.Join(t.TempDir(), "photos.apk")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out,
		e2eharness.RepoPath(galleryApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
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
	for _, name := range []string{"AndroidManifest.xml", "classes.dex", "assets/world.bin", "lib/arm64-v8a/libapp.so", "lib/x86_64/libapp.so"} {
		if !have[name] {
			t.Errorf("the APK has no %s", name)
		}
	}
	if !bytes.Contains(readZipEntry(t, zr, "classes.dex"), []byte("dev/fern/photos/Main")) {
		t.Error("classes.dex has no activity class for the picker of files")
	}
	manifest := readZipEntry(t, zr, "AndroidManifest.xml")
	asks := func(name string) bool {
		var wide []byte
		for _, u := range utf16.Encode([]rune("android.permission." + name)) {
			wide = append(wide, byte(u), byte(u>>8))
		}
		return bytes.Contains(manifest, append(wide, 0, 0))
	}
	for _, name := range []string{"READ_MEDIA_IMAGES", "READ_MEDIA_VIDEO", "READ_MEDIA_VISUAL_USER_SELECTED", "READ_EXTERNAL_STORAGE", "ACCESS_MEDIA_LOCATION"} {
		if !asks(name) {
			t.Errorf("the manifest does not ask for %s", name)
		}
	}
	if asks("INTERNET") {
		t.Error("the manifest asks for INTERNET")
	}
}
