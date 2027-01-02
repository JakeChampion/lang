package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const ownedValueMatchDecls = `struct State { values: i32[] }
struct Wrapper { state: State, selected: Option[i32] }
function consume(own state: State): i32 { return state.values.len(); }
function guard(own state: State): bool { return state.values.len() > 0; }
function take_bytes(own value: u8[]): i32 { return value.len(); }
function take_handles(own value: Writer[]): i32 { return value.len(); }
function copied(input: [u8]): u8[] { let result: u8[] = []; for byte in input { result = result.append(byte); } return result; }
struct Held { out: Writer[], n: i32 }
function step(own held: Held, n: i32): Held { return Held { ...held, n: n }; }
function few(own held: Held): bool { return held.n < 4; }
struct Pair { a: i32, b: i32 }
struct Maybe { o: Option[i32], b: i32 }
struct Kept { a: i32, held: Held }
`

func ownedValueMatchCases(t *testing.T, bin string, runner []string, dir string) {
	t.Helper()
	cases := []struct {
		name, params, result, body string
		reject                     bool
	}{
		{"fresh-local", "tag: i32", "i32", `let state = State { values: [1] }; return match (tag) { 0 => consume(state), _ => consume(state) };`, false},
		{"nested-if", "tag: i32", "i32", `let state = State { values: [1] }; return match (tag) { 0 => consume(state), _ => if (tag > 1) { consume(state) } else { consume(state) } };`, false},
		{"nested-match", "tag: i32", "i32", `let state = State { values: [1] }; return match (tag) { 0 => consume(state), _ => match (tag) { 1 => consume(state), _ => consume(state) } };`, false},
		{"destructured", "own wrapper: Wrapper", "i32", `let Wrapper { state, selected } = wrapper; return match (selected) { None => consume(state), Some(value) => consume(state) };`, false},
		{"after-expression", "tag: i32", "i32", `let state = State { values: [1] }; let n = match (tag) { 0 => consume(state), _ => consume(state) }; return n + state.values.len();`, true},
		{"expression-order", "tag: i32", "i32", `let state = State { values: [1] }; return (match (tag) { 0 => consume(state), _ => consume(state) }) + state.values.len();`, true},
		{"same-arm", "tag: i32", "i32", `let state = State { values: [1] }; return match (tag) { 0 => consume(state) + consume(state), _ => 0 };`, true},
		{"guard-fallthrough", "tag: i32", "i32", `let state = State { values: [1] }; return match (tag) { 0 when guard(state) => 0, _ => consume(state) };`, true},
		{"captured", "tag: i32", "i32", `let state = State { values: [1] }; let later = () => state.values.len(); return match (tag) { 0 => consume(state), _ => consume(state) } + later();`, true},
		{"loop-backedge", "tag: i32", "i32", `let state = State { values: [1] }; let n = 0; for i in [0, 1] { n += match (tag) { 0 => consume(state), _ => consume(state) }; } return n;`, true},
		{"array-with", "", "i32", `return take_bytes(copied([1u8]).with(0, 2u8));`, false},
		{"array-append", "", "i32", `return take_bytes(copied([1u8]).append(2u8));`, false},
		{"array-truncate", "", "i32", `return take_bytes(copied([1u8]).truncate(0));`, false},
		{"array-chain", "", "i32", `return take_bytes(copied([1u8]).with(0, 2u8).append(3u8));`, false},
		{"array-handles-with", "value: Writer[]", "i32", `return take_handles(value.with(0, value[0]));`, true},
		{"array-handles-append", "value: Writer[]", "i32", `return take_handles(value.append(value[0]));`, true},
		{"array-handles-truncate", "value: Writer[]", "i32", `return take_handles(value.truncate(0));`, true},

		{"borrowed", "state: State, tag: i32", "i32", `return match (tag) { 0 => consume(state), _ => consume(state) };`, true},

		{"if-let-variant", "own held: Held, k: Option[i32]", "Held", `held = if let Some(n) = k { step(held, n) } else { step(held, 1) }; return held;`, false},
		{"if-let-alternatives", "own held: Held, k: Result[i32, i32]", "Held", `held = if let Ok(n) | Err(n) = k { step(held, n) } else { held }; return held;`, false},
		{"if-let-literal", "own held: Held, k: i32", "Held", `held = if let 1 | 2 = k { step(held, 1) } else { step(held, 2) }; return held;`, false},
		{"if-let-literal-of-a-call", "own held: Held, k: i32", "Held", `held = if let 4 = k + 1 { step(held, 1) } else { step(held, 2) }; return held;`, false},
		{"if-let-after-else", "own held: Held, k: Option[i32], on: bool", "Held", `held = if (on) { step(held, 0) } else if let Some(n) = k { step(held, n) } else { held }; return held;`, false},
		{"if-let-tuple-payload", "own held: Held, k: Option[(i32, i32)]", "Held", `held = if let Some((1, n)) = k { step(held, n) } else { held }; return held;`, false},
		{"if-let-nested-variant", "own held: Held, k: Option[Option[i32]]", "Held", `held = if let Some(Some(n)) = k { step(held, n) } else { held }; return held;`, false},
		{"if-let-tuple", "own held: Held, k: (i32, i32)", "Held", `held = if let (1, n) | (n, 1) = k { step(held, n) } else { held }; return held;`, false},
		{"match-tuple", "own held: Held, k: (i32, i32)", "Held", `held = match (k) { (1, n) => step(held, n), (2, n) => step(held, n + 1), _ => held }; return held;`, false},
		{"if-let-borrowed-arm", "own held: Held, other: Held, k: Option[i32]", "Held", `held = if let Some(n) = k { step(held, n) } else { other }; return held;`, true},
		{"if-let-borrowed-binder", "own held: Held, other: Option[Held]", "Held", `held = if let Some(inner) = other { inner } else { held }; return held;`, true},
		{"if-let-tuple-payload-borrowed-binder", "own held: Held, other: Option[(Held, i32)]", "Held", `held = if let Some((inner, 1)) = other { inner } else { held }; return held;`, true},
		{"if-let-nested-variant-borrowed-binder", "own held: Held, other: Option[Option[Held]]", "Held", `held = if let Some(Some(inner)) = other { inner } else { held }; return held;`, true},
		{"if-let-nested-variant-borrowed-arm", "own held: Held, other: Held, k: Option[Option[i32]]", "Held", `held = if let Some(Some(n)) = k { step(held, n) } else { other }; return held;`, true},
		{"if-let-tuple-borrowed-binder", "own held: Held, pair: (Held, i32)", "Held", `held = if let (inner, 1) = pair { inner } else { held }; return held;`, true},
		{"match-tuple-borrowed-binder", "own held: Held, pair: (Held, i32)", "Held", `held = match (pair) { (inner, 1) => inner, _ => held }; return held;`, true},
		{"match-tuple-borrowed-arm", "own held: Held, other: Held, k: (i32, i32)", "Held", `held = match (k) { (1, n) => step(held, n), _ => other }; return held;`, true},
		{"if-let-tuple-payload-after-move", "own held: Held, k: Option[(i32, i32)]", "i32", `let next = if let Some((1, n)) = k { step(held, n) } else { held }; return next.n + held.n;`, true},

		{"match-struct", "own held: Held, p: Pair", "Held", `held = match (p) { Pair { a: 1, b } => step(held, b), Pair { a, b: 3 } => step(held, a), _ => held }; return held;`, false},
		{"match-struct-arm-exits", "own held: Held, p: Pair", "Held", `held = match (p) { Pair { a: 1, b } => step(held, b), _ => { exit(3); } }; return held;`, false},
		{"match-variant-arm-exits", "own held: Held, k: Option[i32]", "Held", `held = match (k) { Some(n) => step(held, n), None => { exit(3); } }; return held;`, false},
		{"match-tuple-arm-returns", "own held: Held, k: (i32, i32)", "Held", `held = match (k) { (1, n) => step(held, n), _ => { return held; } }; return held;`, false},
		{"match-struct-arm-continues", "own held: Held, ps: Pair[]", "Held", `for p in ps { held = match (p) { Pair { a: 1, b } => step(held, b), _ => { continue; } }; } return held;`, false},
		{"match-variant-arm-returns-borrowed", "own held: Held, other: Held, k: Option[i32]", "own Held", `held = match (k) { Some(n) => step(held, n), None => { return other; } }; return held;`, true},
		{"match-variant-arm-breaks", "own held: Held, ks: Option[i32][]", "Held", `for k in ks { held = match (k) { Some(n) => step(held, n), None => { break; } }; } return held;`, false},
		{"match-struct-arm-returns-borrowed", "own held: Held, other: Held, p: Pair", "own Held", `held = match (p) { Pair { a: 1, b } => step(held, b), _ => { return other; } }; return held;`, true},
		{"if-branch-exits", "own held: Held, on: bool", "Held", `held = if (on) { step(held, 1) } else { exit(3); }; return held;`, false},
		{"if-branch-exits-other-borrows", "own held: Held, other: Held, on: bool", "Held", `held = if (on) { other } else { exit(3); }; return held;`, true},
		{"match-struct-one-arm", "own held: Held, p: Pair", "Held", `held = match (p) { Pair { a, b } => step(held, a + b) }; return held;`, false},
		{"match-struct-returned", "own held: Held, p: Pair", "own Held", `return match (p) { Pair { a: 1, b } => step(held, b), _ => step(held, 2) };`, false},
		{"match-struct-statement", "own held: Held, p: Pair", "i32", `let n = 0; match (p) { Pair { a: 1, b } => { n = step(held, b).n; }, _ => { n = step(held, 1).n; } } return n;`, false},
		{"match-struct-guard", "own held: Held, p: Pair", "Held", `return match (p) { Pair { a, b } when a > b => step(held, b), _ => step(held, 2) };`, false},
		{"match-struct-nested", "own held: Held, m: Maybe", "Held", `held = match (m) { Maybe { o: Some(1), b } => step(held, b), _ => held }; return held;`, false},
		{"match-struct-local", "p: Pair", "Held", `let held = Held { out: [], n: 3 }; return match (p) { Pair { a: 1, b } => step(held, b), _ => step(held, 2) };`, false},
		{"match-struct-owned-binder", "own held: Held, own k: Kept", "Held", `held = match (k) { Kept { a: 1, held: inner } => inner, _ => held }; return held;`, false},
		{"match-struct-borrowed-binder", "own held: Held, k: Kept", "Held", `held = match (k) { Kept { a: 1, held: inner } => inner, _ => held }; return held;`, true},
		{"match-struct-borrowed-arm", "own held: Held, other: Held, p: Pair", "Held", `held = match (p) { Pair { a: 1, b } => step(held, b), _ => other }; return held;`, true},
		{"match-struct-after-move", "own held: Held, p: Pair", "i32", `match (p) { Pair { a: 1, b } => { let next = step(held, b); }, _ => {} } return held.n;`, true},
		{"match-struct-guard-takes", "own held: Held, p: Pair", "Held", `return match (p) { Pair { a, b } when few(held) => step(Held { out: [], n: a }, b), _ => step(held, 2) };`, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			source := ownedValueMatchDecls + "function work(" + tc.params + "): " + tc.result + " { " + tc.body + " } function main(): i32 { return 0; }"
			check := func(label string, ds []driverDiag) {
				t.Helper()
				if !tc.reject && len(ds) == 0 {
					return
				}
				if tc.reject {
					for _, d := range ds {
						if d.code == "E050" || d.code == "E051" {
							return
						}
					}
				}
				t.Fatalf("%s: reject=%v, diagnostics=%v", label, tc.reject, ds)
			}
			command := exec.Command(bin)
			if len(runner) > 0 {
				command = exec.Command(runner[0], append(append([]string{}, runner[1:]...), bin)...)
			}
			command.Stdin = strings.NewReader(source)
			check("self-host", driverDiags(runCheckerDriver(t, command, tc.name)))
		})
	}
}

func TestSelfHostOwnedValueMatchX86_64(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/checker_codes_run.fern")
	bin := buildSelfHostBin(t, gcc, dir, "drivers/checker_codes_run.fern", "owned_value_match_checker")
	ownedValueMatchCases(t, bin, runner, dir)
}

func TestSelfHostOwnedValueMatchWasm(t *testing.T) {
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/checker_codes_run.fern")
	bin := buildSelfHostBinFor(t, dir, "drivers/checker_codes_run.fern", "owned_value_match_checker.wasm", e2eharness.TargetWasm32Wasi)
	ownedValueMatchCases(t, bin, []string{e2eharness.Wasmtime(t), "run"}, dir)
}

func TestSelfHostOwnedValueMatchRuns(t *testing.T) {
	cli := buildSelfHostCLI(t)
	source := ownedValueMatchDecls + `
import "std/process";

function work(own wrapper: Wrapper): i32 {
 let Wrapper { state, selected } = wrapper;
 return match (selected) { None => consume(state), Some(value) => if (value > 1) { consume(state) } else { consume(state) } };
}
function main(): i32 {
 let a = work(Wrapper { state: State { values: [process.arguments().len(), 2] }, selected: None });
 let b = work(Wrapper { state: State { values: [process.arguments().len(), 2, 3] }, selected: Some(1) });
 let c = work(Wrapper { state: State { values: [process.arguments().len()] }, selected: Some(2) });
 let d = take_bytes(copied([1u8]).with(0, 2u8).append(3u8));
 let e = take_bytes(copied([1u8]).truncate(0));
 return if (a == 2 && b == 3 && c == 1 && d == 2 && e == 0) { 0 } else { 1 };
}`

	runOwnedValueProgram(t, cli, source)
}

func runOwnedValueProgram(t *testing.T, cli *selfHostCLI, source string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			var command *exec.Cmd
			if target == "wasm32-wasi" {
				command = exec.Command(e2eharness.Wasmtime(t), "run", cli.wasmComponent(t, path, "FERN_STRICT_IR=1"))
			} else {
				command = runX86_64Bin(cli.runner, cli.x86Binary(t, path, "FERN_STRICT_IR=1", "FERN_SANITIZE=1"))
			}
			if output, err := command.CombinedOutput(); err != nil {
				t.Fatalf("%s: %v\n%s", target, err, output)
			}
		})
	}
}

// A value `if let` and a value match on a tuple replace an `own` binding.
func TestSelfHostOwnedValueIfLetRuns(t *testing.T) {
	cli := buildSelfHostCLI(t)
	source := ownedValueMatchDecls + `
import "std/process";

function by_variant(own held: Held, k: Option[i32]): Held {
 held = if let Some(n) = k { step(held, n) } else { step(held, 1) };
 return held;
}
function by_tuple_payload(own held: Held, k: Option[(i32, i32)]): Held {
 held = if let Some((1, n)) = k { step(held, n) } else { held };
 return held;
}
function by_nested_variant(own held: Held, k: Option[Option[i32]]): Held {
 held = if let Some(Some(n)) = k { step(held, n) } else { held };
 return held;
}
function by_tuple(own held: Held, k: (i32, i32)): Held {
 held = if let (1, n) | (n, 1) = k { step(held, n) } else { held };
 return held;
}
function by_tuple_match(own held: Held, k: (i32, i32)): Held {
 held = match (k) { (1, n) => step(held, n), (2, n) => step(held, n + 1), _ => held };
 return held;
}
function fresh(): Held {
 return Held { out: [], n: 9 + process.arguments().len() - process.arguments().len() };
}
function main(): i32 {
 let a = by_variant(fresh(), Some(5)).n == 5 && by_variant(fresh(), None).n == 1;
 let b = by_tuple_payload(fresh(), Some((1, 7))).n == 7 && by_tuple_payload(fresh(), Some((2, 7))).n == 9 && by_tuple_payload(fresh(), None).n == 9;
 let c = by_nested_variant(fresh(), Some(Some(4))).n == 4 && by_nested_variant(fresh(), Some(None)).n == 9;
 let d = by_tuple(fresh(), (1, 3)).n == 3 && by_tuple(fresh(), (6, 1)).n == 6 && by_tuple(fresh(), (2, 2)).n == 9;
 let e = by_tuple_match(fresh(), (1, 3)).n == 3 && by_tuple_match(fresh(), (2, 3)).n == 4 && by_tuple_match(fresh(), (5, 5)).n == 9;
 return if (a && b && c && d && e) { 0 } else { 1 };
}`
	runOwnedValueProgram(t, cli, source)
}

// Two arms of a match on a struct can take one owned value, and an arm can
// leave without a value.
func TestSelfHostOwnedStructMatchRuns(t *testing.T) {
	cli := buildSelfHostCLI(t)
	source := ownedValueMatchDecls + `
import "std/process";

function by_struct(own held: Held, p: Pair): Held {
 held = match (p) { Pair { a: 1, b } => step(held, b), Pair { a, b: 3 } => step(held, a), _ => held };
 return held;
}
function by_guard(own held: Held, p: Pair): Held {
 return match (p) { Pair { a, b } when a > b => step(held, b), _ => step(held, 2) };
}
function by_nested(own held: Held, m: Maybe): Held {
 held = match (m) { Maybe { o: Some(1), b } => step(held, b), _ => held };
 return held;
}
function by_statement(own held: Held, p: Pair): i32 {
 let n = 0;
 match (p) { Pair { a: 1, b } => { n = step(held, b).n; }, _ => { n = step(held, 1).n; } }
 return n;
}
function by_local(p: Pair): Held {
 let held = fresh();
 return match (p) { Pair { a: 1, b } => step(held, b), _ => step(held, 2) };
}
function by_binder(own held: Held, own k: Kept): Held {
 held = match (k) { Kept { a: 1, held: inner } => inner, _ => held };
 return held;
}
function to_break(own held: Held, ps: Pair[]): Held {
 for p in ps { held = match (p) { Pair { a: 1, b } => step(held, b), _ => { break; } }; }
 return held;
}
function to_continue(own held: Held, ts: (i32, i32)[]): Held {
 for t in ts { held = match (t) { (1, b) => step(held, b), _ => { continue; } }; }
 return held;
}
function to_return(own held: Held, k: Option[i32]): Held {
 held = match (k) { Some(n) => step(held, n), None => { return held; } };
 let next = held.n + 1;
 return step(held, next);
}
function fresh(): Held {
 return Held { out: [], n: 9 + process.arguments().len() - process.arguments().len() };
}
function main(): i32 {
 let a = by_struct(fresh(), Pair { a: 1, b: 7 }).n == 7 && by_struct(fresh(), Pair { a: 6, b: 3 }).n == 6 && by_struct(fresh(), Pair { a: 6, b: 6 }).n == 9;
 let b = by_guard(fresh(), Pair { a: 5, b: 4 }).n == 4 && by_guard(fresh(), Pair { a: 4, b: 5 }).n == 2;
 let c = by_nested(fresh(), Maybe { o: Some(1), b: 8 }).n == 8 && by_nested(fresh(), Maybe { o: Some(2), b: 8 }).n == 9 && by_nested(fresh(), Maybe { o: None, b: 8 }).n == 9;
 let d = by_statement(fresh(), Pair { a: 1, b: 7 }) == 7 && by_statement(fresh(), Pair { a: 2, b: 7 }) == 1;
 let e = by_local(Pair { a: 1, b: 7 }).n == 7 && by_local(Pair { a: 3, b: 7 }).n == 2;
 let f = by_binder(fresh(), Kept { a: 1, held: step(fresh(), 5) }).n == 5 && by_binder(fresh(), Kept { a: 2, held: step(fresh(), 5) }).n == 9;
 let g = to_break(fresh(), [Pair { a: 1, b: 7 }, Pair { a: 2, b: 5 }, Pair { a: 1, b: 8 }]).n == 7;
 let h = to_continue(fresh(), [(1, 7), (2, 5), (1, 8), (3, 1)]).n == 8;
 let i = to_return(fresh(), Some(4)).n == 5 && to_return(fresh(), None).n == 9;
 return if (a && b && c && d && e && f && g && h && i) { 0 } else { 1 };
}`
	runOwnedValueProgram(t, cli, source)
}
