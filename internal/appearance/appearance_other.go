//go:build !darwin

package appearance

func SystemDark() bool { return false }

func startWatching() {}
