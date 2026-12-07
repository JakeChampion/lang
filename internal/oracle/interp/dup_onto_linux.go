//go:build linux

package interp

import "syscall"

// One descriptor stays where it is, open across exec, as a copy would be.
func hostDupOnto(oldfd, newfd int) error {
	if oldfd == newfd {
		_, _, errno := syscall.Syscall(syscall.SYS_FCNTL, uintptr(oldfd), syscall.F_SETFD, 0)
		if errno != 0 {
			return errno
		}
		return nil
	}
	return syscall.Dup3(oldfd, newfd, 0)
}
