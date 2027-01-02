package e2ecompiler

import (
	"bytes"
	"debug/macho"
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
	} {
		for _, target := range []string{"x86-64-linux", "arm64-linux", "arm64-darwin"} {
			t.Run(name+"/"+target, func(t *testing.T) {
				dir := t.TempDir()
				src := filepath.Join(dir, "main.fern")
				if err := os.WriteFile(src, []byte(source), 0o644); err != nil {
					t.Fatal(err)
				}
				var text [][]byte
				for _, debug := range []bool{false, true} {
					out := filepath.Join(dir, "program")
					args := []string{"-target", target, "-o", out, src, cli.stdlib}
					if target != "arm64-darwin" {
						args = append([]string{"-emit", "asm"}, args...)
					}
					if debug {
						args = append([]string{"-g"}, args...)
					}
					if msg, err := runX86_64Bin(cli.runner, cli.bin, args...).CombinedOutput(); err != nil {
						t.Fatalf("compile (debug=%v): %v\n%s", debug, err, msg)
					}
					if target == "arm64-darwin" {
						text = append(text, machoProgramText(t, out, debug))
					} else {
						text = append(text, assemblerCode(t, out, debug))
					}
				}
				if !bytes.Equal(text[0], text[1]) {
					t.Errorf("-g changes native instructions: plain %d bytes, debug %d bytes", len(text[0]), len(text[1]))
				}
			})
		}
	}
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

var (
	debugRowLine   = regexp.MustCompile(`(?m)^(?:    \.(?:loc|file) .*|\.L\S*_r\d+:)\n`)
	frameLineTable = regexp.MustCompile(`(?s)\n\.Lframe_lines:\n.*?\n    \.text\n`)
)

// assemblerCode reads the assembler text of an ELF program without its rows of
// lines. The table of lines is larger with -g, so the addresses of the data
// after it, which an image has in its instructions, are not the same.
func assemblerCode(t *testing.T, path string, debug bool) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	code := normalizeDebugBuildSymbols(t, raw, debug)
	if n := len(frameLineTable.FindAllIndex(code, -1)); n != 1 {
		t.Fatalf("%d tables of lines, want 1", n)
	}
	return debugRowLine.ReplaceAll(frameLineTable.ReplaceAll(code, nil), nil)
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
