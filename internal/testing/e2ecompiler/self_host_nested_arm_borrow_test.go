package e2ecompiler

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const nestedArmBorrowDecls = `struct St { n: i32, files: Reader[] }
struct Got { st: St, v: i32 }
struct Info { st: St, kind: string, size: i64 }
@noinline
function parse(own s: St, k: i32): Got { return Got { st: St { ...s, n: s.n + k }, v: k }; }
@noinline
function pick(k: i32): Result[(string, i64), string] { return if (k > 2) { Ok(("a", 3)) } else { Err("no") }; }
@noinline
function shut(own r: Reader): i32 { let _ = r.close(); return 1; }
`

// A function whose result is a value match with a nested pattern in an arm.
// The result borrows a handle only when an arm gives a borrowed handle: the
// form of the pattern does not decide it.
func nestedArmBorrowCases(t *testing.T, bin string, runner []string, dir string) {
	t.Helper()
	const useInfo = `let got = info(s, i); s = got.st;`
	const useHandle = `let h = same(f, i); s = St { n: s.n + shut(h), files: s.files };`
	const useFirst = `let h = first(s, i); s = St { n: s.n + shut(h), files: s.files };`
	cases := []struct {
		name, fn, use string
		reject        bool
	}{
		{"struct-with-the-record/nested", `function info(s: St, k: i32): Info { return match (pick(k)) { Ok((kind, size)) => Info { st: s, kind: kind, size: size }, Err(why) => Info { st: s, kind: "", size: 0 } }; }`, useInfo, false},
		{"struct-with-the-record/plain", `function info(s: St, k: i32): Info { return match (pick(k)) { Ok(pair) => Info { st: s, kind: pair.0, size: pair.1 }, Err(why) => Info { st: s, kind: "", size: 0 } }; }`, useInfo, false},
		{"the-handle-of-a-parameter/nested", `function same(r: Reader, k: i32): Reader { return match (pick(k)) { Ok((kind, size)) => r, Err(why) => r }; }`, useHandle, true},
		{"the-handle-of-a-parameter/plain", `function same(r: Reader, k: i32): Reader { return match (pick(k)) { Ok(pair) => r, Err(why) => r }; }`, useHandle, true},
		{"a-handle-in-a-parameter/nested", `function first(s: St, k: i32): Reader { return match (pick(k)) { Ok((kind, size)) => s.files[0], Err(why) => s.files[0] }; }`, useFirst, true},
		{"a-handle-in-a-parameter/plain", `function first(s: St, k: i32): Reader { return match (pick(k)) { Ok(pair) => s.files[0], Err(why) => s.files[0] }; }`, useFirst, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			source := nestedArmBorrowDecls + "@noinline\n" + tc.fn + `
function main(): i32 {
  let s = St { n: 0, files: [] };
  let f = stdin();
  for i in 0..10 {
    let named = parse(s, i);
    s = named.st;
    ` + tc.use + `
  }
  return s.n;
}
`
			checkNestedArmE051(t, bin, runner, tc.name, source, tc.reject)
		})
	}
}

const nestedArmLocalDecls = `struct State { values: i32[] }
function make(): State { return State { values: [1] }; }
function (own state: State) step(): (State, i32) { return (state, 1); }
function pick(k: i32): Result[(string, i64), string] { return if (k > 0) { Ok(("a", 3)) } else { Err("no") }; }
`

// A local whose initial value is a value match with a nested pattern in an
// arm. The local is not owned when an arm gives a borrowed value: the
// receiver of an own method must not take it.
func nestedArmLocalCases(t *testing.T, bin string, runner []string, dir string) {
	t.Helper()
	cases := []struct {
		name, ok, err string
		reject        bool
	}{
		{"fresh-arms/nested", `Ok((kind, size)) => make()`, `Err(why) => make()`, false},
		{"fresh-arms/plain", `Ok(pair) => make()`, `Err(why) => make()`, false},
		{"borrowed-first-arm/nested", `Ok((kind, size)) => borrowed`, `Err(why) => make()`, true},
		{"borrowed-first-arm/plain", `Ok(pair) => borrowed`, `Err(why) => make()`, true},
		{"borrowed-last-arm/nested", `Ok((kind, size)) => make()`, `Err(why) => borrowed`, true},
		{"borrowed-last-arm/plain", `Ok(pair) => make()`, `Err(why) => borrowed`, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			source := nestedArmLocalDecls + `function work(borrowed: State): i32 {
  let state = make();
  for i in [0, 1] {
    let next = match (pick(i)) { ` + tc.ok + `, ` + tc.err + ` };
    let (after, n) = next.step();
    state = after;
  }
  return state.values.len();
}
function main(): i32 { return work(make()); }
`
			checkNestedArmE051(t, bin, runner, tc.name, source, tc.reject)
		})
	}
}

const nestedArmVariantDecls = `struct Names { names: string[] }
struct Tool { n: i32, tick: () => i32, from: Names[] }
enum Why { Locked, Broken(string) }
@noinline
function (own s: Names) add(name: string): Names { return Names { names: s.names.append(name) }; }
@noinline
function made(k: i32): Result[Tool, Why] { return if (k > 2) { Ok(Tool { n: k, tick: (): i32 => 7, from: [] }) } else if (k > 1) { Err(Locked) } else { Err(Broken("no")) }; }
@noinline
function (own t: Tool) used(): i32 { return t.n + t.tick() + t.from.len(); }
`

// A function whose result is a value match with a variant in the payload
// pattern of an arm. The caller owns the result when no arm gives a part of
// a parameter to it: the receiver of an own method can take it.
func nestedArmVariantCases(t *testing.T, bin string, runner []string, dir string) {
	t.Helper()
	const nested = `Err(Locked()) => Err("locked"), Err(Broken(why)) => Err(why)`
	const plain = `Err(e) => Err("no")`
	const fresh = `Ok(t) => Ok(t)`
	const held = `Ok(t) => Ok(Tool { n: t.n, tick: t.tick, from: [names] })`
	cases := []struct {
		name, ok, err string
		reject        bool
	}{
		{"fresh-result/nested", fresh, nested, false},
		{"fresh-result/plain", fresh, plain, false},
		{"result-with-the-parameter/nested", held, nested, true},
		{"result-with-the-parameter/plain", held, plain, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			source := nestedArmVariantDecls + `@noinline
function open(k: i32, names: Names): Result[Tool, string] { return match (made(k)) { ` + tc.ok + `, ` + tc.err + ` }; }
function work(names: Names): i32 {
  let n = 0;
  for i in 0..5 {
    match (open(i, names)) {
      Ok(t) => {
        n = n + t.used();
      },
      Err(why) => {
        n = n + why.len();
      }
    }
  }
  return n;
}
function main(): i32 { return work(Names { names: [] }.add("a")); }
`
			checkNestedArmE051(t, bin, runner, tc.name, source, tc.reject)
		})
	}
}

const nestedArmMethodDecls = `struct Src { can: (i32) => bool, files: Reader[] }
struct Point { a: i32, b: string }
struct Run { out: i32[], n: i32, src: Src }
@noinline
function (own r: Run) spent(k: i32): Run { return Run { ...r, n: r.n - k }; }
@noinline
function (own r: Run) fill(s: Src): Run { return if s.can(r.n) { Run { ...r, n: r.n + 1 } } else { r }; }
@noinline
function (own r: Run) keep(s: Src): Run { return Run { ...r, src: s }; }
@noinline
function none(): Src { return Src { can: (x: i32): bool => false, files: [] }; }
`

// A function whose result is a value match with a call of a method in an arm.
// The body of the method decides if the result borrows the argument: the form
// of the pattern does not. The argument can lend by its type, because it holds
// a function value.
func nestedArmMethodCases(t *testing.T, bin string, runner []string, dir string) {
	t.Helper()
	forms := []struct{ name, let, value string }{
		{"text", ``, `match (k) { "a" => ARM, _ => r }`},
		{"text-with-a-binding", ``, `match (k) { w @ "a" => ARM.spent(w.len()), _ => r }`},
		{"text-with-alternatives", ``, `match (k) { "a" | "b" => ARM, _ => r }`},
		{"text-of-a-call", ``, `match (k + "a") { "aa" => { let z = 1; ARM.spent(z) }, _ => r }`},
		{"text-in-a-text", ``, `match (k) { "b" => r, _ => match (k + k) { "aa" => ARM, _ => r } }`},
		{"number-ranges", ``, `match (k.len()) { 0 => r, 1..5 => if (k == "a") { ARM } else { r }, _ => r }`},
		{"if-let-on-a-text", ``, `if let "a" = k { ARM } else { r }`},
		{"tuple", `let o = (k, 1);`, `match (o) { ("a", _) => ARM, _ => r }`},
		{"nested-variant", `let o: Option[Option[i32]] = Some(Some(1));`, `match (o) { Some(Some(1)) => ARM, Some(q) => r, _ => r }`},
		{"record", `let o = Point { a: 1, b: k };`, `match (o) { Point { a: 1, b } => ARM, _ => r }`},
		{"variant", `let o: Option[i32] = Some(1);`, `match (o) { Some(q) => ARM, _ => r }`},
	}
	for _, form := range forms {
		for _, callee := range []struct {
			name, call string
			reject     bool
		}{{"fresh", "r.fill(s)", false}, {"lent", "r.keep(s)", true}} {
			name := "method/" + form.name + "/" + callee.name
			t.Run(name, func(t *testing.T) {
				source := nestedArmMethodDecls + `@noinline
function (own r: Run) pick(s: Src, k: string): Run {
  ` + form.let + `
  return ` + strings.ReplaceAll(form.value, "ARM", callee.call) + `;
}
function work(s: Src): i32 {
  let r = Run { out: [1], n: 1, src: none() };
  let done = r.pick(s, "a").spent(1);
  return done.n;
}
function main(): i32 { return work(none()); }
`
				checkNestedArmE051(t, bin, runner, name, source, callee.reject)
			})
		}
	}
}

// The checker reports E051, and no other diagnostic, only when reject is set.
func checkNestedArmE051(t *testing.T, bin string, runner []string, name, source string, reject bool) {
	t.Helper()
	command := exec.Command(bin)
	if len(runner) > 0 {
		command = exec.Command(runner[0], append(append([]string{}, runner[1:]...), bin)...)
	}
	command.Stdin = strings.NewReader(e2eharness.StubStdlibCalls(source))
	ds := driverDiags(runCheckerDriver(t, command, name))
	refused := false
	for _, d := range ds {
		if d.code == "E051" {
			refused = true
		} else {
			t.Fatalf("self-host: a diagnostic that is not E051: %v", ds)
		}
	}
	if refused != reject {
		t.Fatalf("self-host: E051 reported is %v, want %v: %v", refused, reject, ds)
	}
}

func TestSelfHostNestedArmBorrowX86_64(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/checker_codes_run.fern")
	bin := buildSelfHostBin(t, gcc, dir, "drivers/checker_codes_run.fern", "nested_arm_borrow_checker")
	nestedArmBorrowCases(t, bin, runner, dir)
	nestedArmLocalCases(t, bin, runner, dir)
	nestedArmVariantCases(t, bin, runner, dir)
	nestedArmMethodCases(t, bin, runner, dir)
}

func TestSelfHostNestedArmBorrowWasm(t *testing.T) {
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/checker_codes_run.fern")
	bin := buildSelfHostBinFor(t, dir, "drivers/checker_codes_run.fern", "nested_arm_borrow_checker.wasm", e2eharness.TargetWasm32Wasi)
	nestedArmBorrowCases(t, bin, []string{e2eharness.Wasmtime(t), "run"}, dir)
	nestedArmLocalCases(t, bin, []string{e2eharness.Wasmtime(t), "run"}, dir)
	nestedArmVariantCases(t, bin, []string{e2eharness.Wasmtime(t), "run"}, dir)
	nestedArmMethodCases(t, bin, []string{e2eharness.Wasmtime(t), "run"}, dir)
}
