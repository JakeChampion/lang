package e2ecompiler

import (
	"bytes"
	"debug/dwarf"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

type wasmSection struct {
	id   byte
	name string
	body []byte
}

// wasmSections reads the sections of a core module. A custom section has its
// name apart from its contents.
func wasmSections(t *testing.T, module []byte) []wasmSection {
	t.Helper()
	take := func(b []byte) ([]byte, []byte) {
		size, n := binary.Uvarint(b)
		if n <= 0 || uint64(len(b)-n) < size {
			t.Fatal("a length is past the end of the module")
		}
		return b[n : n+int(size)], b[n+int(size):]
	}
	var out []wasmSection
	for rest := module[8:]; len(rest) > 0; {
		s := wasmSection{id: rest[0]}
		s.body, rest = take(rest[1:])
		if s.id == 0 {
			var name []byte
			name, s.body = take(s.body)
			s.name = string(name)
		}
		out = append(out, s)
	}
	return out
}

func wasmCoreModule(t *testing.T, cli *selfHostCLI, source string, flags ...string) []wasmSection {
	t.Helper()
	src := filepath.Join(t.TempDir(), "trap.fern")
	if err := os.WriteFile(src, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	module, err := os.ReadFile(cli.wasmComponentWith(t, src, append([]string{"-emit", "core-module"}, flags...)))
	if err != nil {
		t.Fatal(err)
	}
	return wasmSections(t, module)
}

func wasmDWARF(t *testing.T, sections []wasmSection) *dwarf.Data {
	t.Helper()
	body := map[string][]byte{}
	for _, s := range sections {
		if s.id == 0 {
			body[s.name] = s.body
		}
	}
	d, err := dwarf.New(body[".debug_abbrev"], nil, nil, body[".debug_info"], body[".debug_line"], nil, body[".debug_ranges"], nil)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

const wasmTrapSrc = `import "std/process";

@noinline
function pick(xs: i32[], k: i32): i32 {
  let doubled = k * 2;
  xs[doubled]
}

@noinline
function outer(xs: i32[], k: i32): i32 {
  let got = pick(xs, k + 1);
  got + 1
}

function main(): i32 {
  outer([1, 2, 3], process.arguments().len() + 4) + 1
}
`

func TestSelfHostWasmTrapNamesTheLines(t *testing.T) {
	cli := buildSelfHostCLI(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "trap.fern")
	if err := os.WriteFile(src, []byte(wasmTrapSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("wasmtime", "run", cli.wasmComponentWith(t, src, []string{"-g"}))
	cmd.Env = append(os.Environ(), "WASMTIME_BACKTRACE_DETAILS=1")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatal("the program does not trap")
	}
	at := regexp.QuoteMeta(src)
	want := regexp.MustCompile(`(?s)- pick\s+at ` + at + `:6:\d+.*- outer\s+at ` + at + `:11:\d+.*- main\s+at ` + at + `:16:\d+`)
	if !want.Match(out) {
		t.Errorf("the backtrace does not match %s:\n%s", want, out)
	}
}

func TestSelfHostWasmDebugPreservesCode(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for name, source := range map[string]string{
		"trap":    wasmTrapSrc,
		"inline":  inlineFramesSrc,
		"records": dwarfStructsSrc,
		"enums":   dwarfEnumsSrc,
		"vars":    dwarfVarsSrc,
	} {
		t.Run(name, func(t *testing.T) {
			plain := wasmCoreModule(t, cli, source)
			debug := wasmCoreModule(t, cli, source, "-g")
			for _, s := range plain {
				if s.id == 0 && s.name != "fern.build" {
					t.Errorf("a build without -g has the section %s", s.name)
				}
			}
			code := func(sections []wasmSection) []wasmSection {
				return slices.DeleteFunc(slices.Clone(sections), func(s wasmSection) bool { return s.id == 0 })
			}
			if !slices.EqualFunc(code(plain), code(debug), func(a, b wasmSection) bool { return a.id == b.id && bytes.Equal(a.body, b.body) }) {
				t.Error("-g changes the module")
			}
		})
	}
}

func TestSelfHostWasmDWARF(t *testing.T) {
	cli := buildSelfHostCLI(t)
	sections := wasmCoreModule(t, cli, inlineFramesSrc, "-g")
	d := wasmDWARF(t, sections)
	var calls []string
	for _, call := range inlinedCalls(t, d) {
		if strings.HasPrefix(call, "hot > ") {
			calls = append(calls, call)
		}
	}
	if want := []string{"hot > step:14", "hot > step:14 > mix:7", "hot > step:14 > mix:8"}; !slices.Equal(calls, want) {
		t.Errorf("inlined calls of hot: %q, want %q", calls, want)
	}

	r := d.Reader()
	unit, err := r.Next()
	if err != nil {
		t.Fatal(err)
	}
	if got := r.AddressSize(); got != 4 {
		t.Errorf("an address has %d bytes, want 4", got)
	}
	lines, err := d.LineReader(unit)
	if err != nil {
		t.Fatal(err)
	}
	for {
		e, err := r.Next()
		if err != nil {
			t.Fatal(err)
		}
		if e == nil {
			break
		}
		if e.Tag != dwarf.TagSubprogram || e.Val(dwarf.AttrLowpc) == nil {
			continue
		}
		name := e.Val(dwarf.AttrName).(string)
		want, known := map[string]int{"hot": 10, "main": 19, "__fern_lang_run": 0}[name]
		if !known {
			continue
		}
		var row dwarf.LineEntry
		if err := lines.SeekPC(e.Val(dwarf.AttrLowpc).(uint64), &row); err != nil {
			t.Errorf("%s: %v", name, err)
		} else if row.Line != want {
			t.Errorf("%s starts at line %d, want %d", name, row.Line, want)
		}
	}
}
