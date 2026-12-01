package e2ecompiler

import (
	"bytes"
	"os/exec"
	"testing"
)

const fsQueryRegisterCallSource = `function main(): i32 {
    let n = 0;
    match (statfs("/")) {
        Ok(fs) => { if (fs.block_size <= 0i64) { return 1; } },
        Err(_) => { return 2; }
    }
    match (mounts()) {
        Ok(ms) => { if (ms.len() == 0) { return 3; } },
        Err(_) => { return 4; }
    }
    match (unsafe { map_file_unchecked("/proc/self/stat") }) {
        Ok(text) => { n = text.len(); },
        Err(_) => { return 5; }
    }
    if (n == 0) { return 6; }
    match (unsafe { map_file_unchecked("/no/such/file") }) {
        Ok(_) => { return 7; },
        Err(_) => {}
    }
    return 0;
}
`

// statfs, mounts and map_file_unchecked pass their operands in registers.
// A call of the stack entry shows that the emitter captured a stack arm.
func checkFsQueryRegisterCalls(t *testing.T, asm []byte, call string) {
	t.Helper()
	for _, helper := range []string{"statfs", "mounts", "map_file"} {
		sym := call + " __fn___fern_" + helper
		if !bytes.Contains(asm, []byte(sym+".r\n")) {
			t.Errorf("no `%s.r` in the emitted asm", sym)
		}
		if bytes.Contains(asm, []byte(sym+"\n")) {
			t.Errorf("`%s` calls the stack entry", sym)
		}
	}
}

func TestSelfHostFsQueryRegisterCalls(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_ir_run.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/asm_ir_run.fern", "driver")
	asm := runCapture(t, gcc, runner, driverBin, []byte(fsQueryRegisterCallSource))
	if len(asm) == 0 {
		t.Fatal("the compiler emitted 0 bytes")
	}
	checkFsQueryRegisterCalls(t, asm, "call")
	if len(runner) != 0 {
		return
	}
	progBin := buildBin(t, gcc, dir, "fs_query_prog", string(asm))
	run := exec.Command(progBin)
	_ = run.Run()
	if code := run.ProcessState.ExitCode(); code != 0 {
		t.Fatalf("exit = %d, want 0 (the code names the step in fsQueryRegisterCallSource)", code)
	}
}

func TestSelfHostFsQueryRegisterCallsArm64(t *testing.T) {
	arm64gcc, qemu := arm64Tooling(t)
	x86gcc, x86runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_ir_run.fern")
	driverBin := buildSelfHostBin(t, x86gcc, dir, "drivers/asm_ir_run.fern", "driver")
	asm := runCapture(t, x86gcc, x86runner, driverBin, []byte(fsQueryRegisterCallSource), "-target", "arm64-linux")
	if len(asm) == 0 {
		t.Fatal("the compiler emitted 0 bytes")
	}
	checkFsQueryRegisterCalls(t, asm, "bl")
	progBin := buildBinArm64(t, arm64gcc, dir, "fs_query_prog", string(asm))
	run := runArm64Bin(qemu, progBin)
	_ = run.Run()
	if code := run.ProcessState.ExitCode(); code != 0 {
		t.Fatalf("exit = %d, want 0 (the code names the step in fsQueryRegisterCallSource)", code)
	}
}
