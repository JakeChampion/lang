package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

var auditPlatformCases = []struct {
	name string
	src  string
	exit int
}{
	{"env-unset-none", `function main(): i32 { match (env("FERN_AUDIT_UNSET_ZZZ")) { Some(v) => { return 1; }, None => { return 9; } } }`, 9},
	{"now-unix-ms-epoch", `import "std/clock";
function main(): i32 { let t: i64 = clock.unix_millis(); if (t > 1600000000000) { return 7; } return 1; }`, 7},
	{"monotonic-ns-nondecreasing", `import "std/clock";
function main(): i32 { let a: i64 = clock.monotonic_nanos(); let b: i64 = clock.monotonic_nanos(); if (b >= a) { return 7; } return 1; }`, 7},
	{"sleep-ms", `function main(): i32 { sleep_ms(1); return 5; }`, 5},
	{"random-bytes-len", `function main(): i32 { let b: u8[] = random_bytes(16); return b.len(); }`, 16},
	{"random-i32-usable", `function main(): i32 { let x: i32 = random_i32(); if (x == x) { return 7; } return 1; }`, 7},
}

func TestSelfHostAuditPlatformX86_64(t *testing.T) {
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

	for _, tc := range auditPlatformCases {
		t.Run(tc.name, func(t *testing.T) {
			asm := runCapture(t, gcc, runner, driverBin, []byte(tc.src))
			if len(asm) == 0 {
				t.Fatal("self-host compiler emitted 0 bytes")
			}
			progBin := buildBin(t, gcc, dir, tc.name, string(asm))
			var cmd *exec.Cmd
			if len(runner) == 0 {
				cmd = exec.Command(progBin)
			} else {
				cmd = exec.Command(runner[0], append(runner[1:], progBin)...)
			}
			_ = cmd.Run()
			if code := cmd.ProcessState.ExitCode(); code != tc.exit {
				t.Errorf("%s exited %d, want %d", tc.name, code, tc.exit)
			}
		})
	}
}
