package e2ecompiler

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"testing"
)

func openOpRegisterCallSource(dir string) string {
	return fmt.Sprintf(`function main(): i32 {
    let key: u8[] = [1u8, 2u8, 3u8];
    __ct_secret(key);
    __ct_public(key);
    if (key[0] != 1u8 || key[2] != 3u8) { return 1; }
    match (open_exclusive(%[1]q)) {
        Err(_) => { return 2; },
        Ok(w) => {
            match (w.write("0123456789")) { Ok(_) => {}, Err(_) => { return 3; } }
            let _ = w.close();
        }
    }
    match (open_exclusive(%[1]q)) {
        Ok(_) => { return 4; },
        Err(e) => { match (e) { AlreadyExists(_) => {}, _ => { return 5; } } }
    }
    match (stat(%[1]q)) {
        Ok(s) => { if (s.size != 10i64 || (s.mode & 63) != 0) { return 6; } },
        Err(_) => { return 7; }
    }
    match (open_writer_with(%[1]q, 1 | 4)) {
        Ok(_) => { return 8; },
        Err(e) => { match (e) { AlreadyExists(_) => {}, _ => { return 9; } } }
    }
    match (open_writer_with(%[1]q, 0)) {
        Err(_) => { return 10; },
        Ok(w) => {
            match (w.write("ab")) { Ok(_) => {}, Err(_) => { return 11; } }
            let _ = w.close();
        }
    }
    match (open_reader_with(%[1]q, 0)) {
        Err(_) => { return 12; },
        Ok(r) => {
            match (r.stat()) {
                Ok(s) => { if (s.size != 10i64) { return 13; } },
                Err(_) => { return 14; }
            }
            let _ = r.close();
        }
    }
    match (open_reader(%[2]q)) {
        Ok(_) => { return 15; },
        Err(e) => { match (e) { NotFound(_) => {}, _ => { return 16; } } }
    }
    match (open_reader_with(%[2]q, 0)) {
        Ok(_) => { return 17; },
        Err(e) => { match (e) { NotFound(_) => {}, _ => { return 18; } } }
    }
    return 0;
}
`, filepath.Join(dir, "file"), filepath.Join(dir, "none"))
}

var openOpHelpers = []string{"ct_secret", "ct_public", "open_res", "open_with"}

func TestSelfHostOpenOpRegisterCalls(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_ir_run.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/asm_ir_run.fern", "driver")
	asm := runCapture(t, gcc, runner, driverBin, []byte(openOpRegisterCallSource(t.TempDir())))
	if len(asm) == 0 {
		t.Fatal("the compiler emitted 0 bytes")
	}
	checkRegisterCalls(t, asm, "call", openOpHelpers)
	if len(runner) != 0 {
		return
	}
	progBin := buildBin(t, gcc, dir, "open_op_prog", string(asm))
	run := exec.Command(progBin)
	_ = run.Run()
	if code := run.ProcessState.ExitCode(); code != 0 {
		t.Fatalf("exit = %d, want 0 (the code names the step in openOpRegisterCallSource)", code)
	}
}

func TestSelfHostOpenOpRegisterCallsArm64(t *testing.T) {
	arm64gcc, qemu := arm64Tooling(t)
	x86gcc, x86runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_ir_run.fern")
	driverBin := buildSelfHostBin(t, x86gcc, dir, "drivers/asm_ir_run.fern", "driver")
	asm := runCapture(t, x86gcc, x86runner, driverBin, []byte(openOpRegisterCallSource(t.TempDir())), "-target", "arm64-linux")
	if len(asm) == 0 {
		t.Fatal("the compiler emitted 0 bytes")
	}
	checkRegisterCalls(t, asm, "bl", openOpHelpers)
	progBin := buildBinArm64(t, arm64gcc, dir, "open_op_prog", string(asm))
	run := runArm64Bin(qemu, progBin)
	_ = run.Run()
	if code := run.ProcessState.ExitCode(); code != 0 {
		t.Fatalf("exit = %d, want 0 (the code names the step in openOpRegisterCallSource)", code)
	}
}
