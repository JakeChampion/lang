package e2e

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const mapApp = "examples/android/map"

// camera_test.fern checks the places of the camera, the matrix and the tiles
// of a window, each gesture, and the flight from one place to another.
func TestAndroidMapCamera(t *testing.T) {
	runAppSuite(t, mapApp, "camera_test.fern")
}

// places_test.fern searches the places of the app: names in other languages
// and scripts, names with no accents, and a latitude with a longitude.
func TestAndroidMapPlaces(t *testing.T) {
	runAppSuite(t, mapApp, "places_test.fern")
}

// build_test.fern makes the triangles and the names of tiles, and places the
// names of a window.
func TestAndroidMapBuild(t *testing.T) {
	runAppSuite(t, mapApp, "build_test.fern")
}

// relief_test.fern makes the light and the contour lines of hills with a known
// form: a plane, a round hill, two hills with a pass, and a hill on two tiles.
func TestAndroidMapRelief(t *testing.T) {
	runAppSuite(t, mapApp, "relief_test.fern")
}

// map_test.fern runs the app on a simulated phone: the search, the gestures,
// the buttons, the place of the phone, a map file of another app, the last place
// after a restart, a drive from its question to its end, and the ways on foot and
// by bicycle.
func TestAndroidMapApp(t *testing.T) {
	runAppSuite(t, mapApp, "map_test.fern")
}

// route_test.fern checks the routes on a small town: the meeting places of the
// streets, the trips with their steps, the roads for each way to travel and in a
// file, the street of a fix,
// and a drive that leaves its way.
func TestAndroidMapRoute(t *testing.T) {
	runAppSuite(t, mapApp, "route_test.fern")
}

// download_test.fern gets the map of an area from an archive: the tiles of the
// new file, a download that stops and goes on, the answers of a server, and the
// whole way in the app.
func TestAndroidMapDownload(t *testing.T) {
	runAppSuite(t, mapApp, "download_test.fern")
}

// online_test.fern has a server on this machine: the tiles that the map needs,
// the answers of the servers for routes, and each way to travel in the app.
func TestAndroidMapOnline(t *testing.T) {
	runAppSuite(t, mapApp, "online_test.fern")
}

// hierarchy_test.fern compares the shortest routes of the contraction hierarchy
// with those of a plain search, on random graphs.
func TestAndroidMapHierarchy(t *testing.T) {
	runAppSuite(t, mapApp, "hierarchy_test.fern")
}

// gpu_test.fern draws the map with Mesa: the sea, the land and the names, a
// dark map that leans, the marks, the map after the system took the memory, the
// line of a trip, the light on a hill, photos with a road and houses on them, and
// a building with its walls.
func TestAndroidMapGPU(t *testing.T) {
	runGLCheck(t, "examples/android/map/gpu_test.fern", "1111111111")
}

// fern -apk builds the map from the [android] table of its fern.toml: the
// permissions for the place, the filter for map files, the two assets, and the
// native methods of its classes.
func TestAndroidMapApk(t *testing.T) {
	out := filepath.Join(t.TempDir(), "map.apk")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out,
		e2eharness.RepoPath(mapApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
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
	for _, name := range []string{"AndroidManifest.xml", "classes.dex", "assets/places.txt", "assets/world.pmtiles", "lib/arm64-v8a/libapp.so", "lib/x86_64/libapp.so"} {
		if !have[name] {
			t.Errorf("the APK has no %s", name)
		}
	}
	man := readZipEntry(t, zr, "AndroidManifest.xml")
	for _, s := range []string{"dev.fern.map", "Fern Map", "dev.fern.map.Main", "android.intent.action.VIEW", "application/vnd.pmtiles", "android.permission.ACCESS_FINE_LOCATION", "android.permission.ACCESS_COARSE_LOCATION", "dev.fern.map.Drive", "android.permission.FOREGROUND_SERVICE_LOCATION", "android.permission.INTERNET"} {
		if !bytes.Contains(man, utf16le(s)) {
			t.Errorf("the manifest has no string %q", s)
		}
	}
	if n := bytes.Count(man, utf16le("android.permission.")); n != 6 {
		t.Errorf("the manifest names %d permissions, want 6", n)
	}
}
