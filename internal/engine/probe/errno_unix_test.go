//go:build !windows

package probe

import "syscall"

func refusedErrno() syscall.Errno     { return syscall.ECONNREFUSED }
func unreachableErrno() syscall.Errno { return syscall.ENETUNREACH }
func resourceErrno() syscall.Errno    { return syscall.EMFILE }
func privilegeErrno() syscall.Errno   { return syscall.EPERM }
