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
