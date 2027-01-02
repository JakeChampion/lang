package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const writtenTypeArgumentDecls = `import "std/option";
enum E[T] { A(T), B }
struct Box[T] { v: T }
struct S { n: i32 }
function idd[T](x: T): T { x }
function two[T](x: T, y: T): T { x }
function wr[T](x: T): Option[T] { Some(x) }
function (self: S) m[T](x: T): T { x }
`

// TestWrittenTypeArgumentIsFixed gives a call a type argument that names a
// generic type without its type arguments. An argument does not add them.
func TestWrittenTypeArgumentIsFixed(t *testing.T) {
	cli := buildSelfHostCLI(t)
	oracle := e2eharness.BuildLangBinForInterp(t)
	for _, tc := range []struct{ stmt, want string }{
		{`let a = idd[E](A(3));`, `error[E038]: argument 1 to "idd": expected E, got E[i32]`},
		{`let a = idd[E[]]([A(3)]);`, `error[E038]: argument 1 to "idd": expected E[], got E[i32][]`},
		{`let a = idd[(Option, i32)]((Some(3), 3));`, `error[E038]: argument 1 to "idd": expected (Option, i32), got (Option[i32], i32)`},
		{`let a = idd[Box](Box { v: 3 });`, `error[E038]: argument 1 to "idd": expected Box, got Box[i32]`},
		{`let v: E[i32] = A(3); let a = idd[E](v);`, `error[E038]: argument 1 to "idd": expected E, got E[i32]`},
		{`let a: E[i32] = idd[E](A(3));`, `error[E038]: argument 1 to "idd": expected E, got E[i32]`},
		{`let a = two[E](A(3), B);`, `error[E038]: argument 1 to "two": expected E, got E[i32]`},
		{`let a = two[E](B, A(3));`, `error[E038]: argument 2 to "two": expected E, got E[i32]`},
		{`let a = wr[Option](Some(3));`, `error[E038]: argument 1 to "wr": expected Option, got Option[i32]`},
		{`let a = S { n: 1 }.m[E](A(3));`, `error[E038]: argument 1 to "m": expected E, got E[i32]`},
		{`let a = S { n: 1 }.m[E[]]([A(3)]);`, `error[E038]: argument 1 to "m": expected E[], got E[i32][]`},
		{`let a = Some[E](A(3));`, `error[E036]: variant Some payload 0 type E[i32], expected E`},
		{`let a = Box[E] { v: A(3) };`, `error[E043]: field "v": expected E, got E[i32]`},
		{`let a = idd[E](B); let b = wr[Option](None); let c = S { n: 1 }.m[E](B);`, ``},
		{`let a: E[u8] = idd[E[u8]](A(3)); let b = S { n: 1 }.m[E[i64]](A(3));`, ``},
		{`let a = idd[Option[S]](Some(3));`, `error[E038]: argument 1 to "idd": expected Option[S], got Option[i32]`},
		{`let a = idd[Option[bool]](Some(true)); let b = S { n: 1 }.m[Option[S]](Some(S { n: 1 })); let c = idd[Option[E]](Some(B));`, ``},
		{`let a = two[Option[i64]](None, Some(3)); let b = idd[E[E[i64]]](A(B));`, ``},
	} {
		t.Run(tc.stmt, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "main.fern")
			program := writtenTypeArgumentDecls + "function main(): i32 { " + tc.stmt + " 0 }\n"
			if err := os.WriteFile(src, []byte(program), 0o644); err != nil {
				t.Fatal(err)
			}
			for name, cmd := range map[string]*exec.Cmd{
				"oracle":    exec.Command(oracle, "-check", src),
				"self-host": runX86_64Bin(cli.runner, cli.bin, "-check", src, cli.stdlib),
			} {
				_, stderr, code := runInterpCLI(t, cmd, "")
				if (code == 0) != (tc.want == "") || !strings.Contains(stderr, tc.want) {
					t.Errorf("%s: exit %d, want %q; stderr:\n%s", name, code, tc.want, stderr)
				}
			}
		})
	}
}
