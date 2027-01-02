package e2eharness

import (
	"fmt"
	"os/exec"
	"runtime"
	"testing"

	"github.com/jakechampion/lang/internal/envflag"
)

// GDB is the path of gdb and the Linux target whose programs it runs on this
// host.
func GDB(t testing.TB) (path, target string) {
	t.Helper()
	hosts := map[string]string{"amd64": "x86-64-linux", "arm64": "arm64-linux"}
	if runtime.GOOS != "linux" || hosts[runtime.GOARCH] == "" {
		t.Skip("gdb runs a Linux program on x86-64 and ARM64 Linux alone")
	}
	return debugger(t, "gdb"), hosts[runtime.GOARCH]
}

// LLDB is the path of lldb, which runs the arm64-darwin programs.
func LLDB(t testing.TB) string {
	t.Helper()
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("lldb runs an arm64-darwin image only on Apple Silicon")
	}
	return debugger(t, "lldb")
}

// LLVMDwarfdump is the path of llvm-dwarfdump. A Linux distribution can install
// it only with a version suffix, and Xcode names it dwarfdump.
func LLVMDwarfdump(t testing.TB) string {
	t.Helper()
	names := []string{"llvm-dwarfdump"}
	for v := 22; v >= 14; v-- {
		names = append(names, fmt.Sprintf("llvm-dwarfdump-%d", v))
	}
	if runtime.GOOS == "darwin" {
		names = append(names, "dwarfdump")
	}
	return debugger(t, names...)
}

func debugger(t testing.TB, names ...string) string {
	t.Helper()
	for _, name := range names {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	if envflag.On("FERN_REQUIRE_DEBUGGERS") {
		t.Fatalf("%s not on PATH and FERN_REQUIRE_DEBUGGERS=1: this lane installs it, so a skip here covers nothing", names[0])
	}
	t.Skipf("%s not on PATH", names[0])
	return ""
}
