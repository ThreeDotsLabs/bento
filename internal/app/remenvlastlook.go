package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

const agentsEndWithin = 30 * time.Second

func (a *App) endAgentsThere(ctx context.Context, h core.RemEnv) (ended int, _ error) {
	api, release, err := a.remEnvAPIAsked(h)
	if err != nil {
		return 0, err
	}
	defer release()
	stop := func(why string) (int, error) {
		return ended, errors.New(why + ", so nothing was copied or removed")
	}
	list, err := api.ListAgents(ctx)
	if err != nil {
		return stop("bento couldn't list the agents on " + h.Name + " (" + said.Of(err) + ")")
	}
	if len(list) == 0 {
		return 0, nil
	}
	who := func(ag remenv.RemEnvAgent) string {
		return fmt.Sprintf("%s in %s on %s", ag.Agent, ag.WorktreeDir, h.Name)
	}
	ending := map[string]remenv.RemEnvAgent{}
	for _, ag := range list {
		if err := api.CloseTerminal(ctx, ag.TerminalID); err != nil && !errors.Is(err, remenv.ErrNoTerminal) {
			return stop(who(ag) + " didn't end (" + said.Of(err) + ")")
		}
		ending[ag.TerminalID] = ag
		ended++
	}
	deadline := time.Now().Add(agentsEndWithin)
	notEnded := func(still []remenv.RemEnvAgent) (int, error) {
		why := fmt.Sprintf("%s didn't end in %d seconds", who(still[0]), int(agentsEndWithin.Seconds()))
		if len(still) > 1 {
			why += fmt.Sprintf(" (nor %d more)", len(still)-1)
		}
		return stop(why)
	}
	still := slices.Collect(maps.Values(ending))
	for {
		list, err := api.ListAgents(ctx)
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return notEnded(still)
		}
		if err != nil {
			return stop("bento couldn't hear whether the agents on " + h.Name + " ended (" + said.Of(err) + ")")
		}
		still = still[:0]
		for _, ag := range list {
			if _, ok := ending[ag.TerminalID]; ok {
				still = append(still, ag)
			}
		}
		if len(still) == 0 {
			return ended, nil
		}
		if !time.Now().Before(deadline) {
			return notEnded(still)
		}
		select {
		case <-ctx.Done():
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return notEnded(still)
			}
			return stop("the removal was cut off while the agents on " + h.Name + " ended")
		case <-time.After(500 * time.Millisecond):
		}
	}
}

type copyLedger struct {
	mu     sync.Mutex
	copied []copiedFile
}

type copiedFile struct {
	there, mac string
}

type ledgerKey struct{}

type heardKey struct{}

const copyIdleFor = 60 * time.Second

func idleLimited(ctx context.Context, idle time.Duration, cause error) (_ context.Context, stop func()) {
	ctx, cancel := context.WithCancelCause(ctx)
	t := time.AfterFunc(idle, func() { cancel(cause) })
	ctx = context.WithValue(ctx, heardKey{}, func() { t.Reset(idle) })
	return ctx, func() {
		t.Stop()
		cancel(context.Canceled)
	}
}

func heardFrom(ctx context.Context) {
	if f, ok := ctx.Value(heardKey{}).(func()); ok {
		f()
	}
}

func withLedger(ctx context.Context, l *copyLedger) context.Context {
	return context.WithValue(ctx, ledgerKey{}, l)
}

func copiedTo(ctx context.Context, there, mac string) {
	l, _ := ctx.Value(ledgerKey{}).(*copyLedger)
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.copied = append(l.copied, copiedFile{there: there, mac: mac})
}

func (a *App) copyAndLook(ctx context.Context, h core.RemEnv, c remEnvCopy) (notCopied, error) {
	first := &copyLedger{}
	left, err := a.lastCopy(withLedger(ctx, first), h, c)
	if err != nil {
		return notCopied{}, err
	}
	changed, err := a.lookCopied(ctx, h, first.copied, nil)
	if err != nil {
		return notCopied{}, err
	}
	for _, f := range left.files {
		delete(changed, f.Path)
	}
	if len(changed) == 0 {
		return left, nil
	}
	again := &copyLedger{}
	if _, err := a.lastCopy(withLedger(ctx, again), h, c); err != nil {
		return notCopied{}, err
	}
	still, err := a.lookCopied(ctx, h, again.copied, changed)
	if err != nil {
		return notCopied{}, err
	}
	if len(still) == 0 {
		return left, nil
	}
	api, release, err := a.remEnvAPIAsked(h)
	if err != nil {
		return notCopied{}, err
	}
	defer release()
	src, project := c.source()
	var stay notCopied
	for p := range still {
		if slices.ContainsFunc(left.files, func(f core.NotCopiedFile) bool { return f.Path == p }) {
			continue
		}
		fi, err := api.StatFile(ctx, p, true)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return notCopied{}, err
		}
		stay.add(project, src, thereFile{p, fi}, core.WhyChanged)
	}
	stay.files = append(stay.files, left.files...)
	if left.why != "" && stay.why == "" {
		stay.why = left.why
	}
	return stay, nil
}

func (a *App) lookCopied(ctx context.Context, h core.RemEnv, copied []copiedFile, only map[string]bool) (map[string]bool, error) {
	api, release, err := a.remEnvAPIAsked(h)
	if err != nil {
		return nil, err
	}
	defer release()
	changed := map[string]bool{}
	seen := map[string]bool{}
	for _, f := range copied {
		if seen[f.there] || only != nil && !only[f.there] {
			continue
		}
		seen[f.there] = true
		there, err := readRemote(ctx, api, f.there)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		held, err := a.heldHere(f.mac, there)
		if err != nil {
			return nil, err
		}
		if !held {
			changed[f.there] = true
		}
	}
	return changed, nil
}

func (a *App) heldHere(mac string, there []byte) (bool, error) {
	want := sha256.Sum256(there)
	holds := func(p string) bool {
		b, err := a.Files.ReadFile(p)
		if err != nil || len(b) < len(there) {
			return false
		}
		return sha256.Sum256(b[:len(there)]) == want
	}
	if holds(mac) {
		return true, nil
	}
	es, err := a.Files.ReadDir(filepath.Dir(mac))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	base := filepath.Base(mac)
	stem := base[:len(base)-len(path.Ext(base))]
	for _, e := range es {
		if e.Name() != base && e.Type().IsRegular() && bytes.HasPrefix([]byte(e.Name()), []byte(stem)) && holds(filepath.Join(filepath.Dir(mac), e.Name())) {
			return true, nil
		}
	}
	return false, nil
}

func (a *App) knownUncopyable(ctx context.Context, h core.RemEnv, copies []remEnvCopy) (notCopied, error) {
	api, release, err := a.remEnvAPIAsked(h)
	if err != nil {
		return notCopied{}, err
	}
	defer release()
	var out notCopied
	for _, c := range copies {
		if c.volume != "" && !c.whole {
			if c.cfg, err = api.AgentConfig(ctx, c.volume); err != nil {
				return notCopied{}, err
			}
		}
		src, project := c.source()
		if c.mac == "" {
			files, err := filesUnder(ctx, api, src)
			if err != nil {
				return notCopied{}, err
			}
			for _, f := range files {
				out.add(project, src, f, whyNoFolder(c.harness()))
			}
			continue
		}
		top := !c.whole && !c.codex && !c.opencode
		if err := a.uncopyableUnder(ctx, api, src, project, src, top, &out); err != nil {
			return notCopied{}, err
		}
	}
	return out, nil
}

func (a *App) uncopyableUnder(ctx context.Context, api remoteFiles, dir, project, src string, top bool, out *notCopied) error {
	list, err := api.ListDir(ctx, dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	heardFrom(ctx)
	for _, fi := range list {
		p := path.Join(dir, fi.Name)
		switch {
		case top && fi.Mode.IsRegular() && path.Ext(fi.Name) != ".jsonl":
		case !remEnvFileName.MatchString(fi.Name):
			out.add(project, src, thereFile{p, fi}, whyName)
		case fi.Mode.IsDir():
			if err := a.uncopyableUnder(ctx, api, p, project, src, false, out); err != nil {
				return err
			}
		case !fi.Mode.IsRegular():
			out.add(project, src, thereFile{p, fi}, whyLink)
		case fi.Size > maxCopiedFile:
			out.add(project, src, thereFile{p, fi}, whyTooBig())
		}
	}
	return nil
}

func (n notCopied) without(accepted map[string]bool) notCopied {
	var out notCopied
	for _, f := range n.files {
		if !accepted[f.Path] {
			out.files = append(out.files, f)
			if out.why == "" {
				out.why = f.Why
			}
		}
	}
	return out
}
