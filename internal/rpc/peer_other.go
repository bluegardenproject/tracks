//go:build !darwin && !linux

package rpc

import "net"

// peerPID can't tell the process at conn's other end here: 0.
func peerPID(net.Conn) int { return 0 }
