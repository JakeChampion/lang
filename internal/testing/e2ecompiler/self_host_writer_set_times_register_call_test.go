package e2ecompiler

import (
	"bytes"
	"fmt"
	"os/exec"
	"path/filepath"
	"testing"
)

func writerSetTimesRegisterCallSource(dir string) string {
	return fmt.Sprintf(`function main(): i32 {
    match (open_writer(%[1]q)) {
        Err(_) => { return 1; },
        Ok(w) => {
            match (w.set_times(1650000000, 123456789, 1650000001, 987654321, 0)) { Err(_) => { return 2; }, Ok(_) => {} }
            match (w.stat()) {
                Err(_) => { return 3; },
                Ok(s) => {
                    if (s.atime != 1650000000i64 || s.atime_nsec != 123456789i64) { return 4; }
                    if (s.mtime != 1650000001i64 || s.mtime_nsec != 987654321i64) { return 5; }
                }
            }
            match (w.set_times(1, 2, 1700000000, 333444555, 2)) { Err(_) => { return 6; }, Ok(_) => {} }
            match (w.stat()) {
                Err(_) => { return 7; },
                Ok(s) => {
                    if (s.atime != 1650000000i64 || s.atime_nsec != 123456789i64) { return 8; }
                    if (s.mtime != 1700000000i64 || s.mtime_nsec != 333444555i64) { return 9; }
                }
            }
            w.close();
        }
    }
    return 0;
}
`, filepath.Join(dir, "stamped"))
}

// Writer.set_times passes its six operands in registers. A call of the stack
// entry shows that the emitter captured a stack arm.
func checkWriterSetTimesRegisterCall(t *testing.T, asm []byte, call string) {
	t.Helper()
	sym := call + " __fn___fern_writer_set_times"
	if !bytes.Contains(asm, []byte(sym+".r\n")) {
		t.Errorf("no `%s.r` in the emitted asm", sym)
	}
	if bytes.Contains(asm, []byte(sym+"\n")) {
		t.Errorf("`%s` calls the stack entry", sym)
	}
}

func TestSelfHostWriterSetTimesRegisterCall(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	if len(runner) != 0 {
		t.Skip("the Writer.set_times test runs only natively (changes host paths)")
	}
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_ir_run.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/asm_ir_run.fern", "driver")
	asm := runCapture(t, gcc, runner, driverBin, []byte(writerSetTimesRegisterCallSource(t.TempDir())))
	if len(asm) == 0 {
		t.Fatal("the compiler emitted 0 bytes")
	}
	checkWriterSetTimesRegisterCall(t, asm, "call")
	progBin := buildBin(t, gcc, dir, "writer_set_times_prog", string(asm))
	run := exec.Command(progBin)
	_ = run.Run()
	if code := run.ProcessState.ExitCode(); code != 0 {
		t.Fatalf("exit = %d, want 0 (the code names the step in writerSetTimesRegisterCallSource)", code)
	}
}

func TestSelfHostWriterSetTimesRegisterCallArm64(t *testing.T) {
	arm64gcc, qemu := arm64Tooling(t)
	x86gcc, x86runner := x86_64Tooling(t)
	if len(x86runner) != 0 {
		t.Skip("the Writer.set_times test runs only natively (changes host paths)")
	}
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_ir_run.fern")
	driverBin := buildSelfHostBin(t, x86gcc, dir, "drivers/asm_ir_run.fern", "driver")
	asm := runCapture(t, x86gcc, x86runner, driverBin, []byte(writerSetTimesRegisterCallSource(t.TempDir())), "-target", "arm64-linux")
	if len(asm) == 0 {
		t.Fatal("the compiler emitted 0 bytes")
	}
	checkWriterSetTimesRegisterCall(t, asm, "bl")
	progBin := buildBinArm64(t, arm64gcc, dir, "writer_set_times_prog", string(asm))
	run := runArm64Bin(qemu, progBin)
	_ = run.Run()
	if code := run.ProcessState.ExitCode(); code != 0 {
		t.Fatalf("exit = %d, want 0 (the code names the step in writerSetTimesRegisterCallSource)", code)
	}
}
