package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

func (a *App) seedVMVolumes(ctx context.Context, s *sandboxStart, vmEng sandbox.Engine, plan sandbox.Plan, update func(func(*core.PaneSandbox))) error {
	a.sbx.mu.Lock()
	if a.sbx.seeding == nil {
		a.sbx.seeding = map[core.ID]chan struct{}{}
	}
	slot, ok := a.sbx.seeding[s.sp.ID]
	if !ok {
		slot = make(chan struct{}, 1)
		a.sbx.seeding[s.sp.ID] = slot
	}
	a.sbx.mu.Unlock()
	select {
	case slot <- struct{}{}:
	default:
		update(func(p *core.PaneSandbox) { p.Progress = "Waiting for another tab's copy of your Mac's volumes" })
		select {
		case slot <- struct{}{}:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	defer func() { <-slot }()
	var mac sandbox.Engine
	for _, v := range plan.Volumes {
		if v.Owned {
			continue
		}
		share := a.vmShare(s.sp.ID)
		if done, err := seeded(a.Files, share, v.Name); err != nil || done {
			if err != nil {
				return err
			}
			continue
		}
		if mac == nil {
			if mac = a.macEngine(ctx, s, vmEng); mac == nil {
				return nil
			}
		}
		there, err := mac.HasVolume(ctx, v.Name)
		if err != nil {
			return fmt.Errorf("looking for %s in your Mac's Docker: %w", v.Name, err)
		}
		if there {
			if err := copyVolume(ctx, mac, vmEng, v.Name, plan.Image, update); err != nil {
				return fmt.Errorf("copying %s from your Mac's Docker into the VM: %w", v.Name, err)
			}
		}
		if err := markSeeded(a.Files, share, v.Name, a.now()); err != nil {
			return err
		}
	}
	return nil
}

func seeded(fsys files.FS, share, volume string) (bool, error) {
	if err := plainName(share, volume); err != nil {
		return false, err
	}
	r, err := files.OpenFenced(fsys, share)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer r.Close()
	_, err = r.Lstat(filepath.Join("seeded", volume))
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	}
	return false, err
}

func markSeeded(fsys files.FS, share, volume string, at time.Time) error {
	if err := plainName(share, volume); err != nil {
		return err
	}
	if err := fsys.MkdirAll(share, 0o755); err != nil {
		return err
	}
	r, err := files.OpenFenced(fsys, share)
	if err != nil {
		return err
	}
	defer r.Close()
	if err := r.MkdirAll("seeded", 0o755); err != nil {
		return err
	}
	return files.Replace(r, filepath.Join("seeded", volume), []byte(at.Format(time.RFC3339)+"\n"), 0o644)
}

func copyVolume(ctx context.Context, from, to sandbox.Engine, volume, vmImage string, update func(func(*core.PaneSandbox))) error {
	img := ""
	for _, ref := range []string{vmImage, bentoImage()} {
		if ok, err := from.ImageExists(ctx, ref); err == nil && ok {
			img = ref
			break
		}
	}
	if img == "" {
		return fmt.Errorf("no image in your Mac's Docker can read it: start this space once in Docker, then switch")
	}
	r, err := from.ReadVolume(ctx, volume, img)
	if err != nil {
		return err
	}
	defer r.Close()
	say := func(n int64) {
		update(func(p *core.PaneSandbox) {
			p.Progress = fmt.Sprintf("Copying %s from your Mac's Docker, once · %s so far", volume, gigabytesText(n))
		})
	}
	say(0)
	c := &counting{r: r}
	stop := make(chan struct{})
	defer close(stop)
	crash.Go("reporting a volume copy", func() {
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				say(c.n.Load())
			}
		}
	})
	return to.WriteVolume(ctx, volume, vmImage, c)
}

type counting struct {
	r io.Reader
	n atomic.Int64
}

func (c *counting) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n.Add(int64(n))
	return n, err
}

func gigabytesText(n int64) string {
	if n < 1e9 {
		return megabytesText(n)
	}
	return fmt.Sprintf("%.1f GB", float64(n)/1e9)
}
