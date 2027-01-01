package e2eharness

func RelistenProbe() string {
	return `import "core/int";
import "std/time";
` + NetImports + NetCalls + `
// recv reads once from sock within five seconds: the bytes, none at the end
// of the stream, when nothing came, or when the read failed.
function recv(sock: Socket, max: i32): u8[] {
    match (net.read_watched(sock, max, time.duration_millis(5000), 1)) {
        Ok(net.Chunk(b)) => { return b; },
        _ => {}
    }
    let none: u8[] = [];
    return none;
}

function fail(n: i32): i32 {
    print(n.to_string());
    return n;
}

function main(): i32 {
    let any: u8[] = [0u8, 0u8, 0u8, 0u8];
    let ln: Socket = net_listen(any, 0, 4, false);
    if (ln.fd < 0) { return fail(1); }
    let port: i32 = net_port(ln);
    if (port <= 0) { return fail(2); }
    let c: Socket = net_dial([127u8, 0u8, 0u8, 1u8], port, false);
    if (c.fd < 0) { return fail(3); }
    let a: Socket = net_accept(ln);
    if (a.fd < 0) { return fail(4); }
    if (net_write(a, [120u8]) != 1) { return fail(5); }
    net_close(a);
    let got: u8[] = recv(c, 16);
    if (got.len() != 1 || got[0] != 120u8) { return fail(6); }
    let eof: u8[] = recv(c, 16);
    if (eof.len() != 0) { return fail(7); }
    net_close(c);
    net_close(ln);
    let again: Socket = net_listen(any, port, 4, false);
    if (again.fd < 0) { return fail(8); }
    net_close(again);
    let plain: Socket = net_listen_any(port);
    if (plain.fd < 0) { return fail(9); }
    net_close(plain);
    print("ok");
    return 42;
}
`
}
