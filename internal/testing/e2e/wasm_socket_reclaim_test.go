package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

func TestWasmTcpLifecycleCensus(t *testing.T) {
	component := buildLeakCheckCLIComponent(t, e2eharness.WasiTCPCensusProbe, false)
	e2eharness.CheckWasiSocketCensus(t, component)
}

func TestWasmSocketSetupReclaimsOnError(t *testing.T) {
	fern := e2eharness.BuildLangBinForInterp(t)
	for _, tc := range []struct{ name, prelude, expr string }{
		{"listen", e2eharness.NetImports + e2eharness.NetCalls, "net_listen_any(0).fd"},
		{"connect", e2eharness.NetImports + e2eharness.NetCalls, "net_dial([0u8, 0u8, 0u8, 0u8], 1, false).fd"},
		{"udp", e2eharness.UdpStdSend + e2eharness.UDPSendOnce, "send_once([127u8, 0u8, 0u8, 1u8], 1, \"x\")"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			src, wasm := filepath.Join(dir, "main.fern"), filepath.Join(dir, "main.wasm")
			if err := os.WriteFile(src, []byte(tc.prelude+"function main(): i32 { return "+tc.expr+"; }"), 0o644); err != nil {
				t.Fatal(err)
			}
			if out, err := exec.Command(fern, "-target", "wasm32-wasi", "-emit", "core-module", "-o", wasm, src).CombinedOutput(); err != nil {
				t.Fatalf("build socket probe: %v\n%s", err, out)
			}
			e2eharness.CheckWasiSocketReclaim(t, wasm, tc.name)
		})
	}
}

func TestWasmSocketCloseZeroHandles(t *testing.T) {
	fern := e2eharness.BuildLangBinForInterp(t)
	for _, tc := range []struct{ name, expr string }{
		{"listen", "net_listen_any(0)"},
		{"connect", "net_dial([0u8, 0u8, 0u8, 0u8], 1, false)"},
		{"accept", "net_accept(stdin_socket())"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			src, wasm := filepath.Join(dir, "main.fern"), filepath.Join(dir, "main.wasm")
			body := e2eharness.WasiSocketCloseProbe(tc.expr)
			if err := os.WriteFile(src, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			if out, err := exec.Command(fern, "-target", "wasm32-wasi", "-emit", "core-module", "-o", wasm, src).CombinedOutput(); err != nil {
				t.Fatalf("build socket probe: %v\n%s", err, out)
			}
			e2eharness.CheckWasiSocketReclaim(t, wasm, tc.name+"-close")
		})
	}
}

func TestWasmSocketGuestStorage(t *testing.T) {
	fern := e2eharness.BuildLangBinForInterp(t)
	for _, tc := range []struct{ name, expr string }{
		{"listen", "net_listen_any(0)"},
		{"connect", "net_dial(any, 1, false)"},
		{"accept", "net_accept(stdin_socket())"},
		{"port", "net_port(stdin_socket())"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			src, wasm := filepath.Join(dir, "main.fern"), filepath.Join(dir, "main.wasm")
			body := e2eharness.WasiSocketStorageProbe(tc.expr, tc.name != "port", 0)
			if err := os.WriteFile(src, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			if out, err := exec.Command(fern, "-target", "wasm32-wasi", "-emit", "core-module", "-o", wasm, src).CombinedOutput(); err != nil {
				t.Fatalf("build socket probe: %v\n%s", err, out)
			}
			operation := tc.name
			if operation != "port" {
				operation += "-close"
			}
			e2eharness.CheckWasiSocketReclaim(t, wasm, operation)
		})
	}
}
