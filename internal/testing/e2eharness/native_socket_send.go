package e2eharness

import (
	"context"
	"fmt"
	"io"
	"net"
	"os/exec"
	"syscall"
	"testing"
	"time"
)

func NativeSocketSendProbe(payload string, shut bool) string {
	result, rounds := len(payload), 1
	if shut {
		result, rounds = -int(syscall.EPIPE), 32
	}
	return "import \"std/signal\";\n" + BytesOf + fmt.Sprintf(NetImports+NetCalls+`function main(): i32 {
    let sig: i32 = %d;
    let _ = signal.default(sig);
    if (signal.disposition(sig) != Some(signal.Default)) { return 92; }
    let data: u8[] = bytes_of(%q);
    // Descriptor 3 is the connected socket that the test passes in.
    unsafe {
        if (net_write(__socket_from_fd(-1), data) != -%d) { return 90; }
        let peer: Socket = __socket_from_fd(3);
        let i: i32 = 0;
        while (i < %d) {
            if (net_write(peer, data) != %d) { return 91; }
            i = i + 1;
        }
    }
    if (signal.disposition(sig) != Some(signal.Default)) { return 93; }
    return 0;
}`, int(syscall.SIGPIPE), payload, int(syscall.EBADF), rounds, result)
}

func CheckNativeSocketSend(t *testing.T, command *exec.Cmd, payload string, shut bool) {
	t.Helper()
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	client, err := net.DialTCP("tcp4", nil, listener.Addr().(*net.TCPAddr))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	peer, err := listener.AcceptTCP()
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	file, err := client.File()
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if shut {
		if err := syscall.Shutdown(int(file.Fd()), syscall.SHUT_WR); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, command.Path, command.Args[1:]...)
	cmd.Env, cmd.Dir = command.Env, command.Dir
	cmd.ExtraFiles = append(cmd.ExtraFiles, file)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("tcp_send_bytes must return without SIGPIPE: %v\n%s", err, out)
	}
	if !shut {
		if err := peer.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
			t.Fatal(err)
		}
		got := make([]byte, len(payload))
		if _, err := io.ReadFull(peer, got); err != nil {
			t.Fatal(err)
		}
		if string(got) != payload {
			t.Fatal("tcp_send_bytes changed payload bytes")
		}
	}
}
