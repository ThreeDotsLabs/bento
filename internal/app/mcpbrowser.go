package app

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/forward"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
)

type browserWay struct {
	closer io.Closer
	timer  *time.Timer
}

func (a *App) browserFromSandbox(now time.Time, ev agent.Event) {
	page, err := mcp.BrowserSignIn(ev.Prompt)
	if err != nil {
		return
	}
	if _, ok := a.forwardSandboxOf(ev.PaneID); !ok {
		return
	}
	a.apply(now, core.AskBrowserOpen{Caller: ev.PaneID, URL: page.URL, Host: page.Host, Port: page.Port, At: now})
}

func (a *App) openBrowserWay(ask core.BrowserAsk) {
	now := a.now()
	sb, ok := a.forwardSandboxOf(ask.Caller)
	if !ok || a.Forwards.Mac == nil {
		a.apply(now, core.EndBrowserOpen{ID: ask.ID})
		return
	}
	if a.browserWays == nil {
		a.browserWays = map[core.ID]*browserWay{}
	}
	var once sync.Once
	endAs := func(as core.BrowserPhase) {
		a.post(func() {
			if _, ok := a.browserWays[ask.ID]; ok {
				a.closeBrowserWay(ask.ID)
				a.apply(a.now(), core.EndBrowserOpen{ID: ask.ID, As: as})
			}
		})
	}
	end := func() { endAs("") }
	serve := func(c io.ReadWriteCloser) {
		first := false
		once.Do(func() { first = true })
		if !first {
			_ = c.Close()
			return
		}
		defer c.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		in, err := sb.dial(ctx, ask.Port)
		cancel()
		if err != nil {
			endAs(core.BrowserLost)
			return
		}
		defer end()
		defer in.Close()
		carry(c, in)
	}
	closer, err := a.Forwards.Mac.Listen(forward.Localhost, ask.Port, serve, func(error) { end() })
	if err != nil {
		var cant forward.CantError
		if errors.As(err, &cant) && cant.Why == forward.Taken {
			mac, port := a.Forwards.Mac, ask.Port
			a.background(func() {
				holder := mac.Holder(port)
				a.post(func() { a.apply(a.now(), core.BrowserPortTaken{ID: ask.ID, Holder: holder}) })
			})
			return
		}
		a.apply(now, core.EndBrowserOpen{ID: ask.ID})
		return
	}
	a.browserWays[ask.ID] = &browserWay{closer: closer, timer: time.AfterFunc(mcp.BrowserOpenFor, func() { endAs(core.BrowserTimedOut) })}
	a.OpenURL(ask.URL)
}

func (a *App) closeBrowserWay(id core.ID) {
	w, ok := a.browserWays[id]
	if !ok {
		return
	}
	delete(a.browserWays, id)
	w.timer.Stop()
	_ = w.closer.Close()
}

func (a *App) closeGoneBrowserWays() {
	for id := range a.browserWays {
		if _, ok := a.State.BrowserAskOf(id); !ok {
			a.closeBrowserWay(id)
		}
	}
}

func carry(a, b io.ReadWriteCloser) {
	done := make(chan struct{}, 2)
	crash.Go("browser: the way back in", func() { _, _ = io.Copy(b, a); done <- struct{}{} })
	crash.Go("browser: the way back out", func() { _, _ = io.Copy(a, b); done <- struct{}{} })
	<-done
}
