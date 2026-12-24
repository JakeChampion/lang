package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// The checker lets an assignment give the type of its variable to a generic
// call that leaves a type parameter open, also when each element of an array literal
// is a method call on such a call, and in a branch.
const openCallAssignProgram = `struct Box[M] { v: i32, m: Option[M] }

function box[M](v: i32): Box[M] {
  return Box { v: v, m: None };
}

function (b: Box[M]) twice(): Box[M] {
  return Box { ...b, v: b.v * 2 };
}

function both(n: i32): Box[string][] {
  let a: Box[string][] = [];
  a = [box(n).twice(), box(n + 1).twice()];
  return a;
}

function main(): i32 {
  let a: Box[string][] = [];
  if (a.len() == 0) {
    a = [box(1).twice(), box(2)];
  }
  let b: Box[string] = box(3);
  b = box(4).twice();
  let c = both(5);
  return a[0].v + a[1].v + b.v + c[0].v + c[1].v - 34;
}
`

func TestSelfHostOpenCallAssign(t *testing.T) {
	path := filepath.Join(t.TempDir(), "assign.fern")
	if err := os.WriteFile(path, []byte(openCallAssignProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, cmd := range []*exec.Cmd{
		exec.Command(e2eharness.BuildLangBinForInterp(t), "-check", path),
		exec.Command(e2eharness.SelfHostCLI(t), "-check", path, e2eharness.SelfHostStdlibRoot(t)),
	} {
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", cmd.Path, err, out)
		}
	}
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			stderr, code := cli.exitOf(t, openCallAssignProgram, target, "FERN_STRICT_IR=1")
			if code != 0 {
				t.Fatalf("exit = %d, want 0\n%s", code, stderr)
			}
		})
	}
}
