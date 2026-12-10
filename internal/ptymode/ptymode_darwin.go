//go:build darwin

package ptymode

import "golang.org/x/sys/unix"

const getTermios = unix.TIOCGETA
