package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

func TestSelfHostByteBuilderMapsPerModule(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := writeSelfHostModloadProject(t)
	driver := buildSelfHostBin(t, gcc, dir, "drivers/asm_modload_run.fern", "builder-modules")
	project := t.TempDir()
	entry := filepath.Join(project, "main.fern")
	for name, source := range map[string]string{
		"main.fern":     "import \"./builders\"; function main(): i32 { return builders.run(); }",
		"builders.fern": strings.Replace(withBareBuilder(e2eharness.ByteBuilderMapsSource(false)), "function main()", "pub function run()", 1),
	} {
		if err := os.WriteFile(filepath.Join(project, name), []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, target := range []string{"x86-64-linux", "arm64-linux"} {
		t.Run(target, func(t *testing.T) {
			linker, qemu := gcc, ""
			if target == "arm64-linux" {
				linker, qemu = arm64Tooling(t)
			}
			drive := func(args ...string) []byte {
				t.Helper()
				cmd := runX86_64Bin(runner, driver, append([]string{entry, "-target", target}, args...)...)
				out, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("driver %v: %v\n%s", args, err, out)
				}
				return out
			}
			n, err := strconv.Atoi(strings.TrimSpace(string(drive("-per-module-count"))))
			if err != nil || n != 2 {
				t.Fatalf("module count = %d: %v", n, err)
			}
			var needs []string
			for _, line := range strings.Split(string(drive("-per-module-needs")), "\n") {
				if root := strings.TrimSpace(line); root != "" {
					needs = append(needs, "-extra-need", root)
				}
			}
			var units []string
			var asm strings.Builder
			for i := range n {
				unit := drive(append([]string{"-per-module-emit", strconv.Itoa(i)}, needs...)...)
				asm.Write(unit)
				path := filepath.Join(t.TempDir(), "unit.s")
				if err := os.WriteFile(path, unit, 0o644); err != nil {
					t.Fatal(err)
				}
				units = append(units, path)
			}
			for _, operation := range []string{"mapped", "filtered", "expanded"} {
				if !strings.Contains(asm.String(), ".globl __fern_buf_push_bytes_"+operation+"\n") {
					t.Fatalf("missing runtime export: %s", operation)
				}
				if strings.Contains(asm.String(), "__fern_buf_push_bytes_"+operation+"_u8") {
					t.Fatalf("a second table helper for %s: the packed body is the only one", operation)
				}
			}
			bin := filepath.Join(t.TempDir(), "builders")
			args := append([]string{"-static", "-nostdlib", "-no-pie", "-o", bin}, units...)
			if target == "x86-64-linux" {
				probe := filepath.Join(t.TempDir(), "copy.s")
				if err := os.WriteFile(probe, []byte(memcpyExternalProbe), 0o644); err != nil {
					t.Fatal(err)
				}
				args = append(args, probe, "-e", "__memcpy_probe")
			}
			if out, err := exec.Command(linker, args...).CombinedOutput(); err != nil {
				t.Fatalf("link: %v\n%s", err, out)
			}
			cmd := runX86_64Bin(runner, bin)
			if target == "arm64-linux" {
				cmd = runArm64Bin(qemu, bin)
			}
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("run: %v\n%s", err, out)
			}
		})
	}
}

const memcpyExternalProbe = `.text
.globl __memcpy_probe
__memcpy_probe:
    leaq copy_target+1(%rip), %rdi
    leaq copy_source(%rip), %rsi
    movq $65, %rdx
    call __fern_memcpy
    leaq copy_target+1(%rip), %rdi
    leaq copy_source(%rip), %rsi
    movq $65, %rcx
    repe cmpsb
    jne copy_failed
    cmpb $0, copy_target(%rip)
    jne copy_failed
    cmpb $0, copy_target+66(%rip)
    jne copy_failed
    jmp _start
copy_failed:
    movq $1, %rdi
    movq $60, %rax
    syscall
.section .rodata
copy_source:
    .ascii "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ+-!"
.data
copy_target:
    .zero 67
`
