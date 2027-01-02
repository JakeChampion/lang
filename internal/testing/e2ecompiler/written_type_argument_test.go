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
		t.Run(tc.stmt, func(t *testing.T) { checkBothAgree(t, cli, oracle, writtenTypeArgumentDecls, tc.stmt, tc.want) })
	}
}

const declaredReceiverDecls = `import "core/map";
import "std/option";
import "std/result";
enum E[T] { A(T), B }
struct Box[T] { v: T }
function mk(): Box[E] { Box { v: B } }
function wr[T](x: T): Option[T] { Some(x) }
function (self: Box[T]) put(x: T): i32 { 1 }
`

// TestArgumentKeepsADeclaredReceiverType calls a method on a receiver whose
// type names a generic enum without its type arguments. An argument gives them
// only when no source text declares the type.
func TestArgumentKeepsADeclaredReceiverType(t *testing.T) {
	cli := buildSelfHostCLI(t)
	oracle := e2eharness.BuildLangBinForInterp(t)
	const put = `error[E038]: argument 1 to "put": expected E, got E[i32]`
	const insert = `error[E038]: argument 2 to "insert": expected E, got E[i32]`
	for _, tc := range []struct{ stmt, want string }{
		{`let b: Box[E] = Box { v: B }; let k = b.put(A(3));`, put},
		{`let b = Box[E] { v: B }; let k = b.put(A(3));`, put},
		{`let k = Box[E] { v: B }.put(A(3));`, put},
		{`let b = mk(); let k = b.put(A(3));`, put},
		{`let k = mk().put(A(3));`, put},
		{`let b: Box[E] = mk(); let c = b; let k = c.put(A(3));`, put},
		{`let b: Box[E] = mk(); let t = Box { v: b }; let k = t.v.put(A(3));`, put},
		{`let b: Box[Option[E]] = Box { v: None }; let k = b.put(Some(A(3)));`, `error[E038]: argument 1 to "put": expected Option[E], got Option[E[i32]]`},
		{`let m = map_new[i32, E](8).insert(1, A(3));`, insert},
		{`let m = map_new[i32, E](8); let n = m.insert(1, A(3));`, insert},
		{`let m: Map[i32, E] = map_new(8); m = m.insert(1, A(3));`, insert},
		{`let b = Box { v: B }; let k = b.put(A(3));`, ``},
		{`let b = Box { v: B }; let c = b; let k = c.put(A(3));`, ``},
		{`let b = Box { v: None }; let k = b.put(Some(3));`, ``},
		{`let b = Box { v: B }; if true { let b: Box[E] = mk(); let j = b.put(A(3)); }`, put},
		{`let b: Box[E] = mk(); let k = b.put(B); let c: Box[E[i64]] = Box { v: B }; let j = c.put(A(3));`, ``},
		{`let r = Err("e"); let t: Result[u8, string] = r;`, ``},
	} {
		t.Run(tc.stmt, func(t *testing.T) { checkBothAgree(t, cli, oracle, declaredReceiverDecls, tc.stmt, tc.want) })
	}
}

const barePartDecls = `import "core/map";
enum E[T] { A(T), B }
struct Box[T] { v: T }
struct Held { b: Box[E[i64]] }
@noinline
function boxed(): Box[E] { Box { v: B } }
@noinline
function list(): E[] { [B] }
function take(b: Box[E[i64]]): i32 { 1 }
function back(b: Box[E]): Box[E] { b }
`

// A bare enum in a part of a type makes a type of its own. A value with such a
// type does not fit a destination that gives type arguments to the part.
func TestBareEnumPartIsATypeOfItsOwn(t *testing.T) {
	cli := buildSelfHostCLI(t)
	oracle := e2eharness.BuildLangBinForInterp(t)
	const variable = `error[E003]: variable "t": expected `
	for _, tc := range []struct{ stmt, want string }{
		{`let b = boxed(); let t: Box[E[i64]] = b;`, variable + `Box[E[i64]], got Box[E]`},
		{`let t: Box[E[i64]] = boxed();`, variable + `Box[E[i64]], got Box[E]`},
		{`let t: Box[E[i64]] = Box { v: A(3) }; t = boxed();`, variable + `Box[E[i64]], got Box[E]`},
		{`let t: E[i64][] = list();`, variable + `E[i64][], got E[]`},
		{`let b: E[] = [B]; let t: E[i64][] = b;`, variable + `E[i64][], got E[]`},
		{`let b: (E, i32) = (B, 1); let t: (E[i64], i32) = b;`, variable + `(E[i64], i32), got (E, i32)`},
		{`let b: Option[E] = Some(B); let t: Option[E[i64]] = b;`, variable + `Option[E[i64]], got Option[E]`},
		{`let b: Cell[E] = cell_new(B); let t: Cell[E[i64]] = b;`, variable + `Cell[E[i64]], got Cell[E]`},
		{`let k = take(boxed());`, `error[E038]: argument 1 to "take": expected Box[E[i64]], got Box[E]`},
		{`let h = Held { b: boxed() };`, `error[E043]: field "b": expected Box[E[i64]], got Box[E]`},
		{`let b: E = B; let t: E[i64] = b;`, ``},
		{`let b: E = B; let t: Box[E[i64]] = Box { v: b }; let u: E[i64][] = [b];`, ``},
		{`let b = Box { v: B }; let t: Box[E[i64]] = b;`, ``},
		{`let b = [B]; let t: E[i64][] = b;`, ``},
		{`let t: Cell[Option[i32]] = cell_new(None); let u: Box[E] = back(boxed());`, ``},
	} {
		t.Run(tc.stmt, func(t *testing.T) {
			checkBothAgree(t, cli, oracle, barePartDecls, tc.stmt, tc.want)
			if tc.want == "" {
				if stderr, code := cli.exitOf(t, barePartDecls+"function main(): i32 { "+tc.stmt+" 0 }\n", "x86-64-linux"); code != 0 {
					t.Errorf("exit %d, want 0\n%s", code, stderr)
				}
			}
		})
	}
}

const bareJoinDecls = `enum E[T] { A(T), B }
struct Box[T] { v: T }
@noinline
function b(): E[] { [B] }
@noinline
function c(): E[i64][] { [A(4)] }
@noinline
function n(): i32 { 1 }
`

// Each value of a join fits the type of the join, as it fits a destination. A
// value is also a part of a literal, a payload or the result of a block.
func TestBareEnumPartDoesNotJoin(t *testing.T) {
	cli := buildSelfHostCLI(t)
	oracle := e2eharness.BuildLangBinForInterp(t)
	const got = `: expected E[i64][], got E[]`
	const element, branch = `error[E034]: array element` + got, `error[E031]: branch value` + got
	for _, tc := range []struct{ stmt, want string }{
		{`let t = [b(), c()];`, element},
		{`let t = [c(), b()];`, element},
		{`let t = [(b(), 1), (c(), 2)];`, element},
		{`let t = [Some(b()), Some(c())];`, element},
		{`let t = [[b()], [c()]];`, element},
		{`let t = [Box { v: b() }, Box { v: c() }];`, `error[E043]: field "v"` + got},
		{`let t = if n() > 0 { b() } else { c() };`, branch},
		{`let t = if n() > 0 { c() } else { b() };`, branch},
		{`let t = if n() > 0 { b() } else if n() > 1 { b() } else { c() };`, branch},
		{`let t = match n() { 1 => b(), _ => c() };`, branch},
		{`let t = match Some(b()) { Some(x) => x, None => c() };`, branch},
		{`let t = if n() > 0 { Some(b()) } else { Some(c()) };`, branch},
		{`let t = { let g = b(); if n() > 0 { g } else { c() } };`, branch},
		{`let t: E[i64][] = if n() > 0 { b() } else { c() };`, branch},
		{`let t: E[i64][] = if n() > 0 { b() } else { b() };`, `error[E003]: variable "t"` + got},
		{`let t: E[i64][][] = [b()];`, `error[E003]: variable "t": expected E[i64][][], got E[][]`},
		{`let t: (E[i64][], i32) = (b(), 1);`, `error[E003]: variable "t": expected (E[i64][], i32), got (E[], i32)`},
		{`let t: Option[E[i64][]] = Some(b());`, `error[E003]: variable "t": expected Option[E[i64][]], got Option[E[]]`},
		{`let t = if n() > 0 { [B] } else { c() };`, ``},
		{`let t = [b(), [B]]; let u = [c(), [B], [A(3)]];`, ``},
		{`let t = (if n() > 0 { b() } else { b() }, c());`, ``},
		{`let t: E[i64][] = if n() > 0 { [b()[0]] } else { c() };`, ``},
	} {
		t.Run(tc.stmt, func(t *testing.T) {
			checkBothAgree(t, cli, oracle, bareJoinDecls, tc.stmt, tc.want)
			if tc.want == "" {
				if stderr, code := cli.exitOf(t, bareJoinDecls+"function main(): i32 { "+tc.stmt+" 0 }\n", "x86-64-linux"); code != 0 {
					t.Errorf("exit %d, want 0\n%s", code, stderr)
				}
			}
		})
	}
}

const openReceiverDecls = `enum E[T] { A(T), B }
struct Box[T] { v: T }
function (self: Box[T]) put(x: T): i32 { match x { _ => 1 } }
function (self: Box[T]) or(x: T): T { x }
function (self: Box[T]) with_v(x: T): Box[T] { Box { v: x } }
function (self: Box[E[T]]) at(x: T): T { match self.v { A(y) => y, B => x } }
`

// A struct literal with a bare enum in a field is an open receiver. The
// arguments or the destination of the method call give it its type arguments.
func TestLiteralReceiverTakesItsTypeFromTheCall(t *testing.T) {
	cli := buildSelfHostCLI(t)
	oracle := e2eharness.BuildLangBinForInterp(t)
	for _, tc := range []struct {
		body string
		exit int
	}{
		{`Box { v: B }.put(A(3))`, 1},
		{`Box { v: None }.put(Some(3 as i64))`, 1},
		{`Box { v: (B, 1) }.put((A("x"), 2))`, 1},
		{`Box { v: [B] }.put([A(3)])`, 1},
		{`Box { v: B }.at(7)`, 7},
		{`Box { v: B }.or(A(4)); 2`, 2},
		{`match (Box { v: B }.or(A(3))) { A(x) => x, B => 0 }`, 3},
		{`match (Box { v: None }.or(Some(3))) { Some(x) => x, None => 0 }`, 3},
		{`let Some(q) = Box { v: None }.or(Some(3)) else { return 9; }; q`, 3},
		{`let r: E[i64] = Box { v: B }.or(A(3)); match r { A(x) => x as i32, B => 0 }`, 3},
		{`let r: E[i64] = Box { v: B }.with_v(A(3)).or(B); match r { A(x) => x as i32, B => 6 }`, 6},
		{`Box { v: B }.with_v(A(3)).put(B)`, 1},
		{`let x = (Box { v: B }.with_v(A(3))).v; match x { A(y) => y, B => 0 }`, 3},
		{`let xs = [Box { v: B }.or(A(3))]; xs.len() as i32`, 1},
	} {
		t.Run(tc.body, func(t *testing.T) {
			checkBothAgree(t, cli, oracle, openReceiverDecls+"function run(): i32 { "+tc.body+" }\n", `let k = run();`, ``)
			if stderr, code := cli.exitOf(t, openReceiverDecls+"function main(): i32 { "+tc.body+" }\n", "x86-64-linux"); code != tc.exit {
				t.Errorf("exit %d, want %d\n%s", code, tc.exit, stderr)
			}
		})
	}
}

// checkBothAgree checks stmt in main with the two checkers. Each one gives the
// diagnostic want, or accepts the program when want is empty.
func checkBothAgree(t *testing.T, cli *selfHostCLI, oracle, decls, stmt, want string) {
	t.Helper()
	src := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(src, []byte(decls+"function main(): i32 { "+stmt+" 0 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, cmd := range map[string]*exec.Cmd{
		"oracle":    exec.Command(oracle, "-check", src),
		"self-host": runX86_64Bin(cli.runner, cli.bin, "-check", src, cli.stdlib),
	} {
		_, stderr, code := runInterpCLI(t, cmd, "")
		if (code == 0) != (want == "") || !strings.Contains(stderr, want) {
			t.Errorf("%s: exit %d, want %q; stderr:\n%s", name, code, want, stderr)
		}
	}
}
