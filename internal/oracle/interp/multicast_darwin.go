//go:build darwin

package interp

import (
	"encoding/binary"
	"syscall"
	"unsafe"
)

const (
	mcastJoinGroup     = 80
	mcastLeaveGroup    = 81
	ipMulticastIfindex = 66
)

// setGroup joins (op 1) or leaves (op 2) the group with MCAST_JOIN_GROUP or
// MCAST_LEAVE_GROUP. Darwin packs struct group_req to 4 bytes, so the
// sockaddr of the group follows the interface index directly.
func setGroup(fd int, op int64, iface uint32, group []byte) error {
	if err := checkGroup(op, group); err != nil {
		return err
	}
	req := make([]byte, 132)
	binary.NativeEndian.PutUint32(req, iface)
	level := syscall.IPPROTO_IP
	req[4], req[5] = syscall.SizeofSockaddrInet4, syscall.AF_INET
	copy(req[8:], group)
	if len(group) == 16 {
		level = syscall.IPPROTO_IPV6
		req[4], req[5] = syscall.SizeofSockaddrInet6, syscall.AF_INET6
		clear(req[8:12])
		copy(req[12:], group)
	}
	name := mcastJoinGroup
	if op == 2 {
		name = mcastLeaveGroup
	}
	_, _, e := syscall.Syscall6(syscall.SYS_SETSOCKOPT, uintptr(fd), uintptr(level), uintptr(name), uintptr(unsafe.Pointer(&req[0])), uintptr(len(req)), 0)
	if e != 0 {
		return e
	}
	return nil
}

func setMulticastIfV4(fd, index int) error {
	return syscall.SetsockoptInt(fd, syscall.IPPROTO_IP, ipMulticastIfindex, index)
}
