package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

func TestSelfHostWasmTcpLifecycleCensus(t *testing.T) {
	component := buildWasiSocketCensusComponent(t, e2eharness.WasiTCPCensusProbe)
	e2eharness.CheckWasiSocketCensus(t, component)
}

func buildWasiSocketCensusComponent(t *testing.T, src string) string {
	t.Helper()
	e2eharness.Wasmtime(t)
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/wasm_run.fern")
	bin := buildSelfHostBin(t, gcc, dir, "drivers/wasm_run.fern", "wasm_run")
	cmd := runX86_64Bin(runner, bin)
	cmd.Env = append(os.Environ(), "FERN_LEAKCHECK=1", "FERN_STRICT_IR=1")
	cmd.Stdin = strings.NewReader(e2eharness.WithNetBuiltins(src))
	wat, err := cmd.Output()
	if err != nil {
		t.Fatalf("self-host TCP census: %v", err)
	}
	path := filepath.Join(dir, "census.wat")
	if err := os.WriteFile(path, wat, 0o644); err != nil {
		t.Fatal(err)
	}
	return e2eharness.AdaptPreview1Component(t, path)
}

func TestSelfHostWasmSocketSetupReclaimsOnError(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/wasm_run.fern")
	bin := buildSelfHostBin(t, gcc, dir, "drivers/wasm_run.fern", "wasm_run")
	for _, tc := range []struct{ name, prelude, expr string }{
		{"listen", e2eharness.NetImports + e2eharness.NetCalls, "net_listen_any(0).fd"},
		{"connect", e2eharness.NetImports + e2eharness.NetCalls, "net_dial([0u8, 0u8, 0u8, 0u8], 1, false).fd"},
		{"udp", e2eharness.UdpRawSend + e2eharness.UDPSendOnce, "send_once([127u8, 0u8, 0u8, 1u8], 1, \"x\")"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := runX86_64Bin(runner, bin)
			cmd.Stdin = strings.NewReader(e2eharness.WithNetBuiltins(tc.prelude + "function main(): i32 { return " + tc.expr + "; }"))
			wat, err := cmd.Output()
			if err != nil {
				t.Fatalf("self-host socket probe: %v", err)
			}
			path := filepath.Join(t.TempDir(), "socket.wat")
			if err := os.WriteFile(path, wat, 0o644); err != nil {
				t.Fatal(err)
			}
			e2eharness.CheckWasiSocketReclaim(t, path, tc.name)
		})
	}
}

func TestSelfHostWasmSocketCloseZeroHandles(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/wasm_run.fern")
	bin := buildSelfHostBin(t, gcc, dir, "drivers/wasm_run.fern", "wasm_run")
	for _, tc := range []struct{ name, expr string }{
		{"listen", "net_listen_any(0)"},
		{"connect", "net_dial([0u8, 0u8, 0u8, 0u8], 1, false)"},
		{"accept", "net_accept(stdin_socket())"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := runX86_64Bin(runner, bin)
			cmd.Stdin = strings.NewReader(e2eharness.WithNetBuiltins(e2eharness.WasiSocketCloseProbe(tc.expr)))
			wat, err := cmd.Output()
			if err != nil {
				t.Fatalf("self-host socket probe: %v", err)
			}
			path := filepath.Join(t.TempDir(), "socket.wat")
			if err := os.WriteFile(path, wat, 0o644); err != nil {
				t.Fatal(err)
			}
			e2eharness.CheckWasiSocketReclaim(t, path, tc.name+"-close")
		})
	}
}

func TestSelfHostWasmSocketGuestStorage(t *testing.T) {
	gcc, runner := x86_64Tooling(t)
	dir := t.TempDir()
	copySelfHostDriver(t, dir, "drivers/wasm_run.fern")
	bin := buildSelfHostBin(t, gcc, dir, "drivers/wasm_run.fern", "wasm_run")
	t.Run("close-only-heap-dependency", func(t *testing.T) {
		cmd := runX86_64Bin(runner, bin)
		cmd.Stdin = strings.NewReader(e2eharness.StdinSocket + "function main(): i32 { return tcp_close(stdin_socket()); }")
		wat, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "close.wat")
		if err := os.WriteFile(path, wat, 0o644); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command("wasm-tools", "validate", path).CombinedOutput(); err != nil {
			t.Fatalf("close-only module: %v\n%s", err, out)
		}
	})
	for _, tc := range []struct{ name, expr string }{
		{"listen", "net_listen_any(0)"},
		{"connect", "net_dial(any, 1, false)"},
		{"accept", "net_accept(stdin_socket())"},
		{"port", "net_port(stdin_socket())"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := runX86_64Bin(runner, bin)
			cmd.Stdin = strings.NewReader(e2eharness.WithNetBuiltins(e2eharness.WasiSocketStorageProbe(tc.expr, tc.name != "port", 1)))
			wat, err := cmd.Output()
			if err != nil {
				t.Fatalf("self-host socket probe: %v", err)
			}
			path := filepath.Join(t.TempDir(), "socket.wat")
			if err := os.WriteFile(path, wat, 0o644); err != nil {
				t.Fatal(err)
			}
			operation := tc.name
			if operation != "port" {
				operation += "-close"
			}
			e2eharness.CheckWasiSocketReclaim(t, path, operation)
		})
	}
}
