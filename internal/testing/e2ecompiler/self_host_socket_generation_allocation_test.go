package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

// Each open records the close count of its number in the handle, so a socket
// program has the table of counts. Each listen of std/net makes its options and
// its result, and frees them. A socket has no allocation of its own.
func TestSelfHostSocketsAllocateOnlyTheCloseTableX86_64(t *testing.T) {
	cli := buildSelfHostCLI(t)
	src := filepath.Join(t.TempDir(), "main.fern")
	const program = e2eharness.NetImports + e2eharness.NetCalls + `function main(): i32 {
  unsafe {
    let p = __alloc(8);
    __free(p, 8);
  }
  for i in 0..100 {
    let s = net_listen_any(0);
    if (s.fd < 0) { return 1; }
    if (net_close(s) != 0) { return 2; }
  }
  return 0;
}`
	if err := os.WriteFile(src, []byte(program), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := runX86_64Bin(cli.runner, cli.x86Binary(t, src, "FERN_DEBUG_RC_TRACE=1"))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("run: %v\n%s", err, out)
	}
	events, _ := parseHev(t, string(out))
	// The control, the table, and two blocks for each of the 100 sockets.
	if want := 2 * (1 + 1 + 2*100); len(events) != want {
		t.Fatalf("want %d events, got %d:\n%s", want, len(events), out)
	}
	live := map[uint64]int{}
	longLived := 0
	for at, e := range events {
		if e.kind == "a" {
			live[e.ptr] = at
			continue
		}
		if at-live[e.ptr] > 8 {
			longLived++
		}
		delete(live, e.ptr)
	}
	if longLived != 1 || len(live) != 0 {
		t.Fatalf("want the close table to be the only block that outlives a socket, got %d, and %d blocks with no free:\n%s", longLived, len(live), out)
	}
}

func TestSelfHostSocketGenerationSurvivesTableGrowth(t *testing.T) {
	cli := buildSelfHostCLI(t)
	for _, target := range []string{"x86-64-linux", "arm64-linux", "wasm32-wasi"} {
		t.Run(target, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "main.fern")
			const program = e2eharness.NetImports + e2eharness.NetCalls + `function main(): i32 {
  let s = net_listen_any(0);
  if (s.fd < 0) { return 1; }
  let fd = s.fd;
  unsafe {
    let before = __task_fd_gen(fd);
    for i in 1..512 { __task_fd_gen(i); }
    if (__task_fd_gen(fd) != before) { return 2; }
    if (net_close(s) != 0) { return 3; }
    if (__task_fd_gen(fd) != before + 1) { return 4; }
    for i in 512..1024 { __task_fd_gen(i); }
    if (__task_fd_gen(fd) != before + 1) { return 5; }
  }
  return 0;
}`
			if err := os.WriteFile(src, []byte(program), 0o644); err != nil {
				t.Fatal(err)
			}
			var cmd *exec.Cmd
			switch target {
			case "arm64-linux":
				_, qemu := arm64Tooling(t)
				cmd = runArm64Bin(qemu, cli.arm64Binary(t, src))
			case "wasm32-wasi":
				cmd = exec.Command("wasmtime", "run", "-S", "inherit-network", cli.wasmComponent(t, src))
			default:
				cmd = runX86_64Bin(cli.runner, cli.x86Binary(t, src))
			}
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("run: %v\n%s", err, out)
			}
		})
	}
}
