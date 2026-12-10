//go:build unix && !linux

package spawn

func niceOf(p int) int { return p }
