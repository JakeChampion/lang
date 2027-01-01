package e2eharness

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

const WasiTCPCensusProbe = NetImports + NetCalls + `function main(): i32 {
    let i: i32 = 0;
    while (i < 32) {
        let listener: Socket = net_listen_any(0);
        if (listener.fd < 0) { return 1; }
        let port: i32 = net_port(listener);
        if (port <= 0) { return 2; }
        let client: Socket = net_dial([127u8, 0u8, 0u8, 1u8], port, false);
        if (client.fd < 0) { return 3; }
        let server: Socket = net_accept(listener);
        if (server.fd < 0) { return 4; }
        if (net_close(server) != 0) { return 5; }
        if (net_close(client) != 0) { return 6; }
        if (net_close(listener) != 0) { return 7; }
        i = i + 1;
    }
    return 0;
}`

func CheckWasiSocketCensus(t *testing.T, component string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "wasmtime", "run", "-S", "inherit-network", component)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("socket lifecycle: %v\nstdout: %s\nstderr: %s", err, &stdout, &stderr)
	}
	if got := strings.TrimSpace(stdout.String()); got != "" && got != "0" {
		t.Fatalf("socket lifecycle returned %q", got)
	}
	matches := regexp.MustCompile(`(?m)^leakcheck: allocs=([0-9]+) frees=([0-9]+) live_bytes=([0-9]+)$`).FindAllStringSubmatch(stderr.String(), -1)
	if len(matches) != 1 {
		t.Fatalf("want one allocator census, got stderr: %s", &stderr)
	}
	counts := make([]int64, 3)
	for i := range counts {
		n, err := strconv.ParseInt(matches[0][i+1], 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		counts[i] = n
	}
	if counts[0] == 0 || counts[0] != counts[1] || counts[2] != 0 {
		t.Fatalf("socket lifecycle must reclaim all guest storage: %s", matches[0][0])
	}
	t.Log(matches[0][0])
}

func WasiUDPCensusProbe(t *testing.T, calls, data string) (string, func()) {
	t.Helper()
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	done := make(chan error, 1)
	go func() {
		buf := make([]byte, len(data)+1)
		for i := 0; i < 32; i++ {
			n, _, err := conn.ReadFrom(buf)
			if err != nil {
				done <- err
				return
			}
			if string(buf[:n]) != data {
				done <- fmt.Errorf("datagram %d = %q, want %q", i, buf[:n], data)
				return
			}
		}
		done <- nil
	}()
	src := calls + fmt.Sprintf(`function main(): i32 {
    let i: i32 = 0;
    while (i < 32) {
        let s: Socket = udp_any();
        if (s.fd < 0) { return 2; }
        if (udp_text(s, [127u8, 0u8, 0u8, 1u8], %d, %q) != %d) { return 1; }
        if (net_close(s) != 0) { return 3; }
        i = i + 1;
    }
    return 0;
}`, conn.LocalAddr().(*net.UDPAddr).Port, data, len(data))
	return src, func() {
		t.Helper()
		// The deadline starts once the program has run, not before its compile.
		if err := conn.SetReadDeadline(time.Now().Add(30 * time.Second)); err != nil {
			t.Fatal(err)
		}
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
}

func WasiTCPSendCensusProbe(t *testing.T, data string) (string, func()) {
	return wasiTCPStreamCensusProbe(t, data, false)
}

func WasiTCPRecvCensusProbe(t *testing.T, data string) (string, func()) {
	return wasiTCPStreamCensusProbe(t, data, true)
}

func wasiTCPStreamCensusProbe(t *testing.T, data string, receive bool) (string, func()) {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	done := make(chan error, 1)
	go func() {
		for i := 0; i < 32; i++ {
			conn, err := listener.Accept()
			if err != nil {
				done <- err
				return
			}
			if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
				conn.Close()
				done <- err
				return
			}
			var got []byte
			if receive {
				_, err = io.WriteString(conn, data)
			} else {
				got, err = io.ReadAll(io.LimitReader(conn, int64(len(data)+1)))
			}
			conn.Close()
			if err != nil {
				done <- err
				return
			}
			if !receive && string(got) != data {
				done <- fmt.Errorf("connection %d: got %q, want %q", i, got, data)
				return
			}
		}
		done <- nil
	}()
	src := BytesOf + fmt.Sprintf(NetImports+NetCalls+`function main(): i32 {
    let i: i32 = 0;
    while (i < 32) {
        let c: Socket = net_dial([127u8, 0u8, 0u8, 1u8], %d, false);
        if (c.fd < 0) { return 1; }
        if (net_write(c, bytes_of(%q)) != %d) { return 2; }
        if (net_close(c) != 0) { return 3; }
        i = i + 1;
    }
    return 0;
}`, listener.Addr().(*net.TCPAddr).Port, data, len(data))
	if receive {
		src = fmt.Sprintf(NetImports+NetCalls+`// read waits for bytes on c, reads them into buf and checks each is an x.
function read(c: Socket, buf: u8[]): i32 {
    let n: i32 = net_read(c, buf);
    let i: i32 = 0;
    while (i < n) {
        if (buf[i] != 120u8) { return 0 - 1000; }
        i = i + 1;
    }
    return n;
}
function main(): i32 {
    let i: i32 = 0;
    while (i < 32) {
        let c: Socket = net_dial([127u8, 0u8, 0u8, 1u8], %d, false);
        if (c.fd < 0) { return 1; }
        let buf: u8[] = __alloc_u8(4096);
        let total: i32 = 0;
        let n: i32 = read(c, buf);
        while (n > 0) { total = total + n; n = read(c, buf); }
        if (n < 0 || total != %d) { return 2; }
        if (net_close(c) != 0) { return 3; }
        i = i + 1;
    }
    return 0;
}`, listener.Addr().(*net.TCPAddr).Port, len(data))
	}
	return src, func() {
		t.Helper()
		// The deadline starts once the program has run, not before its compile.
		if err := listener.(*net.TCPListener).SetDeadline(time.Now().Add(30 * time.Second)); err != nil {
			t.Fatal(err)
		}
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
}
