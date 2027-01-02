package e2eharness

import (
	"strconv"
	"syscall"
	"testing"
)

// HeldPortEnv names the variable that gives UdpSharedProbe the port of a
// socket with only SO_REUSEADDR.
const HeldPortEnv = "FERN_HELD_PORT"

// HoldReuseAddrPort binds an IPv4 datagram socket with only SO_REUSEADDR, as
// Avahi and Java's MulticastSocket do, and sets HeldPortEnv to its port. The
// socket stays open until the test ends.
func HoldReuseAddrPort(t *testing.T) {
	t.Helper()
	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_DGRAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { syscall.Close(fd) })
	if err := syscall.SetsockoptInt(fd, syscall.SOL_SOCKET, syscall.SO_REUSEADDR, 1); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Bind(fd, &syscall.SockaddrInet4{}); err != nil {
		t.Fatal(err)
	}
	sa, err := syscall.Getsockname(fd)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(HeldPortEnv, strconv.Itoa(sa.(*syscall.SockaddrInet4).Port))
}

// UdpSharedProbe needs HoldReuseAddrPort. On Linux, net.udp_socket_with
// with reuse_port does not share the held port, and net.udp_socket_shared does.
func UdpSharedProbe() string {
	return `import "std/option";
` + NetImports + NetCalls + `
import "std/process";

function fail(n: i32): i32 {
    print(n.to_string());
    return n;
}

function number(text: string): i32 {
    let n: i32 = 0;
    for b in text.as_bytes() {
        if (b < 48u8 || b > 57u8) { return 0 - 1; }
        n = n * 10 + (b - 48u8) as i32;
    }
    return n;
}

function main(): i32 {
    let held: string = process.variable("` + HeldPortEnv + `").unwrap_or("");
    let port: i32 = number(held);
    if (port <= 0) { return fail(1); }
    let any: u8[] = [0u8, 0u8, 0u8, 0u8];
    let alone: Socket = net_open(net.udp_socket_with(net_address(any, port), true));
    if (alone.fd >= 0) { return fail(2); }
    if (net_open(net.udp_socket(net_address(any, port))).fd >= 0) { return fail(3); }
    let a: Socket = net_open(net.udp_socket_shared(net_address(any, port)));
    if (a.fd < 0) { return fail(4); }
    let b: Socket = net_open(net.udp_socket_shared(net_address(any, port)));
    if (b.fd < 0) { return fail(5); }
    if (net_port(a) != port || net_port(b) != port) { return fail(6); }
    let odd: u8[] = [1u8, 2u8, 3u8];
    if (net_open(net.udp_socket_shared(net_address(odd, 0))).fd >= 0) { return fail(7); }
    if (net_close(a) != 0 || net_close(b) != 0) { return fail(8); }
    print("ok");
    return 42;
}
`
}

// MdnsSharedProbe needs HoldReuseAddrPort. net.udp_socket_with does not share
// the held port, and net.udp_socket_shared and mdns.open do. qemu-user refuses
// IP_MULTICAST_IF with ENOPROTOOPT after the bind, so mdns.open may end so.
func MdnsSharedProbe() string {
	return `import "std/errno";
import "std/mdns";
import "std/net";
import "std/option";
import "std/process";
import "std/result";

function fail(n: i32): i32 {
    print(n.to_string());
    return n;
}

function main(): i32 {
    let held: string = process.variable("` + HeldPortEnv + `").unwrap_or("");
    let port: i32 = 0;
    for b in held.as_bytes() {
        if (b < 48u8 || b > 57u8) { return fail(1); }
        port = port * 10 + (b - 48u8) as i32;
    }
    if (port <= 0) { return fail(1); }
    let addr = net.socket_addr(net.ipv4_unspecified(), port);
    if (net.udp_socket_with(addr, true).is_ok()) { return fail(2); }
    let Ok(a) = net.udp_socket_shared(addr) else { return fail(3); };
    let Ok(local) = net.local_addr(a) else { return fail(4); };
    if (local.port != port) { return fail(5); }
    if (net.close(a).is_err()) { return fail(6); }
    match (mdns.open(net.socket_addr(mdns.group_v4().ip, port), 1)) {
        Ok(sock) => {
            if (net.close(sock).is_err()) { return fail(7); }
        },
        Err(e) => {
            if (e.errno() != errno.ENOPROTOOPT) {
                print(e.to_string());
                return 8;
            }
        }
    }
    print("ok");
    return 42;
}
`
}
