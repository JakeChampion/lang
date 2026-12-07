package e2e

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

var unixProbes = []struct {
	name string
	src  func() string
}{
	{"std_net", e2eharness.NetUnixProbe},
}

func TestUnixSocketInterp(t *testing.T) {
	for _, p := range unixProbes {
		t.Run(p.name, func(t *testing.T) {
			if out, got := runInterpExitCode(t, p.src()); got != 42 {
				t.Fatalf("interp got %d, want 42; first failing check: %s", got, out)
			}
		})
	}
}

func TestUnixSocketX86_64(t *testing.T) {
	for _, p := range unixProbes {
		t.Run(p.name, func(t *testing.T) {
			if out, got := compileAndRunX86_64(t, p.src()); got != 42 {
				t.Fatalf("x86-64 got %d, want 42; first failing check: %s", got, out)
			}
		})
	}
}

func TestUnixSocketArm64(t *testing.T) {
	for _, p := range unixProbes {
		t.Run(p.name, func(t *testing.T) {
			if out, got := compileAndRunArm64(t, p.src()); got != 42 {
				t.Fatalf("arm64 got %d, want 42; first failing check: %s", got, out)
			}
		})
	}
}

func TestArm64DarwinUnixSocket(t *testing.T) {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires the Apple Silicon execution lane")
	}
	fern := buildFernCLI(t)
	for _, p := range unixProbes {
		t.Run(p.name, func(t *testing.T) {
			dir := t.TempDir()
			src := filepath.Join(dir, "probe.fern")
			if err := os.WriteFile(src, []byte(p.src()), 0o644); err != nil {
				t.Fatal(err)
			}
			bin := filepath.Join(dir, "probe")
			if out, err := exec.Command(fern, "-target", "arm64-darwin", "-o", bin, src).CombinedOutput(); err != nil {
				t.Fatalf("compile: %v\n%s", err, out)
			}
			out, err := exec.Command(bin).CombinedOutput()
			if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 42 {
				t.Fatalf("arm64-darwin: %v, want exit 42; first failing check: %s", err, out)
			}
		})
	}
}

func TestWASMUnixSocketRefused(t *testing.T) {
	fern := buildFernCLI(t)
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "u.fern")
	src := `import "std/net";

function main(): i32 {
    match (net.listen_unix("/tmp/x", 4)) {
        Ok(s) => { return s.fd; },
        Err(e) => { return e.errno(); }
    }
}
`
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	emit := exec.Command(fern, "-target", "wasm32-wasi", "-o", filepath.Join(dir, "u.wasm"), srcPath)
	var eb bytes.Buffer
	emit.Stderr = &eb
	if err := emit.Run(); err == nil {
		t.Fatalf("expected a refusal for unix_listen on wasm32-wasi, got success")
	}
	for _, want := range []string{"E066", "required by `unix_listen` (reached via \"listen_unix\" from module \"net\")"} {
		if !bytes.Contains(eb.Bytes(), []byte(want)) {
			t.Errorf("refusal missing %q:\n%s", want, eb.String())
		}
	}
}
