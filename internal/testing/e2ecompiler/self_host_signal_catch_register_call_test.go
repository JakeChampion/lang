package e2ecompiler

import (
	"os/exec"
	"testing"
)

// The two catch builtins share one helper. Each raise below runs the catcher
// before signal_raise returns, because a thread takes its own signal at once.
const signalCatchRegisterCallSource = `function main(): i32 {
    let usr1: i32 = 10;
    let usr2: i32 = 12;
    if (signal_taken(usr1) || signal_taken(usr2)) { return 1; }
    if (signal_catch(usr1) != 0) { return 2; }
    if (signal_catch_interrupting(usr2) != 0) { return 3; }
    if (signal_disposition(usr1) != 2 || signal_disposition(usr2) != 2) { return 4; }
    if (signal_taken(usr1) || signal_taken(usr2)) { return 5; }
    if (signal_raise(usr1) != 0) { return 6; }
    if (!signal_taken(usr1)) { return 7; }
    if (signal_taken(usr1) || signal_taken(usr2)) { return 8; }
    if (signal_raise(usr2) != 0) { return 9; }
    if (!signal_taken(usr2)) { return 10; }
    if (signal_raise(usr1) != 0) { return 11; }
    if (!signal_taken(usr1)) { return 12; }
    if (signal_catch(9) != 0 - 22) { return 13; }
    if (signal_catch_interrupting(65) != 0 - 22) { return 14; }
    return 0;
}
`

var signalCatchHelpers = []string{"signal_catch"}

func TestSelfHostSignalCatchRegisterCalls(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_ir_run.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/asm_ir_run.fern", "driver")
	asm := runCapture(t, gcc, runner, driverBin, []byte(signalCatchRegisterCallSource))
	if len(asm) == 0 {
		t.Fatal("the compiler emitted 0 bytes")
	}
	checkRegisterCalls(t, asm, "call", signalCatchHelpers)
	if len(runner) != 0 {
		return
	}
	progBin := buildBin(t, gcc, dir, "signal_catch_prog", string(asm))
	run := exec.Command(progBin)
	_ = run.Run()
	if code := run.ProcessState.ExitCode(); code != 0 {
		t.Fatalf("exit = %d, want 0 (the code names the step in signalCatchRegisterCallSource)", code)
	}
}

func TestSelfHostSignalCatchRegisterCallsArm64(t *testing.T) {
	arm64gcc, qemu := arm64Tooling(t)
	x86gcc, x86runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_ir_run.fern")
	driverBin := buildSelfHostBin(t, x86gcc, dir, "drivers/asm_ir_run.fern", "driver")
	asm := runCapture(t, x86gcc, x86runner, driverBin, []byte(signalCatchRegisterCallSource), "-target", "arm64-linux")
	if len(asm) == 0 {
		t.Fatal("the compiler emitted 0 bytes")
	}
	checkRegisterCalls(t, asm, "bl", signalCatchHelpers)
	progBin := buildBinArm64(t, arm64gcc, dir, "signal_catch_prog", string(asm))
	run := runArm64Bin(qemu, progBin)
	_ = run.Run()
	if code := run.ProcessState.ExitCode(); code != 0 {
		t.Fatalf("exit = %d, want 0 (the code names the step in signalCatchRegisterCallSource)", code)
	}
}
