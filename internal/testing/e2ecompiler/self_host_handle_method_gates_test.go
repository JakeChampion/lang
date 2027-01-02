package e2ecompiler

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/pkg/modload"
	"github.com/jakechampion/lang/internal/testing/e2eharness"
	"github.com/jakechampion/lang/internal/tools/gates"
)

// A method of a builtin handle as a diagnostic names it, and a call of it.
type handleMethod struct{ label, call string }

// handleMethods reads each method of Dir, Reader and Writer from the signature
// table of the compiler, so a new method is in the test.
func handleMethods(t *testing.T) []handleMethod {
	t.Helper()
	table, err := os.ReadFile("../../../compiler/builtinsigs.fern")
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]string{"i32": "1", "i64": "1i64", "string": `"x"`, "bool": "true", "[u8]": `"x".as_bytes()`, "i64[]": "[1i64]", "Writer": "writer([])"}
	var out []handleMethod
	for _, row := range regexp.MustCompile(`name: "__method_(Dir|Reader|Writer)_(\w+)", params: \[(.*?)\], result`).FindAllStringSubmatch(string(table), -1) {
		var args []string
		for _, param := range strings.Split(row[3], ", ")[1:] {
			value, ok := values[strings.Trim(param, `"`)]
			if !ok {
				t.Fatalf("%s.%s: no argument for a parameter of type %s", row[1], row[2], param)
			}
			args = append(args, value)
		}
		call := fmt.Sprintf("%s([]).%s(%s)", strings.ToLower(row[1]), row[2], strings.Join(args, ", "))
		if strings.HasSuffix(row[2], "_unchecked") {
			call = "unsafe { " + call + " }"
		}
		label := row[1] + "." + strings.TrimSuffix(row[2], "_unchecked")
		out = append(out, handleMethod{label, call})
	}
	if len(out) < 50 {
		t.Fatalf("the signature table gave %d methods", len(out))
	}
	return out
}

// handleProgram calls each method from the entry of the target. An empty array
// gives the handles, because some targets have no function that makes one.
func handleProgram(methods []handleMethod, target string) string {
	var b strings.Builder
	if target == "wasm32-wasi-http" {
		b.WriteString("import \"std/http\";\nimport \"std/platform\";\n")
	}
	for _, handle := range []string{"Dir", "Reader", "Writer"} {
		fmt.Fprintf(&b, "@noinline function %s(xs: %s[]): %s {\n  xs[0]\n}\n\n", strings.ToLower(handle), handle, handle)
	}
	b.WriteString("function calls(): () {\n")
	for _, m := range methods {
		fmt.Fprintf(&b, "  let _ = %s;\n", m.call)
	}
	b.WriteString("}\n\n")
	if target == "wasm32-wasi-http" {
		b.WriteString("function handle(req: HttpRequest, plat: platform.Platform): HttpResponse {\n  calls();\n  http.text(200, \"\")\n}\n")
	} else {
		b.WriteString("function main(): i32 {\n  calls();\n  0\n}\n")
	}
	return b.String()
}

// A target refuses each method of a builtin handle that it cannot supply. It
// compiles each of the others.
func TestSelfHostHandleMethodGates(t *testing.T) {
	h := selfHostCLIForHost(t)
	methods := handleMethods(t)
	required := regexp.MustCompile("required by `((?:Dir|Reader|Writer)\\.\\w+)`")
	refusals := func(out string) []string {
		var names []string
		for _, m := range required.FindAllStringSubmatch(out, -1) {
			names = append(names, m[1])
		}
		slices.Sort(names)
		return slices.Compact(names)
	}
	terminal := []string{"Reader.set_extproc", "Reader.set_window_size", "Reader.termios_get", "Reader.termios_set", "Reader.window_size"}
	wasm := func(m string) bool { return strings.HasPrefix(m, "Dir.") || slices.Contains(terminal, m) }
	hostless := func(m string) bool { return !strings.HasSuffix(m, ".isatty") }
	none := func(string) bool { return false }
	for _, tc := range []struct {
		target  string
		flags   []string
		refused func(string) bool
	}{
		{"x86-64-linux", nil, none},
		{"arm64-linux", nil, none},
		{"arm64-darwin", nil, none},
		{"x86-64-android", nil, none},
		{"arm64-android", nil, none},
		{"wasm32-wasi", nil, wasm},
		{"wasm32-wasi-http", nil, wasm},
		{"x86-64-freestanding", []string{"-emit", "asm"}, hostless},
		{"arm64-freestanding", []string{"-emit", "asm"}, hostless},
		{"x86-64-kernel", []string{"-emit", "asm", "-ram", "0x100000,0x10000000"}, hostless},
		{"arm64-kernel", []string{"-emit", "asm", "-ram", "0x40000000,0x10000000"}, hostless},
	} {
		t.Run(tc.target, func(t *testing.T) {
			dir := t.TempDir()
			compile := func(name, src string) (string, error) {
				path := filepath.Join(dir, name)
				if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
					t.Fatal(err)
				}
				out, err := exec.Command(h.cli, append(append([]string{"-target", tc.target}, tc.flags...), "-o", path+".out", path, h.stdlib)...).CombinedOutput()
				return string(out), err
			}
			var want []string
			var legal []handleMethod
			for _, m := range methods {
				if tc.refused(m.label) {
					want = append(want, m.label)
				} else {
					legal = append(legal, m)
				}
			}
			slices.Sort(want)
			want = slices.Compact(want)
			all := handleProgram(methods, tc.target)
			out, err := compile("all.fern", all)
			if got := refusals(out); !slices.Equal(got, want) || (err != nil) != (len(want) > 0) {
				t.Errorf("the compiler refuses %v, want %v (%v)\n%s", got, want, err, out)
			}
			if out, err := compile("legal.fern", handleProgram(legal, tc.target)); err != nil {
				t.Errorf("the methods that the target has do not compile: %v\n%s", err, out)
			}
			prog, _, err := modload.LoadSource(all)
			if err != nil {
				t.Fatal(err)
			}
			_, err = gates.Check("-", prog, tc.target, nil)
			if got := refusals(fmt.Sprint(err)); !slices.Equal(got, want) {
				t.Errorf("the oracle refuses %v, want %v\n%v", got, want, err)
			}
		})
	}
}

// runCoreModule compiles src to a WebAssembly core module and runs it. It gives
// the exit status of the program.
func runCoreModule(t *testing.T, h ssaBackendHost, src string) int {
	t.Helper()
	dir := t.TempDir()
	path, out := filepath.Join(dir, "main.fern"), filepath.Join(dir, "main.wasm")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if msg, err := exec.Command(h.cli, "-target", "wasm32-wasi", "-emit", "core-module", "-o", out, path, h.stdlib).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, msg)
	}
	prog, _, err := modload.LoadSource(src)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := gates.Check("-", prog, "wasm32-wasi", nil); err != nil {
		t.Errorf("the oracle refuses the program: %v", err)
	}
	run := exec.Command(e2eharness.Wasmtime(t), "run", out)
	msg, err := run.CombinedOutput()
	if run.ProcessState == nil {
		t.Fatalf("%v\n%s", err, msg)
	}
	return run.ProcessState.ExitCode()
}

// A method of the program is not a method of a handle, also when it has the name
// of one.
func TestSelfHostHandleMethodGateReadsTheReceiver(t *testing.T) {
	status := runCoreModule(t, selfHostCLIForHost(t), `struct Pane { rows: i32 }

function (p: Pane) window_size(): i32 {
  p.rows
}

function (p: Pane) stat(): i32 {
  p.rows + 1
}

function main(): i32 {
  let p = Pane { rows: 21 };
  p.window_size() + p.stat()
}
`)
	if status != 43 {
		t.Errorf("the program gave the status %d, want 43", status)
	}
}

// A call in an arm that the target does not take is not a call of the program,
// also when the `if` gives a value.
func TestSelfHostGateSkipsTheUntakenArmOfAValue(t *testing.T) {
	status := runCoreModule(t, selfHostCLIForHost(t), `import "std/io";

function kept(r: Reader): bool {
  if target_os() == "wasi" {
    true
  } else {
    match r.window_size() {
      Ok(_) => true,
      Err(_) => false,
    }
  }
}

function bound(r: Reader): i32 {
  let n = if target_os() != "wasi" {
    let size = r.window_size();
    if let Ok(w) = size { w.rows as i32 + 1 } else { 1 }
  } else if target_os() == "linux" {
    2
  } else {
    let size = 3;
    size + 1
  };
  n
}

function early(r: Reader): i32 {
  let n = if target_os() == "wasi" { return 7; } else { r.isatty() };
  if n { 1 } else { 0 }
}

function unit(r: Reader): () {
  if target_os() != "wasi" {
    let _ = r.termios_get();
  } else {
  }
}

function main(): i32 {
  let r = io.stdin();
  unit(r);
  if kept(r) { bound(r) + early(r) + part(r) } else { 40 }
}

function part(r: Reader): i32 {
  if r.isatty() && target_os() != "wasi" { seen(r.window_size()) } else { 0 }
}

function seen(_w: Result[WinSize, IoError]): i32 {
  1
}
`)
	if status != 11 {
		t.Errorf("the program gave the status %d, want 11", status)
	}
}
