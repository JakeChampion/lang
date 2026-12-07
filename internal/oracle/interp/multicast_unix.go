//go:build linux || darwin

package interp

import "syscall"

// checkGroup refuses what the native runtime refuses before any system call.
func checkGroup(op int64, group []byte) error {
	if len(group) != 4 && len(group) != 16 {
		return syscall.EAFNOSUPPORT
	}
	if op != 1 && op != 2 {
		return syscall.EINVAL
	}
	return nil
}

// setMulticastOpt carries socket ops 13 to 18: the TTL or hop limit, the
// loopback of sent datagrams, and the interface sends leave by.
func setMulticastOpt(fd int, op, arg int64) error {
	switch op {
	case 13:
		return syscall.SetsockoptInt(fd, syscall.IPPROTO_IP, syscall.IP_MULTICAST_TTL, int(arg))
	case 14:
		return syscall.SetsockoptInt(fd, syscall.IPPROTO_IPV6, syscall.IPV6_MULTICAST_HOPS, int(arg))
	case 15:
		return syscall.SetsockoptInt(fd, syscall.IPPROTO_IP, syscall.IP_MULTICAST_LOOP, int(arg))
	case 16:
		return syscall.SetsockoptInt(fd, syscall.IPPROTO_IPV6, syscall.IPV6_MULTICAST_LOOP, int(arg))
	case 17:
		return setMulticastIfV4(fd, int(arg))
	case 18:
		return syscall.SetsockoptInt(fd, syscall.IPPROTO_IPV6, syscall.IPV6_MULTICAST_IF, int(arg))
	}
	return syscall.EINVAL
}
