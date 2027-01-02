package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const dynTypeArgumentDecls = `struct Foo { n: i32 }
trait Area { function mk(x: i32): i32; function (self: Self) ok(): i32; }
trait Num { function num(x: i32): i32; }
trait Width { const W: i32; function (self: Self) ok2(): i32; }
impl Area for Foo { function mk(x: i32): i32 { x } function (self: Self) ok(): i32 { 1 } }
impl Width for Foo { const W: i32 = 4; function (self: Self) ok2(): i32 { 1 } }
struct Bx[T] { v: T }
enum En[T] { Is(T), No }
impl[T: Area] Num for Bx[T] { function num(x: i32): i32 { x + 30 } }
impl[T: Area] Area for Bx[T] { function mk(x: i32): i32 { T.mk(x) + 1 } function (self: Self) ok(): i32 { self.v.ok() } }
impl[T: Area] Area for En[T] { function mk(x: i32): i32 { T.mk(x) + 2 } function (self: Self) ok(): i32 { match self { Is(v) => v.ok() + 10, No => 0 } } }
impl[T: Area] Area for T[] { function mk(x: i32): i32 { T.mk(x) + 5 } function (self: Self) ok(): i32 { self.len() + 20 } }
function area(): dyn Area { Foo { n: 9 } }
function width(): dyn Width { Foo { n: 9 } }
function call[T: Area](t: T): i32 { T.mk(4) }
function read[T: Area](t: T): i32 { t.ok() }
function num[T: Num](t: T): i32 { T.num(4) }
function wide[T: Width](t: T): i32 { T.W }
function mk[T](t: T): T { t }
`

// TestDynTypeArgumentCheck calls an associated function of a type parameter
// whose argument is a dyn type. A dyn value has no associated functions.
func TestDynTypeArgumentCheck(t *testing.T) {
	const noFuncs = "error[E021]: the type argument `dyn Area` has no associated functions"
	cli := buildSelfHostCLI(t)
	oracle := e2eharness.BuildLangBinForInterp(t)
	for _, tc := range []struct{ value, want string }{
		{`call(area())`, noFuncs},
		{`call(Bx { v: area() })`, noFuncs},
		{`call(Bx { v: Bx { v: area() } })`, noFuncs},
		{`call(Is(area()))`, noFuncs},
		{`call([area()])`, noFuncs},
		{`wide(width())`, `error[E043]: dyn Width has no associated constant "W"`},
		{`read(Bx { v: width() })`, "error[E021]: type argument T = Bx[dyn Width] does not implement trait Area required by read"},
	} {
		t.Run(tc.value, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "main.fern")
			program := dynTypeArgumentDecls + "function main(): i32 { " + tc.value + " }\n"
			if err := os.WriteFile(src, []byte(program), 0o644); err != nil {
				t.Fatal(err)
			}
			for name, cmd := range map[string]*exec.Cmd{
				"oracle":    exec.Command(oracle, "-check", src),
				"self-host": runX86_64Bin(cli.runner, cli.bin, "-check", src, cli.stdlib),
			} {
				_, stderr, code := runInterpCLI(t, cmd, "")
				if code == 0 || !strings.Contains(stderr, tc.want) {
					t.Errorf("%s: exit %d, want the error %q; stderr:\n%s", name, code, tc.want, stderr)
				}
			}
		})
	}
}

// TestDynTypeArgumentRun gives a dyn type to a bounded type parameter where
// the program calls only methods, or associated functions that do not use it.
func TestDynTypeArgumentRun(t *testing.T) {
	const main = `function main(): i32 {
  print(f"{read(area())} {read(Bx { v: area() })} {read(Bx { v: Bx { v: area() } })}");
  print(f"{read(Is(area()))} {read([area()])} {num(Bx { v: area() })}");
  let e: dyn Area = Bx { v: area() };
  print(f"{e.ok()}");
  let f = Foo { n: 1 };
  print(f"{call(Bx { v: f })} {call(Bx { v: Is(f) })} {call([Is(f)])} {mk(3)} {mk("a")} {wide(f)}");
  0
}
`
	checkConstructorTypeArgsRun(t, dynTypeArgumentDecls+main, "1 1 1\n11 21 34\n1\n5 7 11 3 a 4\n")
}
