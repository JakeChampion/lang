package interp

import (
	"fmt"
	"net"
	"syscall"
	"unsafe"
)

func numberArgs(name string, args []Value, want int) ([]int64, error) {
	if len(args) != want {
		return nil, fmt.Errorf("%s: expected %d args, got %d", name, want, len(args))
	}
	out := make([]int64, want)
	for k, a := range args {
		n, ok := a.(Number)
		if !ok {
			return nil, fmt.Errorf("%s: expected number arg %d, got %T", name, k, a)
		}
		out[k] = int64(n)
	}
	return out, nil
}

func sockaddrOf(name string, addr Value, port int64) (syscall.Sockaddr, error) {
	ip, err := ipArg(name, addr)
	if err != nil {
		return nil, err
	}
	switch len(ip) {
	case 4:
		sa := &syscall.SockaddrInet4{Port: int(port)}
		copy(sa.Addr[:], ip)
		return sa, nil
	case 16:
		sa := &syscall.SockaddrInet6{Port: int(port)}
		copy(sa.Addr[:], ip)
		return sa, nil
	}
	return nil, nil
}

func senderInto(from Array, sa syscall.Sockaddr) {
	senderIntoAt(from, 0, sa)
}

// senderIntoAt writes the 19-byte record of sa at element at of from, when
// from reaches that far.
func senderIntoAt(from Array, at int, sa syscall.Sockaddr) {
	if len(from.Elems()) < at+19 {
		return
	}
	into := from.intoElems()[at:]
	for k := 0; k < 19; k++ {
		into[k] = Number(0)
	}
	var port int
	switch a := sa.(type) {
	case *syscall.SockaddrInet4:
		into[0] = Number(4)
		for k, b := range a.Addr {
			into[1+k] = Number(b)
		}
		port = a.Port
	case *syscall.SockaddrInet6:
		into[0] = Number(6)
		for k, b := range a.Addr {
			into[1+k] = Number(b)
		}
		port = a.Port
	}
	into[17] = Number(port >> 8)
	into[18] = Number(port & 255)
}

func (i *Interp) newUdpHandle(fd int) Value {
	if i.udpSocks == nil {
		i.udpSocks = map[int64]int{}
	}
	i.tcpNextHandle++
	i.udpSocks[i.tcpNextHandle] = fd
	return Number(i.tcpNextHandle)
}

func builtinUdpBind(i *Interp, args []Value) (Value, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("udp_bind: expected 2 args, got %d", len(args))
	}
	return i.udpBind("udp_bind", args[0], args[1], false, reuseNone)
}

func builtinUdpBindWith(i *Interp, args []Value) (Value, error) {
	if len(args) != 3 {
		return nil, fmt.Errorf("udp_bind_with: expected 3 args, got %d", len(args))
	}
	reuse, ok := args[2].(Bool)
	if !ok {
		return nil, fmt.Errorf("udp_bind_with: expected boolean reuse_port arg, got %T", args[2])
	}
	mode := reuseNone
	if reuse {
		mode = reusePort
	}
	return i.udpBind("udp_bind_with", args[0], args[1], true, mode)
}

func builtinUdpBindShared(i *Interp, args []Value) (Value, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("udp_bind_shared: expected 2 args, got %d", len(args))
	}
	return i.udpBind("udp_bind_shared", args[0], args[1], true, reuseShared)
}

// How a datagram socket shares its port with other sockets.
type reuseMode int

const (
	reuseNone reuseMode = iota
	// SO_REUSEPORT: sockets of the same user that set it share the port.
	reusePort
	// SO_REUSEADDR and SO_REUSEPORT: a socket of any user shares the port.
	reuseShared
)

func (i *Interp) udpBind(name string, addr, port Value, dual bool, reuse reuseMode) (Value, error) {
	n, err := numberArgs(name, []Value{port}, 1)
	if err != nil {
		return nil, err
	}
	sa, err := sockaddrOf(name, addr, n[0])
	if err != nil {
		return nil, err
	}
	family := syscall.AF_INET
	switch sa.(type) {
	case *syscall.SockaddrInet6:
		family = syscall.AF_INET6
	case nil:
		return Number(-int64(syscall.EAFNOSUPPORT)), nil
	}
	fd, err := syscall.Socket(family, syscall.SOCK_DGRAM, 0)
	if err != nil {
		return negErrno(err), nil
	}
	if dual && family == syscall.AF_INET6 {
		err = syscall.SetsockoptInt(fd, ipprotoIPv6, ipv6V6only, 0)
	}
	if err == nil && reuse == reuseShared {
		err = syscall.SetsockoptInt(fd, solSocket, syscall.SO_REUSEADDR, 1)
	}
	if err == nil && reuse != reuseNone {
		err = syscall.SetsockoptInt(fd, solSocket, soReusePort, 1)
	}
	if err == nil {
		err = syscall.Bind(fd, sa)
	}
	if err != nil {
		syscall.Close(fd)
		return negErrno(err), nil
	}
	return i.newUdpHandle(fd), nil
}

func builtinUdpConnect(i *Interp, args []Value) (Value, error) {
	if len(args) != 3 {
		return nil, fmt.Errorf("udp_connect: expected 3 args, got %d", len(args))
	}
	n, err := numberArgs("udp_connect", []Value{args[0], args[2]}, 2)
	if err != nil {
		return nil, err
	}
	sa, err := sockaddrOf("udp_connect", args[1], n[1])
	if err != nil {
		return nil, err
	}
	if sa == nil {
		return Number(-int64(syscall.EAFNOSUPPORT)), nil
	}
	fd, ok := i.udpSocks[n[0]]
	if !ok {
		return Number(-int64(syscall.EBADF)), nil
	}
	if err := syscall.Connect(fd, sa); err != nil {
		return negErrno(err), nil
	}
	return Number(0), nil
}

func builtinUdpSendto(i *Interp, args []Value) (Value, error) {
	return udpSendto(i, args, false)
}

func builtinUdpSendtoBytes(i *Interp, args []Value) (Value, error) {
	return udpSendto(i, args, true)
}

func udpPayload(name string, value Value) ([]byte, error) {
	array, ok := value.(Array)
	if !ok {
		return nil, fmt.Errorf("%s: expected u8[] data arg, got %T", name, value)
	}
	data := make([]byte, len(array.Elems()))
	for k, value := range array.Elems() {
		n, ok := value.(Number)
		if !ok {
			return nil, fmt.Errorf("%s: expected u8 data element, got %T", name, value)
		}
		data[k] = byte(n)
	}
	return data, nil
}

func udpSendto(i *Interp, args []Value, raw bool) (Value, error) {
	name := "udp_sendto"
	if raw {
		name = "udp_sendto_bytes"
	}
	if len(args) != 4 {
		return nil, fmt.Errorf("%s: expected 4 args, got %d", name, len(args))
	}
	n, err := numberArgs(name, []Value{args[0], args[2]}, 2)
	if err != nil {
		return nil, err
	}
	var data []byte
	if raw {
		data, err = udpPayload(name, args[3])
		if err != nil {
			return nil, err
		}
	} else {
		text, ok := args[3].(String)
		if !ok {
			return nil, fmt.Errorf("%s: expected string data arg, got %T", name, args[3])
		}
		data = []byte(text)
	}
	fd, ok := i.udpSocks[n[0]]
	if !ok {
		return Number(-int64(syscall.EBADF)), nil
	}
	var to syscall.Sockaddr
	if addr, ok := args[1].(Array); ok && len(addr.Elems()) != 0 {
		to, err = sockaddrOf(name, args[1], n[1])
		if err != nil {
			return nil, err
		}
		if to == nil {
			return Number(-int64(syscall.EAFNOSUPPORT)), nil
		}
	} else if !ok {
		return nil, fmt.Errorf("%s: expected u8[] addr arg, got %T", name, args[1])
	}
	if err := syscall.Sendto(fd, data, 0, to); err != nil {
		return negErrno(err), nil
	}
	return Number(len(data)), nil
}

func builtinUdpRecvfrom(i *Interp, args []Value) (Value, error) {
	if len(args) != 3 {
		return nil, fmt.Errorf("udp_recvfrom: expected 3 args, got %d", len(args))
	}
	id, ok := args[0].(Number)
	if !ok {
		return nil, fmt.Errorf("udp_recvfrom: expected number fd arg, got %T", args[0])
	}
	buf, ok := args[1].(Array)
	if !ok {
		return nil, fmt.Errorf("udp_recvfrom: expected u8[] buf arg, got %T", args[1])
	}
	from, ok := args[2].(Array)
	if !ok {
		return nil, fmt.Errorf("udp_recvfrom: expected u8[] from arg, got %T", args[2])
	}
	fd, ok := i.udpSocks[int64(id)]
	if !ok {
		return Number(-int64(syscall.EBADF)), nil
	}
	bytes := make([]byte, len(buf.Elems()))
	n, sa, err := syscall.Recvfrom(fd, bytes, 0)
	if err != nil {
		return negErrno(err), nil
	}
	into := buf.intoElems()
	for k := 0; k < n; k++ {
		into[k] = Number(bytes[k])
	}
	senderInto(from, sa)
	return Number(n), nil
}

func (i *Interp) udpClose(id int64) (Value, bool) {
	fd, ok := i.udpSocks[id]
	if !ok {
		return nil, false
	}
	delete(i.udpSocks, id)
	if err := syscall.Close(fd); err != nil {
		return negErrno(err), true
	}
	return Number(0), true
}

func (i *Interp) udpLocalPort(id int64) (Value, bool) {
	fd, ok := i.udpSocks[id]
	if !ok {
		return nil, false
	}
	sa, err := getsockname(fd)
	if err != nil {
		return negErrno(err), true
	}
	switch a := sa.(type) {
	case *syscall.SockaddrInet4:
		return Number(a.Port), true
	case *syscall.SockaddrInet6:
		return Number(a.Port), true
	}
	return Number(-int64(syscall.EAFNOSUPPORT)), true
}

func (i *Interp) udpSocketCtl(id, op, arg int64) (Value, bool) {
	fd, ok := i.udpSocks[id]
	if !ok {
		return nil, false
	}
	var err error
	switch op {
	case 1:
		err = syscall.SetsockoptInt(fd, syscall.IPPROTO_TCP, tcpNodelay, int(arg))
	case 2:
		err = syscall.SetsockoptInt(fd, solSocket, soKeepalive, int(arg))
	case 3:
		err = syscall.SetNonblock(fd, arg != 0)
	case 4:
		err = syscall.Shutdown(fd, int(arg))
	case 5:
		err = connectResult(fd)
	case 9:
		err = syscall.SetsockoptInt(fd, solSocket, syscall.SO_BROADCAST, int(arg))
	case 10:
		if udpGRO < 0 {
			err = syscall.ENOPROTOOPT
		} else {
			err = syscall.SetsockoptInt(fd, ipprotoUDP, udpGRO, int(arg))
		}
	case 11:
		err = syscall.SetsockoptInt(fd, ipprotoIP, ipRecvTOS, int(arg))
	case 12:
		err = syscall.SetsockoptInt(fd, ipprotoIPv6, ipv6RecvTclass, int(arg))
	case 13, 14, 15, 16, 17, 18:
		err = setMulticastOpt(fd, op, arg)
	}
	if err != nil {
		return negErrno(err), true
	}
	return Number(0), true
}

func builtinUdpMulticast(i *Interp, args []Value) (Value, error) {
	n, err := numberArgs("udp_multicast", args[:min(len(args), 3)], 3)
	if err != nil || len(args) != 4 {
		return nil, fmt.Errorf("udp_multicast: expected a socket, two numbers and a byte array")
	}
	group, err := ipArg("udp_multicast", args[3])
	if err != nil {
		return nil, err
	}
	fd, ok := i.udpSocks[n[0]]
	if !ok {
		return Number(-int64(syscall.EBADF)), nil
	}
	if err := setGroup(fd, n[1], uint32(n[2]), group); err != nil {
		return negErrno(err), nil
	}
	return Number(0), nil
}

const sunPathMax = 107

func builtinUnixListen(i *Interp, args []Value) (Value, error) {
	if len(args) != 2 {
		return nil, fmt.Errorf("unix_listen: expected 2 args, got %d", len(args))
	}
	path, ok := args[0].(String)
	if !ok {
		return nil, fmt.Errorf("unix_listen: expected string path arg, got %T", args[0])
	}
	if _, ok := args[1].(Number); !ok {
		return nil, fmt.Errorf("unix_listen: expected number backlog arg, got %T", args[1])
	}
	if len(path) > sunPathMax {
		return Number(-int64(syscall.ENAMETOOLONG)), nil
	}
	ln, err := tcpNetListen("unix", string(path))
	if err != nil {
		return negErrno(err), nil
	}
	ln.(*net.UnixListener).SetUnlinkOnClose(false)
	if i.tcpListeners == nil {
		i.tcpListeners = map[int64]tcpListenerHandle{}
	}
	i.tcpNextHandle++
	i.tcpListeners[i.tcpNextHandle] = ln
	return Number(i.tcpNextHandle), nil
}

func builtinUnixConnect(i *Interp, args []Value) (Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("unix_connect: expected 1 arg, got %d", len(args))
	}
	path, ok := args[0].(String)
	if !ok {
		return nil, fmt.Errorf("unix_connect: expected string path arg, got %T", args[0])
	}
	if len(path) > sunPathMax {
		return Number(-int64(syscall.ENAMETOOLONG)), nil
	}
	conn, err := net.Dial("unix", string(path))
	if err != nil {
		return negErrno(err), nil
	}
	if i.tcpConns == nil {
		i.tcpConns = map[int64]tcpConnHandle{}
	}
	i.tcpNextHandle++
	i.tcpConns[i.tcpNextHandle] = conn
	return Number(i.tcpNextHandle), nil
}

// senderSockaddr reads the 19-byte address udp_recvfrom writes: the family
// as 4 or 6, sixteen address bytes, then the port in network order.
func senderSockaddr(b []byte) syscall.Sockaddr {
	port := int(b[17])<<8 | int(b[18])
	if b[0] == 6 {
		sa := &syscall.SockaddrInet6{Port: port}
		copy(sa.Addr[:], b[1:17])
		return sa
	}
	sa := &syscall.SockaddrInet4{Port: port}
	copy(sa.Addr[:], b[1:5])
	return sa
}

// builtinUdpSendmmsg answers udp_sendmmsg(sock, addrs, data, lens): each
// message's bytes go to its address in one datagram, or in one datagram per
// segment when its segment size is set, as the kernel splits a UDP_SEGMENT
// message. Messages sent, or -errno when the first one fails.
func builtinUdpSendmmsg(i *Interp, args []Value) (Value, error) {
	const name = "udp_sendmmsg"
	if len(args) != 4 {
		return nil, fmt.Errorf("%s: expected 4 args, got %d", name, len(args))
	}
	id, ok := args[0].(Number)
	if !ok {
		return nil, fmt.Errorf("%s: expected number fd arg, got %T", name, args[0])
	}
	addrs, err := udpPayload(name, args[1])
	if err != nil {
		return nil, err
	}
	data, err := udpPayload(name, args[2])
	if err != nil {
		return nil, err
	}
	lens, ok := args[3].(Array)
	if !ok {
		return nil, fmt.Errorf("%s: expected i32[] lens arg, got %T", name, args[3])
	}
	fd, ok := i.udpSocks[int64(id)]
	if !ok {
		return Number(-int64(syscall.EBADF)), nil
	}
	elems := lens.Elems()
	off, sent := 0, 0
	for m := 0; 3*m+2 < len(elems); m++ {
		size, ok1 := elems[3*m].(Number)
		seg, ok2 := elems[3*m+1].(Number)
		tos, ok3 := elems[3*m+2].(Number)
		if !ok1 || !ok2 || !ok3 {
			return nil, fmt.Errorf("%s: expected number lens elements", name)
		}
		if size < 0 || off+int(size) > len(data) {
			if sent > 0 {
				return Number(sent), nil
			}
			return Number(-int64(syscall.EINVAL)), nil
		}
		var to syscall.Sockaddr
		if len(addrs) >= 19*(m+1) {
			to = senderSockaddr(addrs[19*m : 19*m+19])
		}
		payload := data[off : off+int(size)]
		step := len(payload)
		if seg > 0 && int(seg) < step {
			step = int(seg)
		}
		for at := 0; ; {
			end := at + step
			if end > len(payload) {
				end = len(payload)
			}
			if err := sendMarked(fd, payload[at:end], to, int(tos)); err != nil {
				if sent > 0 {
					return Number(sent), nil
				}
				return negErrno(err), nil
			}
			at = end
			if at >= len(payload) {
				break
			}
		}
		off += int(size)
		sent++
	}
	return Number(sent), nil
}

// builtinUdpRecvmmsg answers udp_recvmmsg: one Recvmsg per message slot,
// the first in the socket's own mode and the rest without waiting, so the
// call returns at least one message when the socket blocks, as recvmmsg
// with MSG_WAITFORONE does.
func builtinUdpRecvmmsg(i *Interp, args []Value) (Value, error) {
	const name = "udp_recvmmsg"
	if len(args) != 4 {
		return nil, fmt.Errorf("%s: expected 4 args, got %d", name, len(args))
	}
	id, ok := args[0].(Number)
	if !ok {
		return nil, fmt.Errorf("%s: expected number fd arg, got %T", name, args[0])
	}
	buf, ok := args[1].(Array)
	if !ok {
		return nil, fmt.Errorf("%s: expected u8[] buf arg, got %T", name, args[1])
	}
	froms, ok := args[2].(Array)
	if !ok {
		return nil, fmt.Errorf("%s: expected u8[] froms arg, got %T", name, args[2])
	}
	lens, ok := args[3].(Array)
	if !ok {
		return nil, fmt.Errorf("%s: expected i32[] lens arg, got %T", name, args[3])
	}
	fd, ok := i.udpSocks[int64(id)]
	if !ok {
		return Number(-int64(syscall.EBADF)), nil
	}
	n := len(lens.Elems()) / 3
	if n == 0 {
		return Number(0), nil
	}
	stride := len(buf.Elems()) / n
	if stride == 0 {
		return Number(-int64(syscall.EINVAL)), nil
	}
	into := buf.intoElems()
	record := lens.intoElems()
	count := 0
	for m := 0; m < n; m++ {
		flags := 0
		if m > 0 {
			flags = syscall.MSG_DONTWAIT
		}
		p := make([]byte, stride)
		oob := make([]byte, 64)
		got, oobn, _, sa, err := syscall.Recvmsg(fd, p, oob, flags)
		if err != nil {
			if count > 0 {
				break
			}
			return negErrno(err), nil
		}
		for k := 0; k < got; k++ {
			into[m*stride+k] = Number(p[k])
		}
		seg, tos := 0, 0
		if oobn > 0 {
			if msgs, err := syscall.ParseSocketControlMessage(oob[:oobn]); err == nil {
				for _, c := range msgs {
					switch {
					case c.Header.Level == ipprotoUDP && int(c.Header.Type) == udpGRO && len(c.Data) >= 2:
						seg = int(c.Data[0]) | int(c.Data[1])<<8
					case (c.Header.Level == ipprotoIP && c.Header.Type == ipTOS || c.Header.Level == ipprotoIPv6 && c.Header.Type == ipv6Tclass) && len(c.Data) >= 1:
						tos = int(c.Data[0])
					}
				}
			}
		}
		senderIntoAt(froms, 19*m, sa)
		record[3*m] = Number(got)
		record[3*m+1] = Number(seg)
		record[3*m+2] = Number(tos)
		count++
	}
	return Number(count), nil
}

// sendMarked sends one datagram to `to`, or to the connected peer when `to`
// is nil, with the TOS byte in an IP_TOS control message for an IPv4 or a
// v4-mapped peer and in IPV6_TCLASS otherwise.
func sendMarked(fd int, p []byte, to syscall.Sockaddr, tos int) error {
	if tos == 0 {
		return syscall.Sendto(fd, p, 0, to)
	}
	peer := to
	if peer == nil {
		got, err := getpeername(fd)
		if err != nil {
			return err
		}
		peer = got
	}
	level, kind := ipprotoIPv6, ipv6Tclass
	switch a := peer.(type) {
	case *syscall.SockaddrInet4:
		level, kind = ipprotoIP, ipTOS
	case *syscall.SockaddrInet6:
		if a.Addr[10] == 0xff && a.Addr[11] == 0xff && allZero(a.Addr[:10]) {
			level, kind = ipprotoIP, ipTOS
		}
	}
	oob := make([]byte, syscall.CmsgSpace(4))
	h := (*syscall.Cmsghdr)(unsafe.Pointer(&oob[0]))
	h.Level = int32(level)
	h.Type = int32(kind)
	h.SetLen(syscall.CmsgLen(4))
	oob[syscall.CmsgLen(0)] = byte(tos)
	_, err := syscall.SendmsgN(fd, p, oob, to, 0)
	return err
}

func allZero(b []byte) bool {
	for _, x := range b {
		if x != 0 {
			return false
		}
	}
	return true
}
