//go:build !darwin

package perf

func TotalMemory() uint64 { return 0 }
