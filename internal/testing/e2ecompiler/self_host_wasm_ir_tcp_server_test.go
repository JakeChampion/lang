package e2ecompiler

import (
	"fmt"
	"net"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

func TestSelfHostWasmIRTcpServer(t *testing.T) {
	wasmtime := e2eharness.Wasmtime(t)
	dir := t.TempDir()

	compile := func(t *testing.T, name, src string, wantSyms []string) string {
		t.Helper()
		compPath := selfHostSocketComponent(t, dir, name, withPrintInt(src), wantSyms...)
		return compPath
	}

	serveAndDial := func(t *testing.T, compPath, send string) (string, string) {
		t.Helper()
		cmd := exec.Command(wasmtime, "run", "-S", "inherit-network", compPath)
		port, stdout := startListening(t, cmd)
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()

		var reply string
		var dialErr error
		deadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(deadline) {
			c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 500*time.Millisecond)
			if err != nil {
				dialErr = err
				time.Sleep(200 * time.Millisecond)
				continue
			}
			_ = c.SetDeadline(time.Now().Add(5 * time.Second))
			if _, err := c.Write([]byte(send)); err != nil {
				c.Close()
				dialErr = err
				break
			}
			buf := make([]byte, 256)
			n, _ := c.Read(buf)
			reply = string(buf[:n])
			c.Close()
			dialErr = nil
			break
		}
		if dialErr != nil {
			cmd.Process.Kill()
			t.Fatalf("host client could not reach the guest server: %v", dialErr)
		}
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("guest exited with error: %v\nstdout:\n%s", err, stdout())
			}
		case <-time.After(20 * time.Second):
			cmd.Process.Kill()
			t.Fatalf("guest did not exit; stdout:\n%s", stdout())
		}
		return strings.TrimSpace(stdout()), reply
	}

	t.Run("listen_accept_echo", func(t *testing.T) {
		src := wasmRecvHelper + e2eharness.NetImports + e2eharness.NetCalls + `function main(): i32 {
    let l: Socket = net_listen_any(0);
    if (l.fd < 0) { write("listen-failed\n"); return 1; }
    write("listening "); print_int(net_port(l)); write("\n");
    let c: Socket = net_accept(l);
    if (c.fd < 0) { write("accept-failed\n"); return 1; }
    let r: string = recv(c, 64);
    write("recv="); write(r);
    let n: i32 = net_write(c, [112u8, 111u8, 110u8, 103u8]);
    write(" sent="); print_int(n); write("\n");
    net_close(c);
    net_close(l);
    return 0;
}`
		comp := compile(t, "tcp_server", src,
			[]string{"call $__fern_tcp_listen_with", "call $__fern_tcp_accept"})
		out, reply := serveAndDial(t, comp, "ping")
		if want := "recv=ping sent=4"; out != want {
			t.Errorf("guest stdout = %q, want %q", out, want)
		}
		if reply != "pong" {
			t.Errorf("host client read %q, want %q", reply, "pong")
		}
	})

	t.Run("local_port_of_ephemeral_listener", func(t *testing.T) {
		src := e2eharness.NetImports + e2eharness.NetCalls + `function main(): i32 {
    let l: Socket = net_listen_any(0);
    if (l.fd < 0) { write("listen-failed\n"); return 1; }
    let port: i32 = net_port(l);
    net_close(l);
    if (port <= 0) { write("no-port\n"); return 1; }
    if (port > 65535) { write("bad-port\n"); return 1; }
    write("port-in-range\n");
    return 0;
}`
		comp := compile(t, "tcp_local_port", src,
			[]string{"call $__fern_tcp_local_port", "tcp-socket.local-address"})
		out, err := exec.Command(wasmtime, "run", "-S", "inherit-network", comp).Output()
		if err != nil {
			t.Fatalf("guest exited with error: %v\nstdout:\n%s", err, out)
		}
		if got := strings.TrimSpace(string(out)); got != "port-in-range" {
			t.Errorf("guest stdout = %q, want %q", got, "port-in-range")
		}
	})

	t.Run("pollable_feeds_poll", func(t *testing.T) {
		src := `import "std/poll";
` + e2eharness.NetImports + e2eharness.NetCalls + `function main(): i32 {
    let l: Socket = net_listen_any(0);
    if (l.fd < 0) { write("listen-failed\n"); return 1; }
    write("listening "); print_int(net_port(l)); write("\n");
    let c: Socket = net_accept(l);
    if (c.fd < 0) { write("accept-failed\n"); return 1; }
    let p = poll.socket(c.fd);
    let ps: i32[] = [p.token];
    let i: i32 = poll.wait(ps, -1);
    write("polled="); print_int(i);
    let buf: u8[] = [0u8, 0u8, 0u8, 0u8];
    let n: i32 = net_read(c, buf);
    write(" recv="); if (n == 4) { write(unsafe { string_from_bytes_unchecked(buf) }); } write("\n");
    p.close();
    net_close(c);
    net_close(l);
    return 0;
}`
		comp := compile(t, "tcp_pollable", src,
			[]string{"call $__fern_tcp_pollable", "call $__fern_wasm_poll"})
		out, _ := serveAndDial(t, comp, "data")
		if want := "polled=0 recv=data"; out != want {
			t.Errorf("guest stdout = %q, want %q", out, want)
		}
	})
}
