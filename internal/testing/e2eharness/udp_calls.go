package e2eharness

// UdpImports are the imports that UdpCalls needs.
const UdpImports = `import "std/net";
import "std/errno";
`

// UdpRawSend and UdpStdSend declare the calls of UDPSendOnce, the WASI UDP
// probes and the interpreter socket fixture. A driver with no module loader takes the builtins.
const UdpRawSend = `function udp_any(): Socket {
    return udp_bind([0u8, 0u8, 0u8, 0u8], 0);
}

function udp_text(s: Socket, addr: u8[], port: i32, data: string): i32 {
    return udp_sendto(s, addr, port, data);
}

function udp_read(s: Socket, buf: u8[], from: u8[]): i32 {
    return udp_recvfrom(s, buf, from);
}
`

const UdpStdSend = UdpImports + UdpCalls + `
function udp_any(): Socket {
    return udp_open(net.udp_socket(udp_address([0u8, 0u8, 0u8, 0u8], 0)));
}

function udp_text(s: Socket, addr: u8[], port: i32, data: string): i32 {
    return udp_count(net.send_to(s, data.bytes(), udp_address(addr, port)));
}

function udp_read(s: Socket, buf: u8[], from: u8[]): i32 {
    return udp_count(net.recv_into(s, buf, from));
}
`

// UdpCalls gives the results of the UDP functions of std/net as numbers: a
// count, or the negated errno of the host. An open that fails is a Socket
// with that errno as its descriptor. udp_address does not check the length
// of ip, so a probe can send a wrong one to the host.
const UdpCalls = `
function udp_address(ip: u8[], port: i32): net.SocketAddr {
    if (ip.len() == 4) { return net.socket_addr(net.V4(ip), port); }
    return net.socket_addr(net.V6(ip), port);
}

function udp_errno(e: net.NetError): i32 {
    return 0 - errno.to_host(e.errno());
}

function udp_open(r: Result[Socket, net.NetError]): Socket {
    match (r) {
        Ok(s) => { return s; },
        Err(e) => { unsafe { return __socket_from_fd(udp_errno(e)); } },
    }
}

function udp_count(r: Result[i32, net.NetError]): i32 {
    match (r) {
        Ok(n) => { return n; },
        Err(e) => { return udp_errno(e); },
    }
}

function udp_done(r: Result[void, net.NetError]): i32 {
    match (r) {
        Ok(_) => { return 0; },
        Err(e) => { return udp_errno(e); },
    }
}
`
