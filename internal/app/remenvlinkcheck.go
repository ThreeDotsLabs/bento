package app

import (
	"context"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
)

const linkCheckLimit = 5 * time.Second

type linkChecks struct {
	mu   sync.Mutex
	m    map[core.ID]*machineLinks
	stop context.CancelFunc
}

type machineLinks struct {
	h        core.RemEnv
	drops    map[*linkDrop]bool
	checking bool
}

type linkDrop struct{ drop func() }

func (a *App) watchLink(h core.RemEnv, drop func()) (forget func()) {
	if a.RemEnvs.Wakes == nil {
		return func() {}
	}
	lc := &a.remEnvsState().links
	d := &linkDrop{drop: drop}
	lc.mu.Lock()
	if lc.m == nil {
		lc.m = map[core.ID]*machineLinks{}
	}
	if lc.stop == nil {
		ctx, stop := context.WithCancel(a.closing)
		lc.stop = stop
		crash.Go("link checks", func() { a.checkLinksOnWakes(ctx, lc) })
	}
	ml := lc.m[h.ID]
	if ml == nil {
		ml = &machineLinks{h: h, drops: map[*linkDrop]bool{}}
		lc.m[h.ID] = ml
	}
	ml.drops[d] = true
	lc.mu.Unlock()
	return func() {
		lc.mu.Lock()
		defer lc.mu.Unlock()
		delete(ml.drops, d)
		if len(ml.drops) == 0 && !ml.checking && lc.m[h.ID] == ml {
			delete(lc.m, h.ID)
		}
		lc.idle()
	}
}

func (lc *linkChecks) idle() {
	if len(lc.m) == 0 && lc.stop != nil {
		lc.stop()
		lc.stop = nil
	}
}

func (a *App) checkLinksOnWakes(ctx context.Context, lc *linkChecks) {
	wakes := a.RemEnvs.Wakes(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-wakes:
		}
		lc.mu.Lock()
		var now []*machineLinks
		for _, ml := range lc.m {
			if len(ml.drops) > 0 && !ml.checking {
				ml.checking = true
				now = append(now, ml)
			}
		}
		lc.mu.Unlock()
		for _, ml := range now {
			crash.Go("link check", func() { a.checkLink(lc, ml) })
		}
	}
}

func (a *App) checkLink(lc *linkChecks, ml *machineLinks) {
	ctx, cancel := context.WithTimeout(a.closing, linkCheckLimit)
	defer cancel()
	api, release, err := a.remEnvAPI(ml.h)
	if err == nil {
		_, err = api.Hello(ctx)
		release()
	}
	lc.mu.Lock()
	ml.checking = false
	var drops []*linkDrop
	if err != nil {
		for d := range ml.drops {
			drops = append(drops, d)
		}
	}
	if len(ml.drops) == 0 && lc.m[ml.h.ID] == ml {
		delete(lc.m, ml.h.ID)
	}
	lc.idle()
	lc.mu.Unlock()
	if err == nil {
		return
	}
	a.logLink(ml.h.Name, "", "no answer after a wake", err, 0)
	for _, d := range drops {
		d.drop()
	}
}
