//go:build !(darwin && cgo)

package perf

func NewMainThread() LoopProbe { return &WindowLoop{} }
