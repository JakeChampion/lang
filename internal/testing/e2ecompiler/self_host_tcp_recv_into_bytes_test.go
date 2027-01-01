package e2ecompiler

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

func TestSelfHostTcpRecvIntoBytesX86_64(t *testing.T) {
	cli := buildSelfHostCLI(t)

	src := e2eharness.NetImports + e2eharness.NetCalls + `function port_str(n: i32): string {
    let s: string = "";
    let v: i32 = n;
    while (v > 0) {
        let d: i32 = v % 10;
        s = slice_unchecked("0123456789", d, d + 1) + s;
        v = v / 10;
    }
    return s;
}

function main(): i32 {
    let fd: Socket = net_listen_any(0);
    if (fd.fd < 0) { return 91; }
    let port: i32 = net_port(fd);
    if (port <= 0) { return 98; }
    print(port_str(port));
    let c: Socket = net_accept(fd);
    if (c.fd < 0) { return 92; }
    let none: u8[] = [];
    if (net_read(c, none) != 0) { return 97; }
    let req: u8[] = __alloc_u8(4096);
    if (net_read(c, req) != 5) { return 93; }
    if (req[0] != 0) { return 81; }
    if (req[1] != 255) { return 82; }
    if (req[2] != 128) { return 83; }
    if (req[3] != 10) { return 84; }
    if (req[4] != 65) { return 85; }
    if (net_read(c, req) != 0) { return 86; }
    net_close(c);
    net_close(fd);
    return 42;
}`

	dir := t.TempDir()
	srcPath := filepath.Join(dir, "server.fern")
	if err := os.WriteFile(srcPath, []byte(src), 0o644); err != nil {
		t.Fatalf("write src: %v", err)
	}
	cmd := runX86_64Bin(cli.runner, cli.x86Binary(t, srcPath, "FERN_STRICT_IR=1"))
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("stdout pipe: %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start server: %v", err)
	}
	defer func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() }()

	port := readAnnouncedPortWithin(t, stdout, 10*time.Second)
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	payload := []byte{0x00, 0xFF, 0x80, 0x0A, 0x41}
	conn, err := net.DialTimeout("tcp", addr, 200*time.Millisecond)
	if err != nil {
		t.Fatalf("dial the announced port %d: %v", port, err)
	}
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := conn.Write(payload); err != nil {
		conn.Close()
		t.Fatalf("write payload: %v", err)
	}
	conn.Close()

	_ = cmd.Wait()
	if code := cmd.ProcessState.ExitCode(); code != 42 {
		t.Errorf("server exit = %d, want 42 (byte fidelity + sentinel paths)", code)
	}
}
