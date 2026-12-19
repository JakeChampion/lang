package e2eharness

import (
	"debug/elf"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
)

// tinyELF is a static executable that runs code and nothing more. With
// feature1 it has the property note of a -harden arm64 image.
func tinyELF(machine elf.Machine, code []byte, feature1 uint32) []byte {
	const base, ehSize, phSize = 0x400000, 64, 56
	le := binary.LittleEndian
	var note []byte
	phnum := 1
	if feature1 != 0 {
		phnum = 2
		note = le.AppendUint32(note, 4)  // namesz
		note = le.AppendUint32(note, 16) // descsz
		note = le.AppendUint32(note, 5)  // NT_GNU_PROPERTY_TYPE_0
		note = append(note, "GNU\x00"...)
		note = le.AppendUint32(note, Arm64Feature1And)
		note = le.AppendUint32(note, 4)
		note = le.AppendUint32(note, feature1)
		note = le.AppendUint32(note, 0)
	}
	noteOff := uint64(ehSize + phSize*phnum)
	entry := noteOff + uint64(len(note))
	total := entry + uint64(len(code))

	out := []byte{0x7F, 'E', 'L', 'F', 2, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	out = le.AppendUint16(out, uint16(elf.ET_EXEC))
	out = le.AppendUint16(out, uint16(machine))
	out = le.AppendUint32(out, 1)
	out = le.AppendUint64(out, base+entry)
	out = le.AppendUint64(out, ehSize) // e_phoff
	out = le.AppendUint64(out, 0)      // e_shoff
	out = le.AppendUint32(out, 0)      // e_flags
	out = le.AppendUint16(out, ehSize)
	out = le.AppendUint16(out, phSize)
	out = le.AppendUint16(out, uint16(phnum))
	out = le.AppendUint16(out, 64) // e_shentsize
	out = le.AppendUint16(out, 0)
	out = le.AppendUint16(out, 0)
	phdr := func(typ, flags uint32, off, size, align uint64) {
		out = le.AppendUint32(out, typ)
		out = le.AppendUint32(out, flags)
		out = le.AppendUint64(out, off)
		out = le.AppendUint64(out, base+off)
		out = le.AppendUint64(out, base+off)
		out = le.AppendUint64(out, size)
		out = le.AppendUint64(out, size)
		out = le.AppendUint64(out, align)
	}
	phdr(uint32(elf.PT_LOAD), uint32(elf.PF_R|elf.PF_X), 0, total, 0x10000)
	if feature1 != 0 {
		phdr(0x6474e553, uint32(elf.PF_R), noteOff, uint64(len(note)), 8)
	}
	return append(append(out, note...), code...)
}

// The emulator must run the CPU model at the baseline, where a program with
// an instruction above the baseline stops. Only a -harden arm64 image, which
// asks for BTI and PAC, gets the max model.
func TestEmulatedCPUIsTheBaseline(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the user-mode emulators run on a Linux host")
	}
	run := func(t *testing.T, cmd func(bin string) *exec.Cmd, image []byte) syscall.Signal {
		t.Helper()
		bin := filepath.Join(t.TempDir(), "prog")
		if err := os.WriteFile(bin, image, 0o755); err != nil {
			t.Fatal(err)
		}
		c := cmd(bin)
		out, err := c.CombinedOutput()
		if c.ProcessState == nil {
			t.Fatalf("the program did not start: %v\n%s", err, out)
		}
		status := c.ProcessState.Sys().(syscall.WaitStatus)
		if status.Signaled() {
			return status.Signal()
		}
		if status.ExitStatus() != 0 {
			t.Fatalf("exit status %d\n%s", status.ExitStatus(), out)
		}
		return 0
	}
	switch runtime.GOARCH {
	case "amd64":
		qemu := Arm64Runner(t)
		if got := os.Getenv("QEMU_CPU"); got != Arm64BaselineCPU {
			t.Fatalf("QEMU_CPU is %q, want the baseline model %q", got, Arm64BaselineCPU)
		}
		cmd := func(bin string) *exec.Cmd { return RunArm64Bin(qemu, bin) }
		// mov x0, #0; mov x8, #93; svc #0
		exit := []byte{0x00, 0x00, 0x80, 0xD2, 0xA8, 0x0B, 0x80, 0xD2, 0x01, 0x00, 0x00, 0xD4}
		// add z0.b, z0.b, z1.b, which needs SVE
		sve := append([]byte{0x20, 0x00, 0x20, 0x04}, exit...)
		if got := run(t, cmd, tinyELF(elf.EM_AARCH64, exit, 0)); got != 0 {
			t.Fatalf("a program inside the baseline stopped on %v", got)
		}
		if got := run(t, cmd, tinyELF(elf.EM_AARCH64, sve, 0)); got != syscall.SIGILL {
			t.Errorf("an SVE instruction ended with signal %v, want SIGILL: the CPU model is above the baseline", got)
		}
		if got := run(t, cmd, tinyELF(elf.EM_AARCH64, sve, 3)); got != 0 {
			t.Errorf("an image that asks for BTI and PAC stopped on %v, want the max model for it", got)
		}
	case "arm64":
		runner := X86_64Runner(t)
		if got := os.Getenv("QEMU_CPU"); got != X86_64BaselineCPU {
			t.Fatalf("QEMU_CPU is %q, want the baseline model %q", got, X86_64BaselineCPU)
		}
		cmd := func(bin string) *exec.Cmd { return RunX86_64Bin(runner, bin) }
		// mov $60, %eax; xor %edi, %edi; syscall
		exit := []byte{0xB8, 0x3C, 0x00, 0x00, 0x00, 0x31, 0xFF, 0x0F, 0x05}
		// vaesenc %ymm2, %ymm1, %ymm0, which needs VAES
		vaes := append([]byte{0xC4, 0xE2, 0x75, 0xDC, 0xC2}, exit...)
		if got := run(t, cmd, tinyELF(elf.EM_X86_64, exit, 0)); got != 0 {
			t.Fatalf("a program inside the baseline stopped on %v", got)
		}
		if got := run(t, cmd, tinyELF(elf.EM_X86_64, vaes, 0)); got != syscall.SIGILL {
			t.Errorf("a VAES instruction ended with signal %v, want SIGILL: the CPU model is above the baseline", got)
		}
	default:
		t.Skipf("no emulated ISA on %s", runtime.GOARCH)
	}
}
