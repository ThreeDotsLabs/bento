package main

import (
	"runtime"

	"golang.org/x/sys/unix"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

func machine() *reportpb.Machine {
	m := &reportpb.Machine{CpuArchitecture: cpuArchitecture(), Cores: cores(runtime.NumCPU())}
	if v, err := unix.Sysctl("kern.osproductversion"); err == nil {
		m.OsVersion = majorMinor(v)
	}
	if b, err := unix.SysctlUint64("hw.memsize"); err == nil {
		m.MemoryGb = memoryGB(b)
	}
	return m
}

func linux(files.FS) *reportpb.Linux { return nil }
