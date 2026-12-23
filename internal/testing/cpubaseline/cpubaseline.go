// Package cpubaseline reads the instructions of a native image and reports
// each one that needs a CPU feature outside the baseline of its target. The
// tables in internal/tables give the feature of each instruction, and an
// instruction with no row is reported too, so a new instruction cannot pass
// before someone records what it needs.
package cpubaseline

import (
	"bufio"
	"bytes"
	"debug/elf"
	"debug/macho"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/envflag"
)

type Arch string

const (
	X86_64 Arch = "x86-64"
	Arm64  Arch = "arm64"
)

// Code is the instruction bytes of an image and the address of the first one.
type Code struct {
	Arch  Arch
	Addr  uint64
	Bytes []byte
}

// ErrNoText reports an ELF image that does not say where its code is.
var ErrNoText = errors.New("the image has no .text section header: build it with -sections")

// ImageCode finds the code of an ELF or Mach-O image. An ELF image names it
// with a .text section header, which the compiler writes under -sections or -g.
func ImageCode(image []byte) (Code, error) {
	if f, err := elf.NewFile(bytes.NewReader(image)); err == nil {
		arch, err := elfArch(f.Machine)
		if err != nil {
			return Code{}, err
		}
		sec := f.Section(".text")
		if sec == nil {
			return Code{}, ErrNoText
		}
		data, err := sec.Data()
		if err != nil {
			return Code{}, fmt.Errorf(".text: %w", err)
		}
		return Code{Arch: arch, Addr: sec.Addr, Bytes: data}, nil
	}
	f, err := macho.NewFile(bytes.NewReader(image))
	if err != nil {
		return Code{}, errors.New("not an ELF or Mach-O image")
	}
	if f.Cpu != macho.CpuArm64 {
		return Code{}, fmt.Errorf("Mach-O cpu %v has no baseline", f.Cpu)
	}
	sec := f.Section("__text")
	if sec == nil || sec.Seg != "__TEXT" {
		return Code{}, errors.New("the Mach-O image has no __TEXT,__text section")
	}
	data, err := sec.Data()
	if err != nil {
		return Code{}, fmt.Errorf("__text: %w", err)
	}
	return Code{Arch: Arm64, Addr: sec.Addr, Bytes: data}, nil
}

func elfArch(m elf.Machine) (Arch, error) {
	switch m {
	case elf.EM_X86_64:
		return X86_64, nil
	case elf.EM_AARCH64:
		return Arm64, nil
	}
	return "", fmt.Errorf("ELF machine %v has no baseline", m)
}

// Finding is one instruction that the census refuses.
type Finding struct {
	Addr   uint64
	Insn   string
	Reason string
}

func (f Finding) String() string {
	return fmt.Sprintf("%#x: %s: %s", f.Addr, f.Insn, f.Reason)
}

// Report is the result of a census.
type Report struct {
	// Insns is the number of instructions read.
	Insns int
	// Data is the number of bytes inside the code that hold constants.
	Data int
	// Features counts the instructions that need each feature.
	Features map[string]int
	// Findings holds the first refused instruction of each kind, and Refused
	// counts all of them.
	Findings []Finding
	Refused  int
}

// Summary lists the features in use, most used first.
func (r Report) Summary() string {
	names := make([]string, 0, len(r.Features))
	for n := range r.Features {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool {
		if r.Features[names[i]] != r.Features[names[j]] {
			return r.Features[names[i]] > r.Features[names[j]]
		}
		return names[i] < names[j]
	})
	var b strings.Builder
	fmt.Fprintf(&b, "%d instructions", r.Insns)
	for _, n := range names {
		fmt.Fprintf(&b, ", %s %d", n, r.Features[n])
	}
	return b.String()
}

// verdict is what the tables say about one instruction.
type verdict struct {
	feature string
	// allowed is true inside the baseline, and for an instruction that a
	// CPU without the feature runs as a NOP.
	allowed bool
	// reason is set when no row gives the feature.
	reason string
}

// Objdump finds a GNU objdump that reads the instructions of arch.
func Objdump(arch Arch) (string, error) {
	var names []string
	switch arch {
	case X86_64:
		if runtime.GOARCH == "amd64" && runtime.GOOS == "linux" {
			names = append(names, "objdump")
		}
		names = append(names, "x86_64-linux-gnu-objdump")
	case Arm64:
		if runtime.GOARCH == "arm64" && runtime.GOOS == "linux" {
			names = append(names, "objdump")
		}
		names = append(names, "aarch64-linux-gnu-objdump")
	}
	probe := Code{Arch: arch, Bytes: []byte{0xC3}}
	if arch == Arm64 {
		probe.Bytes = []byte{0xC0, 0x03, 0x5F, 0xD6}
	}
	for _, n := range names {
		p, err := exec.LookPath(n)
		if err != nil {
			continue
		}
		insns := 0
		if err := disassemble(p, probe, func(uint64, string, string) { insns++ }); err == nil && insns == 1 {
			return p, nil
		}
	}
	return "", fmt.Errorf("no GNU objdump for %s on PATH (tried %s)", arch, strings.Join(names, ", "))
}

// Census reads every instruction of c with objdump. extra names features
// outside the baseline that this image can use.
func Census(objdump string, c Code, extra ...string) (Report, error) {
	allow := map[string]bool{}
	for _, e := range extra {
		allow[e] = true
	}
	// objdump reads a NOP in the place of each byte that is not an
	// instruction. Version 2.42 stops on an assertion for some arm64
	// constants, and a signature word puts the x86-64 decoder out of step.
	var data map[uint64]bool
	classify := classifyX86
	c.Bytes = bytes.Clone(c.Bytes)
	if c.Arch == Arm64 {
		data = arm64Literals(c)
		classify = classifyArm64
		for addr := range data {
			binary.LittleEndian.PutUint32(c.Bytes[addr-c.Addr:], 0xD503201F)
		}
	} else {
		data = x86Signatures(c)
		for addr := range data {
			c.Bytes[addr-c.Addr] = 0x90
		}
	}
	r := Report{Features: map[string]int{}, Data: len(data)}
	if c.Arch == Arm64 {
		r.Data *= 4
	}
	seen := map[string]bool{}
	err := disassemble(objdump, c, func(addr uint64, mnem, ops string) {
		if data[addr] {
			return
		}
		r.Insns++
		v := classify(mnem, ops)
		if v.reason == "" {
			r.Features[v.feature]++
			if v.allowed || allow[v.feature] {
				return
			}
			v.reason = "it needs " + v.feature + ", which is outside the " + string(c.Arch) + " baseline"
		}
		r.Refused++
		if key := mnem + "\x00" + v.reason; !seen[key] {
			seen[key] = true
			r.Findings = append(r.Findings, Finding{Addr: addr, Insn: strings.TrimSpace(mnem + " " + ops), Reason: v.reason})
		}
	})
	return r, err
}

// Boundary gives the offset in c of the first instruction that starts at
// offset min or after it.
func Boundary(objdump string, c Code, min int) (int, error) {
	at := -1
	err := disassemble(objdump, c, func(addr uint64, _, _ string) {
		if off := int(addr - c.Addr); at < 0 && off >= min {
			at = off
		}
	})
	if err == nil && at < 0 {
		err = fmt.Errorf("no instruction starts at offset %d or after it", min)
	}
	return at, err
}

func disassemble(objdump string, c Code, each func(addr uint64, mnem, ops string)) error {
	dir, err := os.MkdirTemp("", "cpubaseline")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "code.bin")
	if err := os.WriteFile(path, c.Bytes, 0o600); err != nil {
		return err
	}
	machine := []string{"-m", "i386:x86-64", "-M", "att"}
	if c.Arch == Arm64 {
		machine = []string{"-m", "aarch64"}
	}
	args := append([]string{"-D", "-z", "-b", "binary", "--no-show-raw-insn", "--adjust-vma=" + strconv.FormatUint(c.Addr, 10)}, machine...)
	cmd := exec.Command(objdump, append(args, path)...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 1<<16), 1<<20)
	for sc.Scan() {
		addr, mnem, ops, ok := parseLine(c.Arch, sc.Text())
		if ok {
			each(addr, mnem, ops)
		}
	}
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("%s: %w: %s", objdump, err, stderr.String())
	}
	return sc.Err()
}

// parseLine reads one instruction line of objdump: the address, a colon and
// a tab, then the mnemonic and its operands.
func parseLine(arch Arch, line string) (addr uint64, mnem, ops string, ok bool) {
	head, text, found := strings.Cut(line, ":\t")
	if !found {
		return 0, "", "", false
	}
	addr, err := strconv.ParseUint(strings.TrimSpace(head), 16, 64)
	if err != nil {
		return 0, "", "", false
	}
	comments := []string{" #"}
	if arch == Arm64 {
		comments = []string{"//", " ; "}
	}
	for _, mark := range comments {
		if i := strings.Index(text, mark); i >= 0 {
			text = text[:i]
		}
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, "", "", false
	}
	mnem, ops = text, ""
	if i := strings.IndexAny(text, " \t"); i > 0 {
		mnem, ops = text[:i], strings.TrimSpace(text[i+1:])
	}
	return addr, mnem, ops, true
}

// CheckFile runs the census on the image at path. The error lists each kind
// of instruction that the census refuses.
func CheckFile(objdump, path string, extra ...string) (Report, error) {
	image, err := os.ReadFile(path)
	if err != nil {
		return Report{}, err
	}
	code, err := ImageCode(image)
	if err != nil {
		return Report{}, err
	}
	r, err := Census(objdump, code, extra...)
	if err != nil || r.Refused == 0 {
		return r, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%d of %d instructions are outside the %s baseline:", r.Refused, r.Insns, code.Arch)
	for _, f := range r.Findings {
		b.WriteString("\n  " + f.String())
	}
	return r, errors.New(b.String())
}

// RequireObjdump finds the objdump of arch for a test. Without one the test
// is skipped, or fails in a lane that installs the toolchain of arch.
func RequireObjdump(t testing.TB, arch Arch) string {
	t.Helper()
	p, err := legObjdump(t, arch)
	if err != nil {
		t.Skip(err)
	}
	return p
}

// LegObjdump finds the objdump of arch for a test that has other work to do.
// Without one it gives "" and the test runs no census, or fails in a lane
// that installs the toolchain of arch.
func LegObjdump(t testing.TB, arch Arch) string {
	t.Helper()
	p, err := legObjdump(t, arch)
	if err != nil {
		t.Logf("no census of the emitted instructions: %v", err)
	}
	return p
}

func legObjdump(t testing.TB, arch Arch) (string, error) {
	t.Helper()
	p, err := Objdump(arch)
	if err == nil {
		return p, nil
	}
	require := "FERN_REQUIRE_X86_64_TOOLING"
	if arch == Arm64 {
		require = "FERN_REQUIRE_ARM64_TOOLING"
	}
	if envflag.On(require) {
		t.Fatalf("%v and %s=1: this lane installs binutils for %s, so a skip here covers nothing", err, require, arch)
	}
	return "", err
}
