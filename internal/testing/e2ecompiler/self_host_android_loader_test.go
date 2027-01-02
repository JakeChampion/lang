//go:build linux

package e2ecompiler

import (
	"debug/elf"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const androidLoaderSrc = `import "std/process";
import "std/string";

function main(): i32 {
  print(process.arguments()[1] + "|" + process.arguments()[2]);
  let found = 0;
  for e in process.environment() {
    if e == "FERN_LOADER_TEST=1" {
      found += 1;
    }
  }
  let words: string[] = [];
  for i in 0..3 {
    words = words.append(f"w{i}");
  }
  print(f"{process.arguments().len()} {found} {words.join(",")}");
  return 0;
}
`

// An app can start an executable that it wrote only as
// `/system/bin/linker64 PROGRAM ARGS`. The test requires the headers and the
// tables that this loader asks for. It then enters the program as the loader
// does: AT_ENTRY is not the entry of the program, and the arguments have the
// path of the loader ahead of them.
func TestSelfHostAndroidLoader(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(src, []byte(androidLoaderSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-android", "arm64-android"} {
		for _, flag := range []string{"-O", "-g", "-sections", "-harden"} {
			t.Run(target+flag, func(t *testing.T) {
				bin := filepath.Join(dir, target+flag)
				cmd := exec.Command(cli, "-target", target, flag, "-o", bin, src, stdlib)
				cmd.Env = e2eharness.ChildEnv()
				if msg, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("compile: %v\n%s", err, msg)
				}
				dynamic := androidLoaderTables(t, bin)
				entered := androidLoaderEntry(t, bin, dynamic)
				const path = "/system/bin/linker64"
				var runner []string
				if target == "x86-64-android" {
					runner = e2eharness.X86_64Runner(t)
				} else if name := e2eharness.Arm64Runner(t); name != "" {
					runner = []string{name}
				}
				run := exec.Command(entered)
				run.Args = []string{path, bin, "one", "two"}
				if len(runner) > 0 {
					run = exec.Command(runner[0], append(runner[1:], "-0", path, entered, bin, "one", "two")...)
				}
				run.Env = append(os.Environ(), "FERN_LOADER_TEST=1")
				out, err := run.CombinedOutput()
				if want := "one|two\n3 1 w0,w1,w2\n"; err != nil || string(out) != want {
					t.Errorf("the program printed %q with %v, want %q", out, err, want)
				}
			})
		}
	}
}

// The rules of ElfReader::ReadDynamicSection and soinfo::prelink_image of
// bionic. It gives the dynamic segment.
func androidLoaderTables(t *testing.T, bin string) *elf.Prog {
	t.Helper()
	f, err := elf.Open(bin)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var phdr, dynamic, code *elf.Prog
	for _, p := range f.Progs {
		switch p.Type {
		case elf.PT_PHDR:
			phdr = p
		case elf.PT_DYNAMIC:
			dynamic = p
		case elf.PT_LOAD:
			if code == nil {
				code = p
			}
		case elf.PT_GNU_RELRO:
			t.Error("the loader protects the PT_GNU_RELRO range before the startup relocates it")
		}
	}
	if phdr == nil || dynamic == nil {
		t.Fatal("no PT_PHDR or no PT_DYNAMIC")
	}
	if phdr.Off != 64 || phdr.Vaddr != 64 || phdr.Filesz != uint64(len(f.Progs)*56) {
		t.Errorf("PT_PHDR is %+v", phdr.ProgHeader)
	}
	if code.Off != 0 || code.Vaddr != 0 || dynamic.Off+dynamic.Filesz > code.Filesz {
		t.Error("the first segment does not hold the headers and the tables")
	}
	section := f.SectionByType(elf.SHT_DYNAMIC)
	if section == nil {
		t.Fatal("no section of the type SHT_DYNAMIC")
	}
	if section.Offset != dynamic.Off || section.Size != dynamic.Filesz || section.Offset%8 != 0 {
		t.Errorf("the dynamic section %+v does not agree with %+v", section.SectionHeader, dynamic.ProgHeader)
	}
	if section.Name != ".dynamic" || f.Sections[section.Link].Type != elf.SHT_STRTAB || f.Sections[section.Link].Name != ".dynstr" {
		t.Errorf("the section %q has the string table %q", section.Name, f.Sections[section.Link].Name)
	}
	buckets := make([]byte, 4)
	for _, tag := range []elf.DynTag{elf.DT_HASH, elf.DT_STRTAB, elf.DT_SYMTAB, elf.DT_STRSZ, elf.DT_SYMENT} {
		v, err := f.DynValue(tag)
		if err != nil || len(v) != 1 || v[0] == 0 {
			t.Errorf("%v is %v with %v", tag, v, err)
			continue
		}
		if tag == elf.DT_HASH {
			if _, err := code.ReadAt(buckets, int64(v[0])); err != nil {
				t.Error(err)
			}
		}
	}
	if binary.LittleEndian.Uint32(buckets) == 0 {
		t.Error("the hash table has no buckets")
	}
	return dynamic
}

// A copy of the program whose entry is a jump to _start. The jump replaces
// the dynamic section, which is in the code segment.
func androidLoaderEntry(t *testing.T, bin string, dynamic *elf.Prog) string {
	t.Helper()
	image, err := os.ReadFile(bin)
	if err != nil {
		t.Fatal(err)
	}
	entry := binary.LittleEndian.Uint64(image[24:])
	at := dynamic.Off
	if elf.Machine(binary.LittleEndian.Uint16(image[18:])) == elf.EM_X86_64 {
		image[at] = 0xe9
		binary.LittleEndian.PutUint32(image[at+1:], uint32(entry-at-5))
	} else {
		binary.LittleEndian.PutUint32(image[at:], 0x14000000|uint32((entry-at)/4)&0x3ffffff)
	}
	binary.LittleEndian.PutUint64(image[24:], at)
	out := bin + "-entered"
	if err := os.WriteFile(out, image, 0o755); err != nil {
		t.Fatal(err)
	}
	return out
}
