package e2e

import (
	"bytes"
	"debug/elf"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/tables/arm64tbl"
	"github.com/jakechampion/lang/internal/tables/x86tbl"
	"github.com/jakechampion/lang/internal/testing/cpubaseline"
	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// The compiler is the largest program in the tree. Its build for each native
// target must use no instruction above the CPU baseline of that target.
func TestCPUBaselineOfTheCompiler(t *testing.T) {
	requireSelfHostFixtureLeg(t)
	entry, err := filepath.Abs("../../../compiler/fern.fern")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		target string
		arch   cpubaseline.Arch
	}{
		{e2eharness.TargetX86_64Linux, cpubaseline.X86_64},
		{e2eharness.TargetArm64Linux, cpubaseline.Arm64},
		{e2eharness.TargetArm64Darwin, cpubaseline.Arm64},
	} {
		t.Run(tc.target, func(t *testing.T) {
			objdump := cpubaseline.RequireObjdump(t, tc.arch)
			image := compileForCensus(t, tc.target, entry)
			r, err := cpubaseline.CheckFile(objdump, image)
			if err != nil {
				t.Fatal(err)
			}
			if r.Insns < 1_000_000 {
				t.Fatalf("the census read %d instructions of the compiler, which has millions", r.Insns)
			}
			t.Log(r.Summary())
		})
	}
}

// The arm64-darwin corpus leg runs on macOS, which has no GNU objdump. This
// leg compiles the same cases on a Linux host and reads their instructions.
func TestFernFixturesSelfHostArm64DarwinBaseline(t *testing.T) {
	requireSelfHostFixtureLeg(t)
	objdump := cpubaseline.RequireObjdump(t, cpubaseline.Arm64)
	runSelfHostFixtureLeg(t, selfHostLeg{
		backend: "arm64_darwin",
		check: func(t *testing.T, fernBin, stdlibRoot string, f *fixtureSpec, failf failFunc) {
			binPath, ok := compileSelfHostNative(t, fernBin, e2eharness.TargetArm64Darwin, nil, nil, f, stdlibRoot, failf)
			if ok {
				checkCPUBaseline(t, objdump, binPath)
			}
		},
	})
}

const censusProgram = `function main(): i32 {
  let words = ["a", "b"];
  print(words[0] + words[1]);
  return words.len();
}
`

// A -harden program for arm64 has memory tagging instructions, which are
// above the baseline. The census must refuse them until the caller names
// the feature.
func TestCPUBaselineRefusesTheMemoryTaggingOfAHardenedProgram(t *testing.T) {
	requireSelfHostFixtureLeg(t)
	objdump := cpubaseline.RequireObjdump(t, cpubaseline.Arm64)
	image := compileForCensus(t, e2eharness.TargetArm64Linux, writeCensusProgram(t), "-harden")
	_, err := cpubaseline.CheckFile(objdump, image)
	if err == nil {
		t.Fatal("the census passed a -harden image that has memory tagging instructions")
	}
	for _, want := range []string{"irg ", "stg ", string(arm64tbl.MTE)} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal does not name %q:\n%v", want, err)
		}
	}
	if _, err := cpubaseline.CheckFile(objdump, image, string(arm64tbl.MTE)); err != nil {
		t.Fatalf("with %s named: %v", arm64tbl.MTE, err)
	}
}

// One instruction above the baseline, put in the code of a program that
// passes, must make the census refuse the image.
func TestCPUBaselineRefusesAnInstructionAboveIt(t *testing.T) {
	requireSelfHostFixtureLeg(t)
	src := writeCensusProgram(t)
	for _, tc := range []struct {
		target string
		arch   cpubaseline.Arch
		insn   []byte
		want   []string
	}{
		// vpaddd %zmm2,%zmm1,%zmm0
		{e2eharness.TargetX86_64Linux, cpubaseline.X86_64, []byte{0x62, 0xF1, 0x75, 0x48, 0xFE, 0xC2}, []string{"vpaddd", string(x86tbl.AVX512)}},
		// add z0.b, z0.b, z1.b
		{e2eharness.TargetArm64Linux, cpubaseline.Arm64, []byte{0x20, 0x00, 0x20, 0x04}, []string{"add z0.b", string(arm64tbl.SVE)}},
		{e2eharness.TargetArm64Darwin, cpubaseline.Arm64, []byte{0x20, 0x00, 0x20, 0x04}, []string{"add z0.b", string(arm64tbl.SVE)}},
	} {
		t.Run(tc.target, func(t *testing.T) {
			objdump := cpubaseline.RequireObjdump(t, tc.arch)
			path := compileForCensus(t, tc.target, src)
			if _, err := cpubaseline.CheckFile(objdump, path); err != nil {
				t.Fatalf("before the change: %v", err)
			}
			image, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			code, err := cpubaseline.ImageCode(image)
			if err != nil {
				t.Fatal(err)
			}
			at := bytes.Index(image, code.Bytes)
			if at < 0 {
				t.Fatal("the code is not one run of bytes in the image")
			}
			// The instruction can end in the middle of an x86-64 instruction of
			// the image. One-byte NOPs fill the bytes up to the next one.
			next, err := cpubaseline.Boundary(objdump, code, len(tc.insn))
			if err != nil {
				t.Fatal(err)
			}
			copy(image[at:], tc.insn)
			for k := len(tc.insn); k < next; k++ {
				image[at+k] = 0x90
			}
			if err := os.WriteFile(path, image, 0o755); err != nil {
				t.Fatal(err)
			}
			r, err := cpubaseline.CheckFile(objdump, path)
			if err == nil {
				t.Fatal("the census passed an image with an instruction above the baseline")
			}
			if r.Refused != 1 {
				t.Errorf("refused %d instructions, want 1:\n%v", r.Refused, err)
			}
			for _, want := range tc.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("the refusal does not name %q:\n%v", want, err)
				}
			}
		})
	}
}

// -sections adds a section header table and changes nothing that the kernel
// loads but the fields of the ELF header that locate the table.
func TestSectionsFlagNamesTheCodeAndKeepsTheSegments(t *testing.T) {
	requireSelfHostFixtureLeg(t)
	src := writeCensusProgram(t)
	for _, target := range []string{e2eharness.TargetX86_64Linux, "x86-64-android", e2eharness.TargetArm64Linux, "arm64-android"} {
		t.Run(target, func(t *testing.T) {
			plain, err := os.ReadFile(e2eharness.CompileSelfHostFile(t, target, src, nil))
			if err != nil {
				t.Fatal(err)
			}
			with, err := os.ReadFile(compileForCensus(t, target, src))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := cpubaseline.ImageCode(plain); err != cpubaseline.ErrNoText {
				t.Fatalf("a plain image: got %v, want ErrNoText", err)
			}
			if len(with) <= len(plain) {
				t.Fatalf("the image with the table has %d bytes, the plain one %d", len(with), len(plain))
			}
			// e_shoff at 40, then e_shentsize, e_shnum and e_shstrndx at 58.
			for i := range plain[:loadedEnd(t, plain)] {
				header := (i >= 40 && i < 48) || (i >= 58 && i < 64)
				if plain[i] != with[i] && !header {
					t.Fatalf("byte %d of the image changed from %#x to %#x", i, plain[i], with[i])
				}
			}
			code, err := cpubaseline.ImageCode(with)
			if err != nil {
				t.Fatal(err)
			}
			f, err := elf.NewFile(bytes.NewReader(with))
			if err != nil {
				t.Fatal(err)
			}
			if f.Entry < code.Addr || f.Entry >= code.Addr+uint64(len(code.Bytes)) {
				t.Errorf("the entry point %#x is outside .text [%#x, %#x)", f.Entry, code.Addr, code.Addr+uint64(len(code.Bytes)))
			}
			// The loader of Android reads these sections.
			for _, name := range []string{".dynstr", ".dynamic"} {
				if strings.HasSuffix(target, "-android") && f.Section(name) == nil {
					t.Errorf("the image has no section %s", name)
				}
			}
		})
	}
}

// loadedEnd gives the end of the last load segment in the file of image.
func loadedEnd(t *testing.T, image []byte) uint64 {
	t.Helper()
	f, err := elf.NewFile(bytes.NewReader(image))
	if err != nil {
		t.Fatal(err)
	}
	end := uint64(0)
	for _, p := range f.Progs {
		if p.Type == elf.PT_LOAD {
			end = max(end, p.Off+p.Filesz)
		}
	}
	if end == 0 {
		t.Fatal("the image has no load segment")
	}
	return end
}

func writeCensusProgram(t *testing.T) string {
	t.Helper()
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(censusProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	return src
}

// compileForCensus builds entry for target with the section header that
// names its code. A Mach-O image has that section in every build.
func compileForCensus(t *testing.T, target, entry string, flags ...string) string {
	t.Helper()
	out := filepath.Join(t.TempDir(), "prog")
	args := append([]string{"-target", target}, flags...)
	if target != e2eharness.TargetArm64Darwin {
		args = append(args, "-sections")
	}
	cmd := fixtureCompile(e2eharness.SelfHostCLI(t), append(args, "-o", out, entry, e2eharness.SelfHostStdlibRoot(t))...)
	if msg, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compile -target %s %v: %v\n%s", target, flags, err, msg)
	}
	return out
}
