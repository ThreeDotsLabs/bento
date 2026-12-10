package remenvserver

import (
	"fmt"
	"os"
	"strconv"
	"syscall"

	"golang.org/x/sys/unix"
)

func execHandOver(next *os.File, program string, h *handing) error {
	state, secrets, err := handBytes(h)
	if err != nil {
		return err
	}
	if len(secrets) > maxSecrets {
		return fmt.Errorf("%d bytes of sign-ins and keys: at most %d go over an update in place", len(secrets), maxSecrets)
	}
	mfd, err := unix.MemfdCreate("bento-handover", 0)
	if err != nil {
		return fmt.Errorf("making the hand-over's memory: %w", err)
	}
	defer unix.Close(mfd)
	for off := 0; off < len(state); {
		n, err := unix.Write(mfd, state[off:])
		if err != nil {
			return err
		}
		off += n
	}
	if _, err := unix.Seek(mfd, 0, 0); err != nil {
		return err
	}
	pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return fmt.Errorf("making the hand-over's socket pair: %w", err)
	}
	defer unix.Close(pair[1])
	if err := writeAllNow(pair[0], secrets); err != nil {
		_ = unix.Close(pair[0])
		return fmt.Errorf("handing over the sign-ins: %w", err)
	}
	_ = unix.Close(pair[0])
	if _, err := unix.FcntlInt(uintptr(pair[1]), unix.F_SETFD, 0); err != nil {
		return err
	}
	return h.execNow(func() error {
		return syscall.Exec("/proc/self/fd/"+strconv.Itoa(int(next.Fd())), handArgs(program, mfd, pair[1]), handEnv())
	})
}
