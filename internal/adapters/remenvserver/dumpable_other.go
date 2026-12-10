//go:build !linux

package remenvserver

func NotDumpable() error { return nil }
