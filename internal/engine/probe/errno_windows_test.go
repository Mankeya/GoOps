//go:build windows

package probe

import "syscall"

func refusedErrno() syscall.Errno     { return wsaECONNREFUSED }
func unreachableErrno() syscall.Errno { return wsaENETUNREACH }
func resourceErrno() syscall.Errno    { return wsaENOBUFS }
func privilegeErrno() syscall.Errno   { return wsaEACCES }
