package e2eharness

func UdpSocketProbe() string {
	return `import "core/int";
import "std/option";
` + NetImports + NetCalls + `
function fail(n: i32): i32 {
    print(n.to_string());
    return n;
}

function zeros(n: i32): u8[] {
    let b: u8[] = [];
    let i: i32 = 0;
    while (i < n) {
        b = b.append(0u8);
        i = i + 1;
    }
    return b;
}

function port_of(from: u8[]): i32 {
    return ((from[17] as i32) << 8) | (from[18] as i32);
}

function eafnosupport(): i32 {
    if (target_os() == "darwin") { return 47; }
    if (target_os() == "wasi") { return 5; }
    return 97;
}

function main(): i32 {
    let lo: u8[] = [127u8, 0u8, 0u8, 1u8];
    let peer: u8[] = [];
    let a: Socket = net_open(net.udp_socket(net_address(lo, 0)));
    if (a.fd < 0) { return fail(1); }
    let pa: i32 = tcp_local_port(a);
    if (pa <= 0) { return fail(2); }
    let b: Socket = net_open(net.udp_socket(net_address(lo, 0)));
    if (b.fd < 0) { return fail(3); }
    let pb: i32 = tcp_local_port(b);
    if (pb <= 0 || pb == pa) { return fail(4); }
    if (net_count(net.send_to(a, "ping".bytes(), net_address(lo, pb))) != 4) { return fail(5); }
    let buf: u8[] = zeros(16);
    let from: u8[] = zeros(19);
    if (net_count(net.recv_into(b, buf, from)) != 4) { return fail(6); }
    if (buf[0] != 112u8 || buf[1] != 105u8 || buf[2] != 110u8 || buf[3] != 103u8) { return fail(7); }
    if (from[0] != 4u8 || from[1] != 127u8 || from[2] != 0u8 || from[3] != 0u8 || from[4] != 1u8 || from[5] != 0u8) { return fail(8); }
    if (port_of(from) != pa) { return fail(9); }
    // b fixes a as its peer and answers without naming it.
    if (net_done(net.set_peer(b, net_address(lo, pa))) != 0) { return fail(10); }
    // A datagram socket has no peer key, connected or not.
    if (net.peer_key(b).is_some()) { return fail(23); }
    if (net_count(net.send_to(b, "pong!".bytes(), net_address(peer, 0))) != 5) { return fail(11); }
    if (net_count(net.recv_into(a, buf, from)) != 5 || buf[4] != 33u8) { return fail(12); }
    if (port_of(from) != pb) { return fail(13); }
    // A receive buffer shorter than the datagram keeps its first bytes.
    if (net_count(net.send_to(a, "abcdef".bytes(), net_address(lo, pb))) != 6) { return fail(14); }
    let small: u8[] = zeros(4);
    if (net_count(net.recv_into(b, small, from)) != 4 || small[3] != 100u8) { return fail(15); }
    // The port a holds is refused to a second socket, and an address of
    // neither family's length is refused before any socket exists.
    if (net_open(net.udp_socket(net_address(lo, pa))).fd >= 0) { return fail(16); }
    let odd: u8[] = [1u8, 2u8, 3u8];
    if (net_open(net.udp_socket(net_address(odd, 0))).fd != 0 - eafnosupport()) { return fail(20); }
    if (net_count(net.send_to(a, "x".bytes(), net_address(odd, pb))) != 0 - eafnosupport()) { return fail(21); }
    if (target_os() == "wasi") {
        // A wasi:sockets datagram socket has no blocking mode to switch off.
        if (net_done(net.set_nonblocking(a, true)) != 0 - 58) { return fail(17); }
    } else {
        if (net_done(net.set_nonblocking(a, true)) != 0) { return fail(17); }
        if (net_count(net.recv_into(a, buf, from)) >= 0) { return fail(18); }
    }
    if (tcp_close(a) != 0 || tcp_close(b) != 0) { return fail(19); }
    print("ok");
    return 42;
}
`
}

func UdpReuseProbe() string {
	return `import "std/clock";
import "core/int";
` + NetImports + NetCalls + `
function fail(n: i32): i32 {
    print(n.to_string());
    return n;
}

function zeros(n: i32): u8[] {
    let b: u8[] = [];
    let i: i32 = 0;
    while (i < n) {
        b = b.append(0u8);
        i = i + 1;
    }
    return b;
}

function port_of(from: u8[]): i32 {
    return ((from[17] as i32) << 8) | (from[18] as i32);
}

// arrival waits for a datagram of n bytes on non-blocking a or b and
// answers 1 or 2 for the socket that took it, 0 if none did, 3 if both did.
function arrival(a: Socket, b: Socket, n: i32, from: u8[]): i32 {
    let buf: u8[] = zeros(16);
    let tries: i32 = 0;
    while (tries < 400) {
        let got_a: bool = net_count(net.recv_into(a, buf, from)) == n;
        let got_b: bool = net_count(net.recv_into(b, buf, from)) == n;
        if (got_a && got_b) { return 3; }
        if (got_a) { return 1; }
        if (got_b) { return 2; }
        clock.sleep_millis(5);
        tries = tries + 1;
    }
    return 0;
}

function main(): i32 {
    let lo: u8[] = [127u8, 0u8, 0u8, 1u8];
    let a: Socket = net_open(net.udp_socket_with(net_address(lo, 0), true));
    if (a.fd < 0) { return fail(1); }
    let port: i32 = tcp_local_port(a);
    if (port <= 0) { return fail(2); }
    if (net_open(net.udp_socket(net_address(lo, port))).fd >= 0) { return fail(3); }
    if (net_open(net.udp_socket_with(net_address(lo, port), false)).fd >= 0) { return fail(4); }
    let s: Socket = net_open(net.udp_socket(net_address(lo, 0)));
    if (s.fd < 0) { return fail(5); }
    let from: u8[] = zeros(19);
    if (target_os() == "wasi") {
        if (net_open(net.udp_socket_with(net_address(lo, port), true)).fd >= 0) { return fail(6); }
        if (net_count(net.send_to(s, "ping".bytes(), net_address(lo, port))) != 4) { return fail(7); }
        let buf: u8[] = zeros(16);
        if (net_count(net.recv_into(a, buf, from)) != 4 || buf[0] != 112u8 || buf[3] != 103u8) { return fail(8); }
        if (port_of(from) != tcp_local_port(s)) { return fail(9); }
        if (tcp_close(a) != 0 || tcp_close(s) != 0) { return fail(10); }
        print("ok");
        return 42;
    }
    let b: Socket = net_open(net.udp_socket_with(net_address(lo, port), true));
    if (b.fd < 0) { return fail(6); }
    if (tcp_local_port(b) != port) { return fail(11); }
    if (net_done(net.set_nonblocking(a, true)) != 0 || net_done(net.set_nonblocking(b, true)) != 0) { return fail(12); }
    if (net_count(net.send_to(s, "ping".bytes(), net_address(lo, port))) != 4) { return fail(7); }
    let first: i32 = arrival(a, b, 4, from);
    if (first != 1 && first != 2) { return fail(13); }
    if (port_of(from) != tcp_local_port(s)) { return fail(9); }
    if (net_count(net.send_to(s, "again".bytes(), net_address(lo, port))) != 5) { return fail(14); }
    if (arrival(a, b, 5, from) != first) { return fail(15); }
    if (tcp_close(a) != 0 || tcp_close(b) != 0 || tcp_close(s) != 0) { return fail(10); }
    print("ok");
    return 42;
}
`
}

func NetUdpProbe() string {
	return `import "core/int";
import "std/net";
import "std/errno";

function fail(n: i32): i32 {
    print(n.to_string());
    return n;
}

function zeros(n: i32): u8[] {
    let b: u8[] = [];
    let i: i32 = 0;
    while (i < n) {
        b = b.append(0u8);
        i = i + 1;
    }
    return b;
}

function loopback(port: i32): net.SocketAddr {
    return net.socket_addr(net.ipv4_loopback(), port);
}

function port_or(sock: Socket, n: i32): i32 {
    match (net.local_port(sock)) {
        Ok(p) => { return p; },
        Err(e) => { return fail(n); },
    }
}

function sent(r: Result[i32, net.NetError]): i32 {
    match (r) {
        Ok(n) => { return n; },
        Err(e) => { return 0 - 1; },
    }
}

function main(): i32 {
    let Ok(a) = net.udp_socket(loopback(0)) else {
        return fail(1);
    };
    let pa: i32 = port_or(a, 2);
    let Ok(b) = net.udp_socket(loopback(0)) else {
        return fail(3);
    };
    let pb: i32 = port_or(b, 4);
    if (pa <= 0 || pb <= 0) { return 5; }
    if (sent(net.send_to(a, [112u8, 105u8, 110u8, 103u8], loopback(pb))) != 4) { return fail(6); }
    let buf: u8[] = zeros(16);
    match (net.recv_from(b, buf)) {
        Ok(got) => {
            if (got.0 != 4 || buf[0] != 112u8 || buf[3] != 103u8) { return fail(7); }
            if (!got.1.eq(loopback(pa))) { return fail(8); }
        },
        Err(e) => { return fail(9); },
    }
    if (sent(net.send_to(a, [111u8, 107u8], loopback(pb))) != 2) { return fail(25); }
    let from: u8[] = zeros(net.SENDER_BYTES);
    match (net.recv_into(b, buf, from)) {
        Ok(n) => {
            if (n != 2 || buf[0] != 111u8 || buf[1] != 107u8) { return fail(26); }
            if (!net.sender(from).eq(loopback(pa))) { return fail(27); }
        },
        Err(e) => { return fail(28); },
    }
    match (net.set_peer(b, loopback(pa))) {
        Ok(u) => {},
        Err(e) => { return fail(10); },
    }
    match (net.local_addr(b)) {
        Ok(la) => { if (!la.ip.eq(net.ipv4_loopback()) || la.port != pb) { return fail(23); } },
        Err(e) => { return fail(24); },
    }
    if (sent(net.send(b, [112u8, 111u8, 110u8, 103u8, 33u8])) != 5) { return fail(11); }
    match (net.recv(a, buf)) {
        Ok(n) => { if (n != 5 || buf[4] != 33u8) { return fail(12); } },
        Err(e) => { return fail(13); },
    }
    match (net.udp_socket(loopback(pa))) {
        Ok(fd) => { return fail(14); },
        Err(e) => { if (!e.eq(net.AddrInUse)) { return fail(15); } },
    }
    if (target_os() == "wasi") {
        match (net.set_nonblocking(a, true)) {
            Ok(u) => { return fail(18); },
            Err(e) => { if (e.errno() != errno.ENOTSUP) { return fail(19); } },
        }
    } else {
        match (net.set_nonblocking(a, true)) {
            Ok(u) => {},
            Err(e) => { return fail(18); },
        }
        match (net.recv(a, buf)) {
            Ok(n) => { return fail(19); },
            Err(e) => { if (!e.eq(net.WouldBlock)) { return fail(20); } },
        }
    }
    match (net.close(a)) {
        Ok(u) => {},
        Err(e) => { return fail(21); },
    }
    match (net.close(b)) {
        Ok(u) => {},
        Err(e) => { return fail(22); },
    }
    print("ok");
    return 42;
}
`
}

func ConnectProbe() string {
	return `import "std/clock";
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

function einprogress(): i32 {
    if (target_os() == "darwin") { return 36; }
    if (target_os() == "wasi") { return 26; }
    return 115;
}

function econnrefused(): i32 {
    if (target_os() == "darwin") { return 61; }
    if (target_os() == "wasi") { return 14; }
    return 111;
}

// The connect's result once it is no longer under way.
function settle(c: Socket): i32 {
    let tries: i32 = 0;
    while (tries < 5000) {
        let r: i32 = net_done(net.connect_result(c));
        if (r != 0 - einprogress()) { return r; }
        clock.sleep_millis(1);
        tries = tries + 1;
    }
    return 0 - einprogress();
}

function main(): i32 {
    let lo: u8[] = [127u8, 0u8, 0u8, 1u8];
    let ln: Socket = tcp_listen_with(lo, 0, 4, false);
    if (ln.fd < 0) { return fail(1); }
    let port: i32 = tcp_local_port(ln);
    if (port <= 0) { return fail(2); }
    let c: Socket = tcp_connect_with(lo, port, true);
    if (c.fd < 0) { return fail(3); }
    if (settle(c) != 0) { return fail(4); }
    let a: Socket = tcp_accept(ln);
    if (a.fd < 0) { return fail(5); }
    if (net_done(net.connect_result(c)) != 0) { return fail(6); }
    // Blocking again for the exchange: loopback delivery is not synchronous
    // on every kernel, so a non-blocking read of the reply could find
    // nothing queued yet.
    if (net_done(net.set_nonblocking(c, false)) != 0) { return fail(7); }
    if (tcp_send_bytes(c, [104u8, 105u8]) != 2) { return fail(8); }
    let got: u8[] = recv(a, 16);
    if (got.len() != 2 || got[0] != 104u8 || got[1] != 105u8) { return fail(9); }
    if (tcp_send_bytes(a, [121u8, 111u8]) != 2) { return fail(10); }
    let back: u8[] = recv(c, 16);
    if (back.len() != 2 || back[0] != 121u8) { return fail(11); }
    tcp_close(a);
    tcp_close(c);
    tcp_close(ln);
    let c2: Socket = tcp_connect_with(lo, port, true);
    if (c2.fd >= 0) {
        let r: i32 = settle(c2);
        tcp_close(c2);
        if (r != 0 - econnrefused()) { return fail(12); }
    } else if (c2.fd != 0 - econnrefused()) {
        return fail(13);
    }
    print("ok");
    return 42;
}
`
}

func NetConnectProbe() string {
	return `import "std/clock";
import "std/time";
import "std/net";
import "std/errno";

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

function loopback(port: i32): net.SocketAddr {
    return net.socket_addr(net.ipv4_loopback(), port);
}

// The connect's result once it is no longer under way: 0, or its errno.
function settle(c: Socket): i32 {
    let tries: i32 = 0;
    while (tries < 5000) {
        match (net.connect_result(c)) {
            Ok(u) => { return 0; },
            Err(e) => { if (!e.eq(net.InProgress)) { return e.errno(); } },
        }
        clock.sleep_millis(1);
        tries = tries + 1;
    }
    return 0 - 1;
}

function refused(code: i32): bool {
    return code == errno.ECONNREFUSED;
}

function main(): i32 {
    let Ok(ln) = net.listen_with(0, net.listen_options()) else {
        return fail(1);
    };
    let port: i32 = 0;
    match (net.local_port(ln)) {
        Ok(p) => { port = p; },
        Err(e) => { return fail(2); },
    }
    let Ok(c) = net.connect_start(loopback(port)) else {
        return fail(3);
    };
    if (settle(c) != 0) { return fail(4); }
    let a: Socket = tcp_accept(ln);
    if (a.fd < 0) { return fail(5); }
    if (tcp_send_bytes(c, [104u8, 105u8]) != 2) { return fail(6); }
    let got: u8[] = recv(a, 16);
    if (got.len() != 2 || got[0] != 104u8) { return fail(7); }
    tcp_close(a);
    tcp_close(c);
    tcp_close(ln);
    match (net.connect_start(loopback(port))) {
        Ok(sock) => {
            let r: i32 = settle(sock);
            tcp_close(sock);
            if (!refused(r)) { return fail(8); }
        },
        Err(e) => { if (!e.eq(net.ConnectionRefused)) { return fail(9); } },
    }
    match (net.connect(loopback(port))) {
        Ok(fd) => { return fail(10); },
        Err(e) => { if (!e.eq(net.ConnectionRefused)) { return fail(11); } },
    }
    print("ok");
    return 42;
}
`
}
