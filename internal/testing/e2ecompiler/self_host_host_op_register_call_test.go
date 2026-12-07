package e2ecompiler

import (
	"os/exec"
	"testing"
)

const hostOpRegisterCallSource = `function main(): i32 {
    if (!disable_core_dumps()) { return 1; }
    if (prctl_query(3) != 0i64) { return 2; }
    if (prctl_query(999999) >= 0i64) { return 3; }
    unsafe {
        let p: i64 = secret_map(4096i64);
        if (p <= 0i64) { return 4; }
        if (secret_lock(p, 4096i64) != 0i64) { return 5; }
        if (secret_unmap(p, 4096i64) != 0i64) { return 6; }
    }
    let any: u8[] = [0u8, 0u8, 0u8, 0u8];
    let ln: Socket = tcp_listen_with(any, 0, 4, true);
    if (ln.fd < 0) { return 7; }
    if (tcp_socket_ctl(ln, 2, 1) != 0) { return 8; }
    if (tcp_socket_ctl(ln, 19, 0) >= 0) { return 9; }
    return 0;
}
`

var hostOpHelpers = []string{"disable_core_dumps", "prctl_query", "secret_map", "secret_lock", "secret_unmap", "tcp_socket_ctl"}

func TestSelfHostHostOpRegisterCalls(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_ir_run.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/asm_ir_run.fern", "driver")
	asm := runCapture(t, gcc, runner, driverBin, []byte(hostOpRegisterCallSource))
	if len(asm) == 0 {
		t.Fatal("the compiler emitted 0 bytes")
	}
	checkRegisterCalls(t, asm, "call", hostOpHelpers)
	if len(runner) != 0 {
		return
	}
	progBin := buildBin(t, gcc, dir, "host_op_prog", string(asm))
	run := exec.Command(progBin)
	_ = run.Run()
	if code := run.ProcessState.ExitCode(); code != 0 {
		t.Fatalf("exit = %d, want 0 (the code names the step in hostOpRegisterCallSource)", code)
	}
}

func TestSelfHostHostOpRegisterCallsArm64(t *testing.T) {
	arm64gcc, qemu := arm64Tooling(t)
	x86gcc, x86runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_ir_run.fern")
	driverBin := buildSelfHostBin(t, x86gcc, dir, "drivers/asm_ir_run.fern", "driver")
	asm := runCapture(t, x86gcc, x86runner, driverBin, []byte(hostOpRegisterCallSource), "-target", "arm64-linux")
	if len(asm) == 0 {
		t.Fatal("the compiler emitted 0 bytes")
	}
	checkRegisterCalls(t, asm, "bl", hostOpHelpers)
	progBin := buildBinArm64(t, arm64gcc, dir, "host_op_prog", string(asm))
	run := runArm64Bin(qemu, progBin)
	_ = run.Run()
	if code := run.ProcessState.ExitCode(); code != 0 {
		t.Fatalf("exit = %d, want 0 (the code names the step in hostOpRegisterCallSource)", code)
	}
}
