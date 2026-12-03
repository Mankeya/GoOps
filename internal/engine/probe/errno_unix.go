//go:build !windows

package probe

import "syscall"

func isRefused(e syscall.Errno) bool { return e == syscall.ECONNREFUSED }

func isUnreachable(e syscall.Errno) bool {
	return e == syscall.EHOSTUNREACH || e == syscall.ENETUNREACH
}

func isLocalResource(e syscall.Errno) bool {
	return e == syscall.EMFILE || e == syscall.ENFILE || e == syscall.ENOBUFS || e == syscall.EADDRNOTAVAIL
}

// isPrivilege reports errors of opening an ICMP socket without permission
// or support (ADR 0016: icmp_unavailable, never down).
func isPrivilege(e syscall.Errno) bool {
	return e == syscall.EPERM || e == syscall.EACCES || e == syscall.EPROTONOSUPPORT || e == syscall.EAFNOSUPPORT
}
