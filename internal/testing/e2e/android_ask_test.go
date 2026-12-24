package e2e

import (
	"archive/zip"
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const askApp = "examples/android/ask"

// page_test.fern runs the page of the app on the simulator, with the small
// checkpoint as the model: no model, the copy and the load, an answer, a
// stop with a second prompt, a wrong file, the download button, a
// conversation of two turns, and a conversation that is too long.
func TestAndroidAskPage(t *testing.T) {
	host := e2eharness.HostSelfHostTarget()
	if host == "" {
		t.Skipf("no self-host target runs natively on %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	bin := filepath.Join(t.TempDir(), "page_test")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-target", host, "-o", bin, e2eharness.RepoPath(askApp, "page_test.fern"), e2eharness.SelfHostStdlibRoot(t))
	cmd.Env = e2eharness.ChildEnv()
	if o, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fern: %v\n%s", err, o)
	}
	run := exec.Command(bin, e2eharness.RepoPath("examples/ai", "testdata", "tiny"))
	run.Dir = e2eharness.RepoPath(askApp)
	out, err := run.CombinedOutput()
	if err != nil || !bytes.Contains(out, []byte("# pass 7\n")) || !bytes.Contains(out, []byte("# fail 0\n")) {
		t.Fatalf("page_test: %v\n%s", err, out)
	}
}

// fern -apk builds the app from its fern.toml. The network is its only
// permission, for the download of the model, and the APK has no weights.
func TestAndroidAskApk(t *testing.T) {
	out := filepath.Join(t.TempDir(), "ask.apk")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-apk", out,
		e2eharness.RepoPath(askApp, "app.fern"), e2eharness.SelfHostStdlibRoot(t))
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
	for _, name := range []string{"AndroidManifest.xml", "lib/arm64-v8a/libapp.so", "lib/x86_64/libapp.so"} {
		if !have[name] {
			t.Errorf("the APK has no %s", name)
		}
	}
	if have["assets/model.safetensors"] {
		t.Error("the APK has the weights of a model")
	}
	manifest := readZipEntry(t, zr, "AndroidManifest.xml")
	if !bytes.Contains(manifest, utf16le("android.permission.INTERNET")) {
		t.Error("the manifest does not ask for the network, which the download of the model needs")
	}
	if n := bytes.Count(manifest, utf16le("android.permission.")); n != 1 {
		t.Errorf("the manifest names %d permissions, want the network only", n)
	}
	if !bytes.Contains(manifest, utf16le("android.intent.action.SEND")) {
		t.Error("the manifest does not take a shared file")
	}
}
