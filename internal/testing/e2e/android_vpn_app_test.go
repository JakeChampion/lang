package e2e

import (
	"archive/zip"
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const vpnApp = "examples/android/vpn"

// core_test.fern checks the block list, the DNS questions in the packets,
// and the tunnel with no I/O.
func TestAndroidVPNAppCore(t *testing.T) {
	runAppSuite(t, vpnApp, "core_test.fern")
}

// pump_test.fern runs the process of the packets with a socket in the place
// of the interface, and a second WireGuard device as the server.
func TestAndroidVPNAppPump(t *testing.T) {
	runAppSuite(t, vpnApp, "pump_test.fern")
}

// gate_test.fern checks the rules of the firewall, and the connections that
// wait for their app.
func TestAndroidVPNAppGate(t *testing.T) {
	runAppSuite(t, vpnApp, "gate_test.fern")
}

// proxy_test.fern runs connections of an app through the proxy, to sockets
// on this computer.
func TestAndroidVPNAppProxy(t *testing.T) {
	runAppSuite(t, vpnApp, "proxy_test.fern")
}

// direct_test.fern runs the process of a phone with no tunnel: the questions,
// with a server of names over HTTP, and the firewall.
func TestAndroidVPNAppDirect(t *testing.T) {
	runAppSuite(t, vpnApp, "direct_test.fern")
}

// page_test.fern runs the pages on the simulator of std/android/ui with a
// phone that writes down what the app asks of it.
func TestAndroidVPNAppPages(t *testing.T) {
	runAppSuite(t, vpnApp, "page_test.fern")
}

// fern -apk builds Fern VPN from its fern.toml: the service with its
// permission, the Quick Settings tile, and no permission for the camera or
// the storage.
func TestAndroidVPNAppApk(t *testing.T) {
	out := filepath.Join(t.TempDir(), "vpn.apk")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out,
		e2eharness.RepoPath(vpnApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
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
	for _, s := range []string{"dev.fern.vpn.Tunnel", "android.permission.BIND_VPN_SERVICE", "android.net.VpnService",
		"dev.fern.vpn.Switch", "android.permission.BIND_QUICK_SETTINGS_TILE", "android.permission.INTERNET"} {
		if !bytes.Contains(man, utf16le(s)) {
			t.Errorf("the manifest has no string %q", s)
		}
	}
	for _, s := range []string{"android.permission.CAMERA", "android.permission.READ_EXTERNAL_STORAGE"} {
		if bytes.Contains(man, utf16le(s)) {
			t.Errorf("the app has the permission %q", s)
		}
	}
	checkDex(t, readZipEntry(t, zr, "classes.dex"))
}
