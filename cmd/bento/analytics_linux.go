package main

import (
	"runtime"

	"golang.org/x/sys/unix"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/files"
)

func machine() *reportpb.Machine {
	m := &reportpb.Machine{CpuArchitecture: cpuArchitecture(), Cores: cores(runtime.NumCPU())}
	var u unix.Utsname
	if err := unix.Uname(&u); err == nil {
		m.OsVersion = majorMinor(unix.ByteSliceToString(u.Release[:]))
	}
	var si unix.Sysinfo_t
	if err := unix.Sysinfo(&si); err == nil {
		m.MemoryGb = memoryGB(uint64(si.Totalram) * uint64(si.Unit))
	}
	return m
}

func linux(f files.FS) *reportpb.Linux {
	release, _ := f.ReadFile("/etc/os-release")
	l := &reportpb.Linux{
		Distribution: distribution(string(release)),
		Desktop:      desktopOf(f.Getenv("XDG_CURRENT_DESKTOP")),
	}
	switch {
	case f.Getenv("WAYLAND_DISPLAY") != "":
		l.DisplayServer = reportpb.DisplayServer_DISPLAY_SERVER_WAYLAND
	case f.Getenv("DISPLAY") != "":
		l.DisplayServer = reportpb.DisplayServer_DISPLAY_SERVER_X11
	}
	return l
}
