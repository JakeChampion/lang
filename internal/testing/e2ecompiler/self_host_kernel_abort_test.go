package e2ecompiler

import (
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// Each board stops its VM in the exit provider, after it writes the status.
const abortArm64BoardSrc = `const UART: usize = 0x09000000;

@provide("log")
pub function uart_write(data: usize, len: i32): () {
  unsafe {
    for i in 0..len {
      __mmio_store8(UART, __load_u8(data + i as usize));
    }
  }
}

@provide("exit")
pub function power_off(code: i32): () {
  unsafe {
    __mmio_store8(UART, 48 + code / 100);
    __mmio_store8(UART, 48 + code / 10 % 10);
    __mmio_store8(UART, 48 + code % 10);
    __hvc(0x84000008i64, 0i64, 0i64, 0i64);
  }
}
`

const abortX86BoardSrc = `const COM1: i32 = 0x3f8;

@provide("log")
pub function uart_write(data: usize, len: i32): () {
  unsafe {
    for i in 0..len {
      __port_out8(COM1, __load_u8(data + i as usize));
    }
  }
}

@provide("exit")
pub function exit_qemu(code: i32): () {
  unsafe {
    __port_out8(COM1, 48 + code / 100);
    __port_out8(COM1, 48 + code / 10 % 10);
    __port_out8(COM1, 48 + code % 10);
    __port_out8(0xf4, code);
  }
}
`

// An abort in a kernel gives its message to the log provider and its status
// to the exit provider, so the machine stops and the console has the reason.
func TestSelfHostKernelAbortReportsOnQemu(t *testing.T) {
	cases := []struct{ name, body, want string }{
		{"bounds", "  let xs = [1, 2, 3];\n  let at = __boot_info() as i32 | 7;\n  print(\"before\");\n  return xs[at];\n", "before\nfern: array index out of range\n134"},
		{"heap", "  let n = 1024;\n  print(\"before\");\n  while (n > 0) {\n    n += __alloc_u8(1 << 30).len() & 1;\n  }\n  return n;\n", "before\nfern: out of memory (heap arena exhausted)\n125"},
	}
	targets := []struct {
		target, ram, qemu, board string
		args                     func(kernel string) []string
	}{
		{"arm64-kernel", "0x40200000,126M", "qemu-system-aarch64", abortArm64BoardSrc, qemuVirtArgs},
		{"x86-64-kernel", "0x200000,125M", "qemu-system-x86_64", abortX86BoardSrc, func(kernel string) []string {
			return []string{"-M", "microvm,acpi=off", "-cpu", e2eharness.X86_64BaselineCPU, "-m", "128M",
				"-nodefaults", "-no-user-config", "-nographic", "-no-reboot", "-serial", "stdio",
				"-device", "isa-debug-exit,iobase=0xf4,iosize=4", "-kernel", kernel, "-append", "fern=pvh"}
		}},
	}
	for _, tg := range targets {
		t.Run(tg.target, func(t *testing.T) {
			qemu := e2eharness.QemuSystem(t, tg.qemu)
			cli := buildSelfHostCLI(t)
			for _, c := range cases {
				t.Run(c.name, func(t *testing.T) {
					src := writeTickProgram(t, tg.board, "import \"./board\";\n\nfunction main(): i32 {\n"+c.body+"}\n")
					kernel := filepath.Join(t.TempDir(), "kernel.elf")
					if msg, err := cli.compileCmd(tg.target, kernel, src, "-ram", tg.ram).CombinedOutput(); err != nil {
						t.Fatalf("build: %v\n%s", err, msg)
					}
					// The isa-debug-exit device gives the VM a nonzero status.
					console, _ := bootQemu(t, qemu, tg.args(kernel)...)
					if got := strings.ReplaceAll(string(console), "\r", ""); !strings.Contains(got, c.want) {
						t.Errorf("console:\n%s\nwant %q", got, c.want)
					}
				})
			}
		})
	}
}

// An abort in the log provider does not call the provider again: the program
// stops at the trap.
func TestSelfHostAbortInTheLogProviderTraps(t *testing.T) {
	cli := buildSelfHostCLI(t)
	board := strings.Replace(providerBoardSrc, "    let i = 0;\n", "    let i = 0;\n    let xs = [1, 2, 3];\n    i = xs[at + 3] * 0;\n", 1)
	if board == providerBoardSrc {
		t.Fatal("the board of the provider test changed")
	}
	dir := writeProviderProgram(t, map[string]string{"board.fern": board, "lib.fern": providerLibSrc})
	for target, want := range map[string]syscall.Signal{"x86-64-freestanding": syscall.SIGILL, "arm64-freestanding": syscall.SIGTRAP} {
		t.Run(target, func(t *testing.T) {
			bin, runner := buildProviderEmbedder(t, cli, target, filepath.Join(dir, "lib.fern"))
			cmd := runner(bin)
			out, err := cmd.CombinedOutput()
			if _, ok := err.(*exec.ExitError); !ok {
				t.Fatalf("run: %v\n%s", err, out)
			}
			if got := cmd.ProcessState.Sys().(syscall.WaitStatus); !got.Signaled() || got.Signal() != want {
				t.Errorf("status %v, want the signal %v\n%s", got, want, out)
			}
		})
	}
}
