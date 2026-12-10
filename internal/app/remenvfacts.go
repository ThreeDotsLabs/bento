package app

import (
	"context"
	"errors"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

type remEnvFacts interface {
	loadAverage() float64
	onPower() bool
	heldOpen(ctx context.Context, path string) (held, known bool)
}

func (a *App) remEnvFacts() remEnvFacts {
	if runtime.GOOS == "linux" {
		return linuxFacts{progs: a.programs(), fsys: a.Files}
	}
	return macFacts{progs: a.programs()}
}

type macFacts struct{ progs Programs }

func (m macFacts) loadAverage() float64 {
	out, err := m.progs.Command(context.Background(), "sysctl", "-n", "vm.loadavg").Output()
	if err != nil {
		return 0
	}
	return firstFloat(strings.Trim(strings.TrimSpace(string(out)), "{}"))
}

func (m macFacts) onPower() bool {
	out, err := m.progs.Command(context.Background(), "pmset", "-g", "batt").Output()
	if err != nil {
		return true
	}
	return !strings.Contains(string(out), "'Battery Power'")
}

func (m macFacts) heldOpen(ctx context.Context, path string) (bool, bool) {
	return lsofHolds(ctx, m.progs, path)
}

func lsofHolds(ctx context.Context, progs Programs, path string) (held, known bool) {
	err := progs.Command(ctx, "lsof", "-t", path).Run()
	var exit interface{ ExitCode() int }
	if errors.As(err, &exit) && exit.ExitCode() == 1 && ctx.Err() == nil {
		return false, true
	}
	return err == nil, err == nil
}

type linuxFacts struct {
	progs Programs
	fsys  files.FS
}

func (l linuxFacts) loadAverage() float64 {
	b, err := l.fsys.ReadFile("/proc/loadavg")
	if err != nil {
		return 0
	}
	return firstFloat(string(b))
}

func (l linuxFacts) onPower() bool {
	const supplies = "/sys/class/power_supply"
	entries, err := l.fsys.ReadDir(supplies)
	if err != nil {
		return true
	}
	for _, e := range entries {
		typ, _ := l.fsys.ReadFile(filepath.Join(supplies, e.Name(), "type"))
		if strings.TrimSpace(string(typ)) != "Battery" {
			continue
		}
		status, _ := l.fsys.ReadFile(filepath.Join(supplies, e.Name(), "status"))
		if strings.TrimSpace(string(status)) == "Discharging" {
			return false
		}
	}
	return true
}

func (l linuxFacts) heldOpen(ctx context.Context, path string) (bool, bool) {
	if held, known := lsofHolds(ctx, l.progs, path); known {
		return held, known
	}
	procs, err := l.fsys.ReadDir("/proc")
	if err != nil {
		return false, false
	}
	deadline, _ := ctx.Deadline()
	for _, p := range procs {
		if _, err := strconv.Atoi(p.Name()); err != nil {
			continue
		}
		if !deadline.IsZero() && time.Now().After(deadline) {
			return false, false
		}
		fdDir := filepath.Join("/proc", p.Name(), "fd")
		fds, err := l.fsys.ReadDir(fdDir)
		if err != nil {
			continue
		}
		for _, fd := range fds {
			if target, err := l.fsys.Readlink(filepath.Join(fdDir, fd.Name())); err == nil && target == path {
				return true, true
			}
		}
	}
	return false, true
}

func firstFloat(s string) float64 {
	f := strings.Fields(s)
	if len(f) == 0 {
		return 0
	}
	v, _ := strconv.ParseFloat(f[0], 64)
	return v
}
