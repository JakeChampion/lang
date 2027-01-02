package e2ecompiler

import (
	"bytes"
	"debug/elf"
	"debug/macho"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func TestSelfHostDebugPreservesNativeCode(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for name, source := range map[string]string{
		"leaf-frame":             leafFrameSource(),
		"and-not":                andNotProgram,
		"scalar-record-wide":     scalarRecordWide,
		"scalar-record-phis":     scalarRecordSmallPhis,
		"scalar-record-pressure": scalarRecordPressure,
		"append-report":          selfHostAppendReportSrc,
		"abort-chain":            deepAbortSrc,
		"tail-call":              ssaTailCallProg,
		"register-pressure":      dwarfVarsSrc,
		"extra-caller-registers": extraCallerSource(9, false),
		"extra-caller-twelve":    extraCallerSource(12, false),
		"extra-caller-spills":    extraCallerSource(20, false),
		"extra-caller-rhs":       extraCallerSource(20, true),
		"extra-caller-record":    extraCallerReadSource(9, "record"),
		"extra-caller-array":     extraCallerReadSource(20, "array-variable"),
		"extra-caller-string":    extraCallerReadSource(20, "string-constant"),
		"enum-locals":            dwarfEnumsSrc,
		"partial-enum": `enum Direction { North, East, South, West }
@noinline function pick(d: Direction): i32 { match (d) { South => { return 2; }, _ => { return 3; }, } return 0; }
function main(): i32 { let d: Direction = South; return pick(d); }`,
		"aggregate-locals": dwarfStructsSrc,
		"scalar-option": `import "std/option";
import "std/process";
@noinline function maybe(x: i32): Option[i32] { if (x > 0) { return Some(x + 4); } return None; }
function main(): i32 { let v: Option[i32] = maybe(process.arguments().len()); return v.unwrap_or(17); }`,
		"scalar-record": `import "std/process";

struct Pair { first: i32, second: i32 }
function pair(x: i32): Pair { return Pair { first: x, second: x + 3 }; }
function main(): i32 {
  let value: Pair = pair(process.arguments().len());
  return value.first + value.second;
}`,
		"early-exit": earlyExitSrc,
		"index-sum":  indexSumSrc,
	} {
		for _, target := range []string{"x86-64-linux", "arm64-linux", "arm64-darwin"} {
			t.Run(name+"/"+target, func(t *testing.T) {
				src := filepath.Join(t.TempDir(), "main.fern")
				if err := os.WriteFile(src, []byte(source), 0o644); err != nil {
					t.Fatal(err)
				}
				debugKeepsCode(t, cli, src, target)
			})
		}
	}
}

// A walk of this program returns before it makes a frame, when x is y. So a
// parameter has one place before the frame and a different place after it.
const earlyExitSrc = `import "std/process";
@noinline
function fold(x: i32): i32 {
  if x > 64 { x + 32 } else { x }
}
@noinline
function walk(x: i32, y: i32): i32 {
  if x == y {
    return 1;
  }
  let r = fold(x);
  let q = fold(y);
  r * q + x - y
}
function main(): i32 {
  let n = process.arguments().len();
  return walk(n + 4, n + 4) + walk(n + 5, n + 7);
}
`

// One instruction of x86-64 computes `less`, so `sum` has no register.
const indexSumSrc = `import "std/process";
@noinline
function below(xs: i32[], x: i32, y: i32): i32 {
  let t = 0;
  while x < xs.len() && x + y > 0 {
    let sum = x + y;
    let less = sum - 1;
    t += xs[less];
    x += 1;
  }
  return t;
}
function main(): i32 {
  let n = process.arguments().len();
  return below([1, 2, 3, 4], n, n - 1);
}
`

// TestSelfHostDebugPreservesLargePrograms compares programs that have each
// shape of code that a pass or the emitter can change for a debugger.
func TestSelfHostDebugPreservesLargePrograms(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, program := range []string{"jq/jq.fern", "api.fern"} {
		for _, target := range []string{"x86-64-linux", "arm64-linux"} {
			t.Run(program+"/"+target, func(t *testing.T) {
				debugKeepsCode(t, cli, langSrcAbs(t, "examples/"+program), target)
			})
		}
	}
}

// debugKeepsCode checks that a -g image has the code of an image without it.
func debugKeepsCode(t *testing.T, cli *selfHostCLI, src, target string) {
	t.Helper()
	var text [2][]byte
	for i, debug := range []bool{false, true} {
		out := filepath.Join(t.TempDir(), "program")
		args := []string{"-target", target, "-o", out, src, cli.stdlib}
		if debug {
			args = append([]string{"-g"}, args...)
		}
		if msg, err := runX86_64Bin(cli.runner, cli.bin, args...).CombinedOutput(); err != nil {
			t.Fatalf("compile (debug=%v): %v\n%s", debug, err, msg)
		}
		if target == "arm64-darwin" {
			text[i] = machoProgramText(t, out, debug)
		} else {
			text[i] = elfProgramText(t, out, debug)
		}
	}
	plain, debug := text[0], text[1]
	if len(plain) != len(debug) {
		t.Fatalf("-g changes native instructions: plain %d bytes, debug %d bytes", len(plain), len(debug))
	}
	same := sameX86Code
	if target != "x86-64-linux" {
		same = sameArm64Code
	}
	if at := same(plain, debug); at >= 0 {
		t.Errorf("-g changes the native instructions at byte %d of %d: plain % x, debug % x", at, len(plain), plain[at:min(at+8, len(plain))], debug[at:min(at+8, len(plain))])
	}
}

// maxDataMove is more than the growth of the table of lines with -g. The data
// after the table moves by that growth, so an instruction can have a larger
// address.
const maxDataMove = 1 << 20

// sameX86Code compares two texts, in which the 32-bit offset of a datum can be
// larger in `debug`. It returns the first byte that is not the same, or -1.
func sameX86Code(plain, debug []byte) int {
	for i := 0; i < len(plain); i++ {
		if plain[i] == debug[i] {
			continue
		}
		moved := false
		for at := max(i-3, 0); at <= i && at+4 <= len(plain) && !moved; at++ {
			by := int64(int32(binary.LittleEndian.Uint32(debug[at:]))) - int64(int32(binary.LittleEndian.Uint32(plain[at:])))
			if by > 0 && by < maxDataMove && bytes.Equal(plain[at:i], debug[at:i]) {
				i, moved = at+3, true
			}
		}
		if !moved {
			return i
		}
	}
	return -1
}

// sameArm64Code compares two texts, in which the page of a datum and its offset
// in the page can be different.
func sameArm64Code(plain, debug []byte) int {
	code := func(word uint32) uint32 {
		switch {
		case word&0x9f000000 == 0x90000000: // adrp
			return word & 0x9f00001f
		case word&0xffc00000 == 0x91000000, word&0x3b000000 == 0x39000000: // add and a load or a store, with a 12-bit offset
			return word &^ 0x3ffc00
		}
		return word
	}
	for i := 0; i+4 <= len(plain); i += 4 {
		if code(binary.LittleEndian.Uint32(plain[i:])) != code(binary.LittleEndian.Uint32(debug[i:])) {
			return i
		}
	}
	return -1
}

func machoProgramText(t *testing.T, path string, debug bool) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	normalizeDebugBuildSymbols(t, raw, debug)
	f, err := macho.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	s := f.Section("__text")
	if s == nil {
		t.Fatal("missing __text")
	}
	data, err := s.Data()
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// elfProgramText reads the code of an image, which ends at the build note.
func elfProgramText(t *testing.T, path string, debug bool) []byte {
	t.Helper()
	f, err := elf.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	header, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	start := binary.LittleEndian.Uint64(header[32:40]) + uint64(binary.LittleEndian.Uint16(header[54:56]))*uint64(binary.LittleEndian.Uint16(header[56:58]))
	for _, p := range f.Progs {
		if p.Type == elf.PT_LOAD && p.Flags&elf.PF_X != 0 {
			data, err := io.ReadAll(p.Open())
			if err != nil {
				t.Fatal(err)
			}
			if start < p.Off || start-p.Off >= uint64(len(data)) {
				t.Fatal("invalid executable payload offset")
			}
			text := normalizeDebugBuildSymbols(t, data[start-p.Off:], debug)
			return text[:bytes.Index(text, []byte("FERNBUILD1 "))]
		}
	}
	t.Fatal("missing executable load")
	return nil
}

// The manifest records -g even when the instructions are unchanged.
// Validate that flag, then normalize its one byte for the code comparison.
func normalizeDebugBuildSymbols(t *testing.T, data []byte, debug bool) []byte {
	t.Helper()
	note := regexp.MustCompile(`FERNBUILD1 [^\n]* symbols=([01]) `)
	matches := note.FindAllSubmatchIndex(data, -1)
	if len(matches) != 1 {
		t.Fatalf("build note count = %d, want 1", len(matches))
	}
	at := matches[0][2]
	want := byte('0')
	if debug {
		want = '1'
	}
	if data[at] != want {
		t.Fatalf("build note symbols = %c, want %c", data[at], want)
	}
	code := bytes.Clone(data)
	code[at] = '0'
	return code
}
