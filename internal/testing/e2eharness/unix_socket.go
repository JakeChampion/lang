package e2eharness

func NetUnixProbe() string {
	return `import "std/filesystem";
import "std/clock";
import "std/time";
import "std/net";
import "std/errno";
import "std/string";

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

function errno_of[T](r: Result[T, net.NetError]): i32 {
    match (r) {
        Ok(fd) => { return 0; },
        Err(e) => { return e.errno(); },
    }
}

function main(): i32 {
    let path: string = "/tmp/fern-net-unix-" + ((clock.unix_millis() % (1000000 as i64)) as i32).to_string();
    let Ok(ln) = net.listen_unix(path, 4) else { return fail(1); };
    let Ok(c) = net.connect_unix(path) else { return fail(2); };
    let Ok(a) = net.accept(ln) else { return fail(3); };
    if (tcp_send_bytes(c, [104u8, 105u8]) != 2) { return fail(4); }
    let got: u8[] = recv(a, 16);
    if (got.len() != 2 || got[0] != 104u8 || got[1] != 105u8) { return fail(5); }
    if (tcp_send_bytes(a, [121u8, 111u8]) != 2) { return fail(6); }
    let back: u8[] = recv(c, 16);
    if (back.len() != 2 || back[0] != 121u8) { return fail(7); }
    match (net.listen_unix(path, 4)) {
        Ok(fd) => { return fail(8); },
        Err(e) => { if (!e.eq(net.AddrInUse)) { return fail(9); } },
    }
    tcp_close(a);
    tcp_close(c);
    tcp_close(ln);
    match (filesystem.remove(path)) {
        Ok(_) => {},
        Err(e) => { return fail(10); },
    }
    if (errno_of(net.connect_unix(path)) != errno.ENOENT) { return fail(11); }
    let long: string = "/tmp/" + "a".repeat(120);
    if (errno_of(net.listen_unix(long, 4)) != errno.ENAMETOOLONG) { return fail(12); }
    if (errno_of(net.connect_unix(long)) != errno.ENAMETOOLONG) { return fail(13); }
    print("ok");
    return 42;
}
`
}
