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

const bleApp = "examples/android/ble"

// uuid_test.fern checks the UUIDs of GATT: the short forms, the text, the
// bytes and the constants of the profiles.
func TestAndroidBleUuid(t *testing.T) {
	runAppSuite(t, bleApp, "uuid_test.fern")
}

// profile_test.fern checks the decoders and the encoders of the GATT values:
// known values, values that are not correct, and the speed and the cadence
// between two cycling samples.
func TestAndroidBleProfile(t *testing.T) {
	runAppSuite(t, bleApp, "profile_test.fern")
}

// queue_test.fern checks the queue of GATT operations: one operation at a
// time, the time limits, and the new tries after the status GATT_ERROR.
func TestAndroidBleQueue(t *testing.T) {
	runAppSuite(t, bleApp, "queue_test.fern")
}

// link_test.fern checks the link with a transport that is not real: a sensor
// goes out of range and comes back, and the link subscribes again.
func TestAndroidBleLink(t *testing.T) {
	runAppSuite(t, bleApp, "link_test.fern")
}

// session_test.fern checks the log of a session: its rows, the columns of a
// chart and the summary.
func TestAndroidBleSession(t *testing.T) {
	runAppSuite(t, bleApp, "session_test.fern")
}

// chart_test.fern checks the chart of a session: its scale, the place of
// each bar, a column with no value, and the pixels that the chart draws.
func TestAndroidBleChart(t *testing.T) {
	runAppSuite(t, bleApp, "chart_test.fern")
}

// recorder_test.fern checks the rows that the recorder makes from the values
// of the sensors: the speed and the distance of two counts, a value that is
// old, and a new session.
func TestAndroidBleRecorder(t *testing.T) {
	runAppSuite(t, bleApp, "recorder_test.fern")
}

// hub_test.fern checks the hub with a radio that is not real: the list of the
// scan, the subscriptions and the reads of a sensor, a session, and a sensor
// that the user removes.
func TestAndroidBleHub(t *testing.T) {
	runAppSuite(t, bleApp, "hub_test.fern")
}

// simulator_test.fern checks the phone as a sensor with a GATT server that
// is not real: the start, the reads, the subscriptions of each central, and
// one notification at a time to a central.
func TestAndroidBleSimulator(t *testing.T) {
	runAppSuite(t, bleApp, "simulator_test.fern")
}

// simulator_screen_test.fern runs the screen of the simulator on the
// simulator of std/android/ui, with a GATT server that is not real.
func TestAndroidBleSimulatorScreen(t *testing.T) {
	runAppSuite(t, bleApp, "simulator_screen_test.fern")
}

// radio_check.fern checks that each event of std/android/ble becomes the
// correct input of the hub. That module has JNI methods, so the check is a
// shared library, with a libandroid.so that has no function that works.
func TestAndroidBleRadio(t *testing.T) {
	loadBleCheck(t, bleApp+"/radio_check.fern", "111")
}

// server_check.fern checks that each event of std/android/ble/peripheral
// becomes the correct event of the simulator, and the services that the
// GATT server gets.
func TestAndroidBleServer(t *testing.T) {
	loadBleCheck(t, bleApp+"/server_check.fern", "1111")
}

// loadBleCheck runs the check of src in a shared library, with a
// libandroid.so that has no function that works.
func loadBleCheck(t *testing.T, src, want string) {
	t.Helper()
	cc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc is not on PATH")
	}
	dir := t.TempDir()
	text, err := os.ReadFile(e2eharness.RepoPath(src))
	if err != nil {
		t.Fatal(err)
	}
	stub := filepath.Join(dir, "android.c")
	if err := os.WriteFile(stub, []byte(e2eharness.LibandroidStub(t, "", string(text))), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(cc, "-shared", "-fPIC", "-o", filepath.Join(dir, "libandroid.so"), stub).CombinedOutput(); err != nil {
		t.Fatalf("build libandroid.so: %v\n%s", err, out)
	}
	libc, err := exec.Command(cc, "-print-file-name=libc.so.6").Output()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(strings.TrimSpace(string(libc)), filepath.Join(dir, "libc.so")); err != nil {
		t.Fatal(err)
	}
	loadCheck(t, src, want, append(os.Environ(), "LD_LIBRARY_PATH="+dir))
}

// logger_test.fern runs the screens of the app on the simulator of
// std/android/ui, with a radio that is not real: the permission, a sensor
// from the scan, the values, a session and its charts, the size of the
// wheel, the page of a sensor with a read, a write and a subscription, and
// commands that Android refuses.
func TestAndroidBleLogger(t *testing.T) {
	runAppSuite(t, bleApp, "logger_test.fern")
}

// fern -apk builds the app from its fern.toml. The APK has the two callback
// classes of std/android/ble and the service class of the app. Its manifest
// has the Bluetooth permissions, with the flag that tells Android that the
// scan is not for the location, and the foreground service with its type.
func TestAndroidBleApk(t *testing.T) {
	out := filepath.Join(t.TempDir(), "ble.apk")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out,
		e2eharness.RepoPath(bleApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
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
	for _, name := range []string{"AndroidManifest.xml", "classes.dex", "lib/arm64-v8a/libapp.so", "lib/x86_64/libapp.so"} {
		if !have[name] {
			t.Errorf("the APK has no %s", name)
		}
	}
	dex := readZipEntry(t, zr, "classes.dex")
	for _, class := range []string{"dev/fern/android/BleScan", "dev/fern/android/BleGatt", "dev/fern/android/BleServer", "dev/fern/android/BleAdvert", "dev/fern/ble/Keep"} {
		if !bytes.Contains(dex, []byte(class)) {
			t.Errorf("classes.dex has no class %s", class)
		}
	}
	man := readZipEntry(t, zr, "AndroidManifest.xml")
	for _, s := range []string{"dev.fern.ble", "android.permission.BLUETOOTH_SCAN", "android.permission.BLUETOOTH_CONNECT", "android.permission.BLUETOOTH_ADVERTISE", "android.permission.ACCESS_FINE_LOCATION", "usesPermissionFlags", "maxSdkVersion", "android.permission.FOREGROUND_SERVICE_CONNECTED_DEVICE", "android.permission.WAKE_LOCK", "dev.fern.ble.Keep", "foregroundServiceType"} {
		if !bytes.Contains(man, utf16le(s)) {
			t.Errorf("the manifest has no string %q", s)
		}
	}
}

// csv_file_test.fern checks the CSV file of a session.
func TestAndroidBleCsvFile(t *testing.T) {
	runAppSuite(t, bleApp, "csv_file_test.fern")
}

// fit_test.fern checks the FIT file of a session: the exact bytes of a small
// file, and each message of a long file with a reader of the FIT protocol.
func TestAndroidBleFit(t *testing.T) {
	runAppSuite(t, bleApp, "fit_test.fern")
}
