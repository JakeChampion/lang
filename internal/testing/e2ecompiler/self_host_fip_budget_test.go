package e2ecompiler

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	// A record in an array keeps its box, so the fresh record allocates. A
	// record result does not: it goes to the lanes or to an area.
	fipUnpairedFbipSrc = `struct State { count: i32, total: i64, label: string, lo: i32, hi: i32 }
fbip function make(own rows: State[], n: i32): State[] {
	return rows.with(0, State { count: n, total: 0 as i64, label: "boxed", lo: n, hi: n });
}
function main(): i32 { let rows: State[] = [State { count: 0, total: 0 as i64, label: "none", lo: 0, hi: 0 }]; return make(rows, 3)[0].count; }
`
	fipUnpairedFipSrc = `struct State { count: i32, total: i64, label: string, lo: i32, hi: i32 }
fip function make(own rows: State[], n: i32): State[] {
	return rows.with(0, State { count: n, total: 0 as i64, label: "boxed", lo: n, hi: n });
}
function main(): i32 { let rows: State[] = [State { count: 0, total: 0 as i64, label: "none", lo: 0, hi: 0 }]; return make(rows, 3)[0].count; }
`
	fipPairedSrc = `struct State { count: i32, total: i64 }
fip function bump(own s: State): State {
	return State { ...s, count: s.count + 1 };
}
function main(): i32 { let s: State = bump(State { count: 0, total: 0 as i64 }); return s.count; }
`
	fipGradedSrc = `struct State { count: i32, total: i64 }
fip(1) function make(n: i32): State {
	return State { count: n, total: 0 as i64 };
}
function main(): i32 { return make(3).count; }
`
	fipArrayFieldSpreadSrc = `struct S { xs: i64[], n: i32 }
fbip function two(own s: S, k: i32): S {
	if (k > 0) { return S { ...s, n: s.n + k }; }
	return S { ...s, n: s.n - 1 };
}
function main(): i32 { let s: S = two(S { xs: [1, 2], n: 0 }, 1); return s.n; }
`
	fipNoClaimSrc = `struct State { count: i32, total: i64 }
function make(n: i32): State {
	return State { count: n, total: 0 as i64 };
}
function main(): i32 { return make(3).count; }
`
	fipOwnedMapSrc = `import "std/array";
fip function dbl(x: i32): i32 { return x * 2; }
fip function twice(own xs: i32[]): i32[] { return xs.map((x: i32): i32 => dbl(x)); }
function main(): i32 { return twice([1, 2]).len(); }
`
)

func TestSelfHostCompilePathEnforcesFipBudget(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	if len(runner) != 0 {
		t.Skip("CLI driver test runs only natively (argv paths)")
	}
	dir := writeSelfHostAsmProject(t)
	copySelfHostDriver(t, dir, "fern.fern")
	fernBin := buildSelfHostBin(t, gcc, dir, "fern.fern", "fern")

	stdlibRoot, err := filepath.Abs("../../stdlib")
	if err != nil {
		t.Fatalf("abs stdlib root: %v", err)
	}

	compile := func(t *testing.T, target, src string) (string, int) {
		t.Helper()
		caseDir := t.TempDir()
		srcPath := filepath.Join(caseDir, "main.fern")
		if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
			t.Fatalf("write src: %v", err)
		}
		cmd := exec.Command(fernBin, "-target", target,
			"-o", filepath.Join(caseDir, "out"), srcPath, stdlibRoot)
		out, _ := cmd.CombinedOutput()
		return string(out), cmd.ProcessState.ExitCode()
	}

	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			for _, tc := range []struct{ name, src, kw string }{
				{"unpaired fbip", fipUnpairedFbipSrc, "`fbip` function"},
				{"unpaired fip", fipUnpairedFipSrc, "`fip` function"},
				{"owned map without an in-place shape", fipOwnedMapSrc, "R7 writes a map in place only"},
			} {
				t.Run(tc.name, func(t *testing.T) {
					out, code := compile(t, target, tc.src)
					if code == 0 {
						t.Fatalf("compiled an un-paired construction, want E068\n%s", out)
					}
					if !strings.Contains(out, "E068") {
						t.Errorf("refusal is not E068:\n%s", out)
					}
					if !strings.Contains(out, tc.kw) {
						t.Errorf("refusal does not name %s:\n%s", tc.kw, out)
					}
					if !strings.Contains(out, "un-reused allocation site") {
						t.Errorf("refusal does not name the un-paired site:\n%s", out)
					}
				})
			}

			eventLoop, err := os.ReadFile("../../../examples/fip/event_loop_fbip.fern")
			if err != nil {
				t.Fatalf("read event_loop_fbip: %v", err)
			}
			for _, tc := range []struct{ name, src string }{
				{"paired rebuild", fipPairedSrc},
				{"paired array-field spread", fipArrayFieldSpreadSrc},
				{"event_loop_fbip", string(eventLoop)},
				{"graded claim", fipGradedSrc},
				{"scalar result holds fip without a donor", strings.Replace(fipNoClaimSrc, "function make", "fip function make", 1)},
				{"scalar result holds fbip without a donor", strings.Replace(fipNoClaimSrc, "function make", "fbip function make", 1)},
				{"no claim, no budget", fipNoClaimSrc},
			} {
				t.Run(tc.name, func(t *testing.T) {
					out, code := compile(t, target, tc.src)
					if code != 0 {
						t.Fatalf("a claim that holds was refused (exit %d):\n%s", code, out)
					}
					if strings.Contains(out, "E068") {
						t.Errorf("E068 reported for a claim that holds:\n%s", out)
					}
				})
			}
		})
	}
}

func TestSelfHostPerUnitEmitEnforcesFipBudget(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := writeSelfHostAsmProject(t)
	copySelfHostFiles(t, dir, "asm_arm64_ir.fern", "drivers/asm_ir_run.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/asm_ir_run.fern", "airun")

	for _, unit := range []string{"entry", "lib"} {
		t.Run(unit, func(t *testing.T) {
			var cmd *exec.Cmd
			args := []string{"-ir-unit", unit}
			if len(runner) == 0 {
				cmd = exec.Command(driverBin, args...)
			} else {
				cmd = exec.Command(runner[0], append(append(append([]string{}, runner[1:]...), driverBin), args...)...)
			}
			cmd.Stdin = bytes.NewReader([]byte(fipUnpairedFbipSrc))
			out, _ := cmd.CombinedOutput()
			if !strings.Contains(string(out), "E068") {
				t.Errorf("-ir-unit %s accepted an un-paired `fbip` claim (exit %d):\n%s",
					unit, cmd.ProcessState.ExitCode(), out)
			}
		})
	}
}

func TestSelfHostRoutingProbeAnswersWhereEmitRefuses(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/wasm_run.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/wasm_run.fern", "wasm_run")

	run := func(t *testing.T, args ...string) (string, string, int) {
		t.Helper()
		var cmd *exec.Cmd
		if len(runner) == 0 {
			cmd = exec.Command(driverBin, args...)
		} else {
			cmd = exec.Command(runner[0], append(append(append([]string{}, runner[1:]...), driverBin), args...)...)
		}
		cmd.Stdin = bytes.NewReader([]byte(fipUnpairedFbipSrc))
		var ob, eb bytes.Buffer
		cmd.Stdout = &ob
		cmd.Stderr = &eb
		_ = cmd.Run()
		return ob.String(), eb.String(), cmd.ProcessState.ExitCode()
	}

	out, errs, code := run(t, "-decide")
	if code != 0 {
		t.Errorf("the routing probe exited %d instead of answering:\n%s%s", code, out, errs)
	}
	if strings.Contains(out+errs, "E068") {
		t.Errorf("the routing probe refused instead of answering:\n%s%s", out, errs)
	}
	if v := strings.TrimSpace(out); v != "ir" && v != "refused" {
		t.Errorf("the routing probe printed %q, not a verdict", v)
	}

	out, errs, code = run(t)
	if code == 0 {
		t.Errorf("the wasm emit path compiled an un-paired `fbip` claim:\n%s", out)
	}
	if !strings.Contains(out+errs, "E068") {
		t.Errorf("the wasm emit path's refusal is not E068:\n%s%s", out, errs)
	}
}
