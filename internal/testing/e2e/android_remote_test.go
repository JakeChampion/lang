package e2e

import (
	"debug/elf"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// The client of the remote desktop is a NativeActivity library on both
// Android ABIs. It needs libandroid.so, libc.so and the libraries of the
// GPU only: its sockets, its handshake and its video decoder are Fern code.
func TestRemoteAndroidLibrary(t *testing.T) {
	for _, tc := range []struct {
		target  string
		machine elf.Machine
	}{{"arm64-android", elf.EM_AARCH64}, {"x86-64-android", elf.EM_X86_64}} {
		t.Run(tc.target, func(t *testing.T) {
			so := filepath.Join(t.TempDir(), "libremote.so")
			cmd := exec.Command(e2eharness.SelfHostCLI(t), "-target", tc.target, "-shared", "-export", "ANativeActivity_onCreate",
				"-o", so, e2eharness.RepoPath("examples/remote/android", "app.fern"), e2eharness.SelfHostStdlibRoot(t))
			cmd.Env = e2eharness.ChildEnv()
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("build app.fern: %v\n%s", err, out)
			}
			raw, err := os.ReadFile(so)
			if err != nil {
				t.Fatal(err)
			}
			sharedImageCheck(t, raw, tc.machine)
			f, err := elf.Open(so)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			libs, err := f.ImportedLibraries()
			if err != nil {
				t.Fatal(err)
			}
			if strings.Join(libs, " ") != "libandroid.so libc.so libEGL.so libGLESv2.so" {
				t.Errorf("NEEDED = %v, want libandroid.so, libc.so, libEGL.so and libGLESv2.so", libs)
			}
			syms, err := f.DynamicSymbols()
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, s := range syms {
				if s.Name == "ANativeActivity_onCreate" && s.Section != elf.SHN_UNDEF {
					found = true
				}
			}
			if !found {
				t.Error("the library does not export ANativeActivity_onCreate")
			}
		})
	}
}
