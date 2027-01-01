package e2eharness

func ReactorProbe() string {
	return `import "std/clock";
import "core/int";
import "std/errno";
import "std/reactor";
import "std/result";
` + NetImports + NetCalls + `
function fail(n: i32): i32 {
    print(n.to_string());
    return n;
}

// EINVAL as the target numbers it: wasi's own table on wasm.
function einval(): i32 {
    if (target_os() == "wasi") { return 28; }
    return 22;
}

function eagain(): i32 {
    if (target_os() == "darwin") { return 35; }
    if (target_os() == "wasi") { return 6; }
    return 11;
}

// The floor exposes -errno, including a kernel wait a signal interrupts
// where nothing restarts it. Keep the original deadline when retrying
// EINTR.
function wait_until(r: reactor.Reactor, events: i32[], timeout_ms: i32): i32 {
    let interrupted: i32 = 0 - 4;
    if (target_os() == "wasi") { interrupted = 0 - 27; }
    let deadline: i64 = clock.monotonic_nanos() + timeout_ms as i64 * (1000000 as i64);
    let remaining: i32 = timeout_ms;
    while (true) {
        let n: i32 = r.wait(events, remaining);
        if (n != interrupted) { return n; }
        let ns: i64 = deadline - clock.monotonic_nanos();
        if (ns <= (0 as i64)) { return 0; }
        remaining = ((ns + (999999 as i64)) / (1000000 as i64)) as i32;
    }
    return 0;
}

// One wait that must report want with the readiness bits in ready
// among its pairs; a host may report a socket ready spuriously, so other
// pairs are not a failure. Anything else is the failing check.
function expect_ready(r: reactor.Reactor, want: i32, ready: i32, timeout_ms: i32, check: i32): i32 {
    let events: i32[] = [0, 0, 0, 0, 0, 0, 0, 0];
    let n: i32 = wait_until(r, events, timeout_ms);
    if (n < 1 || n > 4) { return fail(check); }
    let i: i32 = 0;
    while (i < n) {
        if (events[i * 2] == want && (events[i * 2 + 1] & ready) == ready) { return 0; }
        i = i + 1;
    }
    return fail(check);
}

// One wait that must report both pairs: want_a with the bits in ready_a
// and want_b with the bits in ready_b. Two descriptors ready before the
// wait come back in one batch, which is what shows each of the kernel's
// events turned into its pair in the caller's array without treading on
// the next.
function expect_both(r: reactor.Reactor, want_a: i32, ready_a: i32, want_b: i32, ready_b: i32, timeout_ms: i32, check: i32): i32 {
    let events: i32[] = [0, 0, 0, 0, 0, 0, 0, 0];
    let n: i32 = wait_until(r, events, timeout_ms);
    if (n < 2 || n > 4) { return fail(check); }
    let seen_a: bool = false;
    let seen_b: bool = false;
    let i: i32 = 0;
    while (i < n) {
        if (events[i * 2] == want_a && (events[i * 2 + 1] & ready_a) == ready_a) { seen_a = true; }
        if (events[i * 2] == want_b && (events[i * 2 + 1] & ready_b) == ready_b) { seen_b = true; }
        i = i + 1;
    }
    if (seen_a && seen_b) { return 0; }
    return fail(check);
}

function refused(r: Result[(), IoError]): i32 {
    return match (r) { Ok(_) => 0, Err(e) => errno.of(e) };
}

function main(): i32 {
    let r = reactor.open();
    if (r.token < 0) { return fail(1); }
    let one: i32[] = [0];
    if (r.wait(one, 0) != 0 - einval()) { return fail(3); }
    let events: i32[] = [0, 0, 0, 0];
    if (wait_until(r, events, 20) != 0) { return fail(4); }
    let any: u8[] = [0u8, 0u8, 0u8, 0u8];
    let ln: Socket = net_listen(any, 0, 4, false);
    if (ln.fd < 0) { return fail(5); }
    let port: i32 = net_port(ln);
    if (r.watch(ln.fd, reactor.READ).is_err()) { return fail(6); }
    if (wait_until(r, events, 20) != 0) { return fail(7); }
    // Interest 4 is EPOLLEXCLUSIVE, which the kernel refuses on a
    // modification: asking it of a descriptor already in the set proves
    // the bit reached epoll_ctl rather than being masked off.
    if (target_os() == "linux" && refused(r.watch(ln.fd, reactor.READ.with(reactor.EXCLUSIVE))) != einval()) { return fail(31); }
    let c: Socket = net_dial([127u8, 0u8, 0u8, 1u8], port, false);
    if (c.fd < 0) { return fail(8); }
    if (expect_ready(r, ln.fd, 1, 2000, 9) != 0) { return 9; }
    let a: Socket = net_accept(ln);
    if (a.fd < 0) { return fail(10); }
    if (r.watch(a.fd, reactor.READ).is_err()) { return fail(11); }
    if (r.unwatch(ln.fd).is_err()) { return fail(12); }
    // A host may report a new connection readable before any bytes come
    // (wasmtime 51 does), so a read clears that before the idle wait.
    if (net_done(net.set_nonblocking(a, true)) != 0) { return fail(39); }
    if (net_read(a, [0u8]) != 0 - eagain()) { return fail(40); }
    if (net_done(net.set_nonblocking(a, false)) != 0) { return fail(41); }
    if (wait_until(r, events, 20) != 0) { return fail(13); }
    if (net_write(c, [104u8, 105u8]) != 2) { return fail(14); }
    if (expect_ready(r, a.fd, 1, 2000, 15) != 0) { return 15; }
    let buf: u8[] = [0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8];
    if (net_read(a, buf) != 2) { return fail(16); }
    if (buf[0] != 104u8 || buf[1] != 105u8) { return fail(17); }
    if (r.watch(c.fd, reactor.WRITE).is_err()) { return fail(18); }
    if (expect_ready(r, c.fd, 2, 2000, 19) != 0) { return 19; }
    if (r.watch(c.fd, reactor.READ).is_err()) { return fail(20); }
    if (net_done(net.set_nonblocking(a, true)) != 0) { return fail(21); }
    // Reading until -EAGAIN is what clears a readiness the host reported
    // spuriously, so the idle wait after it must be quiet. A serve loop
    // drains every readable event this way, so the empty read must also
    // leave nothing behind: the wasm leg runs under the leak census, which
    // is what catches the empty list the host materialises through
    // cabi_realloc (#10608).
    if (net_read(a, buf) != 0 - eagain()) { return fail(22); }
    if (wait_until(r, events, 20) != 0) { return fail(23); }
    if (net_write(a, [121u8, 111u8]) != 2) { return fail(29); }
    if (expect_ready(r, c.fd, 1, 2000, 24) != 0) { return 24; }
    let got: u8[] = [0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8, 0u8];
    if (net_read(c, got) != 2 || got[0] != 121u8) { return fail(25); }
    // Closing a watched socket unwatches it.
    net_close(c);
    if (expect_ready(r, a.fd, 1, 2000, 27) != 0) { return 27; }
    if (net_read(a, buf) != 0) { return fail(28); }
    // a at its end and a second connection pending at the listener,
    // watched again: two descriptors ready before one wait, reported as
    // two pairs. The connection reaches the listener on the host's time
    // (Darwin's loopback is asynchronous), so the listener is waited for
    // alone, with a unwatched, before both are watched for the one wait.
    if (r.unwatch(a.fd).is_err()) { return fail(36); }
    if (r.watch(ln.fd, reactor.READ).is_err()) { return fail(32); }
    let c2: Socket = net_dial([127u8, 0u8, 0u8, 1u8], port, false);
    if (c2.fd < 0) { return fail(33); }
    if (expect_ready(r, ln.fd, 1, 2000, 37) != 0) { return 37; }
    if (r.watch(a.fd, reactor.READ).is_err()) { return fail(38); }
    if (expect_both(r, ln.fd, 1, a.fd, 1, 2000, 34) != 0) { return 34; }
    net_close(c2);
    if (r.unwatch(ln.fd).is_err()) { return fail(35); }
    if (r.unwatch(a.fd).is_err()) { return fail(42); }
    net_close(a);
    net_close(ln);
    if (r.close() != 0) { return fail(30); }
    print("ok");
    return 42;
}
`
}
