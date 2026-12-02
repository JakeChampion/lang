package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A free block of a larger class serves a request of a smaller class, and the
// tail goes back as blocks of exact classes (#18421).
func TestSelfHostLargeFreelistSplitsDonor(t *testing.T) {
	const source = `function main(): i32 {
  unsafe {
    let donor = __alloc(2097152);
    __free(donor, 2097152);
    let before = __heap_bump_bytes();
    let first = __alloc(1310720);
    let second = __alloc(655360);
    let small = __alloc(131072);
    if (first != donor) { return 1; }
    if (second != donor + 1310720) { return 2; }
    if (small != donor + 1966080) { return 3; }
    if (__heap_bump_bytes() != before) { return 4; }
    __free(first, 1310720);
    __free(second, 655360);
    __free(small, 131072);
    let again = __alloc(1310720);
    if (again != donor) { return 5; }
    __free(again, 1310720);
    return 0;
  }
}`
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		for _, mode := range []string{"normal", "hardened"} {
			t.Run(target+"/"+mode, func(t *testing.T) {
				dir := t.TempDir()
				asm := filepath.Join(dir, "out.s")
				args := []string{"-target", target, "-emit", "asm", "-o", asm, src, cli.stdlib}
				if mode == "hardened" {
					args = append([]string{"-harden"}, args...)
				}
				if out, err := runX86_64Bin(cli.runner, cli.bin, args...).CombinedOutput(); err != nil {
					t.Fatalf("emit: %v\n%s", err, out)
				}
				var cmd *exec.Cmd
				if target == "x86-64-linux" {
					bin := filepath.Join(dir, "prog")
					if out, err := exec.Command(cli.gcc, "-nostdlib", "-static", "-o", bin, asm).CombinedOutput(); err != nil {
						t.Fatalf("link: %v\n%s", err, out)
					}
					cmd = runX86_64Bin(cli.runner, bin)
				} else {
					armgcc, qemu := arm64Tooling(t)
					text, err := os.ReadFile(asm)
					if err != nil {
						t.Fatal(err)
					}
					cmd = runArm64Bin(qemu, buildBinArm64(t, armgcc, dir, "prog", string(text)))
				}
				out, _ := cmd.CombinedOutput()
				if cmd.ProcessState == nil {
					t.Fatal("program did not run")
				}
				if code := cmd.ProcessState.ExitCode(); code != 0 {
					t.Fatalf("exit %d: %s", code, out)
				}
			})
		}
	}
}
