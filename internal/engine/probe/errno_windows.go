//go:build windows

package probe

import "syscall"

// Winsock error codes (winerror.h); the syscall package names only some.
const (
	wsaEACCES          syscall.Errno = 10013
	wsaEMFILE          syscall.Errno = 10024
	wsaEPROTONOSUPPORT syscall.Errno = 10043
	wsaEAFNOSUPPORT    syscall.Errno = 10047
	wsaEADDRNOTAVAIL   syscall.Errno = 10049
	wsaENETUNREACH     syscall.Errno = 10051
	wsaENOBUFS         syscall.Errno = 10055
	wsaECONNREFUSED    syscall.Errno = 10061
	wsaEHOSTUNREACH    syscall.Errno = 10065
)

func isRefused(e syscall.Errno) bool { return e == wsaECONNREFUSED || e == syscall.ECONNREFUSED }

func isUnreachable(e syscall.Errno) bool {
	return e == wsaEHOSTUNREACH || e == wsaENETUNREACH || e == syscall.EHOSTUNREACH || e == syscall.ENETUNREACH
}

func isLocalResource(e syscall.Errno) bool {
	return e == wsaEMFILE || e == wsaENOBUFS || e == wsaEADDRNOTAVAIL || e == syscall.EMFILE || e == syscall.ENOBUFS
}

// isPrivilege reports errors of opening an ICMP socket without permission
// or support (ADR 0016: icmp_unavailable, never down).
func isPrivilege(e syscall.Errno) bool {
	return e == wsaEACCES || e == wsaEPROTONOSUPPORT || e == wsaEAFNOSUPPORT
}
