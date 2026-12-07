package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/pkg/platforms"
	"github.com/jakechampion/lang/internal/syntax/parser"
	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// The host of a virtual machine is context ID 2. No test listens on the
// port, so the kernel answers with an errno, which the Go reference finds
// with the same two system calls.
const (
	vsockTestCID  = 2
	vsockTestPort = 45391
)

// The program prints "connected" or the errno of the NetError.
var vsockConnectSource = fmt.Sprintf(`import "std/net";

function main(): i32 {
    match (net.connect_vsock(%d, %d)) {
        Ok(_) => {
            print("connected");
        },
        Err(e) => {
            print(e.errno().to_string());
        }
    }
    return 0;
}
`, vsockTestCID, vsockTestPort)

func vsockConnectWant(t *testing.T) string {
	t.Helper()
	errno, ok := e2eharness.VsockConnectErrno(vsockTestCID, vsockTestPort)
	if !ok {
		t.Fatalf("the VSOCK reference runs on Linux only, not %s", runtime.GOOS)
	}
	if errno == 0 {
		return "connected"
	}
	return fmt.Sprintf("%d\n", errno)
}

func checkVsockConnect(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	want := vsockConnectWant(t)
	out, err := cmd.CombinedOutput()
	if code := exitCodeOf(err); code != 0 {
		t.Fatalf("exit = %d, output %q", code, out)
	}
	if want == "connected" {
		if strings.TrimSpace(string(out)) != "connected" {
			t.Fatalf("the reference connected, the program printed %q", out)
		}
		return
	}
	if string(out) != want {
		t.Fatalf("output %q, want %q: the errno of the Go reference", out, want)
	}
}

func TestX86_64VsockConnect(t *testing.T) {
	runner := e2eharness.X86_64Runner(t)
	bin := e2eharness.CompileSelfHostSource(t, e2eharness.TargetX86_64Linux, vsockConnectSource, nil)
	checkVsockConnect(t, runX86_64Bin(runner, bin))
}

func TestArm64VsockConnect(t *testing.T) {
	qemu := e2eharness.Arm64Runner(t)
	bin := e2eharness.CompileSelfHostSource(t, e2eharness.TargetArm64Linux, vsockConnectSource, nil)
	checkVsockConnect(t, runArm64Bin(qemu, bin))
}

// vsockRefusedSource exits with the errno of net.connect_vsock, or 1 when it
// connects.
const vsockRefusedSource = `import "std/net";

function main(): i32 {
    match (net.connect_vsock(2, 1)) {
        Ok(_) => {
            return 1;
        },
        Err(e) => {
            return e.errno();
        }
    }
    return 2;
}
`

// Darwin has no VSOCK: std/net gives EAFNOSUPPORT without the builtin.
func TestArm64DarwinVsockConnect(t *testing.T) {
	bin := e2eharness.CompileSelfHostSource(t, e2eharness.TargetArm64Darwin, vsockRefusedSource, nil)
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		return
	}
	if code := exitCodeOf(exec.Command(bin).Run()); code != 97 {
		t.Errorf("std/net on arm64-darwin: exit %d, want EAFNOSUPPORT (97)", code)
	}
}

// The interpreters open no VSOCK socket.
func TestInterpVsockConnect(t *testing.T) {
	p := filepath.Join(t.TempDir(), "prog.fern")
	src := `import "std/net";

function main(): i32 {
    match (net.connect_vsock(2, 1)) {
        Ok(_) => { return 2; },
        Err(_) => { return 0; }
    }
}
`
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	checkStatuses(t, exec.Command(buildLangBinForInterp(t), "-interp", p))
}

// The vsock gate refuses the builtin on every target without VSOCK, and
// std/net does not reach it there: it gives EAFNOSUPPORT.
func TestWASMVsockConnectRefused(t *testing.T) {
	prog, err := parser.Parse(`function main(): i32 { return vsock_connect(2, 1).fd; }`)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	for _, target := range []string{e2eharness.TargetWasm32Wasi, "wasm32-wasi-http", "arm64-darwin"} {
		vs := platforms.Enforce(prog, target)
		if len(vs) == 0 || vs[0].Builtin != "vsock_connect" || vs[0].Capability != "vsock" {
			t.Errorf("platforms.Enforce on %s: %v, want vsock_connect refused on vsock", target, vs)
		}
	}
	if vs := platforms.Enforce(prog, "arm64-linux"); len(vs) != 0 {
		t.Errorf("platforms.Enforce on arm64-linux: %v, want none", vs)
	}
	if got := runWasm(t, vsockRefusedSource); got != 97 {
		t.Errorf("std/net on wasm32-wasi: %d, want EAFNOSUPPORT (97)", got)
	}
}
