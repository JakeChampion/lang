package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const enumConstructorDecls = `enum Opt[T] { Has(T), No }
enum Rec[T] { Item { v: T, n: i32 }, Nil }
enum Pair[A, B] { Both(A, B), Nope }
enum Color { Red(i32), Blue }
struct Foo { n: i32 }
struct Hold { o: Option[i64] }
function take(o: Option[i64]): i64 { match o { Some(v) => v, None => 0 } }
`

// enumConstructorTypeArgCases are statements with the first error that the two
// checkers give, or "" when they accept the program.
var enumConstructorTypeArgCases = []struct{ stmt, want string }{
	{`let a = Some[string](3);`, `error[E036]: variant Some payload 0 type i32, expected string`},
	{`let a = Opt.Has[string](3);`, `error[E036]: variant Has payload 0 type i32, expected string`},
	{`let a = Has[string](3);`, `error[E036]: variant Has payload 0 type i32, expected string`},
	{`let a = Opt.Has[i64, u8](3);`, `error[E040]: variant Has takes 1 type argument but was given 2`},
	{`let a = Some[i64, u8](3);`, `error[E040]: variant Some takes 1 type argument but was given 2`},
	{`let a = Ok[i32](3);`, `error[E040]: variant Ok takes 2 type arguments but was given 1`},
	{`let a = Color.Red[i32](3);`, `error[E040]: variant Red takes 0 type arguments but was given 1`},
	{`let a = Ok[string, i32](3);`, `error[E036]: variant Ok payload 0 type i32, expected string`},
	{`let a = Err[string, i32]("x");`, `error[E036]: variant Err payload 0 type string, expected i32`},
	{`let a = Pair.Both[i64](3, 2);`, `error[E040]: variant Both takes 2 type arguments but was given 1`},
	{`let a = Pair.Both[string, i32](3, "a");`, `error[E036]: variant Both payload 0 type i32, expected string`},
	{`let a = Some[Foo](3);`, `error[E036]: variant Some payload 0 type i32, expected Foo`},
	{`let a = Some[u8](300);`, `error[E047]: literal 300 does not fit in u8`},
	{`let a = Some[i32](5000000000);`, `error[E047]: literal 5000000000 does not fit in i32`},
	{`let a = Some[i32](2.5);`, `error[E036]: variant Some payload 0 type f64, expected i32`},
	{`let w: i64 = 5; let a = Some[i32](w);`, `error[E036]: variant Some payload 0 type i64, expected i32`},
	{`let a = Some[i64[]]([1, "x"]);`, `error[E034]: array element: expected i64, got string`},
	{`let a = Some[i32](1, 2);`, `error[E036]: variant Some takes 1 argument but was given 2`},
	{`let a: Option[i64] = Some[i32](3);`, `error[E003]: variable "a": expected Option[i64], got Option[i32]`},
	{`let a = take(Some[i32](3));`, `error[E038]: argument 1 to "take": expected Option[i64], got Option[i32]`},
	{`let a = Hold { o: Some[i32](3) };`, `error[E043]: field "o": expected Option[i64], got Option[i32]`},
	{`let a: Opt[i32] = Has[i64](3);`, `error[E003]: variable "a": expected Opt[i32], got Opt[i64]`},
	{`let a = [Some[i32](3), Some[i64](4)];`, `error[E034]: array element: expected Option[i32], got Option[i64]`},
	{`let a = [Some(3), Some[i64](4)]; let b = take(a[0]);`, ``},
	{`let a = Some(1); a = Some[i64](2); let b = take(a);`, ``},
	{`let a = Some[i64](1); a = Some[i32](2);`, `error[E003]: variable "a": expected Option[i64], got Option[i32]`},
	{`let t = 7; let a = Some[i64](t); let b = Some[u8](t);`, `error[E036]: variant Some payload 0 type i64, expected u8`},
	{`let a = Item[string] { v: 3, n: 4 };`, `error[E036]: variant Item field "v" type i32, expected string`},
	{`let a = Item[i64, i32] { v: 3, n: 4 };`, `error[E040]: variant Item takes 1 type argument but was given 2`},
	{`let a: Rec[i32] = Item[i64] { v: 3, n: 4 };`, `error[E003]: variable "a": expected Rec[i32], got Rec[i64]`},
	{`let a = cell_new[Foo](Foo { n: 3 });`, ``},
	{`let a = Some[Foo](Foo { n: 3 });`, ``},
}

func TestEnumConstructorTypeArgsCheck(t *testing.T) {
	cli := buildSelfHostCLI(t)
	oracle := e2eharness.BuildLangBinForInterp(t)
	for _, tc := range enumConstructorTypeArgCases {
		t.Run(tc.stmt, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "main.fern")
			prog := enumConstructorDecls + "function main(): i32 {\n  " + tc.stmt + "\n  0\n}\n"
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

// The written type gives the width of each literal in a payload.
const enumConstructorTypeArgsProgram = `import "std/i32";
import "std/i64";
import "std/option";
import "core/map";
enum Opt[T] { Has(T), Two(T, T[]), No }
enum Deep[T] { Node { b: Box[T], n: i32 }, Leaf }
enum Two[A, B] { Left(A), Right(B), Both(A, Option[B]) }
struct Foo { n: i32 }
struct Box[T] { v: T }
trait Area { function (self: Self) area(): i32; }
impl Area for Foo { function (self: Self) area(): i32 { self.n } }
function id[T](x: T): T { x }
function wrap[T](x: T): Option[T] { Some[T](x) }
function wrapo[T](x: T): Opt[T] { Opt.Has[T](x) }
function both[A, B](a: A, b: B): Two[A, B] { Two.Both[A, B](a, Some[B](b)) }
function big(o: Option[i64]): i64 { match o { Some(v) => v * 3000000000, None => 0 } }
function res(n: i32): Result[i64, string] { if n > 0 { Ok[i64, string](4) } else { Err[i64, string]("neg") } }
function main(): i32 {
  let a = Some[Foo](Foo { n: 3 });
  match a { Some(f) => { print(f"{f.n}"); }, None => {} }
  let b = Opt.Has[Foo](Foo { n: 4 });
  match b { Opt.Has(f) => { print(f"{f.n}"); }, _ => {} }
  let c = Has[Box[i64]](Box { v: 5 });
  match c { Has(f) => { print(f"{f.v * 3000000000}"); }, _ => {} }
  let d = cell_new[Foo](Foo { n: 6 });
  print(f"{d.get().n}");
  print(f"{big(Some[i64](4))} {big(Some[i64](id(4)))} {big(wrap(7))}");
  match wrapo("s") { Opt.Has(v) => { print(v); }, _ => {} }
  match both(1, 2.5) { Two.Both(x, Some(y)) => { print(f"{x} {y}"); }, _ => {} }
  let e = Two.Both[i64, Option[i64]](4, Some(Some(5)));
  match e { Two.Both(x, Some(Some(y))) => { print(f"{x * 3000000000} {y * 3000000000}"); }, _ => {} }
  let f = Opt.Two[i64](1, [2, 3]);
  match f { Opt.Two(x, ys) => { print(f"{(x + ys[1]) * 3000000000}"); }, _ => {} }
  let g = [Some[i64](4), None, Some(5)];
  for o in g { print(f"{big(o)}"); }
  match res(1) { Ok(v) => { print(f"{v * 3000000000}"); }, Err(m) => { print(m); } }
  match res(0) { Ok(v) => { print(f"{v}"); }, Err(m) => { print(m); } }
  let h = Some[dyn Area](Foo { n: 9 });
  match h { Some(s) => { print(f"{s.area()}"); }, None => {} }
  let k = 4;
  let l = Some[i64](k);
  print(f"{big(l)}");
  let m = Some[f64](1);
  print(f"{m.unwrap_or(0.0) / 2.0}");
  print(f"{Some[i64](4).unwrap_or(0) * 3000000000}");
  print(f"{Some[u8](200).unwrap_or(0)}");
  let n = Some[(i32) => i64]((x: i32) => 3);
  match n { Some(q) => { print(f"{q(1) * 3000000000}"); }, None => {} }
  let p = Some[i64[]]([]);
  print(f"{p.unwrap_or([1]).len()}");
  let q = Some[(i64, f64)]((1, 2));
  match q { Some((x, y)) => { print(f"{x * 3000000000} {y / 4.0}"); }, None => {} }
  let r = Some[Map[string, i64]](Map { "a": 4 });
  match r { Some(mm) => { print(f"{mm.get_or("a", 0) * 3000000000}"); }, None => {} }
  let t = Some[f32](if k > 3 { 1 } else { 2 });
  print(f"{t.unwrap_or(0.0) / 2.0}");
  let u = Option.Some[i64](8);
  print(f"{big(u)}");
  let z = Node[i64] { b: Box { v: 3 }, n: 4 };
  match z { Node(bx, n) => { print(f"{bx.v * 3000000000} {n}"); }, _ => {} }
  0
}
`

const enumConstructorTypeArgsOutput = `3
4
15000000000
6
12000000000 12000000000 21000000000
s
1 2.5
12000000000 15000000000
12000000000
12000000000
0
15000000000
12000000000
neg
9
12000000000
0.5
12000000000
200
9000000000
0
3000000000 0.5
12000000000
0.5
24000000000
9000000000 4
`

func TestEnumConstructorTypeArgsRun(t *testing.T) {
	checkConstructorTypeArgsRun(t, enumConstructorTypeArgsProgram, enumConstructorTypeArgsOutput)
}
