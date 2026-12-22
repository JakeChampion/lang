package e2e

import (
	"bytes"
	"debug/elf"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const fluidApp = "examples/android/fluid"

// fluid_test.fern checks the rules of the app on the host: the settings of
// the simulation, its clock, and what a touch, a key and a frame do to the
// fluid, to the dialog and to kid mode.
func TestAndroidFluidRules(t *testing.T) {
	runAppSuite(t, fluidApp, "fluid_test.fern")
}

// fingers_test.fern checks the fingers on the fluid: the estimate of the
// place of a finger at the time of the display, the lag between a frame and
// the place that it takes, and how near the dye is to a finger that moves.
func TestAndroidFluidFingers(t *testing.T) {
	runAppSuite(t, fluidApp, "fingers_test.fern")
}

// report_test.fern checks the text of what the app measured, which the
// dialog and the log show.
func TestAndroidFluidReport(t *testing.T) {
	runAppSuite(t, fluidApp, "report_test.fern")
}

// pace_test.fern checks the pace of the frames: a frame for each refresh of
// a display of 60 or 90 Hz, a frame for each second refresh at 120 Hz, and
// a slower pace when many frames are late.
func TestAndroidFluidPace(t *testing.T) {
	runAppSuite(t, fluidApp, "pace_test.fern")
}

// overlay_test.fern checks the places of the controls on a phone that
// stands and on a phone on its side, the pictures of the exit button, and
// the items that an accessibility service reads.
func TestAndroidFluidOverlay(t *testing.T) {
	runAppSuite(t, fluidApp, "overlay_test.fern")
}

// The simulation runs in its shaders on Mesa's OpenGL ES: a splat shows
// dye, steps move it, a new window size keeps it, the bloom and the sun
// rays change the picture, and the capture reads it. The canvas of
// std/android/gl then draws the controls over the fluid, and the settings
// screen of the wallpaper in place of the fluid. A window with many pixels
// for each dp shows the fluid from a smaller picture.
func TestAndroidFluidGPU(t *testing.T) {
	runGLCheck(t, "examples/android/fluid/gpu_test.fern", "111111111")
}

// work_check.fern measures the work of the GPU in one second of the app
// and of the web page, on Mesa's OpenGL ES. The app does no more work than
// the page at 60 Hz, and less at 90 and 120 Hz.
func TestAndroidFluidGPUWork(t *testing.T) {
	runGLCheck(t, "examples/android/fluid/work_check.fern", "1111")
}

// fern -apk builds the app from its fern.toml: a library for each ABI, the
// icon, and the classes.dex of the accessibility classes of
// std/android/access and of the two classes of the live wallpaper. The
// manifest declares the service class as a wallpaper service, with the
// permission, the intent filter and the meta-data that the wallpaper picker
// needs, and it has the XML resource that the meta-data names. The engine
// class is no service. Its constructor takes the service, and it is a
// Handler.Callback, so the app can give its colours to the system. Each
// library exports the entry of the activity and the native methods of the
// two classes.
//
// The class of the Quick Settings tile is a second service, with the
// permission and the intent filter of a tile, and with the icon of
// tile_icon. The settings activity of fern.toml is a second activity, with
// a class of its own in a second DEX file, and the XML resource of the
// wallpaper names it.
func TestAndroidFluidApk(t *testing.T) {
	out := filepath.Join(t.TempDir(), "fluid.apk")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out,
		e2eharness.RepoPath(fluidApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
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
	for _, name := range []string{"AndroidManifest.xml", "classes.dex", "classes2.dex", "res/drawable/icon.png", "res/drawable/tile.png", "res/xml/wallpaper.xml", "lib/arm64-v8a/libapp.so", "lib/x86_64/libapp.so"} {
		if !have[name] {
			t.Errorf("the APK has no %s", name)
		}
	}
	man := readZipEntry(t, zr, "AndroidManifest.xml")
	for _, s := range []string{"dev.fern.fluid", "android.app.NativeActivity", "dev.fern.fluid.Paper", "android.permission.BIND_WALLPAPER", "android.service.wallpaper.WallpaperService", "android.service.wallpaper",
		"dev.fern.fluid.Palette", "android.permission.BIND_QUICK_SETTINGS_TILE", "android.service.quicksettings.action.QS_TILE", "dev.fern.fluid.Settings"} {
		if !bytes.Contains(man, utf16le(s)) {
			t.Errorf("the manifest has no string %q", s)
		}
	}
	if bytes.Contains(man, utf16le("dev.fern.fluid.Engine")) {
		t.Error("the manifest names the engine class, which is not a service")
	}
	paper := readZipEntry(t, zr, "res/xml/wallpaper.xml")
	for _, s := range []string{"settingsActivity", "dev.fern.fluid.Settings"} {
		if !bytes.Contains(paper, utf16le(s)) {
			t.Errorf("res/xml/wallpaper.xml has no string %q", s)
		}
	}
	if tree, ok := aaptTree(t, out, "res/xml/wallpaper.xml"); ok && !strings.Contains(tree, `A: android:settingsActivity(0x01010225)="dev.fern.fluid.Settings"`) {
		t.Errorf("the file of the wallpaper has no settingsActivity attribute in\n%s", tree)
	}
	if tree, ok := aaptTree(t, out, "AndroidManifest.xml"); ok {
		checkFluidManifest(t, tree)
	}
	settings := readZipEntry(t, zr, "classes2.dex")
	checkDex(t, settings)
	for _, s := range []string{"Ldev/fern/fluid/Settings;", "Landroid/app/NativeActivity;"} {
		if !bytes.Contains(settings, []byte(s)) {
			t.Errorf("classes2.dex has no string %q", s)
		}
	}
	classes := readZipEntry(t, zr, "classes.dex")
	checkDex(t, classes)
	for _, s := range []string{"Ldev/fern/fluid/Paper;", "Ldev/fern/fluid/Engine;", "Landroid/service/wallpaper/WallpaperService$Engine;", "onCreateEngine", "onSurfaceCreated", "onSurfaceChanged", "onSurfaceDestroyed", "onVisibilityChanged", "onOffsetsChanged", "onTouchEvent", "onComputeColors", "Landroid/app/WallpaperColors;", "Landroid/os/Handler$Callback;", "handleMessage",
		"Ldev/fern/fluid/Palette;", "Landroid/service/quicksettings/TileService;", "onTileAdded", "onTileRemoved", "onStartListening", "onStopListening", "onClick"} {
		if !bytes.Contains(classes, []byte(s)) {
			t.Errorf("classes.dex has no string %q", s)
		}
	}
	want := []string{"ANativeActivity_onCreate", "Java_dev_fern_fluid_Paper_onCreateEngine", "Java_dev_fern_fluid_Paper_onDestroy",
		"Java_dev_fern_fluid_Engine_onCreate", "Java_dev_fern_fluid_Engine_onSurfaceCreated", "Java_dev_fern_fluid_Engine_onSurfaceChanged",
		"Java_dev_fern_fluid_Engine_onSurfaceDestroyed", "Java_dev_fern_fluid_Engine_onVisibilityChanged",
		"Java_dev_fern_fluid_Engine_onOffsetsChanged", "Java_dev_fern_fluid_Engine_onTouchEvent", "Java_dev_fern_fluid_Engine_onDestroy",
		"Java_dev_fern_fluid_Engine_onComputeColors", "Java_dev_fern_fluid_Engine_handleMessage",
		"Java_dev_fern_fluid_Palette_onTileAdded", "Java_dev_fern_fluid_Palette_onTileRemoved", "Java_dev_fern_fluid_Palette_onStartListening",
		"Java_dev_fern_fluid_Palette_onStopListening", "Java_dev_fern_fluid_Palette_onClick", "Java_dev_fern_fluid_Palette_onDestroy"}
	for _, name := range []string{"lib/arm64-v8a/libapp.so", "lib/x86_64/libapp.so"} {
		f, err := elf.NewFile(bytes.NewReader(readZipEntry(t, zr, name)))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		syms, err := f.DynamicSymbols()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		exports := map[string]bool{}
		imports := map[string]bool{}
		for _, s := range syms {
			if s.Section != elf.SHN_UNDEF {
				exports[s.Name] = true
			} else {
				imports[s.Name] = true
			}
		}
		for _, w := range want {
			if !exports[w] {
				t.Errorf("%s does not export %s", name, w)
			}
		}
		for _, w := range []string{"ANativeWindow_fromSurface", "ANativeWindow_release", "eglCreateWindowSurface", "eglMakeCurrent"} {
			if !imports[w] {
				t.Errorf("%s does not import %s", name, w)
			}
		}
	}
	verifyApkV2(t, raw)
}

// checkFluidManifest requires, in the tree that aapt prints for the manifest,
// the settings activity as an exported activity that loads the library of
// the app, and the service of the tile with its icon, its permission and
// its intent filter. The icon of the tile is the second drawable, after the
// icon of the app.
func checkFluidManifest(t *testing.T, tree string) {
	t.Helper()
	at := strings.Index(tree, `A: android:name(0x01010003)="dev.fern.fluid.Settings"`)
	if at < 0 {
		t.Fatalf("the manifest has no settings activity:\n%s", tree)
	}
	start := strings.LastIndex(tree[:at], "E: activity")
	end := strings.Index(tree[at:], "E: service")
	if start < 0 || end < 0 {
		t.Fatalf("the settings activity is not an activity before the services:\n%s", tree)
	}
	activity := tree[start : at+end]
	for _, s := range []string{`android:exported(0x01010010)=(type 0x12)0xffffffff`, `android:label(0x01010001)="Fluid wallpaper"`, `"android.app.lib_name"`, `android:value(0x01010024)="app"`} {
		if !strings.Contains(activity, s) {
			t.Errorf("the settings activity has no %s:\n%s", s, activity)
		}
	}
	at = strings.Index(tree, `A: android:name(0x01010003)="dev.fern.fluid.Palette"`)
	if at < 0 {
		t.Fatalf("the manifest has no service of the tile:\n%s", tree)
	}
	service := tree[strings.LastIndex(tree[:at], "E: service"):]
	for _, s := range []string{"android:icon(0x01010002)=@0x7f010001", `android:permission(0x01010006)="android.permission.BIND_QUICK_SETTINGS_TILE"`,
		`android:exported(0x01010010)=(type 0x12)0xffffffff`, `"android.service.quicksettings.action.QS_TILE"`} {
		if !strings.Contains(service, s) {
			t.Errorf("the service of the tile has no %s:\n%s", s, service)
		}
	}
}

// sheet_test.fern checks the settings screen of the wallpaper on the host:
// the places of its rows, its picture, what a tap on a row does, and the
// items that an accessibility service reads.
func TestAndroidFluidSheet(t *testing.T) {
	runAppSuite(t, fluidApp, "sheet_test.fern")
}

// paper_test.fern checks the rules of the live wallpaper on the host: the
// events of the engines, the place of the fluid on a surface for each page
// of the home screen, the frames with and without the battery saver, the
// touches of each engine, the colours for the system, and the settings: the
// palette of the tile, the splats with no touch, and the battery saver.
func TestAndroidFluidPaper(t *testing.T) {
	runAppSuite(t, fluidApp, "paper_test.fern")
}

// The fluid of the live wallpaper shows on two canvases of one context on
// Mesa's OpenGL ES: on two sizes of surface, for the first and the last
// page of the home screen, with the dye of a touch below the finger, on a
// surface that went away and came back, and with the battery saver on.
func TestAndroidFluidPaperGPU(t *testing.T) {
	runGLCheck(t, "examples/android/fluid/paper_gpu_test.fern", "11111")
}
