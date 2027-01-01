package e2ecompiler

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakechampion/lang/internal/testing/e2eharness"
)

func TestSelfHostWasmComponentWaits(t *testing.T) {
	for _, tool := range []string{"wasm-tools", "wasmtime"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s not on PATH", tool)
		}
	}
	cli := newStrictCLI(t)

	component := func(t *testing.T, name, src string) string {
		t.Helper()
		dir := t.TempDir()
		path := filepath.Join(dir, name+".fern")
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		comp := filepath.Join(dir, name+".component.wasm")
		cmd := runX86_64Bin(cli.runner, cli.bin, "-target", "wasm32-wasi", "-o", comp, path, cli.stdlib)
		cmd.Env = append(os.Environ(), "FERN_STRICT_IR=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("component build: %v\n%s", err, out)
		}
		return comp
	}

	t.Run("sleep", func(t *testing.T) {
		comp := component(t, "sleep", `import "std/clock";
function main(): i32 {
    let t0: i64 = clock.monotonic_nanos();
    clock.sleep_millis(80 as i64);
    let t1: i64 = clock.monotonic_nanos();
    clock.sleep_nanos(5000000 as i64);
    let t2: i64 = clock.monotonic_nanos();
    if (t1 - t0 < 80000000 as i64) { print("sleep_ms returned early"); return 1; }
    if (t2 - t1 < 5000000 as i64) { print("sleep_ns returned early"); return 2; }
    print("ok");
    return 0;
}
`)
		out, err := exec.Command("wasmtime", "run", comp).CombinedOutput()
		if got := strings.TrimSpace(string(out)); err != nil || got != "ok" {
			t.Fatalf("stdout %q (%v), want \"ok\"", got, err)
		}
	})

	t.Run("poll_empty_set", func(t *testing.T) {
		const src = `import "core/int";
import "std/poll";

function main(): i32 {
    let fds: i32[] = [];
    print(poll.wait(fds, 0).to_string());
    return 0;
}
`
		comp := component(t, "poll", src)
		gotOut, gerr := exec.Command("wasmtime", "run", comp).CombinedOutput()
		native := buildFernCLIBin(t)
		dir := t.TempDir()
		path := filepath.Join(dir, "poll.fern")
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		ncomp := filepath.Join(dir, "poll.native.wasm")
		if out, err := exec.Command(native, "-target", "wasm32-wasi", "-o", ncomp, path).CombinedOutput(); err != nil {
			t.Fatalf("native component build: %v\n%s", err, out)
		}
		wantOut, werr := exec.Command("wasmtime", "run", ncomp).CombinedOutput()
		if werr != nil || strings.TrimSpace(string(wantOut)) == "" {
			t.Fatalf("native's component printed no verdict: %v\n%s", werr, wantOut)
		}
		if gerr != nil || string(gotOut) != string(wantOut) {
			t.Fatalf("self-host component printed %q (%v), native's %q", gotOut, gerr, wantOut)
		}
	})

	for _, p := range []struct {
		name string
		src  func() string
	}{
		{"reactor_floor", e2eharness.ReactorProbe},
		{"socket_ctl", e2eharness.SocketCtlProbe},
		{"udp", e2eharness.UdpSocketProbe},
		{"net_udp", e2eharness.NetUdpProbe},
		{"tcp_bytes", tcpBytesProbe},
		{"reactor_grow", reactorGrowProbe},
	} {
		t.Run(p.name, func(t *testing.T) {
			comp := component(t, p.name, p.src())
			out, err := exec.Command("wasmtime", "run", "-S", "inherit-network", comp).CombinedOutput()
			if _, exited := err.(*exec.ExitError); err != nil && !exited {
				t.Fatalf("wasmtime run: %v\n%s", err, out)
			}
			if got := strings.TrimSpace(string(out)); got != "ok" {
				t.Fatalf("want \"ok\" on stdout; first failing check: %s", got)
			}
		})
	}
}

func tcpBytesProbe() string {
	return `import "core/int";
` + e2eharness.NetImports + e2eharness.NetCalls + `
function fail(n: i32): i32 {
    print(n.to_string());
    return n;
}

function main(): i32 {
    let any: u8[] = [0u8, 0u8, 0u8, 0u8];
    let ln: Socket = net_listen(any, 0, 4, false);
    if (ln.fd < 0) { return fail(1); }
    let c: Socket = net_dial([127u8, 0u8, 0u8, 1u8], net_port(ln), false);
    if (c.fd < 0) { return fail(2); }
    let a: Socket = net_accept(ln);
    if (a.fd < 0) { return fail(3); }
    if (net_write(c, [98u8, 121u8, 116u8, 101u8, 115u8]) != 5) { return fail(4); }
    let buf: u8[] = [0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8];
    if (net_read(a, buf) != 5) { return fail(5); }
    if (buf[0] != 98u8 || buf[4] != 115u8) { return fail(6); }
    net_close(a);
    net_close(c);
    net_close(ln);
    print("ok");
    return 0;
}
`
}

func reactorGrowProbe() string {
	return `import "std/clock";
import "std/reactor";
import "std/result";
import "core/int";
` + e2eharness.NetImports + e2eharness.NetCalls + `
function fail(n: i32): i32 {
    print(n.to_string());
    return n;
}

function index_of(fds: i32[], fd: i32): i32 {
    let i: i32 = 0;
    while (i < fds.len()) {
        if (fds[i] == fd) { return i; }
        i = i + 1;
    }
    return 0 - 1;
}

// Waits until every descriptor in fds has been reported with bit, or 200
// waits pass; whether all were.
function all_report(r: reactor.Reactor, events: i32[], fds: i32[], bit: i32): bool {
    let seen: i32[] = [];
    while (seen.len() < fds.len()) {
        seen = seen.append(0);
    }
    let left: i32 = fds.len();
    let waits: i32 = 0;
    while (left > 0 && waits < 200) {
        let n: i32 = r.wait(events, 2000);
        let j: i32 = 0;
        while (j < n) {
            let at: i32 = index_of(fds, events[j * 2]);
            if (at >= 0 && seen[at] == 0 && (events[j * 2 + 1] & bit) == bit) {
                seen = seen.with(at, 1);
                left = left - 1;
            }
            j = j + 1;
        }
        waits = waits + 1;
    }
    return left == 0;
}

function main(): i32 {
    let any: u8[] = [0u8, 0u8, 0u8, 0u8];
    let ln: Socket = net_listen(any, 0, 32, false);
    if (ln.fd < 0) { return fail(1); }
    let port: i32 = net_port(ln);
    let r = reactor.open();
    if (r.token < 0) { return fail(2); }
    let cs: Socket[] = [];
    let accs: Socket[] = [];
    let all: i32[] = [];
    let acc_fds: i32[] = [];
    let i: i32 = 0;
    while (i < 20) {
        let c: Socket = net_dial([127u8, 0u8, 0u8, 1u8], port, false);
        if (c.fd < 0) { return fail(3); }
        let a: Socket = net_accept(ln);
        let tries: i32 = 0;
        while (a.fd < 0 && tries < 200) {
            clock.sleep_millis(5 as i64);
            a = net_accept(ln);
            tries = tries + 1;
        }
        if (a.fd < 0) { return fail(4); }
        if (r.watch(c.fd, reactor.READ.with(reactor.WRITE)).is_err() || r.watch(a.fd, reactor.READ.with(reactor.WRITE)).is_err()) { return fail(5); }
        all = all.append(c.fd).append(a.fd);
        acc_fds = acc_fds.append(a.fd);
        cs = cs.append(c);
        accs = accs.append(a);
        i = i + 1;
    }
    let events: i32[] = [];
    while (events.len() < 128) {
        events = events.append(0);
    }
    if (!all_report(r, events, all, 2)) { return fail(6); }
    let before: i64 = __heap_alloc_count();
    let n: i32 = r.wait(events, 2000);
    let after: i64 = __heap_alloc_count();
    if (n < 1) { return fail(7); }
    if (after != before) { return fail(8); }
    i = 0;
    while (i < 20) {
        if (net_write(cs[i], [120u8]) != 1) { return fail(9); }
        i = i + 1;
    }
    if (!all_report(r, events, acc_fds, 1)) { return fail(10); }
    let buf: u8[] = [0u8, 0u8, 0u8, 0u8];
    i = 0;
    while (i < 20) {
        if (net_read(accs[i], buf) != 1 || buf[0] != 120u8) { return fail(11); }
        i = i + 1;
    }
    i = 0;
    while (i < 20) {
        if (r.unwatch(cs[i].fd).is_err() || r.unwatch(accs[i].fd).is_err()) { return fail(12); }
        i = i + 1;
    }
    for conn in cs { net_close(conn); }
    for acc in accs { net_close(acc); }
    net_close(ln);
    if (r.close() != 0) { return fail(13); }
    print("ok");
    return 0;
}
`
}
