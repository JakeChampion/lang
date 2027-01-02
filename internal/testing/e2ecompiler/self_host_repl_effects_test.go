package e2ecompiler

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

func TestSelfHostREPL(t *testing.T) {
	in := strings.Join([]string{
		"1 + 2 * 3",
		`"hi"`,
		"let x = 5;",
		"x + 10",
		"function dbl(x: i32): i32 { return x * 2; }",
		"dbl(21)",
		`print("side")`,
		`function f(): () { print("in f"); }`,
		"f()",
		"let a: i32[] = [1, 2];",
		"a",
		"let y: i32 = ;",
		"function dbl(x: i32): i32 { return x * 3; }",
		"dbl(2)",
		"x = x + 1;",
		"x",
		"2.5",
		"0.1 + 0.2",
		"(1, 2.5)",
		"[0.5, 1.5]",
		"true",
		"struct P { x: i32, y: i32 }",
		"let p = P { x: 1, y: 2 };",
		"p",
		"p.x",
		"let o: Option[i32] = Some(3);",
		"o",
		`(1, "a")`,
		"9000000000",
		"'c'",
		"let get = (): i32 => x;",
		"get()",
		"let x = 8;",
		"get()",
		"let scoped = (): i32 => { let y = 5; if (true) { let y = 99; } return y; };",
		"scoped()",
		"",
	}, "\n")
	want := strings.Join([]string{
		"fern REPL — Ctrl+D to exit",
		"> 7",
		"> hi",
		"> > 15",
		"> > 42",
		"> side",
		"> > in f",
		"> > [1, 2]",
		"> > > 6",
		"> > 6",
		"> 2.5",
		"> 0.30000000000000004",
		"> (1, 2.5)",
		"> [0.5, 1.5]",
		"> true",
		"> > > P { x: 1, y: 2 }",
		"> 1",
		"> > Some(3)",
		"> (1, a)",
		"> 9000000000",
		"> c",
		"> > 6",
		"> > 6",
		"> > 5",
		"> ",
		"",
	}, "\n")
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-repl", e2eharness.SelfHostStdlibRoot(t))
	cmd.Stdin = strings.NewReader(in)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if got := stderr.String(); !strings.Contains(got, `<stdin>:12:14: error[P001]:`) || !strings.Contains(got, `expected an expression`) {
		t.Errorf("unexpected parse diagnostic: %q", got)
	}
	if err != nil || string(out) != want {
		t.Errorf("%v\n--- got ---\n%s\n--- want ---\n%s", err, out, want)
	}
}

func TestSelfHostREPLDiagnosticsJSON(t *testing.T) {
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-repl", "-diag-format", "json", e2eharness.SelfHostStdlibRoot(t))
	cmd.Stdin = strings.NewReader("\n  let y: i32 = ;\nbogus_name\n1+2\n")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil || string(out) != "fern REPL — Ctrl+D to exit\n> > > > 3\n> \n" {
		t.Fatalf("REPL stdout %q, err %v", out, err)
	}
	lines := strings.Split(strings.TrimSpace(stderr.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected two diagnostics, got %q", stderr.String())
	}
	var parse struct {
		File, Code string
		Line, Col  int
	}
	if err := json.Unmarshal([]byte(lines[0]), &parse); err != nil || parse.File != "<stdin>" || parse.Line != 2 || parse.Col != 16 || parse.Code != "P001" {
		t.Errorf("unexpected parse diagnostic %s (%v)", lines[0], err)
	}
	var runtime struct{ Message string }
	if err := json.Unmarshal([]byte(lines[1]), &runtime); err != nil || !strings.Contains(runtime.Message, "undefined identifier: bogus_name") {
		t.Errorf("unexpected evaluation diagnostic %s (%v)", lines[1], err)
	}
}

func TestSelfHostREPLStdlibRootWithDotDot(t *testing.T) {
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-repl", e2eharness.SelfHostStdlibRoot(t)+"/../stdlib/./")
	cmd.Stdin = strings.NewReader("2.5\n")
	out, err := cmd.CombinedOutput()
	want := "fern REPL — Ctrl+D to exit\n> 2.5\n> \n"
	if err != nil || string(out) != want {
		t.Errorf("%v\n--- got ---\n%s\n--- want ---\n%s", err, out, want)
	}
}

// effectsProcess is all of std/process that these programs use. The report has
// a row for each function, so the real module would fill it.
const effectsProcess = `pub function variable(name: string): Option[string] { return env(name); }
`

func effectsRun(t *testing.T, src string) (string, int) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "main.fern")
	if err := os.MkdirAll(filepath.Join(dir, "stdlib", "std"), 0o755); err != nil {
		t.Fatal(err)
	}
	for file, text := range map[string]string{path: src, filepath.Join(dir, "stdlib", "std", "process.fern"): effectsProcess} {
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(e2eharness.SelfHostCLI(t), "-effects", path, filepath.Join(dir, "stdlib"))
	var stdout, stderr strings.Builder
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	_ = cmd.Run()
	return stdout.String() + stderr.String(), cmd.ProcessState.ExitCode()
}

func TestSelfHostEffects(t *testing.T) {
	src := `import "std/process";

struct Logger { path: string }

function (l: Logger) log(msg: string): () {
  match (process.variable(l.path)) {
    Some(_) => {},
    None => {}
  }
}

function save(p: string): () {
  let l: Logger = Logger { path: p };
  l.log("x");
}

function wrap(n: i32): Option[i32] {
  return Some(n);
}

function shout(): () {
  print("hi");
}

function apply(f: () => ()): () {
  f();
}

pub function run(): () {
  apply(shout);
  let k: () => () = () => { save("y"); };
  k();
}

function main(): i32 {
  run();
  match (wrap(0)) {
    Some(v) => {
      return v;
    },
    None => {
      return 1;
    }
  }
}
`
	want := `== authority (caps) — what a dependency can reach ==
process__variable  env  (example: process__variable → env)
Logger.log  env  (example: Logger.log → process__variable → env)
save  env  (example: save → Logger.log → process__variable → env)
apply  env  (via a function value: env)  (example: apply → (function value) → save → Logger.log → process__variable → env)
run  env  (example: run → save → Logger.log → process__variable → env)
main  env  (example: main → run → save → Logger.log → process__variable → env)

8 functions; 6 reach an effect, of which 1 call a tagged builtin themselves and 5 only inherit
2 are ` + "`pub`" + `, of which 2 reach an effect — the size of a "require a row on public signatures" rule
1 reach an effect only through a function value
  row size 0: 2 functions
  row size 1: 6 functions

== host (platforms) — what the target must provide ==
process__variable  env  (example: process__variable → env)
Logger.log  env  (example: Logger.log → process__variable → env)
save  env  (example: save → Logger.log → process__variable → env)
shout  log  (example: shout → print)
apply  env,log  (via a function value: env,log)  (example: apply → (function value) → save → Logger.log → process__variable → env)
run  env,log  (example: run → save → Logger.log → process__variable → env)
main  env,log  (example: main → run → save → Logger.log → process__variable → env)

8 functions; 7 reach an effect, of which 2 call a tagged builtin themselves and 5 only inherit
2 are ` + "`pub`" + `, of which 2 reach an effect — the size of a "require a row on public signatures" rule
1 reach an effect only through a function value
  row size 0: 1 functions
  row size 1: 4 functions
  row size 2: 3 functions

`
	if out, code := effectsRun(t, src); code != 0 || out != want {
		t.Errorf("exit %d\n%s", code, firstDifference(out, want))
	}

	field := `struct Route { handler: () => () }

function shout(): () {
  print("hi");
}

function dispatch(r: Route): () {
  r.handler();
}

function main(): i32 {
  dispatch(Route { handler: shout });
  return 0;
}
`
	if out, _ := effectsRun(t, field); !strings.Contains(out, "dispatch  log  (via a function value: log)  (example: dispatch → (function value) → shout → print)") {
		t.Errorf("a call through a function field is not charged:\n%s", out)
	}

	sameName := `import "std/process";

struct Quiet { n: i32 }

struct Loud { path: string }

function (q: Quiet) log(msg: string): () {
}

function (l: Loud) log(msg: string): () {
  match (process.variable(l.path)) {
    Some(_) => {},
    None => {}
  }
}

function save(): () {
  let q: Quiet = Quiet { n: 1 };
  q.log("x");
}

function main(): i32 {
  save();
  return 0;
}
`
	if out, _ := effectsRun(t, sameName); !strings.Contains(out, "Loud.log  env") || strings.Contains(out, "save  env") {
		t.Errorf("a method call is charged with another type's method of the same name:\n%s", out)
	}

	methodFirst := `import "std/process";

struct Loud { path: string }

function (l: Loud) save(msg: string): () {
  match (process.variable(l.path)) {
    Some(_) => {},
    None => {}
  }
}

function save(): () {
}

function apply(f: () => ()): () {
  f();
}

function main(): i32 {
  save();
  apply(save);
  return 0;
}
`
	if out, _ := effectsRun(t, methodFirst); !strings.Contains(out, "Loud.save  env") || strings.Contains(out, "main  env") || strings.Contains(out, "apply  env") {
		t.Errorf("a call of a free function is charged with an earlier method of the same name:\n%s", out)
	}

	if out, code := effectsRun(t, "function main(): i32 { return \"s\"; }\n"); code != 1 || !strings.Contains(out, "error[E002]") {
		t.Errorf("exit %d\n%s", code, out)
	}
}

// A binding that an input declares stays in the session after a read at its
// last use in that input. A loop that replaces a session binding with an
// update of it changes the array in place.
func TestSelfHostREPLMovesKeepSession(t *testing.T) {
	run := func(in string) string {
		cmd := exec.Command(e2eharness.SelfHostCLI(t), "-repl", e2eharness.SelfHostStdlibRoot(t))
		cmd.Stdin = strings.NewReader(in)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("fern -repl: %v\n%s", err, out)
		}
		return string(out)
	}
	in := strings.Join([]string{
		"let a: i32[] = [1, 2];",
		"let b = a.append(3); let c = a.append(4);",
		"a.len()",
		"b.len() + c.len()",
		"let d: i32[] = []; for i in 0..3 { d = d.append(i); }",
		"d",
		"",
	}, "\n")
	want := "fern REPL — Ctrl+D to exit\n> > > 2\n> 6\n> > [0, 1, 2]\n> \n"
	if got := run(in); got != want {
		t.Errorf("--- got ---\n%s\n--- want ---\n%s", got, want)
	}

	fill := func(n int) time.Duration {
		start := time.Now()
		got := run(fmt.Sprintf("let xs: i32[] = [];\nfor i in 0..%d { xs = xs.append(i); }\nxs.len()\n", n))
		if !strings.Contains(got, fmt.Sprintf("> %d\n", n)) {
			t.Fatalf("fill of %d elements printed %q", n, got)
		}
		return time.Since(start)
	}
	small, large := fill(20000), fill(80000)
	if large > 8*small {
		t.Errorf("a fill of 80000 elements took %v and 20000 took %v: the writes copy the array", large, small)
	}
}
