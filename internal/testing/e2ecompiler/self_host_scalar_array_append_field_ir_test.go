package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestSelfHostIRScalarArrayAppendFieldX86_64(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := writeSelfHostAsmProject(t)
	src, err := os.ReadFile("../../../compiler/drivers/asm_run.fern")
	if err != nil {
		t.Fatalf("read asm_run.fern: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "drivers/asm_run.fern"), src, 0o644); err != nil {
		t.Fatalf("write asm_run.fern: %v", err)
	}
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/asm_run.fern", "driver")

	for _, tc := range []struct {
		name string
		src  string
		want int
	}{
		{"append-local-i32-arr-field", `struct Acc { flags: i32[] }
function build(n: i32): Acc {
	let flags: i32[] = [];
	let i: i32 = 0;
	while (i < n) { flags = flags.append(i); i = i + 1; }
	return Acc { flags: flags.append(99) };
}
function main(): i32 {
	let a: Acc = build(4);
	let sum: i32 = 0; let j: i32 = 0;
	while (j < a.flags.len()) { sum = sum + a.flags[j]; j = j + 1; }
	return a.flags.len() + sum;
}`, 5 + (0 + 1 + 2 + 3 + 99)},

		{"with-param-i32-arr-field", `struct Acc { flags: i32[] }
function rebuild(flags: i32[], v: i32): Acc { return Acc { flags: flags.with(0, v) }; }
function main(): i32 {
	let base: i32[] = [10, 20, 30];
	let a: Acc = rebuild(base, 7);
	return a.flags.len() + a.flags[0] + a.flags[1] + a.flags[2];
}`, 3 + 7 + 20 + 30},

		{"dl-collect-stmt-shape", `struct SVar { x: i32 }
struct SDefer { action: Stm, on_error: i32 }
enum Stm { SVar(SVar), SDefer(SDefer) }
struct Acc { stmts: Stm[], actions: Stm[], flags: i32[] }
function collect(st: Stm, actions: Stm[], flags: i32[]): Acc {
	match (st) {
		SDefer(d) => {
			let one: Stm[] = [d.action];
			return Acc { stmts: one, actions: actions.append(d.action), flags: flags.append(d.on_error) };
		},
		_ => { let one: Stm[] = [st]; return Acc { stmts: one, actions: actions, flags: flags }; }
	}
}
function collect_list(stmts: Stm[], actions: Stm[], flags: i32[]): Acc {
	let acc: Stm[] = actions;
	let afl: i32[] = flags;
	let i: i32 = 0;
	while (i < stmts.len()) {
		let r: Acc = collect(stmts[i], acc, afl);
		acc = r.actions;
		afl = r.flags;
		i = i + 1;
	}
	return Acc { stmts: stmts, actions: acc, flags: afl };
}
function main(): i32 {
	let prog: Stm[] = [];
	prog = prog.append(SVar(SVar { x: 1 }));
	prog = prog.append(SDefer(SDefer { action: SVar(SVar { x: 2 }), on_error: 1 }));
	prog = prog.append(SDefer(SDefer { action: SVar(SVar { x: 3 }), on_error: 0 }));
	let r: Acc = collect_list(prog, [], []);
	return r.actions.len() * 10 + r.flags.len();
}`, 2*10 + 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			asm := runCapture(t, gcc, runner, driverBin, []byte(tc.src))
			if len(asm) == 0 {
				t.Fatalf("%s: driver produced no asm", tc.name)
			}
			progBin := buildBin(t, gcc, dir, "saaf_"+tc.name, string(asm))
			var cmd *exec.Cmd
			if len(runner) == 0 {
				cmd = exec.Command(progBin)
			} else {
				cmd = exec.Command(runner[0], append(runner[1:], progBin)...)
			}
			_ = cmd.Run()
			if code := cmd.ProcessState.ExitCode(); code != tc.want {
				t.Errorf("%s: exit %d, want %d", tc.name, code, tc.want)
			}
		})
	}
}
