package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/git"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

const linkSpeedFrom = 256 << 10

const (
	linkProbeMost = 8 << 20
	linkProbeFor  = time.Second
)

type linkSpeeds struct {
	mu sync.Mutex
	by map[core.ID]*linkSpeed
}

type linkSpeed struct {
	up, down float64
	sending  int
	gen      int
}

func (s *linkSpeeds) of(remEnv core.ID) *linkSpeed {
	if s.by == nil {
		s.by = map[core.ID]*linkSpeed{}
	}
	l := s.by[remEnv]
	if l == nil {
		l = &linkSpeed{}
		s.by[remEnv] = l
	}
	return l
}

func (a *App) noteLinkSpeed(remEnv core.ID, n int64, d time.Duration) {
	if remEnv == "" || n < linkSpeedFrom || d <= 0 {
		return
	}
	a.speeds.mu.Lock()
	defer a.speeds.mu.Unlock()
	l := a.speeds.of(remEnv)
	l.up = max(l.up, float64(n)/d.Seconds())
}

func (a *App) linkSpeed(remEnv core.ID) float64 {
	up, _ := a.linkSpeeds(remEnv)
	return up
}

func (a *App) linkSpeeds(remEnv core.ID) (up, down float64) {
	a.speeds.mu.Lock()
	defer a.speeds.mu.Unlock()
	if l := a.speeds.by[remEnv]; l != nil {
		return l.up, l.down
	}
	return 0, 0
}

func (a *App) forgetLinkSpeeds(remEnv core.ID) {
	a.speeds.mu.Lock()
	defer a.speeds.mu.Unlock()
	l := a.speeds.of(remEnv)
	l.up, l.down = 0, 0
	l.gen++
}

func (a *App) sendingTo(remEnv core.ID) (done func()) {
	a.speeds.mu.Lock()
	a.speeds.of(remEnv).sending++
	a.speeds.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			a.speeds.mu.Lock()
			a.speeds.of(remEnv).sending--
			a.speeds.mu.Unlock()
		})
	}
}

func (a *App) sendsTo(remEnv core.ID) bool {
	a.speeds.mu.Lock()
	sending := a.speeds.of(remEnv).sending > 0
	a.speeds.mu.Unlock()
	if sending {
		return true
	}
	for _, run := range a.continues {
		if run.ended || !run.pc.Moves {
			continue
		}
		if run.ask.remEnv == remEnv {
			return true
		}
		if _, own, _, ok := a.State.Pane(run.caller); ok && own.RemEnv == remEnv {
			return true
		}
	}
	return false
}

func (a *App) measureLinkOnUp(remEnv core.ID) {
	h, ok := a.State.RemEnv(remEnv)
	if !ok || a.RemEnvs.Link == nil || a.sendsTo(remEnv) {
		return
	}
	if l := a.remEnvsState().live[remEnv]; l != nil && lowDiskThere(*l) {
		return
	}
	measure := a.RemEnvs.MeasureLink
	if measure == nil {
		dir, ok := a.linkProbeDir(remEnv)
		if !ok {
			return
		}
		measure = func(ctx context.Context, _ core.RemEnv) (float64, float64, error) {
			return a.measureLinkAt(ctx, dir)
		}
	}
	a.speeds.mu.Lock()
	gen := a.speeds.of(remEnv).gen
	a.speeds.mu.Unlock()
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		up, down, err := measure(ctx, h)
		if err != nil {
			return
		}
		a.speeds.mu.Lock()
		l := a.speeds.of(remEnv)
		if l.gen == gen {
			l.up, l.down = max(l.up, up), max(l.down, down)
		}
		a.speeds.mu.Unlock()
		a.post(func() {
			if l := a.remEnvsState().live[remEnv]; l != nil {
				l.Up, l.Down = a.linkSpeeds(remEnv)
			}
		})
	})
}

func lowDiskThere(l remenv.Live) bool {
	switch {
	case l.Stats.DiskTotal > 0:
		return remenv.LowDisk(l.Stats.DiskFree)
	case l.Disk.Free > 0:
		return remenv.LowDisk(l.Disk.Free)
	}
	return false
}

func (a *App) linkProbeDir(remEnv core.ID) (string, bool) {
	for _, sp := range a.State.Spaces {
		for _, wt := range sp.Worktrees {
			if wt.RemEnv == remEnv && wt.Path != "" && !wt.Gone && !wt.Removing {
				return expandHome(a.Files, wt.Path), true
			}
		}
	}
	return "", false
}

func (a *App) measureLinkAt(ctx context.Context, dir string) (up, down float64, err error) {
	_, _, common, ok := git.FoldersOf(a.realAt(dir))
	if !ok || common == "" {
		return 0, 0, errors.New("the remote environment's repository isn't open")
	}
	api, remote, ok, err := a.remEnvFiles.on(common + "/bento-link-" + newStartID() + ".tmp")
	if err != nil {
		return 0, 0, err
	}
	if !ok {
		return 0, 0, errors.New("not in a remote environment")
	}
	up, down = measureLink(ctx, api, remote, a.now)
	return up, down, nil
}

type linkProber interface {
	SeedInto(ctx context.Context, path string, bundle io.Reader, sum string, sent func(int64)) error
	ReadFile(ctx context.Context, path string) ([]byte, error)
	RemoveFile(ctx context.Context, path string, all bool) error
}

func measureLink(ctx context.Context, api linkProber, file string, now func() time.Time) (up, down float64) {
	data := make([]byte, linkProbeMost)
	r := rand.NewChaCha8([32]byte(sha256.Sum256([]byte(file))))
	_, _ = r.Read(data)
	sum := sha256.Sum256(data)
	defer func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), linkProbeFor)
		defer cancel()
		_ = api.RemoveFile(ctx, file, false)
	}()
	var sent int64
	upCtx, cancel := context.WithTimeout(ctx, linkProbeFor)
	began := now()
	err := api.SeedInto(upCtx, file, bytes.NewReader(data), hex.EncodeToString(sum[:]), func(n int64) { sent = n })
	took := now().Sub(began)
	cutAt := errors.Is(upCtx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded)
	cancel()
	if took <= 0 {
		return 0, 0
	}
	if err != nil {
		if cutAt && sent > 0 {
			return float64(sent) / max(took, linkProbeFor).Seconds(), 0
		}
		return 0, 0
	}
	up = float64(len(data)) / took.Seconds()
	downCtx, cancel := context.WithTimeout(ctx, linkProbeFor)
	defer cancel()
	began = now()
	got, err := api.ReadFile(downCtx, file)
	took = now().Sub(began)
	if err == nil && took > 0 && len(got) == len(data) {
		down = float64(len(got)) / took.Seconds()
	}
	return up, down
}
