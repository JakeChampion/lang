//go:build !linux && !darwin

package interp

import "syscall"

func setGroup(int, int64, uint32, []byte) error { return syscall.ENOSYS }

func setMulticastOpt(int, int64, int64) error { return syscall.ENOSYS }
