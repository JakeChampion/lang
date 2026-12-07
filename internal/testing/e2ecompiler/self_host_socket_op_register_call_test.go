package e2ecompiler

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func socketOpRegisterCallSource(dir string) string {
	src := `function main(): i32 {
    if (random_bytes(16).len() != 16) { return 1; }
    let lo: u8[] = [127u8, 0u8, 0u8, 1u8];
    let a: Socket = udp_bind(lo, 0);
    let b: Socket = udp_bind_with(lo, 0, true);
    if (a.fd < 0 || b.fd < 0) { return 2; }
    if (udp_connect(a, lo, tcp_local_port(b)) != 0) { return 3; }
    let none: u8[] = [];
    let msg: u8[] = [104u8, 105u8];
    if (udp_sendto_bytes(a, none, 0, msg) != 2) { return 4; }
    let r = reactor_new();
    if (r < 0) { return 5; }
    if (reactor_ctl(r, 1, b.fd, 1) < 0) { return 6; }
    let events: i32[] = [0, 0, 0, 0, 0, 0, 0, 0];
    if (reactor_wait(r, events, 5000) != 1) { return 7; }
    let buf: u8[] = [0u8, 0u8, 0u8, 0u8];
    let from: u8[] = [0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8];
    if (udp_recvfrom(b, buf, from) != 2 || buf[1] != 105u8) { return 8; }
    let ln: Socket = tcp_listen_with(lo, 0, 4, true);
    if (ln.fd < 0) { return 9; }
    let c: Socket = tcp_connect_with(lo, tcp_local_port(ln), false);
    if (c.fd < 0) { return 10; }
    let peer: Socket = tcp_accept_with(ln, false);
    if (peer.fd < 0) { return 11; }
    if (tcp_addr_into(c, true, from) != 19) { return 12; }
    if (tcp_send_bytes(c, msg) != 2) { return 13; }
    if (tcp_recv_into(peer, buf) != 2 || buf[0] != 104u8) { return 14; }
    let ul: Socket = unix_listen("SOCK", 4);
    if (ul.fd < 0) { return 15; }
    let uc: Socket = unix_connect("SOCK");
    if (uc.fd < 0) { return 16; }
    return 0;
}
`
	return strings.ReplaceAll(src, "SOCK", filepath.Join(dir, "s"))
}

var socketOpHelpers = []string{
	"random_bytes_u8", "udp_bind_u8", "udp_bind_with_u8", "udp_connect_u8", "udp_sendto_bytes_u8", "udp_recvfrom_u8",
	"reactor_new", "reactor_ctl", "reactor_wait",
	"tcp_listen_with_u8", "tcp_connect_with_u8", "tcp_accept_with", "tcp_addr_into_u8", "tcp_send_bytes_u8", "tcp_recv_into_u8",
	"unix_listen", "unix_connect",
}

func TestSelfHostSocketOpRegisterCalls(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_ir_run.fern")
	driverBin := buildSelfHostBin(t, gcc, dir, "drivers/asm_ir_run.fern", "driver")
	asm := runCapture(t, gcc, runner, driverBin, []byte(socketOpRegisterCallSource(t.TempDir())))
	if len(asm) == 0 {
		t.Fatal("the compiler emitted 0 bytes")
	}
	checkRegisterCalls(t, asm, "call", socketOpHelpers)
	if len(runner) != 0 {
		return
	}
	progBin := buildBin(t, gcc, dir, "socket_op_prog", string(asm))
	run := exec.Command(progBin)
	_ = run.Run()
	if code := run.ProcessState.ExitCode(); code != 0 {
		t.Fatalf("exit = %d, want 0 (the code names the step in socketOpRegisterCallSource)", code)
	}
}

func TestSelfHostSocketOpRegisterCallsArm64(t *testing.T) {
	arm64gcc, qemu := arm64Tooling(t)
	x86gcc, x86runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/asm_ir_run.fern")
	driverBin := buildSelfHostBin(t, x86gcc, dir, "drivers/asm_ir_run.fern", "driver")
	asm := runCapture(t, x86gcc, x86runner, driverBin, []byte(socketOpRegisterCallSource(t.TempDir())), "-target", "arm64-linux")
	if len(asm) == 0 {
		t.Fatal("the compiler emitted 0 bytes")
	}
	checkRegisterCalls(t, asm, "bl", socketOpHelpers)
	progBin := buildBinArm64(t, arm64gcc, dir, "socket_op_prog", string(asm))
	run := runArm64Bin(qemu, progBin)
	_ = run.Run()
	if code := run.ProcessState.ExitCode(); code != 0 {
		t.Fatalf("exit = %d, want 0 (the code names the step in socketOpRegisterCallSource)", code)
	}
}
