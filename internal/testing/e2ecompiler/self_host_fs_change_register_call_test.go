package e2ecompiler

import (
	"bytes"
	"fmt"
	"os/exec"
	"path/filepath"
	"testing"
)

func fsChangeRegisterCallSource(dir string) string {
	return fmt.Sprintf(`function main(): i32 {
    match (write_file(%[1]q, "0123456789")) { Ok(_) => {}, Err(_) => { return 1; } }
    match (truncate(%[1]q, 4i64)) { Ok(_) => {}, Err(_) => { return 2; } }
    match (stat(%[1]q)) {
        Ok(s) => { if (s.size != 4i64) { return 3; } },
        Err(_) => { return 4; }
    }
    match (set_file_times(%[1]q, 1600000000, 11, 1600000001, 22, 0)) { Ok(_) => {}, Err(_) => { return 5; } }
    match (stat(%[1]q)) {
        Ok(s) => { if (s.atime != 1600000000i64 || s.atime_nsec != 11i64 || s.mtime != 1600000001i64 || s.mtime_nsec != 22i64) { return 6; } },
        Err(_) => { return 7; }
    }
    match (open_writer(%[2]q)) {
        Err(_) => { return 8; },
        Ok(w) => {
            match (w.set_times(1650000000, 123456789, 1650000001, 987654321, 0)) { Ok(_) => {}, Err(_) => { return 9; } }
            let _ = w.close();
        }
    }
    match (stat(%[2]q)) {
        Ok(s) => { if (s.atime != 1650000000i64 || s.atime_nsec != 123456789i64 || s.mtime != 1650000001i64 || s.mtime_nsec != 987654321i64) { return 10; } },
        Err(_) => { return 11; }
    }
    match (mknod(%[3]q, 4534, 0, 0)) { Ok(_) => {}, Err(_) => { return 12; } }
    match (lstat(%[3]q)) {
        Ok(f) => { if (f.is_file || f.is_dir) { return 13; } },
        Err(_) => { return 14; }
    }
    match (chown_at(%[1]q, -1, -1, true)) { Ok(_) => {}, Err(_) => { return 15; } }
    match (chown_at(%[4]q, -1, -1, true)) { Ok(_) => { return 16; }, Err(_) => {} }
    return 0;
}
`, filepath.Join(dir, "file"), filepath.Join(dir, "stamped"), filepath.Join(dir, "fifo"), filepath.Join(dir, "absent"))
}

// truncate, mknod, chown_at, set_file_times and Writer.set_times pass their
// operands in registers. A call of the stack entry shows that the emitter
// captured a stack arm.
func checkFsChangeRegisterCalls(t *testing.T, asm []byte, call string) {
	t.Helper()
	for _, helper := range []string{"truncate", "mknod", "chown_at", "set_file_times", "writer_set_times"} {
		sym := call + " __fn___fern_" + helper
		if !bytes.Contains(asm, []byte(sym+".r\n")) {
			t.Errorf("no `%s.r` in the emitted asm", sym)
		}
		if bytes.Contains(asm, []byte(sym+"\n")) {
			t.Errorf("`%s` calls the stack entry", sym)
		}
	}
}

func TestSelfHostFsChangeRegisterCalls(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_ir_run.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/asm_ir_run.fern", "driver")
	asm := runCapture(t, gcc, runner, driverBin, []byte(fsChangeRegisterCallSource(t.TempDir())))
	if len(asm) == 0 {
		t.Fatal("the compiler emitted 0 bytes")
	}
	checkFsChangeRegisterCalls(t, asm, "call")
	if len(runner) != 0 {
		return
	}
	progBin := buildBin(t, gcc, dir, "fs_change_prog", string(asm))
	run := exec.Command(progBin)
	_ = run.Run()
	if code := run.ProcessState.ExitCode(); code != 0 {
		t.Fatalf("exit = %d, want 0 (the code names the step in fsChangeRegisterCallSource)", code)
	}
}

func TestSelfHostFsChangeRegisterCallsArm64(t *testing.T) {
	arm64gcc, qemu := arm64Tooling(t)
	x86gcc, x86runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_ir_run.fern")
	driverBin := buildSelfHostBin(t, x86gcc, dir, "drivers/asm_ir_run.fern", "driver")
	asm := runCapture(t, x86gcc, x86runner, driverBin, []byte(fsChangeRegisterCallSource(t.TempDir())), "-target", "arm64-linux")
	if len(asm) == 0 {
		t.Fatal("the compiler emitted 0 bytes")
	}
	checkFsChangeRegisterCalls(t, asm, "bl")
	progBin := buildBinArm64(t, arm64gcc, dir, "fs_change_prog", string(asm))
	run := runArm64Bin(qemu, progBin)
	_ = run.Run()
	if code := run.ProcessState.ExitCode(); code != 0 {
		t.Fatalf("exit = %d, want 0 (the code names the step in fsChangeRegisterCallSource)", code)
	}
}
