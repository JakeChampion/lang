//go:build linux

package interp

import "syscall"

// setGroup joins (op 1) or leaves (op 2) the group with IP_ADD_MEMBERSHIP or
// IPV6_ADD_MEMBERSHIP and their drop options, as the native runtime does.
func setGroup(fd int, op int64, iface uint32, group []byte) error {
	if err := checkGroup(op, group); err != nil {
		return err
	}
	if len(group) == 4 {
		m := &syscall.IPMreqn{Ifindex: int32(iface)}
		copy(m.Multiaddr[:], group)
		name := syscall.IP_ADD_MEMBERSHIP
		if op == 2 {
			name = syscall.IP_DROP_MEMBERSHIP
		}
		return syscall.SetsockoptIPMreqn(fd, syscall.IPPROTO_IP, name, m)
	}
	m := &syscall.IPv6Mreq{Interface: iface}
	copy(m.Multiaddr[:], group)
	name := syscall.IPV6_ADD_MEMBERSHIP
	if op == 2 {
		name = syscall.IPV6_DROP_MEMBERSHIP
	}
	return syscall.SetsockoptIPv6Mreq(fd, syscall.IPPROTO_IPV6, name, m)
}

func setMulticastIfV4(fd, index int) error {
	return syscall.SetsockoptIPMreqn(fd, syscall.IPPROTO_IP, syscall.IP_MULTICAST_IF, &syscall.IPMreqn{Ifindex: int32(index)})
}
