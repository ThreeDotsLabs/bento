//go:build !darwin

package closeguard

const Supported = false

func guard(uintptr) {}
