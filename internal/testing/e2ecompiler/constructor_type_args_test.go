package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// constructorTypeArgCases are statements with the first error that the two
// checkers give, or "" when they accept the program.
var constructorTypeArgCases = []struct{ stmt, want string }{
	{`let m = map_new[i32, i32](4).insert(1, 2);`, ``},
	{`let m = map_new[i32, string](4); let k = m.insert(1, 2);`, `error[E038]: argument 2 to "insert": expected string, got i32`},
	{`let m = map_new[i32](4); let k = m.insert(1, 2);`, `error[E040]: map_new takes 2 type arguments but was given 1`},
	{`let m = map_new[i64, i64](4); let k: Map[i32, i32] = m;`, `error[E003]: variable "k": expected Map[i32, i32], got Map[i64, i64]`},
	{`let m: Map[i32, i32] = map_new[i64, i64](4);`, `error[E003]: variable "m": expected Map[i32, i32], got Map[i64, i64]`},
	{`let m = map_new[i32, i32]("a");`, `error[E038]: argument 1 to "map_new": expected i32, got string`},
	{`let m = map_new[string, i64](4).insert("a", 2).insert("b", 5000000000);`, ``},
	{`let c = cell_new[i64](4); let k: i32 = c.get();`, `error[E003]: variable "k": expected i32, got i64`},
	{`let c = cell_new[i64](4); let k: i64 = c.get();`, ``},
	{`let c = cell_new[i64, i64](4);`, `error[E040]: cell_new takes 1 type argument but was given 2`},
	{`let c = cell_new[string](4);`, `error[E038]: argument 1 to "cell_new": expected string, got i32`},
	{`let c = cell_new[Option[i64]](None); c.set(Some(4));`, ``},
	{`let c = cell_new[i32[]]([]); let n = c.get().len();`, ``},
	{`let c: Cell[i32] = cell_new[i64](4);`, `error[E003]: variable "c": expected Cell[i32], got Cell[i64]`},
	{`let c = cell_new[Cell[i32][]]([]);`, `error[E057]: Cell[Cell[i32][]] is not allowed: a cell's element must be built from scalars, strings, arrays, tuples, maps, structs and enums, and Cell[i32][] contains Cell[i32]`},
	{`let c = cell_new[Cell[i32]](cell_new(1));`, `error[E057]: Cell[Cell[i32]] is not allowed: a cell's element must be built from scalars, strings, arrays, tuples, maps, structs and enums, which Cell[i32] is not`},
	{`let c = cell_new(cell_new(1));`, `error[E057]: Cell[Cell[i32]] is not allowed: a cell's element must be built from scalars, strings, arrays, tuples, maps, structs and enums, which Cell[i32] is not`},
	{`let c = cell_new[f64](4); let d: f64 = c.get();`, ``},
}

func TestConstructorTypeArgsCheck(t *testing.T) {
	cli := buildSelfHostCLI(t)
	oracle := e2eharness.BuildLangBinForInterp(t)
	for _, tc := range constructorTypeArgCases {
		t.Run(tc.stmt, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "main.fern")
			prog := "import \"core/map\";\nfunction main(): i32 {\n  " + tc.stmt + "\n  0\n}\n"
			if err := os.WriteFile(src, []byte(prog), 0o644); err != nil {
				t.Fatal(err)
			}
			for name, cmd := range map[string]*exec.Cmd{
				"self-host": runX86_64Bin(cli.runner, cli.bin, "-check", src, cli.stdlib),
				"oracle":    exec.Command(oracle, "-check", src),
			} {
				stdout, stderr, code := runInterpCLI(t, cmd, "")
				if (code == 0) != (tc.want == "") || !strings.Contains(stdout+stderr, tc.want) {
					t.Errorf("%s: exit %d, want %q; output:\n%s%s", name, code, tc.want, stdout, stderr)
				}
			}
		})
	}
}

// The written type gives the width of each literal that the constructor and
// the methods after it take.
const constructorTypeArgsProgram = `import "core/map";
import "std/i32";
import "std/i64";
import "std/option";
struct Box[T] { m: Map[string, T] }
function make[T](x: T): Box[T] { Box { m: map_new[string, T](4).insert("x", x) } }
function main(): i32 {
  let m = map_new[string, i64](4).insert("a", 2).insert("b", 5000000000);
  print(f"{m.len()} {m.get_or("a", 0) + m.get_or("b", 0)}");
  let c = cell_new[i64](4);
  c.set(c.get() * 3000000000);
  print(f"{c.get()}");
  let f = cell_new[f64](1);
  print(f"{f.get() / 2.0}");
  let o = cell_new[Option[i64]](None);
  o.set(Some(6000000000));
  print(f"{o.get().unwrap_or(0)}");
  let xs = cell_new[i64[]]([1, 7000000000]);
  print(f"{xs.get()[0] + xs.get()[1]}");
  let b = make("v");
  print(f"{b.m.len()} {b.m.get_or("x", "")}");
  print(f"{cell_new[u8](200).get()}");
  0
}
`

const constructorTypeArgsOutput = `2 5000000002
12000000000
0.5
6000000000
7000000001
1 v
200
`

func TestConstructorTypeArgsRun(t *testing.T) {
	checkConstructorTypeArgsRun(t, constructorTypeArgsProgram, constructorTypeArgsOutput)
}

// checkConstructorTypeArgsRun runs program in both interpreters and on each
// native and WASM target, and compares what it prints with want.
func checkConstructorTypeArgsRun(t *testing.T, program, want string) {
	t.Helper()
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(program), 0o644); err != nil {
		t.Fatal(err)
	}
	check := func(name string, cmd func(t *testing.T) *exec.Cmd) {
		t.Run(name, func(t *testing.T) {
			stdout, stderr, code := runInterpCLI(t, cmd(t), "")
			if code != 0 || stdout != want {
				t.Errorf("exit %d; stdout %q, want %q; stderr %s", code, stdout, want, stderr)
			}
		})
	}
	check("oracle", func(t *testing.T) *exec.Cmd {
		return exec.Command(e2eharness.BuildLangBinForInterp(t), "-interp", src)
	})
	check("interp", func(t *testing.T) *exec.Cmd {
		return runX86_64Bin(cli.runner, cli.bin, "-interp", src, cli.stdlib)
	})
	check("x86-64-linux", func(t *testing.T) *exec.Cmd { return runX86_64Bin(cli.runner, cli.x86Binary(t, src)) })
	check("arm64-linux", func(t *testing.T) *exec.Cmd {
		_, qemu := arm64Tooling(t)
		return runArm64Bin(qemu, cli.arm64Binary(t, src))
	})
	check("wasm32-wasi", func(t *testing.T) *exec.Cmd {
		return exec.Command(e2eharness.Wasmtime(t), "run", cli.emit(t, src, "wasm32-wasi"))
	})
}
