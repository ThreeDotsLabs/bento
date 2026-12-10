//go:build linux

package ptymode

import "golang.org/x/sys/unix"

const getTermios = unix.TCGETS
