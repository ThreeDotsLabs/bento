//go:build !(darwin && cgo)

package perf

func RoleInFront() error { return nil }
