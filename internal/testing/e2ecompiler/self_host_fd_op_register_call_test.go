package e2ecompiler

import (
	"bytes"
	"fmt"
	"os/exec"
	"path/filepath"
	"testing"
)

func fdOpRegisterCallSource(dir string) string {
	return fmt.Sprintf(`function main(): i32 {
    match (open_writer(%[1]q)) {
        Err(_) => { return 1; },
        Ok(w) => {
            match (w.write("0123456789")) { Ok(_) => {}, Err(_) => { return 2; } }
            match (w.fsync()) { Ok(_) => {}, Err(_) => { return 3; } }
            match (w.fdatasync()) { Ok(_) => {}, Err(_) => { return 4; } }
            match (w.syncfs()) { Ok(_) => {}, Err(_) => { return 5; } }
            match (w.stat()) {
                Ok(s) => { if (s.size != 10i64) { return 6; } },
                Err(_) => { return 7; }
            }
            match (w.flags()) { Ok(_) => {}, Err(_) => { return 8; } }
            match (w.drop_cache(0i64, 0i64)) { Ok(_) => {}, Err(_) => { return 9; } }
            match (w.drop_cache(0i64, 0i64 - 1i64)) { Ok(_) => { return 10; }, Err(_) => {} }
            match (w.dup_onto(9)) { Ok(_) => {}, Err(_) => { return 11; } }
            match (w.dup_onto(0 - 1)) { Ok(_) => { return 12; }, Err(_) => {} }
            let _ = w.close();
        }
    }
    sync();
    return 0;
}
`, filepath.Join(dir, "file"))
}

var fdOpHelpers = []string{"fd_fsync", "fd_fdatasync", "fd_syncfs", "fd_stat", "fd_flags", "fd_drop_cache", "fd_dup_onto", "sync"}

// Each helper gets its operands in registers. A call of the stack entry
// shows that the emitter captured a stack arm.
func checkRegisterCalls(t *testing.T, asm []byte, call string, helpers []string) {
	t.Helper()
	for _, helper := range helpers {
		sym := call + " __fn___fern_" + helper
		if !bytes.Contains(asm, []byte(sym+".r\n")) {
			t.Errorf("no `%s.r` in the emitted asm", sym)
		}
		if bytes.Contains(asm, []byte(sym+"\n")) {
			t.Errorf("`%s` calls the stack entry", sym)
		}
	}
}

func TestSelfHostFdOpRegisterCalls(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_ir_run.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/asm_ir_run.fern", "driver")
	asm := runCapture(t, gcc, runner, driverBin, []byte(fdOpRegisterCallSource(t.TempDir())))
	if len(asm) == 0 {
		t.Fatal("the compiler emitted 0 bytes")
	}
	checkRegisterCalls(t, asm, "call", fdOpHelpers)
	if len(runner) != 0 {
		return
	}
	progBin := buildBin(t, gcc, dir, "fd_op_prog", string(asm))
	run := exec.Command(progBin)
	_ = run.Run()
	if code := run.ProcessState.ExitCode(); code != 0 {
		t.Fatalf("exit = %d, want 0 (the code names the step in fdOpRegisterCallSource)", code)
	}
}

func TestSelfHostFdOpRegisterCallsArm64(t *testing.T) {
	arm64gcc, qemu := arm64Tooling(t)
	x86gcc, x86runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_ir_run.fern")
	driverBin := buildSelfHostBin(t, x86gcc, dir, "drivers/asm_ir_run.fern", "driver")
	asm := runCapture(t, x86gcc, x86runner, driverBin, []byte(fdOpRegisterCallSource(t.TempDir())), "-target", "arm64-linux")
	if len(asm) == 0 {
		t.Fatal("the compiler emitted 0 bytes")
	}
	checkRegisterCalls(t, asm, "bl", fdOpHelpers)
	progBin := buildBinArm64(t, arm64gcc, dir, "fd_op_prog", string(asm))
	run := runArm64Bin(qemu, progBin)
	_ = run.Run()
	if code := run.ProcessState.ExitCode(); code != 0 {
		t.Fatalf("exit = %d, want 0 (the code names the step in fdOpRegisterCallSource)", code)
	}
}
