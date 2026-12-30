package app

import (
	"context"
	"errors"
	"slices"
	"sync"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
)

type remEnvClients struct {
	link      func() remenv.Link
	dir       *remEnvDir
	knownDown func(core.ID) bool

	mu         sync.Mutex
	kept       map[core.ID]keptClient
	closed     bool
	connecting map[core.ID]chan struct{}
}

type keptClient struct {
	rev    uint64
	device string
	api    remenv.API
}

func noRelease() {}

func (p *remEnvClients) use(h core.RemEnv) (remenv.API, func(), error) {
	return p.client(h, false)
}

func (p *remEnvClients) useAsked(h core.RemEnv) (remenv.API, func(), error) {
	return p.client(h, true)
}

func (p *remEnvClients) client(h core.RemEnv, asked bool) (remenv.API, func(), error) {
	l := p.link()
	if l == nil {
		return nil, nil, errors.New("bento has no link to remote environments")
	}
	if _, known := p.dir.get(h.ID); !known {
		api, err := l.Connect(h.Name, h.Target, h.Revision, h.Device)
		if err != nil {
			return nil, nil, err
		}
		return api, func() { _ = api.Close() }, nil
	}
	for {
		down := !asked && p.knownDown != nil && p.knownDown(h.ID)
		p.mu.Lock()
		k, ok := p.kept[h.ID]
		if ok && k.rev >= h.Revision && k.device == h.Device && !k.api.Ended() {
			p.mu.Unlock()
			return k.api, noRelease, nil
		}
		wait, busy := p.connecting[h.ID]
		if busy {
			p.mu.Unlock()
			<-wait
			continue
		}
		if down {
			p.mu.Unlock()
			return nil, nil, reachDown{name: h.Name}
		}
		if p.connecting == nil {
			p.connecting = map[core.ID]chan struct{}{}
		}
		done := make(chan struct{})
		p.connecting[h.ID] = done
		p.mu.Unlock()

		api, err := l.Connect(h.Name, h.Target, h.Revision, h.Device)
		p.mu.Lock()
		delete(p.connecting, h.ID)
		close(done)
		if err != nil {
			p.mu.Unlock()
			return nil, nil, err
		}
		if p.closed {
			p.mu.Unlock()
			return api, func() { _ = api.Close() }, nil
		}
		if old, ok := p.kept[h.ID]; ok {
			_ = old.api.Close()
		}
		if p.kept == nil {
			p.kept = map[core.ID]keptClient{}
		}
		p.kept[h.ID] = keptClient{rev: h.Revision, device: h.Device, api: api}
		p.mu.Unlock()
		return api, noRelease, nil
	}
}

func (p *remEnvClients) ended(id core.ID) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	k, ok := p.kept[id]
	return ok && k.api.Ended()
}

func (p *remEnvClients) open(id core.ID) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	k, ok := p.kept[id]
	return ok && !k.api.Ended()
}

func (p *remEnvClients) keepOnly(list []core.RemEnv) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for id, k := range p.kept {
		if !slices.ContainsFunc(list, func(h core.RemEnv) bool { return h.ID == id }) {
			_ = k.api.Close()
			delete(p.kept, id)
		}
	}
}

func (p *remEnvClients) closeAll() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closed = true
	for id, k := range p.kept {
		_ = k.api.Close()
		delete(p.kept, id)
	}
}

func (a *App) remEnvAPI(h core.RemEnv) (remenv.API, func(), error) {
	return a.remEnvFiles.clients.use(h)
}

func (a *App) remEnvAPIAsked(h core.RemEnv) (remenv.API, func(), error) {
	api, release, err := a.remEnvFiles.clients.useAsked(h)
	if err == nil && a.reachKnownDown(h.ID) {
		crash.Go("reach asked", func() {
			ctx, cancel := context.WithTimeout(a.closing, reachTryLimit)
			defer cancel()
			if _, err := api.Hello(ctx); err == nil {
				a.reachTryNow(h.ID)
			}
		})
	}
	return api, release, err
}

func (a *App) remEnvAPIFresh(ctx context.Context, h core.RemEnv) (remenv.API, remenv.Hello, func(), error) {
	kept := a.remEnvFiles.clients.open(h.ID)
	api, release, err := a.remEnvFiles.clients.useAsked(h)
	if err != nil {
		return nil, remenv.Hello{}, nil, err
	}
	hello, err := api.Hello(ctx)
	if err == nil || !api.Ended() || !kept {
		if err != nil {
			release()
			return nil, remenv.Hello{}, nil, err
		}
		a.reachTryNow(h.ID)
		return api, hello, release, nil
	}
	release()
	if api, release, err = a.remEnvFiles.clients.useAsked(h); err != nil {
		return nil, remenv.Hello{}, nil, err
	}
	if hello, err = api.Hello(ctx); err != nil {
		release()
		return nil, remenv.Hello{}, nil, err
	}
	a.reachTryNow(h.ID)
	return api, hello, release, nil
}

func (a *App) closeRemEnvClients() {
	if a.remEnvFiles != nil {
		a.remEnvFiles.clients.closeAll()
	}
}
