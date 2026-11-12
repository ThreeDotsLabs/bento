//go:build !(darwin && cgo)

package perf

func NewMainThread() MainThread { return nil }
