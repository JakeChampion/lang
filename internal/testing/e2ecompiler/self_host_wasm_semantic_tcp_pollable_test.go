package e2ecompiler

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	e2eharness "github.com/jakechampion/lang/internal/testing/e2eharness"
)

func TestSelfHostWasmSemanticTCPPollable(t *testing.T) {
	wasmtime := e2eharness.Wasmtime(t)
	dir := t.TempDir()
	h := selfHostCLIForHost(t)
	driver := h.cli
	src, wat := filepath.Join(dir, "main.fern"), filepath.Join(dir, "main.wat")
	const probe = `import "std/poll";
` + e2eharness.NetImports + e2eharness.NetCalls + `function main(): i32 {
    let fd: Socket = net_listen_any(0);
    if (fd.fd < 0) { return 1; }
    let p = poll.socket(fd.fd);
    if (p.token < 0) { return 2; }
    if (!p.close()) { return 3; }
    return net_close(fd);
}`
	if err := os.WriteFile(src, []byte(probe), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(driver, "-target", "wasm32-wasi", "-emit", "asm", "-o", wat, src, h.stdlib)
	cmd.Env = append(os.Environ(), "FERN_STRICT_IR=1", "FERN_SEM_IR_REPORT=1")
	report, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("compile: %v\n%s", err, report)
	}
	requireCompleteHTTPSemanticLowering(t, report)
	text, err := os.ReadFile(wat)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(text), "call $__fern_tcp_pollable") {
		t.Fatal("semantic tcp_pollable call was not emitted")
	}
	component := filepath.Join(dir, "main.wasm")
	if out, err := exec.Command(driver, "-target", "wasm32-wasi", "-o", component, src, h.stdlib).CombinedOutput(); err != nil {
		t.Fatalf("compile to a component: %v\n%s", err, out)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, wasmtime, "run", "-S", "inherit-network", component).CombinedOutput(); err != nil {
		t.Fatalf("live socket subscription: %v\n%s", err, out)
	}
}
