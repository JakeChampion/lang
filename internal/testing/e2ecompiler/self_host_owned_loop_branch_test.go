package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// A local that a loop body declares ends with the body. The next turn of the
// loop does not read it, so a read in a different branch does not follow a
// move of it (#21769). Box has a method that takes its receiver, so the
// checker must prove each move.
const ownedLoopBranchDecls = `struct Box { values: u8[] }
function take(own box: Box): Box { let Box { values } = box; return Box { values: values.append(1u8) }; }
function (own box: Box) step(): Box { let Box { values } = box; return Box { values: values.append(2u8) }; }
function both(own a: Box, own b: Box): Box { return a; }
function pair(own box: Box): (Box, i32) { let Box { values } = box; return (Box { values: values.append(3u8) }, 1); }
struct Pack { box: Box, n: i64 }
`

func ownedLoopBranchCases(t *testing.T, bin string, runner []string) {
	t.Helper()
	const turn = `while (flag) { let next = take(now); `
	// A branch that returns has no run that goes on, so the other branch gives
	// the local its new value for the next turn (#21770).
	const apart = `let m = Pack { box: now, n: 0 }; while (flag) { let Pack { box: c, n } = m; let (after, k) = pair(c); `
	const whole = ` } let Pack { box: last, .. } = m; return last;`
	cases := []struct{ name, body, want string }{
		{"return-in-else", apart + `if (other) { m = Pack { box: after, n: n }; } else { return after; }` + whole, ""},
		{"return-in-arm", apart + `match (opt) { Some(d) => { m = Pack { box: after, n: n + d }; }, None => { return after; } }` + whole, ""},
		{"return-in-let-else", apart + `let Some(d) = opt else { return after; }; m = Pack { box: after, n: n + d };` + whole, ""},
		{"continue-in-let-else", apart + `let Some(d) = opt else { continue; }; m = Pack { box: after, n: n + d };` + whole, "E051"},
		{"break-in-let-else", apart + `let Some(d) = opt else { break; }; m = Pack { box: after, n: n + d };` + whole, "E051"},
		{"arm-without-a-value", apart + `match (opt) { Some(d) => { m = Pack { box: after, n: n + d }; }, None => { let z = k; } }` + whole, "E051"},
		{"no-else", apart + `if (other) { m = Pack { box: after, n: n }; }` + whole, "E051"},
		{"statement-name-first", turn + `if (other) { now = next; } else { now = take(next); } } return now;`, ""},
		{"statement-call-first", turn + `if (other) { now = take(next); } else { now = next; } } return now;`, ""},
		{"statement-names", turn + `if (other) { now = next; } else { now = next; } } return now;`, ""},
		{"for-each", `for i in 0..3 { let next = take(now); if (other) { now = next; } else { now = take(next); } } return now;`, ""},
		{"value-name-first", turn + `now = if (other) { next } else { take(next) }; } return now;`, ""},
		{"value-names", turn + `now = if (other) { next } else { next }; } return now;`, ""},
		{"value-nested", turn + `now = if (other) { if (flag) { next } else { take(next) } } else { next }; } return now;`, ""},
		{"value-local", turn + `let after = if (other) { next } else { take(next) }; now = after; } return now;`, ""},
		{"value-unpack", turn + `let (after, k) = if (other) { pair(next) } else { (next, 0) }; now = after; } return now;`, ""},
		{"value-receiver", turn + `let (after, k) = if (other) { (next.step(), 1) } else { (next, 0) }; now = after; } return now;`, ""},
		{"inner-loop", turn + `for i in 0..2 { if (other) { now = next; } else { now = take(next); } } } return now;`, "E051"},
		{"read-after", turn + `now = if (other) { next } else { take(next) }; let n = next.values[0]; } return now;`, "E051"},
		{"outer-local", `let keep = Box { values: [2u8] }; ` + turn + `now = if (other) { next } else { keep }; } return now;`, "E051"},
		{"outer-local-value", `let keep = Box { values: [2u8] }; ` + turn + `let after = if (other) { next } else { keep }; now = after; } return now;`, "E051"},
		{"two-holders", turn + `let after = if (other) { next } else { take(next) }; now = both(after, next); } return now;`, "E051"},
		{"borrowed-parameter", turn + `now = if (other) { next } else { lent }; } return now;`, "E051"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			source := ownedLoopBranchDecls + `function work(flag: boolean, other: boolean, lent: Box, opt: Option[i64]): Box { let box = Box { values: [1u8] }; let first = box.values[0]; let now = box; ` + tc.body + ` } function main(): i32 { return 0; }`
			command := exec.Command(bin)
			if len(runner) > 0 {
				command = exec.Command(runner[0], append(append([]string{}, runner[1:]...), bin)...)
			}
			command.Stdin = strings.NewReader(source)
			ds := driverDiags(runCheckerDriver(t, command, tc.name))
			if tc.want == "" && len(ds) == 0 {
				return
			}
			for _, d := range ds {
				if tc.want != "" && d.code == tc.want {
					return
				}
			}
			t.Fatalf("want %q, got %v", tc.want, ds)
		})
	}
}

func TestSelfHostOwnedLoopBranchX86_64(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/checker_codes_run.fern")
	bin := buildSelfHostBin(t, gcc, dir, "drivers/checker_codes_run.fern", "owned_loop_branch_checker")
	ownedLoopBranchCases(t, bin, runner)
}

func TestSelfHostOwnedLoopBranchWasm(t *testing.T) {
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/checker_codes_run.fern")
	bin := buildSelfHostBinFor(t, dir, "drivers/checker_codes_run.fern", "owned_loop_branch_checker.wasm", e2eharness.TargetWasm32Wasi)
	ownedLoopBranchCases(t, bin, []string{e2eharness.Wasmtime(t), "run"})
}

// The program moves a local of a loop in each kind of branch. Each call adds
// one byte, so the length of the result counts the calls.
func TestSelfHostOwnedLoopBranchRuns(t *testing.T) {
	cli := buildSelfHostCLI(t)
	source := ownedLoopBranchDecls + `function work(turns: i32): Box {
  let box = Box { values: [] };
  let first = box.values.len();
  let now = box;
  for i in 0..turns {
    let next = take(now);
    let after = if (i % 2 == 0) { next } else { next.step() };
    let (last, k) = if (i % 3 == 0) { pair(after) } else { (after, 0) };
    if (k + first > 0) { now = last; } else { now = take(last); }
  }
  return now;
}
function packed(turns: i64): Box {
  let m = Pack { box: Box { values: [] }, n: 0 };
  loop {
    let Pack { box: c, n } = m;
    let (after, k) = pair(c);
    if (n < turns) { m = Pack { box: after, n: n + 1 }; } else { return after; }
  }
}
function main(): i32 {
  return work(6).values.len() - 15 + packed(4).values.len() - 5;
}`
	path := filepath.Join(t.TempDir(), "main.fern")
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"x86-64-linux", "wasm32-wasi", "interpreter"} {
		t.Run(target, func(t *testing.T) {
			var command *exec.Cmd
			switch target {
			case "wasm32-wasi":
				command = exec.Command(e2eharness.Wasmtime(t), "run", cli.wasmComponent(t, path, "FERN_STRICT_IR=1"))
			case "interpreter":
				command = runX86_64Bin(cli.runner, cli.bin, "-interp", path, cli.stdlib)
			default:
				command = runX86_64Bin(cli.runner, cli.x86Binary(t, path, "FERN_STRICT_IR=1", "FERN_SANITIZE=1"))
			}
			if output, err := command.CombinedOutput(); err != nil {
				t.Fatalf("%s: %v\n%s", target, err, output)
			}
		})
	}
}
