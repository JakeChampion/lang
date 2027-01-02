package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// A move in an arm of an if or match expression is a last use when the arm
// leaves the function after it (#19801).
const ownedDivergingArmDecls = `struct Box { v: i32[] }
function take(own b: Box): i32 { return b.v.len(); }
`

func ownedDivergingArmCases(t *testing.T, bin string, runner []string) {
	t.Helper()
	cases := []struct {
		name, body string
		reject     bool
	}{
		{"if-return", `let a=Box {v:[1]};let n=if(a.v.len()==3) {let d=take(a);return d;} else {4};return take(a)+n;`, false},
		{"match-return", `let a=Box {v:[1]};let n=match(a.v.len()) {3=>{let d=take(a);return d;},_=>4};return take(a)+n;`, false},
		{"if-later-return", `let a=Box {v:[1]};let n=if(a.v.len()==3) {let d=take(a);let e=d+1;return e;} else {4};return take(a)+n;`, false},
		{"if-no-return", `let a=Box {v:[1]};let n=if(a.v.len()==3) {let d=take(a);d} else {4};return take(a)+n;`, true},
		{"read-before-return", `let a=Box {v:[1]};let n=if(a.v.len()==3) {let d=take(a);let e=a.v.len();return d+e;} else {4};return take(a)+n;`, true},
		{"break-before-return", `let a=Box {v:[1]};while(true) {let n=if(a.v.len()==3) {let d=take(a);if(d>0) {break;} return d;} else {4};} return take(a);`, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			source := ownedDivergingArmDecls + "function work(): i32 { " + tc.body + " } function main(): i32 { return 0; }"
			command := exec.Command(bin)
			if len(runner) > 0 {
				command = exec.Command(runner[0], append(append([]string{}, runner[1:]...), bin)...)
			}
			command.Stdin = strings.NewReader(source)
			ds := driverDiags(runCheckerDriver(t, command, tc.name))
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
			t.Fatalf("reject=%v, diagnostics=%v", tc.reject, ds)
		})
	}
}

func TestSelfHostOwnedDivergingArmX86_64(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/checker_codes_run.fern")
	bin := buildSelfHostBin(t, gcc, dir, "drivers/checker_codes_run.fern", "owned_diverging_arm_checker")
	ownedDivergingArmCases(t, bin, runner)
}

func TestSelfHostOwnedDivergingArmWasm(t *testing.T) {
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/checker_codes_run.fern")
	bin := buildSelfHostBinFor(t, dir, "drivers/checker_codes_run.fern", "owned_diverging_arm_checker.wasm", e2eharness.TargetWasm32Wasi)
	ownedDivergingArmCases(t, bin, []string{e2eharness.Wasmtime(t), "run"})
}

func TestSelfHostOwnedDivergingArmRuns(t *testing.T) {
	cli := buildSelfHostCLI(t)
	source := ownedDivergingArmDecls + `
import "std/process";

function by_if(k: i32): i32 {
 let a = Box { v: [k, 2, 3] };
 let n = if (a.v[0] == 3) { let d = take(a); return d * 10; } else { 4 };
 return take(a) + n;
}
function by_match(k: i32): i32 {
 let a = Box { v: [k, 2] };
 let n = match (a.v[0]) { 3 => { let d = take(a); return d * 10; }, _ => 5 };
 return take(a) + n;
}
function main(): i32 {
 let k = process.arguments().len() + 2;
 if (by_if(k) != 30 || by_if(k + 1) != 7) { return 1; }
 if (by_match(k) != 20 || by_match(k + 1) != 7) { return 2; }
 return 0;
}
`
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
