package rpc

import (
	"net"
	"syscall"
)

// solLocal and localPeerPID are SOL_LOCAL and LOCAL_PEERPID from
// <sys/un.h>, which package syscall doesn't name.
const (
	solLocal     = 0
	localPeerPID = 0x002
)

// peerPID is the process at conn's other end, 0 when it can't tell.
func peerPID(conn net.Conn) int {
	uc, ok := conn.(*net.UnixConn)
	if !ok {
		return 0
	}
	raw, err := uc.SyscallConn()
	if err != nil {
		return 0
	}
	pid := 0
	_ = raw.Control(func(fd uintptr) {
		if p, err := syscall.GetsockoptInt(int(fd), solLocal, localPeerPID); err == nil {
			pid = p
		}
	})
	return pid
}
