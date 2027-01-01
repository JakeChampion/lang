package e2ecompiler

import (
	"os"
	"os/exec"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

const tcpSendBufProgram = e2eharness.NetImports + e2eharness.NetCalls + `import "std/bench";
import "std/builder";
function send_from(fd: Socket, b: builder.Builder, from: i32): () {
    let at: i32 = from;
    while (at < b.len()) {
        let n: i32 = net_count(net.write_builder(fd, b, at));
        assert(n > 0 && n <= b.len() - at);
        at = at + n;
    }
}
function fill(b: builder.Builder): () {
    for i in 0..8193 { b.push_byte(i % 256); }
}
function main(): i32 {
    let fd: Socket = net_dial([127u8, 0u8, 0u8, 1u8], TCP_PORT, false);
    assert(fd.fd >= 0);
    let b: builder.Builder = builder.new(16);
    fill(b);
    send_from(fd, b, 0);
    send_from(fd, b, 8000);
    assert(net_count(net.write_builder(fd, b, 8193)) == 0);
    assert(net_count(net.write_builder(fd, b, 9000)) == 0);
    b.clear();
    assert(b.len() == 0);
    assert(net_count(net.write_builder(fd, b, 0)) == 0);
    let a0: i64 = bench.alloc_count();
    fill(b);
    let a1: i64 = bench.alloc_count();
    if (a1 != a0) {
        return 3;
    }
    b.clear();
    b.push_byte(255);
    b.push_byte(0);
    b.push_byte(128);
    send_from(fd, b, 0);
    let kept: u8[] = b.take_bytes();
    assert(kept.len() == 3 && kept[0] == 255u8 && kept[2] == 128u8);
    assert(net_close(fd) == 0);
    return 0;
}
`

func tcpSendBufWant() []byte {
	all := make([]byte, 8193)
	for i := range all {
		all[i] = byte(i)
	}
	want := append([]byte{}, all...)
	want = append(want, all[8000:]...)
	return append(want, 255, 0, 128)
}

func TestSelfHostTCPSendBuf(t *testing.T) {
	primary, stdlib := witSelfHostCLI(t)
	bootstrap := buildLangBinForInterp(t)
	targets, _ := hostTargets()
	if _, err := exec.LookPath("wasmtime"); err == nil {
		targets = append(targets, ssaBackendTarget{target: "wasm32-wasi"})
	}
	for _, compiler := range []struct{ name, path string }{{"primary", primary}, {"bootstrap", bootstrap}} {
		for _, target := range targets {
			t.Run(compiler.name+"/"+target.target, func(t *testing.T) {
				compile := func(src, bin string) *exec.Cmd {
					args := []string{"-target", target.target, "-o", bin}
					args = append(args, src)
					if compiler.name == "primary" {
						args = append(args, stdlib)
					}
					compile := exec.Command(compiler.path, args...)
					compile.Env = append(os.Environ(), "FERN_SANITIZE=1", "FERN_LEAKCHECK=1", "FERN_STRICT_IR=1")
					if out, err := compile.CombinedOutput(); err != nil {
						t.Fatalf("compile: %v\n%s", err, out)
					}
					if target.target == "wasm32-wasi" {
						return exec.Command("wasmtime", "run", "-S", "inherit-network", bin)
					}
					return runX86_64Bin(target.runner, bin)
				}
				checkTCPSendBytes(t, compile, tcpSendBufProgram, tcpSendBufWant(), compiler.name == "primary" && target.target != "wasm32-wasi")
			})
		}
	}
	t.Run("bootstrap/interpreter", func(t *testing.T) {
		checkTCPSendBytes(t, func(src, _ string) *exec.Cmd {
			return exec.Command(bootstrap, "-interp", src)
		}, tcpSendBufProgram, tcpSendBufWant(), false)
	})
}
