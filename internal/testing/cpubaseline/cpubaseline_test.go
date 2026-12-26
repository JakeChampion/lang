package cpubaseline

import (
	"encoding/binary"
	"errors"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/tables/arm64tbl"
	"github.com/jakechampion/lang/internal/tables/x86tbl"
)

func words(ws ...uint32) []byte {
	var b []byte
	for _, w := range ws {
		b = binary.LittleEndian.AppendUint32(b, w)
	}
	return b
}

type censusCase struct {
	name string
	code []byte
	// feature is the feature of the first instruction.
	feature string
	// reason is a part of the finding, or "" for an instruction inside the baseline.
	reason string
}

func runCases(t *testing.T, arch Arch, cases []censusCase) {
	objdump := RequireObjdump(t, arch)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, err := Census(objdump, Code{Arch: arch, Addr: 0x400000, Bytes: tc.code})
			if err != nil {
				t.Fatal(err)
			}
			if r.Insns != 1 {
				t.Fatalf("objdump read %d instructions, want 1: %+v", r.Insns, r)
			}
			if tc.feature != "" && r.Features[tc.feature] != 1 {
				t.Errorf("features %v, want one %s instruction", r.Features, tc.feature)
			}
			if tc.reason == "" {
				if r.Refused != 0 {
					t.Errorf("refused an instruction inside the baseline: %v", r.Findings)
				}
				return
			}
			if r.Refused != 1 || len(r.Findings) != 1 {
				t.Fatalf("refused %d instructions, want 1: %v", r.Refused, r.Findings)
			}
			if f := r.Findings[0]; f.Addr != 0x400000 || !strings.Contains(f.Reason, tc.reason) {
				t.Errorf("finding %v, want a reason with %q at 0x400000", f, tc.reason)
			}
		})
	}
}

func TestX86_64Census(t *testing.T) {
	const outside, unknown = "outside the x86-64 baseline", "no row of internal/tables/x86tbl"
	runCases(t, X86_64, []censusCase{
		{"mov", []byte{0x48, 0x89, 0xC8}, string(x86tbl.Base), ""},
		{"cmpl with a size suffix", []byte{0x83, 0x3F, 0x01}, string(x86tbl.Base), ""},
		{"rep stos", []byte{0xF3, 0x48, 0xAB}, string(x86tbl.Base), ""},
		{"lock cmpxchg", []byte{0xF0, 0x48, 0x0F, 0xB1, 0x0F}, string(x86tbl.Base), ""},
		{"the scalar movsd", []byte{0xF2, 0x0F, 0x10, 0x07}, string(x86tbl.SSE2), ""},
		{"the string movsl", []byte{0xA5}, string(x86tbl.Base), ""},
		{"bsr", []byte{0x48, 0x0F, 0xBD, 0xC1}, string(x86tbl.Base), ""},
		{"lzcnt", []byte{0xF3, 0x48, 0x0F, 0xBD, 0xC1}, string(x86tbl.LZCNT), ""},
		{"tzcnt", []byte{0xF3, 0x48, 0x0F, 0xBC, 0xC1}, string(x86tbl.BMI1), ""},
		{"popcnt", []byte{0xF3, 0x48, 0x0F, 0xB8, 0xC1}, string(x86tbl.POPCNT), ""},
		{"shlx", []byte{0xC4, 0xE2, 0xF1, 0xF7, 0xC3}, string(x86tbl.BMI2), ""},
		{"bzhi", []byte{0xC4, 0xE2, 0xF0, 0xF5, 0xC3}, string(x86tbl.BMI2), ""},
		{"pclmulqdq under its objdump name", []byte{0x66, 0x0F, 0x3A, 0x44, 0xC1, 0x00}, string(x86tbl.PCLMULQDQ), ""},
		{"cmpps under its objdump name", []byte{0x0F, 0xC2, 0xEB, 0x01}, string(x86tbl.SSE), ""},
		{"sha256rnds2", []byte{0x0F, 0x38, 0xCB, 0xCA}, string(x86tbl.SHA), ""},
		{"aesenc", []byte{0x66, 0x0F, 0x38, 0xDC, 0xC1}, string(x86tbl.AES), ""},
		{"vpcmpeqb on xmm", []byte{0xC5, 0xF9, 0x74, 0xC1}, string(x86tbl.AVX), ""},
		{"vpcmpeqb on ymm", []byte{0xC5, 0xFD, 0x74, 0xC1}, string(x86tbl.AVX2), ""},
		{"vpbroadcastw on xmm", []byte{0xC4, 0xE2, 0x79, 0x79, 0xC0}, string(x86tbl.AVX2), ""},
		{"vfmadd231sd", []byte{0xC4, 0xE2, 0xF1, 0xB9, 0xC2}, string(x86tbl.FMA), ""},
		{"vcvtph2ps", []byte{0xC4, 0xE2, 0x7D, 0x13, 0xC1}, string(x86tbl.F16C), ""},
		{"endbr64 is a NOP below CET", []byte{0xF3, 0x0F, 0x1E, 0xFA}, string(x86tbl.CETIBT), ""},

		{"vaddps on zmm", []byte{0x62, 0xF1, 0x7C, 0x48, 0x58, 0xC1}, string(x86tbl.AVX512), outside},
		{"vpcmpeqb into a mask register", []byte{0x62, 0xF1, 0x7D, 0x28, 0x74, 0xC9}, string(x86tbl.AVX512), outside},
		{"vpaddd on xmm17", []byte{0x62, 0xA1, 0x7D, 0x08, 0xFE, 0xC9}, string(x86tbl.AVX512), outside},
		{"rdrand", []byte{0x0F, 0xC7, 0xF0}, "", unknown},
		{"adcx", []byte{0x66, 0x0F, 0x38, 0xF6, 0xC1}, "", unknown},
		{"vpermd, which is AVX2 with no row", []byte{0xC4, 0xE2, 0x75, 0x36, 0xC2}, "", unknown},
		{"movbe", []byte{0x0F, 0x38, 0xF0, 0x07}, "", unknown},
		{"vaesenc on ymm", []byte{0xC4, 0xE2, 0x75, 0xDC, 0xC2}, "", unknown},
	})
}

func TestArm64Census(t *testing.T) {
	const outside, unknown = "outside the arm64 baseline", "no row of internal/tables/arm64tbl"
	runCases(t, Arm64, []censusCase{
		{"ret", words(0xD65F03C0), string(arm64tbl.V8_0), ""},
		{"b.ne", words(0x54000041), string(arm64tbl.V8_0), ""},
		{"the scalar add", words(0x8B020020), string(arm64tbl.V8_0), ""},
		{"the vector add", words(0x4E228420), string(arm64tbl.AdvSIMD), ""},
		{"fadd on d registers", words(0x1E622820), string(arm64tbl.FP), ""},
		{"fcvt to half precision", words(0x1E63C020), string(arm64tbl.FP), ""},
		{"fadd on h registers", words(0x1EE22820), string(arm64tbl.FP16), ""},
		{"fadd on half-precision lanes", words(0x0E421420), string(arm64tbl.FP16), ""},
		{"sdot", words(0x4E829420), string(arm64tbl.DotProd), ""},
		{"crc32x", words(0x9AC24C20), string(arm64tbl.CRC32), ""},
		{"casal", words(0xC8E0FC22), string(arm64tbl.LSE), ""},
		{"aese", words(0x4E284820), string(arm64tbl.AES), ""},
		{"sha256h", words(0x5E024020), string(arm64tbl.SHA256), ""},
		{"pmull on bytes", words(0x0E22E020), string(arm64tbl.AdvSIMD), ""},
		{"pmull on doublewords", words(0x0EE2E020), string(arm64tbl.PMULL), ""},
		{"paciasp is a NOP below PAuth", words(0xD503233F), string(arm64tbl.PAuth), ""},
		{"bti c is a NOP below BTI", words(0xD503245F), string(arm64tbl.BTI), ""},
		{"mrs of tpidr_el0", words(0xD53BD049), string(arm64tbl.V8_0), ""},
		{"a zero word", words(0), string(arm64tbl.V8_0), ""},

		{"irg", words(0x9AC11020), string(arm64tbl.MTE), outside},
		{"stg", words(0xD9201440), string(arm64tbl.MTE), outside},
		{"the SVE add", words(0x04210000), string(arm64tbl.SVE), outside},
		{"ptrue", words(0x2518E3E0), "", unknown},
		{"sha512h", words(0xCE628020), "", unknown},
		{"retaa", words(0xD65F0BFF), "", unknown},
		{"mrs of rndr", words(0xD53B2400), "", "no row for the system register rndr"},
		{"an encoding with no instruction", words(0x00FFFFFF), "", "objdump knows no instruction"},
	})
}

func TestCensusAllowsANamedFeature(t *testing.T) {
	objdump := RequireObjdump(t, Arm64)
	code := Code{Arch: Arm64, Bytes: words(0x9AC11020, 0xD65F03C0)}
	r, err := Census(objdump, code, string(arm64tbl.MTE))
	if err != nil {
		t.Fatal(err)
	}
	if r.Refused != 0 || r.Features[string(arm64tbl.MTE)] != 1 {
		t.Errorf("with FEAT_MTE2 allowed: refused %d, features %v", r.Refused, r.Features)
	}
}

func TestCensusCountsEachRefusalAndListsEachKindOnce(t *testing.T) {
	objdump := RequireObjdump(t, X86_64)
	rdrand := []byte{0x0F, 0xC7, 0xF0}
	var code []byte
	for i := 0; i < 3; i++ {
		code = append(code, rdrand...)
	}
	code = append(code, 0xC3)
	r, err := Census(objdump, Code{Arch: X86_64, Bytes: code})
	if err != nil {
		t.Fatal(err)
	}
	if r.Insns != 4 || r.Refused != 3 || len(r.Findings) != 1 {
		t.Errorf("insns %d, refused %d, findings %v; want 4, 3 and one finding", r.Insns, r.Refused, r.Findings)
	}
}

// A literal pool word is a constant, and here the constant has the encoding
// of irg. The same word with no load that reads it is an instruction.
func TestArm64LiteralPoolIsNotCode(t *testing.T) {
	objdump := RequireObjdump(t, Arm64)
	const ldrX0Plus8, ret, irg = 0x58000040, 0xD65F03C0, 0x9AC11020

	pool := Code{Arch: Arm64, Addr: 0x1000, Bytes: words(ldrX0Plus8, ret, irg, 0)}
	r, err := Census(objdump, pool)
	if err != nil {
		t.Fatal(err)
	}
	if r.Refused != 0 || r.Data != 8 || r.Insns != 2 {
		t.Errorf("pool: refused %d, data %d, insns %d; want 0, 8 and 2: %v", r.Refused, r.Data, r.Insns, r.Findings)
	}

	bare := Code{Arch: Arm64, Addr: 0x1000, Bytes: words(ret, ret, irg, 0)}
	r, err = Census(objdump, bare)
	if err != nil {
		t.Fatal(err)
	}
	if r.Refused != 1 || r.Data != 0 {
		t.Errorf("no load: refused %d, data %d; want 1 and 0", r.Refused, r.Data)
	}
}

// GNU objdump 2.42 stops on an assertion when it decodes this constant.
func TestArm64PoolConstantThatObjdumpCannotDecode(t *testing.T) {
	objdump := RequireObjdump(t, Arm64)
	const ldrW0Plus8, ret = 0x18000040, 0xD65F03C0
	r, err := Census(objdump, Code{Arch: Arm64, Addr: 0x1000, Bytes: words(ldrW0Plus8, ret, 0x9D89D89E)})
	if err != nil {
		t.Fatal(err)
	}
	if r.Refused != 0 || r.Data != 4 || r.Insns != 2 {
		t.Errorf("refused %d, data %d, insns %d; want 0, 4 and 2: %v", r.Refused, r.Data, r.Insns, r.Findings)
	}
}

// The stub of an indirect-call target in a -harden image has its signature
// word ahead of the landing pad. The word is not an instruction.
func TestSignatureWordOfAStubIsNotCode(t *testing.T) {
	t.Run("x86-64", func(t *testing.T) {
		objdump := RequireObjdump(t, X86_64)
		// ret; the word 7a 29 49 59; endbr64; jmp .; ret
		stub := []byte{0xC3, 0x7A, 0x29, 0x49, 0x59, 0xF3, 0x0F, 0x1E, 0xFA, 0xE9, 0xFB, 0xFF, 0xFF, 0xFF, 0xC3}
		r, err := Census(objdump, Code{Arch: X86_64, Addr: 0x1000, Bytes: stub})
		if err != nil {
			t.Fatal(err)
		}
		if r.Refused != 0 || r.Data != 4 || r.Insns != 4 {
			t.Errorf("refused %d, data %d, insns %d; want 0, 4 and 4: %v", r.Refused, r.Data, r.Insns, r.Findings)
		}
		// The assembler gives a near target the short jmp.
		short := []byte{0xC3, 0x2F, 0x82, 0xC7, 0xB6, 0xF3, 0x0F, 0x1E, 0xFA, 0xEB, 0xFE, 0xC3}
		r, err = Census(objdump, Code{Arch: X86_64, Addr: 0x1000, Bytes: short})
		if err != nil {
			t.Fatal(err)
		}
		if r.Refused != 0 || r.Data != 4 || r.Insns != 4 {
			t.Errorf("short jmp: refused %d, data %d, insns %d; want 0, 4 and 4: %v", r.Refused, r.Data, r.Insns, r.Findings)
		}
		// With no jmp after the endbr64, the same four bytes are code.
		entry := append([]byte{}, stub[:9]...)
		r, err = Census(objdump, Code{Arch: X86_64, Addr: 0x1000, Bytes: append(entry, 0xC3)})
		if err != nil {
			t.Fatal(err)
		}
		if r.Data != 0 || r.Refused == 0 {
			t.Errorf("no stub: data %d, refused %d; want 0 and a refusal", r.Data, r.Refused)
		}
	})
	t.Run("arm64", func(t *testing.T) {
		objdump := RequireObjdump(t, Arm64)
		const ret, irg, btiC, branch, paciasp = 0xD65F03C0, 0x9AC11020, 0xD503245F, 0x14000000, 0xD503233F
		r, err := Census(objdump, Code{Arch: Arm64, Addr: 0x1000, Bytes: words(ret, irg, btiC, branch)})
		if err != nil {
			t.Fatal(err)
		}
		if r.Refused != 0 || r.Data != 4 || r.Insns != 3 {
			t.Errorf("refused %d, data %d, insns %d; want 0, 4 and 3: %v", r.Refused, r.Data, r.Insns, r.Findings)
		}
		// The entry of an export has a landing pad and no signature word.
		r, err = Census(objdump, Code{Arch: Arm64, Addr: 0x1000, Bytes: words(ret, irg, btiC, paciasp)})
		if err != nil {
			t.Fatal(err)
		}
		if r.Data != 0 || r.Refused != 1 {
			t.Errorf("no stub: data %d, refused %d; want 0 and 1", r.Data, r.Refused)
		}
	})
}

// The first pool word has the encoding of a load of the word after the pool.
// A load inside a pool marks nothing, so that word stays an instruction.
func TestArm64LoadInsideAPoolMarksNothing(t *testing.T) {
	const ldrW0Plus8, ldrX1Plus12, ret, irg = 0x18000040, 0x58000061, 0xD65F03C0, 0x9AC11020
	c := Code{Arch: Arm64, Bytes: words(ldrW0Plus8, ret, ldrX1Plus12, ret, ret, irg, 0)}
	data := arm64Literals(c)
	if len(data) != 1 || !data[8] {
		t.Fatalf("data words %v, want only the word at 8", data)
	}
	objdump := RequireObjdump(t, Arm64)
	r, err := Census(objdump, c)
	if err != nil {
		t.Fatal(err)
	}
	if r.Refused != 1 {
		t.Errorf("refused %d, want the irg that only a pool word points at: %v", r.Refused, r.Findings)
	}
}

func TestImageCodeRefusesWhatItCannotRead(t *testing.T) {
	if _, err := ImageCode([]byte("#!/bin/sh\n")); err == nil {
		t.Error("a shell script has no code to read")
	}
	// An ELF header for x86-64 with no section header table.
	hdr := make([]byte, 64)
	copy(hdr, "\x7fELF\x02\x01\x01")
	binary.LittleEndian.PutUint16(hdr[16:], 2)
	binary.LittleEndian.PutUint16(hdr[18:], 62)
	binary.LittleEndian.PutUint32(hdr[20:], 1)
	binary.LittleEndian.PutUint16(hdr[52:], 64)
	if _, err := ImageCode(hdr); !errors.Is(err, ErrNoText) {
		t.Errorf("an ELF image with no section headers: %v, want ErrNoText", err)
	}
}

func TestParseLine(t *testing.T) {
	for _, tc := range []struct {
		arch            Arch
		line, mnem, ops string
		addr            uint64
	}{
		{X86_64, "  4001c5:\tmov    %rax,0x475f78(%rip)        # 0x1776ca8", "mov", "%rax,0x475f78(%rip)", 0x4001c5},
		{X86_64, "  400205:\tret", "ret", "", 0x400205},
		{Arm64, "  434ce0:\t.inst\t0x000186a0 ; undefined", ".inst", "0x000186a0", 0x434ce0},
		{Arm64, "  400220:\tmov\tx0, #0x1                   \t// #1", "mov", "x0, #0x1", 0x400220},
	} {
		addr, mnem, ops, ok := parseLine(tc.arch, tc.line)
		if !ok || addr != tc.addr || mnem != tc.mnem || ops != tc.ops {
			t.Errorf("parseLine(%q) = %#x %q %q %v", tc.line, addr, mnem, ops, ok)
		}
	}
	for _, line := range []string{"", "Disassembly of section .data:", "0000000000400000 <.data>:", "\t..."} {
		if _, _, _, ok := parseLine(X86_64, line); ok {
			t.Errorf("parseLine(%q) read an instruction", line)
		}
	}
}
