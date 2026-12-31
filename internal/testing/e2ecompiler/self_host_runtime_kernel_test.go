package e2ecompiler

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSelfHostRuntimeKernels(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := writeSelfHostAsmProject(t)
	const driver = `import "./asmcore";
function main(): i32 {
  for k in [asmcore.X86LinuxKernel, asmcore.Arm64LinuxKernel, asmcore.Arm64DarwinKernel] {
    print(asmcore.sysno(k, "read") + " " + asmcore.oflag(k, "wr_creat_trunc"));
  }
  return 0;
}`
	if err := os.WriteFile(filepath.Join(dir, "runtime_kernel.fern"), []byte(driver), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := buildSelfHostBin(t, gcc, dir, "runtime_kernel.fern", "runtime_kernel")
	out, err := runX86_64Bin(runner, bin).Output()
	if err != nil {
		t.Fatal(err)
	}
	if want := "0 577\n63 577\n3 1537\n"; string(out) != want {
		t.Errorf("got %q, want %q", out, want)
	}
}
