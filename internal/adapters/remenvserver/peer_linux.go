package remenvserver

import (
	"net"

	"golang.org/x/sys/unix"
)

func PeerUID(c *net.UnixConn) (int, error) {
	uid, _, err := peerCred(c)
	return uid, err
}

func PeerPID(c *net.UnixConn) (int, error) {
	_, pid, err := peerCred(c)
	return pid, err
}

func peerCred(c *net.UnixConn) (uid, pid int, err error) {
	raw, err := c.SyscallConn()
	if err != nil {
		return -1, -1, err
	}
	uid, pid = -1, -1
	var opErr error
	if err := raw.Control(func(fd uintptr) {
		cred, err := unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
		if err != nil {
			opErr = err
			return
		}
		uid, pid = int(cred.Uid), int(cred.Pid)
	}); err != nil {
		return -1, -1, err
	}
	return uid, pid, opErr
}

func peerBesideServer(c *net.UnixConn) bool {
	_, pid, err := peerCred(c)
	return err == nil && pid > 0 && inServersPIDNS("/proc", pid)
}
