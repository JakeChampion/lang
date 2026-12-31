package e2e

import (
	"archive/zip"
	"bytes"
	"debug/elf"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const paperApp = "examples/android/paper"

// The assets of Paper: the wallpaper. The fonts come from the system.
var paperAssets = []string{"wallpaper.jpg"}

// The last line of a program that the compiler built with FERN_LEAKCHECK.
var leakCensus = regexp.MustCompile(`leakcheck: allocs=(\d+) frees=(\d+) live_bytes=(\d+)\n`)

// runAppProgram builds the program file of the app in the directory app for
// the host, and runs it from that directory with env added to the
// environment. The program must end with status 0 and must free each block
// that it allocates. runAppProgram returns the output of the run without
// the line of the leak census.
func runAppProgram(t *testing.T, app, file string, env []string, args ...string) []byte {
	t.Helper()
	host := e2eharness.HostSelfHostTarget()
	if host == "" {
		t.Skipf("no self-host target runs natively on %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	bin := filepath.Join(t.TempDir(), strings.TrimSuffix(file, ".fern"))
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-target", host, "-o", bin,
		e2eharness.RepoPath(app, file), e2eharness.SelfHostStdlibRoot(t))
	cmd.Env = e2eharness.ChildEnv("FERN_LEAKCHECK=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build %s: %v\n%s", file, err, out)
	}
	run := exec.Command(bin, args...)
	run.Dir = e2eharness.RepoPath(app)
	run.Env = append(os.Environ(), env...)
	out, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v\n%s", file, err, out)
	}
	census := leakCensus.FindSubmatch(out)
	if census == nil {
		t.Fatalf("%s: no leak census\n%s", file, out)
	}
	if !bytes.Equal(census[1], census[2]) || string(census[3]) != "0" {
		t.Fatalf("%s leaves memory live: %s", file, census[0])
	}
	return bytes.Replace(out, census[0], nil, 1)
}

// runAppSuite runs one std/test suite of an app with runAppProgram, and
// requires that each test passes.
func runAppSuite(t *testing.T, app, file string, env ...string) {
	t.Helper()
	if out := runAppProgram(t, app, file, env); !bytes.Contains(out, []byte("# fail 0")) {
		t.Fatalf("%s:\n%s", file, out)
	}
}

// runAppIconSuite runs ui_test.fern of an app. The suite writes the icon
// that ui.icon draws to the file that the variable env names. The launcher
// icon in the repository must be that icon.
func runAppIconSuite(t *testing.T, app, env string) {
	t.Helper()
	icon := filepath.Join(t.TempDir(), "icon.png")
	runAppSuite(t, app, "ui_test.fern", env+"="+icon)
	got, err := os.ReadFile(icon)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(e2eharness.RepoPath(app, "icon.png"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("icon.png is not the icon that ui.icon draws; write it again with %s=%s", env, e2eharness.RepoPath(app, "icon.png"))
	}
}

// The suites of Paper read the fonts from the directory of the app.
func runPaperSuite(t *testing.T, file string) {
	t.Helper()
	runAppSuite(t, paperApp, file)
}

// paper_test.fern checks the rules: the names and the search, with Paper
// in the list, the settings file, the blocks, the notification filter, the
// weather reply and the text of the clock.
func TestAndroidPaperModel(t *testing.T) {
	runPaperSuite(t, "paper_test.fern")
}

// ui_test.fern draws each screen with the real wallpaper, which std/jpeg
// decodes, and the Roboto fonts of testfonts, which std/truetype draws, and
// checks its layout.
func TestAndroidPaperUI(t *testing.T) {
	runPaperSuite(t, "ui_test.fern")
}

// control_test.fern runs the app on the host through a fake device: the
// swipes, a search that opens Paper itself, any number of home apps, a
// rename, a block, the pause before an app and the held notifications.
func TestAndroidPaperControl(t *testing.T) {
	runPaperSuite(t, "control_test.fern")
}

// fern -apk builds Paper as a home screen from the [android] table of its
// fern.toml, with no -apk- flag: the home categories, the wallpaper theme,
// the notification listener service, the accessibility service with its
// XML file, the wallpaper under assets/ with no font file, and the native
// methods of its four classes.
func TestAndroidPaperApk(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "paper.apk")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out,
		e2eharness.RepoPath(paperApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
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
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	want := "AndroidManifest.xml classes.dex resources.arsc res/drawable/icon.png res/xml/data_extraction_rules.xml res/xml/full_backup_content.xml res/xml/accessibility.xml"
	for _, a := range paperAssets {
		want += " assets/" + a
	}
	want += " lib/arm64-v8a/libapp.so lib/x86_64/libapp.so"
	if got := strings.Join(names, " "); got != want {
		t.Errorf("entries = %s, want %s", got, want)
	}
	for _, name := range names {
		if strings.Contains(name, "Roboto") || strings.HasSuffix(name, ".ttf") {
			t.Errorf("the APK holds the font file %s; Paper takes its fonts from the system", name)
		}
	}
	for _, a := range paperAssets {
		disk, err := os.ReadFile(e2eharness.RepoPath(paperApp, "assets", a))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(readZipEntry(t, zr, "assets/"+a), disk) {
			t.Errorf("assets/%s differs from the file", a)
		}
	}
	man := readZipEntry(t, zr, "AndroidManifest.xml")
	for _, s := range []string{"dev.fern.paper.Home", "android.intent.category.HOME", "android.intent.category.DEFAULT",
		"dev.fern.paper.Filter", "android.permission.BIND_NOTIFICATION_LISTENER_SERVICE", "android.service.notification.NotificationListenerService",
		"dev.fern.paper.Stopper", "android.permission.BIND_ACCESSIBILITY_SERVICE", "android.accessibilityservice.AccessibilityService", "android.accessibilityservice"} {
		if !bytes.Contains(man, utf16le(s)) {
			t.Errorf("the manifest has no string %q", s)
		}
	}
	// The file of the accessibility service lets it read the windows, and
	// gives it the events of a change to them.
	access := readZipEntry(t, zr, "res/xml/accessibility.xml")
	if n := xmlElements(t, "res/xml/accessibility.xml", access); n != 1 {
		t.Errorf("the file of the accessibility service has %d elements, want 1", n)
	}
	for _, s := range []string{"accessibility-service", "canRetrieveWindowContent", "accessibilityEventTypes", "accessibilityFeedbackType"} {
		if !bytes.Contains(access, utf16le(s)) {
			t.Errorf("the file of the accessibility service has no string %q", s)
		}
	}
	if v, ok := applicationAttr(t, man, themeID); !ok || v != homeThemeID {
		t.Errorf("android:theme = %#x (set %v), want Theme.DeviceDefault.Wallpaper.NoTitleBar", v, ok)
	}
	classes := readZipEntry(t, zr, "classes.dex")
	checkDex(t, classes)
	exports := []string{"ANativeActivity_onCreate", "Java_dev_fern_paper_Home_onNewIntent", "Java_dev_fern_paper_Bars_run",
		"Java_dev_fern_paper_Filter_onNotificationPosted", "Java_dev_fern_paper_Filter_onListenerConnected",
		"Java_dev_fern_paper_Stopper_onAccessibilityEvent", "Java_dev_fern_paper_Stopper_onInterrupt", "Java_dev_fern_paper_Stopper_onServiceConnected", "Java_dev_fern_paper_Stopper_onUnbind", "Java_dev_fern_paper_Press_run"}
	for _, name := range []string{"lib/arm64-v8a/libapp.so", "lib/x86_64/libapp.so"} {
		f, err := elf.NewFile(bytes.NewReader(readZipEntry(t, zr, name)))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		syms, err := f.DynamicSymbols()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		have := map[string]bool{}
		for _, s := range syms {
			if s.Section != elf.SHN_UNDEF {
				have[s.Name] = true
			}
		}
		for _, w := range exports {
			if !have[w] {
				t.Errorf("%s does not export %s", name, w)
			}
		}
	}
	verifyApkV2(t, raw)
}
