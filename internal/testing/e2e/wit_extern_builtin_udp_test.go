package e2e

import (
	"github.com/jakechampion/lang/internal/testing/e2eharness"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestExternImportWithBuiltinUDPViaCLI(t *testing.T) {
	wasmtime, err := exec.LookPath("wasmtime")
	if err != nil {
		t.Skip("wasmtime not on PATH")
	}
	dir := t.TempDir()

	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen udp: %v", err)
	}
	defer pc.Close()
	udpPort := pc.LocalAddr().(*net.UDPAddr).Port

	const want = "world-udp-ok"
	src := e2eharness.UdpImports + e2eharness.UdpCalls + `@import("wasi:random/random@0.2.0", "get-random-bytes")
function rand_bytes(n: u64): u8[];

function main(): i32 {
	let b: u8[] = rand_bytes(4 as u64);
	if (b.len() != 4) { return 2; }
	let s: Socket = udp_open(net.udp_socket(udp_address([0u8, 0u8, 0u8, 0u8], 0)));
	if (s.fd < 0) { return 3; }
	let n: i32 = udp_count(net.send_to(s, "` + want + `".bytes(), udp_address([127u8, 0u8, 0u8, 1u8], ` + strconv.Itoa(udpPort) + `)));
	tcp_close(s);
	if (n > 0) { return 0; }
	return 1;
}`
	progPath := filepath.Join(dir, "prog.fern")
	if err := os.WriteFile(progPath, []byte(src), 0o644); err != nil {
		t.Fatalf("write prog: %v", err)
	}
	compPath := filepath.Join(dir, "prog.wasm")
	if out, err := e2eharness.SelfHostCompileCmd(t, "wasm32-wasi", progPath, compPath).CombinedOutput(); err != nil {
		t.Fatalf("self-host fern -target wasm32-wasi: %v\n%s", err, out)
	}
	if out, err := exec.Command(wasmtime, "run", "-S", "inherit-network", compPath).CombinedOutput(); err != nil {
		t.Fatalf("wasmtime run: %v\n%s", err, out)
	}

	pc.SetReadDeadline(time.Now().Add(3 * time.Second))
	buf := make([]byte, 2048)
	n, _, err := pc.ReadFrom(buf)
	if err != nil {
		t.Fatalf("read datagram: %v", err)
	}
	if got := string(buf[:n]); got != want {
		t.Fatalf("datagram = %q; want %q", got, want)
	}
}
