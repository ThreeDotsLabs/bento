//go:build !(darwin && cgo)

package perf

func Interactive() error { return nil }
