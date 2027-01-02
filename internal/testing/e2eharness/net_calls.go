package e2eharness

import "strings"

// NetImports are the imports that NetCalls needs.
const NetImports = `import "std/net";
import "std/errno";
`

// netBuiltins declares the TCP functions of NetCalls over the builtins.
const netBuiltins = `function net_listen(ip: u8[], port: i32, backlog: i32, reuse_port: bool): Socket {
    return tcp_listen_with(ip, port, backlog, reuse_port);
}

function net_listen_any(port: i32): Socket {
    return tcp_listen_with([0u8, 0u8, 0u8, 0u8], port, 128, false);
}

function net_dial(ip: u8[], port: i32, nonblocking: bool): Socket {
    return tcp_connect_with(ip, port, nonblocking);
}

function net_accept(listener: Socket): Socket {
    return tcp_accept(listener);
}

function net_port(s: Socket): i32 {
    return tcp_local_port(s);
}

function net_read(s: Socket, buf: u8[]): i32 {
    return tcp_recv_into(s, buf);
}

function net_write(s: Socket, data: u8[]): i32 {
    return tcp_send_bytes(s, data);
}

function net_close(own s: Socket): i32 {
    return tcp_close(s);
}
`

// WithNetBuiltins gives the probe src to a driver that has no module loader:
// its NetCalls use the builtins.
func WithNetBuiltins(src string) string {
	return strings.Replace(src, NetImports+NetCalls, netBuiltins, 1)
}

// UdpRawSend and UdpStdSend declare the calls of UDPSendOnce, the WASI UDP
// probes and the interpreter socket fixture. A driver with no module loader takes the builtins.
const UdpRawSend = netBuiltins + `function udp_any(): Socket {
    return udp_bind([0u8, 0u8, 0u8, 0u8], 0);
}

function udp_text(s: Socket, addr: u8[], port: i32, data: string): i32 {
    return udp_sendto(s, addr, port, data);
}

function udp_read(s: Socket, buf: u8[], from: u8[]): i32 {
    return udp_recvfrom(s, buf, from);
}
`

const UdpStdSend = NetImports + NetCalls + `
function udp_any(): Socket {
    return net_open(net.udp_socket(net_address([0u8, 0u8, 0u8, 0u8], 0)));
}

function udp_text(s: Socket, addr: u8[], port: i32, data: string): i32 {
    return net_count(net.send_to(s, data.bytes(), net_address(addr, port)));
}

function udp_read(s: Socket, buf: u8[], from: u8[]): i32 {
    return net_count(net.recv_into(s, buf, from));
}
`

// NetCalls gives the results of the functions of std/net as numbers: a
// count, or the negated errno of the host. An open that fails is a Socket
// with that errno as its descriptor. net_address does not check the length
// of ip, so a probe can send a wrong one to the host.
const NetCalls = `
function net_address(ip: u8[], port: i32): net.SocketAddr {
    if (ip.len() == 4) { return net.socket_addr(net.V4(ip), port); }
    return net.socket_addr(net.V6(ip), port);
}

function net_listen(ip: u8[], port: i32, backlog: i32, reuse_port: bool): Socket {
    return net_open(net.listen_at(net_address(ip, port), net.ListenOptions { backlog: backlog, reuse_port: reuse_port }));
}

function net_listen_any(port: i32): Socket {
    return net_open(net.listen_with(port, net.listen_options()));
}

function net_dial(ip: u8[], port: i32, nonblocking: bool): Socket {
    let to = net_address(ip, port);
    return net_open(if (nonblocking) { net.connect_start(to) } else { net.connect(to) });
}

function net_accept(listener: Socket): Socket {
    return net_open(net.accept(listener));
}

function net_port(s: Socket): i32 {
    return net_count(net.local_port(s));
}

function net_read(s: Socket, buf: u8[]): i32 {
    return net_count(net.read(s, buf));
}

function net_write(s: Socket, data: u8[]): i32 {
    return net_count(net.write(s, data));
}

function net_close(own s: Socket): i32 {
    return net_done(net.close(s));
}

function net_errno(e: net.NetError): i32 {
    return 0 - errno.to_host(e.errno());
}

function net_open(own r: Result[Socket, net.NetError]): Socket {
    match (r) {
        Ok(s) => { return s; },
        Err(e) => { unsafe { return __socket_from_fd(net_errno(e)); } },
    }
}

function net_count(r: Result[i32, net.NetError]): i32 {
    match (r) {
        Ok(n) => { return n; },
        Err(e) => { return net_errno(e); },
    }
}

function net_done(r: Result[(), net.NetError]): i32 {
    match (r) {
        Ok(_) => { return 0; },
        Err(e) => { return net_errno(e); },
    }
}
`
