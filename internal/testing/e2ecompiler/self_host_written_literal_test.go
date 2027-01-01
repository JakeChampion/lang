package e2ecompiler

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

var poolLoad = regexp.MustCompile(`\.K\d+\(%rip\)`)

// A literal that a builtin writes in place is a heap box, directly and through
// a callee's parameter. A literal that a callee only reads stays a constant
// (#14013). A scalar array literal leaves the constant pool for a box; a byte
// literal keeps its constant source and copies it into a box.
func TestSelfHostWrittenLiteralIsHeapX86_64(t *testing.T) {
	boxedProbes(t)
	cli := newStrictCLI(t)
	const imports = "import \"std/reactor\";\n"
	const watch = "@noinline function watch(r: reactor.Reactor, events: i32[]): i32 { return r.wait(events, 0); }\n"
	const relay = "@noinline function relay(r: reactor.Reactor, events: i32[]): i32 { return watch(r, events); }\n"
	const forward = "@noinline function forward(r: reactor.Reactor, events: i32[]): i32 { return relay(r, events); }\n"
	const peek = "@noinline function peek(events: i32[]): i32 { return events[0]; }\n"
	const peekBytes = "@noinline function peek(buf: u8[]): i32 { return buf[0] as i32; }\n"
	const box = "call __fern_arr_box"
	const copy = "call __fn___fern_arr_slice_u8"
	for _, tc := range []struct {
		name, src, marker string
		heap, pool        bool
	}{
		{"direct", imports + "function main(): i32 { let r = reactor.open(); let e: i32[] = [0, 0, 0, 0]; return r.wait(e, 0) + e[0]; }", box, true, false},
		{"through-a-call", imports + watch + "function main(): i32 { let r = reactor.open(); let e: i32[] = [0, 0, 0, 0]; return watch(r, e) + e[0]; }", box, true, false},
		{"through-two-calls", imports + watch + relay + "function main(): i32 { let r = reactor.open(); let e: i32[] = [0, 0, 0, 0]; return relay(r, e) + e[0]; }", box, true, false},
		{"caller-first-chain", imports + forward + relay + watch + "function main(): i32 { let r = reactor.open(); let e: i32[] = [0, 0, 0, 0]; return forward(r, e) + e[0]; }", box, true, false},
		{"leaf-first-chain", imports + watch + relay + forward + "function main(): i32 { let r = reactor.open(); let e: i32[] = [0, 0, 0, 0]; return forward(r, e) + e[0]; }", box, true, false},
		{"udp-data", "import \"std/net\"; import \"std/result\"; function main(): i32 { let e: u8[] = [0u8, 0u8, 0u8, 0u8]; let n = 0; unsafe { let s: Socket = __socket_from_fd(0 - 1); n = net.recv_into(s, e, __alloc_u8(19)).unwrap_or(0); } return e[0] as i32; }", copy, true, true},
		{"udp-sender", "import \"std/net\"; import \"std/result\"; function main(): i32 { let e: u8[] = [0u8, 0u8, 0u8, 0u8]; let n = 0; unsafe { let s: Socket = __socket_from_fd(0 - 1); n = net.recv_into(s, __alloc_u8(4), e).unwrap_or(0); } return e[0] as i32; }", copy, true, true},
		{"read-only-callee", peek + "function main(): i32 { let e: i32[] = [0, 0, 0, 0]; return peek(e); }", box, false, true},
		{"tcp_recv_into", e2eharness.NetImports + e2eharness.NetCalls + "function main(): i32 { let b: u8[] = [0u8, 0u8]; let r = 0; unsafe { let s: Socket = __socket_from_fd(0 - 1); r = net_read(s, b); } return (b[0] as i32) & 0; }", copy, true, true},
		{"socket-address", "import \"std/net\"; import \"std/result\"; function main(): i32 { let b: u8[] = [0u8, 0u8, 0u8, 0u8]; let r = 0; unsafe { let s: Socket = __socket_from_fd(0 - 1); r = net.addr_into(s, false, b).unwrap_or(0); } return (b[0] as i32) & 0; }", copy, true, true},
		{"udp-both", "import \"std/net\"; import \"std/result\"; function main(): i32 { let b: u8[] = [0u8, 0u8]; let f: u8[] = [1u8, 1u8]; let r = 0; unsafe { let s: Socket = __socket_from_fd(0 - 1); r = net.recv_into(s, b, f).unwrap_or(0); } return ((b[0] as i32) + (f[0] as i32)) & 0; }", copy, true, true},
		{"read-only-bytes", peekBytes + "function main(): i32 { let b: u8[] = [0u8, 0u8]; return peek(b); }", copy, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			asm := cli.emit(t, "x86-64-linux", tc.src)
			body := selfHostFnBody(t, []byte(asm), "main")
			if got := poolLoad.MatchString(body); got != tc.pool {
				t.Errorf("constant-pool load present=%v, want %v:\n%s", got, tc.pool, body)
			}
			if got := strings.Contains(body, tc.marker); got != tc.heap {
				t.Errorf("%s present=%v, want %v:\n%s", tc.marker, got, tc.heap, body)
			}
			if code, out := cli.runX86(t, asm); code != 0 {
				t.Errorf("exit %d, want 0: %s", code, out)
			}
		})
	}
}

// The constant data is read-only in the image. A literal handed to
// reactor_wait, directly and through a callee, and a length write on the
// shared empty array must not touch it.
func TestSelfHostWrittenLiteralImage(t *testing.T) {
	cli := buildSelfHostCLI(t)
	if len(cli.runner) != 0 {
		t.Skip("requires native x86-64 Linux memory protection")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "main.fern")
	if err := os.WriteFile(src, []byte(`import "std/reactor";
@noinline function watch(r: reactor.Reactor, events: i32[]): i32 { return r.wait(events, 0); }
function main(): i32 {
  let r = reactor.open();
  let a: i32[] = [0, 0, 0, 0];
  let b: i32[] = [0, 0, 0, 0];
  let empty: u8[] = __alloc_u8(0);
  unsafe { __arr_set_len(empty, 0); }
  return r.wait(a, 0) + watch(r, b) + empty.len() + a[0] + b[0];
}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, flags := range [][]string{nil, {"-pie"}} {
		name := strings.TrimPrefix(strings.Join(flags, "-"), "-")
		if name == "" {
			name = "plain"
		}
		t.Run(name, func(t *testing.T) {
			bin := filepath.Join(dir, name)
			cmd := cli.compileCmd("x86-64-linux", bin, src, flags...)
			cmd.Env = childEnv()
			if msg, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("compile: %v\n%s", err, msg)
			}
			if err := os.Chmod(bin, 0o755); err != nil {
				t.Fatal(err)
			}
			c := withoutCoreDump(runX86_64Bin(cli.runner, bin))
			out, _ := c.CombinedOutput()
			if c.ProcessState == nil || c.ProcessState.ExitCode() != 0 {
				t.Fatalf("want exit 0, got %v\n%s", c.ProcessState, out)
			}
		})
	}
}
