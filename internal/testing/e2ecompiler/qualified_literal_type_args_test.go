package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const qualifiedLiteralModule = `pub struct Dot { n: i32 }
pub struct Box[T] { v: T }
pub enum Rec[T] { Item { v: T, n: i32 }, Nil }
pub function read(r: Rec[i64]): i64 { match r { Item(v, n) => v, Nil => 0 } }
`

const qualifiedLiteralMain = `import "./shape";
struct Hold { xs: i32[] }
function main(): i32 {
  let a = shape.Box[i64] { v: 3 };
  print(f"{a.v * 3000000000}");
  let b = shape.Box[shape.Dot] { v: shape.Dot { n: 5 } };
  print(f"{b.v.n}");
  let c = shape.Box[(i64, string)] { v: (4, "t") };
  print(f"{c.v.0} {c.v.1}");
  print(f"{shape.read(shape.Rec.Item[i64] { v: 6, n: 1 }) * 3000000000}");
  print(f"{shape.read(shape.Item[i64] { n: 1, v: 7 }) * 3000000000}");
  let h = Hold { xs: [1, 2] };
  if h.xs[0] == 1 { print("one"); }
  0
}
`

// TestQualifiedLiteralTypeArgs writes type arguments on a literal whose name
// has a module, an enum, or the two.
func TestQualifiedLiteralTypeArgs(t *testing.T) {
	const want = "9000000000\n5\n4 t\n18000000000\n21000000000\none\n"
	cli := buildSelfHostCLI(t)
	dir := t.TempDir()
	src := filepath.Join(dir, "main.fern")
	for name, text := range map[string]string{"shape.fern": qualifiedLiteralModule, "main.fern": qualifiedLiteralMain} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name, cmd := range map[string]*exec.Cmd{
		"oracle":       exec.Command(e2eharness.BuildLangBinForInterp(t), "-interp", src),
		"interp":       runX86_64Bin(cli.runner, cli.bin, "-interp", src, cli.stdlib),
		"x86-64-linux": runX86_64Bin(cli.runner, cli.x86Binary(t, src)),
	} {
		if stdout, stderr, code := runInterpCLI(t, cmd, ""); code != 0 || stdout != want {
			t.Errorf("%s: exit %d; stdout %q, want %q; stderr %s", name, code, stdout, want, stderr)
		}
	}
}
