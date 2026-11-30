package perf

import (
	"context"
	"fmt"
	"path/filepath"
	"runtime/pprof"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/files"
)

type Profiler struct {
	Files files.FS
	Dir   string
	Every time.Duration
	Keep  int
	CPU   bool
}

func DefaultProfileDir(fsys files.FS) string {
	return filepath.Join(filepath.Dir(DefaultFreezeDir(fsys)), "profiles")
}

func (p Profiler) Run(ctx context.Context) error {
	if err := p.Files.MkdirAll(p.Dir, 0o755); err != nil {
		return fmt.Errorf("profile dir: %w", err)
	}
	for {
		stamp := time.Now().Format("2006-01-02-150405.000")
		if err := p.record(ctx, stamp); err != nil {
			return err
		}
		if err := p.snapshotHeap(stamp); err != nil {
			return err
		}
		p.prune("cpu-")
		p.prune("heap-")
		if ctx.Err() != nil {
			return nil
		}
	}
}

func (p Profiler) record(ctx context.Context, stamp string) error {
	if !p.CPU {
		wait(ctx, p.Every)
		return nil
	}
	f, err := p.Files.Create(filepath.Join(p.Dir, "cpu-"+stamp+".pprof"))
	if err != nil {
		return fmt.Errorf("cpu profile: %w", err)
	}
	defer f.Close()
	if err := pprof.StartCPUProfile(f); err != nil {
		return fmt.Errorf("cpu profile: %w", err)
	}
	wait(ctx, p.Every)
	pprof.StopCPUProfile()
	return f.Close()
}

func wait(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}

func (p Profiler) snapshotHeap(stamp string) error {
	f, err := p.Files.Create(filepath.Join(p.Dir, "heap-"+stamp+".pprof"))
	if err != nil {
		return fmt.Errorf("heap profile: %w", err)
	}
	defer f.Close()
	if err := pprof.Lookup("heap").WriteTo(f, 0); err != nil {
		return fmt.Errorf("heap profile: %w", err)
	}
	return f.Close()
}

func (p Profiler) prune(prefix string) {
	entries, err := p.Files.ReadDir(p.Dir)
	if err != nil {
		return
	}
	var names []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), prefix) && strings.HasSuffix(e.Name(), ".pprof") {
			names = append(names, e.Name())
		}
	}
	slices.Sort(names)
	for len(names) > p.Keep {
		_ = p.Files.Remove(filepath.Join(p.Dir, names[0]))
		names = names[1:]
	}
}
