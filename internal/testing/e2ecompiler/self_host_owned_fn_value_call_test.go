package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// A call of a function value through a local name or a parameter gives an
// owned result when the type of the function value has an `own` result.
func TestSelfHostOwnedResultOfFunctionValueCalledByName(t *testing.T) {
	cli := e2eharness.SelfHostCLI(t)
	root := e2eharness.SelfHostStdlibRoot(t)
	const decls = `@must_consume
struct W { id: i32 }
function done(own w: W): i32 { return 0; }
struct Owned { f: (string) => own W }
struct Lent { f: (string) => W, k: W }
`
	const main = `
function main(): i32 { return 0; }
`
	code := regexp.MustCompile(`error\[(E\d+)\]`)
	cases := []struct{ name, body, want string }{
		{"field", `function inner(sys: Owned): W { return sys.f("a"); }
function outer(sys: Owned): own W { return inner(sys); }`, ""},
		{"local", `function inner(sys: Owned): W { let start = sys.f; return start("a"); }
function outer(sys: Owned): own W { return inner(sys); }`, ""},
		{"typed-local", `function inner(sys: Owned): W { let start: (string) => own W = sys.f; return start("a"); }
function outer(sys: Owned): own W { return inner(sys); }`, ""},
		{"result-local", `function inner(sys: Owned): W { let start = sys.f; let w = start("a"); return w; }
function outer(sys: Owned): own W { return inner(sys); }`, ""},
		{"branch", `function inner(sys: Owned): W { let start = sys.f; if (true) { return start("a"); } return start("b"); }
function outer(sys: Owned): own W { return inner(sys); }`, ""},
		{"parameter", `function inner(g: (string) => own W): W { return g("a"); }
function outer(sys: Owned): own W { return inner(sys.f); }`, ""},
		{"lent-local", `function inner(sys: Lent): W { let start = sys.f; return start("a"); }
function outer(sys: Lent): own W { return inner(sys); }`, "E051"},
		{"lent-parameter", `function inner(g: (string) => W): W { return g("a"); }
function outer(sys: Lent): own W { return inner(sys.f); }`, "E051"},
		{"lent-capture", `function inner(sys: Lent): W { let start = (q: string): W => sys.k; return start("a"); }
function outer(sys: Lent): own W { return inner(sys); }`, "E051"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := filepath.Join(t.TempDir(), "prog.fern")
			if err := os.WriteFile(p, []byte(decls+tc.body+main), 0o644); err != nil {
				t.Fatal(err)
			}
			out, _ := exec.Command(cli, "-check", p, root).CombinedOutput()
			var got []string
			for _, m := range code.FindAllStringSubmatch(string(out), -1) {
				got = append(got, m[1])
			}
			if strings.Join(got, " ") != tc.want {
				t.Errorf("got %q, want %q\n%s", strings.Join(got, " "), tc.want, out)
			}
		})
	}
}
