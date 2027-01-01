package gates

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/pkg/modload"
	"github.com/jakechampion/lang/internal/syntax/ast"
	"github.com/jakechampion/lang/internal/syntax/diag"
)

func load(t *testing.T, src string) map[string]func() (string, *ast.Program) {
	return map[string]func() (string, *ast.Program){
		"relative-path": func() (string, *ast.Program) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "main.fern"), []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			t.Chdir(dir)
			prog, _, err := modload.Load("main.fern")
			if err != nil {
				t.Fatal(err)
			}
			return "main.fern", prog
		},
		"stdin": func() (string, *ast.Program) {
			prog, _, err := modload.LoadSource(src)
			if err != nil {
				t.Fatal(err)
			}
			return "-", prog
		},
	}
}

func TestCheckPlacesEntryModuleViolations(t *testing.T) {
	cases := []struct {
		name, target, src, code string
		line, col               int
	}{
		{"ambient", "", `import "std/http";
import "std/platform";
function helper(): () { eprint("hit"); }
function handle(req: HttpRequest, plat: platform.Platform): HttpResponse {
    helper();
    return http.ok("");
}
function main(): i32 { return 0; }
`, "E080", 4, 1},
		{"target", "arm64-freestanding", `function main(): i32 {
  let r: Option[string] = env("x");
  return 0;
}
`, "E066", 2, 30},
	}
	for _, c := range cases {
		for how, ld := range load(t, c.src) {
			t.Run(c.name+"/"+how, func(t *testing.T) {
				entry, prog := ld()
				_, err := Check(entry, prog, c.target, nil)
				es, ok := err.(diag.Errors)
				if !ok || len(es) != 1 {
					t.Fatalf("want one %s, got %v", c.code, err)
				}
				e := es[0]
				if cd, ok := e.(diag.Coded); !ok || cd.Code() != c.code {
					t.Fatalf("want %s, got %v", c.code, e)
				}
				if p := e.(diag.Positioned).Position(); p.Line != c.line || p.Col != c.col {
					t.Errorf("at %d:%d, want %d:%d: %v", p.Line, p.Col, c.line, c.col, e)
				}
				if msg := e.Error(); strings.Contains(msg, "module") {
					t.Errorf("message names the entry as another module: %s", msg)
				}
			})
		}
	}
}

// An ill-typed program gets its target findings too, as from the self-host.
func TestCheckReportsTargetFindingsOfAnIllTypedProgram(t *testing.T) {
	prog, _, err := modload.LoadSource("import \"std/process\";\nfunction main(): i32 {\n  let x: i32 = \"no\";\n  return process.run_text(\"/bin/true\", [], \"\").exit_code;\n}\n")
	if err != nil {
		t.Fatal(err)
	}
	_, err = Check("-", prog, "wasm32-wasi", nil)
	es, _ := err.(diag.Errors)
	var got []string
	for _, e := range es {
		if cd, ok := e.(diag.Coded); ok {
			p := e.(diag.Positioned).Position()
			got = append(got, fmt.Sprintf("%d:%d %s", p.Line, p.Col, cd.Code()))
		}
	}
	if want := "3:3 E003,4:26 E066"; strings.Join(got, ",") != want {
		t.Fatalf("got %v, want %s: %v", got, want, err)
	}
}

// A builtin that the program reaches through the standard library is reported
// at the call in the entry module.
func TestTargetFindingsAreAtTheCallInTheEntryModule(t *testing.T) {
	for name, tc := range map[string]struct{ src, want string }{
		"a call": {`import "std/process";
import "std/result";
function helper(): i32 {
  return process.fork().map_or(1, (_: process.Forked): i32 => 0);
}
function main(): i32 {
  return helper();
}
`, "4:22"},
		"a function value": {`import "std/process";
function apply(f: () => Result[process.Forked, IoError]): i32 {
  return match (f()) { Ok(_) => 0, Err(_) => 1 };
}
function main(): i32 {
  return apply(process.fork);
}
`, "5:1"},
	} {
		t.Run(name, func(t *testing.T) {
			prog, _, err := modload.LoadSource(tc.src)
			if err != nil {
				t.Fatal(err)
			}
			_, err = Check("-", prog, "wasm32-wasi", nil)
			es, _ := err.(diag.Errors)
			if len(es) != 1 {
				t.Fatalf("got %v, want one E066", err)
			}
			p := es[0].(diag.Positioned).Position()
			if got := fmt.Sprintf("%d:%d", p.Line, p.Col); got != tc.want {
				t.Errorf("position = %s, want %s: %v", got, tc.want, err)
			}
		})
	}
}

func TestCheckFoldsConstsBeforeTheTypeCheck(t *testing.T) {
	prog, _, err := modload.LoadSource("const LIMIT: i32 = 10;\nfunction main(): i32 {\n  return LIMIT;\n}\n")
	if err != nil {
		t.Fatal(err)
	}
	if ws, err := Check("-", prog, "", nil); err != nil || len(ws) != 0 {
		t.Fatalf("want a clean check, got warnings %v, error %v", ws, err)
	}
}

func TestCheckWarnsOfTodoStubs(t *testing.T) {
	prog, _, err := modload.LoadSource("function f(): i32 {\n  todo;\n}\nfunction main(): i32 {\n  return 0;\n}\n")
	if err != nil {
		t.Fatal(err)
	}
	ws, err := Check("-", prog, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(ws) != 1 {
		t.Fatalf("want one warning, got %v", ws)
	}
	if got, want := ws[0].Format("<stdin>"), "<stdin>:2:3: warning[W001]: `todo` stub remaining"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := (Warning{Code: "W002", Msg: "m"}).Format("x.fern"), "warning[W002]: m"; got != want {
		t.Errorf("a positionless warning: got %q, want %q", got, want)
	}
	if got, want := (Warning{Pos: ast.Position{Line: 4, Col: 1}, Path: "dep/lib.fern", Code: "W002", Msg: "m"}).Format("x.fern"), "dep/lib.fern:4:1: warning[W002]: m"; got != want {
		t.Errorf("a warning in another file: got %q, want %q", got, want)
	}
}

func TestCheckOfALibraryRootsOnlyTheEntryModule(t *testing.T) {
	const src = `import "std/async";
pub function f(): i32 {
  return 0;
}
`
	for how, ld := range load(t, src) {
		t.Run("unused/"+how, func(t *testing.T) {
			entry, prog := ld()
			if _, err := Check(entry, prog, "x86-64-linux", nil); err != nil {
				t.Fatalf("a library that calls no kernel function: %v", err)
			}
		})
	}
	const uses = `import "std/async";
pub function f(): async.Future[i32] {
  return async.irq(1);
}
`
	for how, ld := range load(t, uses) {
		t.Run("used/"+how, func(t *testing.T) {
			entry, prog := ld()
			_, err := Check(entry, prog, "x86-64-linux", nil)
			es, ok := err.(diag.Errors)
			if !ok || len(es) == 0 {
				t.Fatalf("want E066, got %v", err)
			}
			if cd, ok := es[0].(diag.Coded); !ok || cd.Code() != "E066" {
				t.Fatalf("want E066, got %v", es[0])
			}
		})
	}
}
