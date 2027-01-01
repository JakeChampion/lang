package e2eharness

func SendQueueProbe() string {
	return `import "std/clock";
import "core/int";
import "std/string";
` + NetImports + NetCalls + `
function fail(n: i32): i32 {
    print(n.to_string());
    return n;
}

function main(): i32 {
    let any: u8[] = [0u8, 0u8, 0u8, 0u8];
    let ln: Socket = tcp_listen_with(any, 0, 4, false);
    if (ln.fd < 0) { return fail(1); }
    let port: i32 = tcp_local_port(ln);
    if (port <= 0) { return fail(2); }
    let c: Socket = tcp_connect_with([127u8, 0u8, 0u8, 1u8], port, false);
    if (c.fd < 0) { return fail(3); }
    let a: Socket = tcp_accept(ln);
    if (a.fd < 0) { return fail(4); }
    if (target_os() == "wasi") {
        if (net_count(net.send_queue(a)) != 0 - 58) { return fail(5); }
    } else {
        if (net_count(net.send_queue(a)) != 0) { return fail(6); }
        if (net_done(net.set_nonblocking(a, true)) != 0) { return fail(7); }
        let chunk: u8[] = "x".repeat(65536).bytes();
        let sent: i32 = 0;
        let refused: bool = false;
        let rounds: i32 = 0;
        while (rounds < 1024) {
            let n: i32 = tcp_send_bytes(a, chunk);
            if (n <= 0) { refused = true; break; }
            sent = sent + n;
            rounds = rounds + 1;
        }
        // The kernel refused a send, so the queue holds unacknowledged bytes.
        if (!refused || sent < 65536) { return fail(8); }
        if (net_count(net.send_queue(a)) <= 0) { return fail(9); }
        let buf: u8[] = __alloc_u8(65536);
        let total: i32 = 0;
        while (total < sent) {
            let got: i32 = tcp_recv_into(c, buf);
            if (got <= 0) { return fail(10); }
            total = total + got;
        }
        let waited: i32 = 0;
        while (waited < 200 && net_count(net.send_queue(a)) > 0) {
            clock.sleep_millis(10 as i64);
            waited = waited + 1;
        }
        if (net_count(net.send_queue(a)) != 0) { return fail(11); }
    }
    tcp_close(c);
    tcp_close(a);
    tcp_close(ln);
    print("ok");
    return 42;
}
`
}
