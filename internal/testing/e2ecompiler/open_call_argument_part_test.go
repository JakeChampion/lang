package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const openCallPartPrelude = `import "std/option";
struct El[M] { n: i32 }
enum Op[M] { No, Yes(i32) }
enum Msg { A, B }
struct Box[T] { v: T }
function rows[T](x: T[]): T { return x[0]; }
function id[T](x: T): T { return x; }
function two[T](x: T, y: T): T { return y; }
function fst[A, B](x: (A, B)): A { return x.0; }
function unbox[T](b: Box[T]): T { return b.v; }
function text[M](s: string): El[M] { return El { n: s.len() }; }
function op[M](): Op[M] { return No; }
`

// openCallPartCases are programs that pass a generic call which leaves a type
// parameter open as a part of an argument. want is the output, or the code of
// the first error.
var openCallPartCases = []struct{ name, prog, want string }{
	{"return-rows", `function v(): El[Msg] { return rows([text("x")]); } function main(): i32 { print(f"{v().n}"); 0 }`, "1"},
	{"let-rows", `function main(): i32 { let e: El[Msg] = rows([text("x")]); print(f"{e.n}"); 0 }`, "1"},
	{"tail", `function v(): El[Msg] { rows([text("x")]) } function main(): i32 { print(f"{v().n}"); 0 }`, "1"},
	{"id-array", `function v(): El[Msg][] { return id([text("x")]); } function main(): i32 { print(f"{v()[0].n}"); 0 }`, "1"},
	{"id-tuple", `function v(): (El[Msg], i32) { return id((text("x"), 1)); } function main(): i32 { print(f"{v().0.n}"); 0 }`, "1"},
	{"fst-tuple", `function v(): El[Msg] { return fst((text("x"), 1)); } function main(): i32 { print(f"{v().n}"); 0 }`, "1"},
	{"rows-tuple", `function v(): (El[Msg], i32) { return rows([(text("x"), 1)]); } function main(): i32 { print(f"{v().0.n}"); 0 }`, "1"},
	{"rows-rows", `function v(): El[Msg] { return rows([rows([text("x")])]); } function main(): i32 { print(f"{v().n}"); 0 }`, "1"},
	{"rows-nest", `function v(): El[Msg] { return rows(rows([[text("x")]])); } function main(): i32 { print(f"{v().n}"); 0 }`, "1"},
	{"two-elems", `function v(): El[Msg] { return rows([text("x"), text("yy")]); } function main(): i32 { print(f"{v().n}"); 0 }`, "1"},
	{"two-args", `function v(): El[Msg] { return two(rows([text("x")]), text("yy")); } function main(): i32 { print(f"{v().n}"); 0 }`, "2"},
	{"rows-op", `function v(): Op[Msg] { return rows([op(), Yes(3)]); } function main(): i32 { match v() { No => print("no"), Yes(n) => print(f"{n}") } 0 }`, "no"},
	{"id-some", `function v(): Option[El[Msg]] { return id(Some(text("x"))); } function main(): i32 { print(f"{v().is_some()}"); 0 }`, "true"},
	{"box", `function v(): El[Msg] { return unbox(Box { v: text("x") }); } function main(): i32 { print(f"{v().n}"); 0 }`, "1"},
	{"id-box", `function v(): Box[El[Msg]] { return id(Box { v: text("x") }); } function main(): i32 { print(f"{v().v.n}"); 0 }`, "1"},
	{"if", `function v(c: bool): El[Msg] { return rows(if c { [text("x")] } else { [text("yy")] }); } function main(): i32 { print(f"{v(false).n}"); 0 }`, "2"},
	{"if-out", `function v(c: bool): El[Msg] { return if c { rows([text("x")]) } else { text("yy") }; } function main(): i32 { print(f"{v(true).n}"); 0 }`, "1"},
	{"arg", `function take(e: El[Msg]): i32 { e.n } function main(): i32 { print(f"{take(rows([text("x")]))}"); 0 }`, "1"},
	{"field", `function main(): i32 { let b: Box[El[Msg]] = Box { v: rows([text("x")]) }; print(f"{b.v.n}"); 0 }`, "1"},
	{"elem", `function main(): i32 { let b: El[Msg][] = [rows([text("x")])]; print(f"{b[0].n}"); 0 }`, "1"},
	{"written", `function v(): El[Msg] { return rows[El[Msg]]([text("x")]); } function main(): i32 { print(f"{v().n}"); 0 }`, "1"},
	{"wrong", `function v(): i32 { return rows([text("x")]); } function main(): i32 { v() }`, "E040"},
	{"none", `function main(): i32 { let e = rows([text("x")]); print(f"{e.n}"); 0 }`, "E040"},
	{"none-tuple", `function main(): i32 { let e = id((text("x"), 1)); print(f"{e.1}"); 0 }`, "E040"},
	{"local", `function main(): i32 { let e = rows([text("x")]); let f: El[Msg] = e; print(f"{f.n}"); 0 }`, "E040"},
	{"discard", `function main(): i32 { rows([text("x")]); 0 }`, "E040"},
	{"ints", `function v(): i64 { return rows([id(3)]); } function main(): i32 { print(f"{v()}"); 0 }`, "3"},
	{"if-elem", `function v(c: bool): El[Msg] { return rows([if c { text("x") } else { text("yy") }]); } function main(): i32 { print(f"{v(false).n}"); 0 }`, "2"},
	{"if-id", `function v(c: bool): El[Msg] { return id(if c { text("x") } else { text("yy") }); } function main(): i32 { print(f"{v(false).n}"); 0 }`, "2"},
	{"view-arg", `function (xs: T[]) view(o: [T]): i32 { o.len() } function (xs: T[]) own(o: T[]): i32 { o.len() } function g(a: El[Msg][], c: bool): i32 { a.view([text("x")]) } function main(): i32 { let a: El[Msg][] = []; print(f"{g(a, true)}"); 0 }`, "1"},
	{"view-arg-generic", `function (xs: T[]) view(o: [T]): i32 { o.len() } function (xs: T[]) own(o: T[]): i32 { o.len() } function g[M](a: El[M][], c: bool): i32 { a.view([text("x")]) } function main(): i32 { let a: El[Msg][] = []; print(f"{g(a, true)}"); 0 }`, "1"},
	{"view-if-generic", `function (xs: T[]) view(o: [T]): i32 { o.len() } function (xs: T[]) own(o: T[]): i32 { o.len() } function g[M](a: El[M][], c: bool): i32 { a.view(if c { [text("x")] } else { [] }) } function main(): i32 { let a: El[Msg][] = []; print(f"{g(a, true)}"); 0 }`, "1"},
	{"own-match-generic", `function (xs: T[]) view(o: [T]): i32 { o.len() } function (xs: T[]) own(o: T[]): i32 { o.len() } function g[M](a: El[M][], c: bool): i32 { a.own(match c { true => [text("x")], false => [] }) } function main(): i32 { let a: El[Msg][] = []; print(f"{g(a, true)}"); 0 }`, "1"},
	{"view-let-generic", `function (xs: T[]) view(o: [T]): i32 { o.len() } function (xs: T[]) own(o: T[]): i32 { o.len() } function g[M](a: El[M][], c: bool): i32 { let b: [El[M]] = [text("x")]; b.len() } function main(): i32 { let a: El[Msg][] = []; print(f"{g(a, true)}"); 0 }`, "1"},
	{"earlier-arg-generic", `function (xs: T[]) view(o: [T]): i32 { o.len() } function (xs: T[]) own(o: T[]): i32 { o.len() } function both[K](a: El[K][], b: [El[K]]): i32 { b.len() } function g[M](a: El[M][], c: bool): i32 { both(a, [text("x")]) } function main(): i32 { let a: El[Msg][] = []; print(f"{g(a, true)}"); 0 }`, "1"},
	{"same-name-generic", `function (xs: T[]) view(o: [T]): i32 { o.len() } function (xs: T[]) own(o: T[]): i32 { o.len() } function both[M](a: El[M][], b: El[M][]): i32 { b.len() } function g[M](a: El[M][], c: bool): i32 { both(a, [text("x")]) } function main(): i32 { let a: El[Msg][] = []; print(f"{g(a, true)}"); 0 }`, "1"},
	{"match-arg", `function v(c: i32): El[Msg] { return rows(match c { 1 => [text("x")], _ => [text("yy")] }); } function main(): i32 { print(f"{v(2).n}"); 0 }`, "2"},
	{"fst-id", `function v(): El[Msg] { return fst((id(text("x")), 1)); } function main(): i32 { print(f"{v().n}"); 0 }`, "1"},
	{"fst-str", `function v(): El[Msg] { return fst((text("x"), "s")); } function main(): i32 { print(f"{v().n}"); 0 }`, "1"},
	{"fst-open2", `function v(): El[Msg] { return fst((text("x"), text("y"))); } function main(): i32 { print(f"{v().n}"); 0 }`, "E040"},
	{"wide", `function v(): (El[Msg], i64) { return id((text("x"), 5000000000)); } function main(): i32 { print(f"{v().1}"); 0 }`, "5000000000"},
	{"u8", `function v(): (El[Msg], u8) { return id((text("x"), 7)); } function main(): i32 { print(f"{v().1}"); 0 }`, "7"},
	{"u8-bad", `function v(): (El[Msg], u8) { return id((text("x"), 700)); } function main(): i32 { print(f"{v().1}"); 0 }`, "E047"},
	{"mix-bad", `function v(): El[Msg] { return rows([text("x"), 3]); } function main(): i32 { print(f"{v().n}"); 0 }`, "E034"},
	{"let-tuple-bad", `function main(): i32 { let t: (El[Msg], i32) = id((text("x"), "s")); print(f"{t.1}"); 0 }`, "E003"},
	{"tuple-bad", `function v(): (El[Msg], i32) { return id((text("x"), "s")); } function main(): i32 { print(f"{v().1}"); 0 }`, "E002"},
	{"rows-bad", `function v(): El[Msg] { return rows([id(3)]); } function main(): i32 { print(f"{v().n}"); 0 }`, "E002"},
	{"if-elem-bad", `function v(): El[Msg] { return rows([if true { text("x") } else { 3 }]); } function main(): i32 { print(f"{v().n}"); 0 }`, "E031"},
	{"outer-param", `function v[Q](q: Q): (El[Q], Q) { return id((text("x"), q)); } function main(): i32 { let t = v(4); print(f"{t.0.n + t.1}"); 0 }`, "5"},
	{"outer-same-name", `function v[T](q: T): (El[T], T) { return id((text("x"), q)); } function main(): i32 { let t = v(4); print(f"{t.0.n + t.1}"); 0 }`, "5"},
	{"if-none", `function main(): i32 { let e = rows([if true { text("x") } else { text("yy") }]); print(f"{e.n}"); 0 }`, "E040"},
}

// The type of the result reaches the open call in the two checkers, in the
// interpreters and in a compiled program.
func TestOpenCallInArgumentPartTakesTheResultType(t *testing.T) {
	cli := buildSelfHostCLI(t)
	oracle := e2eharness.BuildLangBinForInterp(t)
	for _, tc := range openCallPartCases {
		t.Run(tc.name, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "main.fern")
			if err := os.WriteFile(src, []byte(openCallPartPrelude+tc.prog+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			runs := map[string]func() *exec.Cmd{
				"self-host": func() *exec.Cmd { return runX86_64Bin(cli.runner, cli.bin, "-interp", src, cli.stdlib) },
				"oracle":    func() *exec.Cmd { return exec.Command(oracle, "-interp", src) },
			}
			refused := strings.HasPrefix(tc.want, "E0")
			if !refused {
				runs["x86-64-linux"] = func() *exec.Cmd { return runX86_64Bin(cli.runner, cli.x86Binary(t, src)) }
			}
			checks := map[string]func() *exec.Cmd{
				"self-host -check": func() *exec.Cmd { return runX86_64Bin(cli.runner, cli.bin, "-check", src, cli.stdlib) },
				"oracle -check":    func() *exec.Cmd { return exec.Command(oracle, "-check", src) },
			}
			for name, cmd := range checks {
				stdout, stderr, code := runInterpCLI(t, cmd(), "")
				ok := code == 0
				if refused {
					ok = code != 0 && strings.Contains(stdout+stderr, "error["+tc.want+"]")
				}
				if !ok {
					t.Errorf("%s: exit %d, want %q; output:\n%s%s", name, code, tc.want, stdout, stderr)
				}
			}
			for name, cmd := range runs {
				stdout, stderr, code := runInterpCLI(t, cmd(), "")
				ok := code == 0 && stdout == tc.want+"\n"
				if refused {
					ok = code != 0 && strings.Contains(stdout+stderr, "error["+tc.want+"]")
				}
				if !ok {
					t.Errorf("%s: exit %d, want %q; output:\n%s%s", name, code, tc.want, stdout, stderr)
				}
			}
		})
	}
}

// Each case gives a result type and a value at it. want is the first error.
var openCallErrorPlaceCases = []struct{ name, ret, value, want string }{
	{"array-open-first", `El[Msg]`, `rows([text("x"), e])`, `error[E034]: array element: expected El[Msg], got El[i32]`},
	{"array-open-last", `El[Msg]`, `rows([e, text("x")])`, `error[E002]: return value: expected El[Msg], got El[i32]`},
	{"two-number", `El[Msg]`, `two(text("x"), 3)`, `error[E038]: argument 2 to "two": expected El[Msg], got i32`},
	{"two-nested", `El[Msg]`, `two(rows([text("x")]), 3)`, `error[E038]: argument 2 to "two": expected El[Msg], got i32`},
	{"two-struct", `El[Msg]`, `two(text("x"), e)`, `error[E038]: argument 2 to "two": expected El[Msg], got El[i32]`},
	{"two-open-last", `El[Msg]`, `two(e, text("x"))`, `error[E002]: return value: expected El[Msg], got El[i32]`},
	{"call-long-tuple", `(El[Msg], i32)`, `id((text("x"), 1, 2))`, `error[E002]: return value: expected (El[Msg], i32), got (El[Msg], i32, i32)`},
	{"call-short-tuple", `(El[Msg], i32, i32)`, `id((text("x"), 1))`, `error[E002]: return value: expected (El[Msg], i32, i32), got (El[Msg], i32)`},
	{"short-tuple", `(El[Msg], i32, i32)`, `(text("x"), 1)`, `error[E002]: return value: expected (El[Msg], i32, i32), got (El[Msg], i32)`},
	{"no-tuple", `i32`, `id((text("x"), 1))`, `error[E040]: could not infer type parameter M for text`},
}

func TestOpenCallArgumentKeepsThePlaceOfAnError(t *testing.T) {
	cli := buildSelfHostCLI(t)
	oracle := e2eharness.BuildLangBinForInterp(t)
	for _, tc := range openCallErrorPlaceCases {
		t.Run(tc.name, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "main.fern")
			prog := "function v(e: El[i32]): " + tc.ret + " { return " + tc.value + "; }\nfunction main(): i32 { 0 }\n"
			if err := os.WriteFile(src, []byte(openCallPartPrelude+prog), 0o644); err != nil {
				t.Fatal(err)
			}
			for name, cmd := range map[string]*exec.Cmd{
				"self-host": runX86_64Bin(cli.runner, cli.bin, "-check", src, cli.stdlib),
				"oracle":    exec.Command(oracle, "-check", src),
			} {
				stdout, stderr, code := runInterpCLI(t, cmd, "")
				_, first, _ := strings.Cut(stdout+stderr, ": ")
				if code == 0 || !strings.HasPrefix(first, tc.want) {
					t.Errorf("%s: exit %d, want %q; output:\n%s%s", name, code, tc.want, stdout, stderr)
				}
			}
		})
	}
}
