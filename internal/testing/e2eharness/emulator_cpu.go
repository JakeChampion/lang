package e2eharness

import (
	"debug/elf"
	"encoding/binary"
	"os"
	"runtime"
)

// The CPU model that each emulator runs: the nearest one to the CPU baseline
// of its ISA (docs/BACKEND-PARITY.md). A program that needs an instruction
// above the baseline stops there with an illegal instruction.
const (
	Arm64BaselineCPU = "cortex-a76"
	// The switches name the features of the model that TCG does not have.
	// Without them the emulator writes a warning for each one to stderr.
	X86_64BaselineCPU = "EPYC-v1,misalignsse=off,topoext=off,xsavec=off"
)

// The user-mode emulators read QEMU_CPU. One variable serves the two ISAs,
// because a host emulates only the ISA that it does not run natively.
func init() {
	if os.Getenv("QEMU_CPU") != "" {
		return
	}
	switch runtime.GOARCH {
	case "amd64":
		os.Setenv("QEMU_CPU", Arm64BaselineCPU)
	case "arm64":
		os.Setenv("QEMU_CPU", X86_64BaselineCPU)
	}
}

// GNUProperty gives the word of one property in the PT_GNU_PROPERTY note of
// the ELF image at path. It is 0 for an image with no such property.
func GNUProperty(path string, prType uint32) (uint32, error) {
	f, err := elf.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	for _, p := range f.Progs {
		if p.Type != elf.ProgType(0x6474e553) {
			continue
		}
		b := make([]byte, p.Filesz)
		if _, err := p.ReadAt(b, 0); err != nil {
			return 0, err
		}
		for off := 16; off+12 <= len(b); off += 8 + int((binary.LittleEndian.Uint32(b[off+4:])+7)&^7) {
			if binary.LittleEndian.Uint32(b[off:]) == prType {
				return binary.LittleEndian.Uint32(b[off+8:]), nil
			}
		}
	}
	return 0, nil
}

// Arm64Feature1And is GNU_PROPERTY_AARCH64_FEATURE_1_AND: bit 0 is BTI and
// bit 1 is PAC.
const Arm64Feature1And = 0xc0000000

// arm64CPUFlags gives the emulator flags for one image. A -harden image
// asks for BTI and PAC in its property note, and uses MTE where the kernel
// offers it. Those features are above the baseline, so only the max model
// has them.
func arm64CPUFlags(binPath string) []string {
	if word, err := GNUProperty(binPath, Arm64Feature1And); err == nil && word != 0 {
		return []string{"-cpu", "max"}
	}
	return nil
}
