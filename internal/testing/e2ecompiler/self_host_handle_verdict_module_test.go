package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// The program uses `shapes.Box` as a handle only when `shapes` gives it a
// consuming method. The import of `sink`, which gives `Box` a consuming
// method from another module, must not change the verdict (#19942).
func TestSelfHostHandleVerdictIgnoresForeignConsumingMethod(t *testing.T) {
	primary := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	const shapes = "pub struct Box { fd: i32 }\n"
	const close = "pub function (own b: Box) close(): i32 { return b.fd; }\n"
	const sink = `import "./shapes";
pub trait Take { function (own self: Self) take(): i32; }
impl Take for shapes.Box { function (own self: Self) take(): i32 { return self.fd; } }
pub function drain(own b: shapes.Box): i32 { return b.take(); }
`
	const body = `function finish(own b: shapes.Box): i32 { return b.fd; }
function peek(b: shapes.Box): i32 { return b.fd; }
function keep(): i32 {
  let h = shapes.Box { fd: 1 };
  let f = () => h;
  let g: shapes.Box = f();
  let n = finish(h);
  return n + peek(g);
}
function main(): i32 { return keep(); }
`
	for _, tc := range []struct {
		name, shapes string
		reject       bool
	}{
		{"foreign-method-only", shapes, false},
		{"declaring-module-method", shapes + close, true},
	} {
		for _, imports := range []string{`import "./shapes";` + "\n", `import "./shapes";` + "\n" + `import "./sink";` + "\n"} {
			name := tc.name + "/without-sink"
			if strings.Contains(imports, "sink") {
				name = tc.name + "/with-sink"
			}
			t.Run(name, func(t *testing.T) {
				dir := t.TempDir()
				for file, src := range map[string]string{"shapes.fern": tc.shapes, "sink.fern": sink, "main.fern": imports + body} {
					if err := os.WriteFile(filepath.Join(dir, file), []byte(src), 0o644); err != nil {
						t.Fatal(err)
					}
				}
				out, err := exec.Command(primary, "-check", filepath.Join(dir, "main.fern"), stdlib).CombinedOutput()
				if (err != nil) != tc.reject {
					t.Fatalf("check returned %v, reject=%t:\n%s", err, tc.reject, out)
				}
				if tc.reject && !strings.Contains(string(out), `error[E050]: "g" borrows from "h", and is used after "h" was consumed`) {
					t.Fatalf("want E050 for g:\n%s", out)
				}
			})
		}
	}
}

// An impl that inherits a consuming trait default gives the same verdict as
// an impl that writes the method out. The module of the impl decides, not
// the module of the trait.
func TestSelfHostHandleVerdictTakesTheImplModuleOfATraitDefault(t *testing.T) {
	primary := e2eharness.SelfHostCLI(t)
	stdlib := e2eharness.SelfHostStdlibRoot(t)
	const trait = "pub trait Close { function (own self: Self) close(): i32 { return 0; } }\n"
	const main = `import "./shapes";
import "./tr";
function finish(own b: shapes.Box): i32 { return b.fd; }
function peek(b: shapes.Box): i32 { return b.fd; }
function keep(): i32 {
  let h = shapes.Box { fd: 1 };
  let f = () => h;
  let g: shapes.Box = f();
  let n = finish(h);
  return n + peek(g);
}
function main(): i32 { return keep(); }
`
	for _, tc := range []struct {
		name, shapes, tr string
		reject           bool
	}{
		{"type-module/inherited", "import \"./tr\";\npub struct Box { fd: i32 }\nimpl tr.Close for Box {}\n", trait, true},
		{"type-module/written-out", "import \"./tr\";\npub struct Box { fd: i32 }\nimpl tr.Close for Box { function (own self: Self) close(): i32 { return self.fd; } }\n", trait, true},
		{"trait-module/inherited", "pub struct Box { fd: i32 }\n", "import \"./shapes\";\n" + trait + "impl Close for shapes.Box {}\n", false},
		{"trait-module/written-out", "pub struct Box { fd: i32 }\n", "import \"./shapes\";\n" + trait + "impl Close for shapes.Box { function (own self: Self) close(): i32 { return self.fd; } }\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for file, src := range map[string]string{"shapes.fern": tc.shapes, "tr.fern": tc.tr, "main.fern": main} {
				if err := os.WriteFile(filepath.Join(dir, file), []byte(src), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			out, err := exec.Command(primary, "-check", filepath.Join(dir, "main.fern"), stdlib).CombinedOutput()
			if (err != nil) != tc.reject {
				t.Fatalf("check returned %v, reject=%t:\n%s", err, tc.reject, out)
			}
			if tc.reject && !strings.Contains(string(out), `error[E050]: "g" borrows from "h", and is used after "h" was consumed`) {
				t.Fatalf("want E050 for g:\n%s", out)
			}
		})
	}
}
