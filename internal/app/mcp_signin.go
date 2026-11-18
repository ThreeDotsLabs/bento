package app

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
)

const DefaultSignInWait = 10 * time.Minute

func (a *App) signInWait() time.Duration {
	if a.MCPServers.SignInWait > 0 {
		return a.MCPServers.SignInWait
	}
	return DefaultSignInWait
}

type mcpSignInRun struct {
	gen    int
	cancel context.CancelFunc
	again  chan struct{}
	view   mcp.SignInRun
}

func (a *App) MCPSignIn(url string) mcp.SignInRun {
	if run := a.mcpRT().signing[url]; run != nil {
		return run.view
	}
	return mcp.SignInRun{}
}

func (a *App) SignInMCP(url string) {
	r := a.mcpRT()
	if run := r.signing[url]; run != nil && run.view.Active() {
		if run.view.Step == mcp.SignInWaiting {
			a.openSignInAgain(url, run)
		}
		return
	}
	gen := 1
	if old := r.signing[url]; old != nil {
		gen = old.gen + 1
	}
	if r.signing == nil {
		r.signing = map[string]*mcpSignInRun{}
	}
	ctx, cancel := context.WithCancel(context.Background())
	run := &mcpSignInRun{gen: gen, cancel: cancel, again: make(chan struct{}, 1),
		view: mcp.SignInRun{Step: mcp.SignInFinding, Name: a.mcpServerName(url), Started: a.now(), Wait: a.signInWait()}}
	r.signing[url] = run
	a.runSignIn(ctx, url, run)
}

func (a *App) stopSignIns() {
	for _, run := range a.mcpx.signing {
		run.cancel()
	}
}

func (a *App) CancelMCPSignIn(url string) {
	run := a.mcpRT().signing[url]
	if run == nil || !run.view.Active() {
		return
	}
	run.cancel()
	run.view = mcp.SignInRun{Name: run.view.Name, Wait: run.view.Wait}
}

func (a *App) runSignIn(ctx context.Context, url string, run *mcpSignInRun) {
	gen, name, wait, again := run.gen, run.view.Name, run.view.Wait, run.again
	oauth, hook, named, open := a.mcpRT().oauth, a.MCPServers.SignIn, a.MCPServers.Browser, a.GitHub.OpenURL
	a.background(func() {
		browser := ""
		if named != nil {
			browser = named()
		}
		if hook != nil {
			a.post(func() {
				a.signInStep(url, gen, func(v *mcp.SignInRun) {
					v.Step, v.Browser, v.Opened = mcp.SignInWaiting, browser, a.now()
				})
			})
			tok, err := hook(ctx, url)
			a.signInEnded(ctx, url, gen, name, tok, err)
			return
		}
		p, err := oauth.Begin(ctx, url, name)
		if err != nil {
			a.signInEnded(ctx, url, gen, name, mcp.Token{}, err)
			return
		}
		a.post(func() {
			a.signInStep(url, gen, func(v *mcp.SignInRun) {
				v.Step, v.Link, v.Host, v.Browser = mcp.SignInWaiting, p.Link, p.Host, browser
			})
		})
		openErr := openSignInPage(open, p.Link)
		a.post(func() {
			a.signInStep(url, gen, func(v *mcp.SignInRun) { v.Opened, v.OpenErr = a.now(), openErr })
		})
		wctx, stop := waitFor(ctx, wait, again)
		tok, err := p.Wait(wctx)
		stop()
		if ctx.Err() != nil {
			linger, done := context.WithTimeout(a.closing, wait)
			came := p.Linger(linger)
			done()
			p.Close()
			if came {
				a.post(func() { a.signInLate(url, gen, name) })
			}
			return
		}
		p.Close()
		a.signInEnded(ctx, url, gen, name, tok, err)
	})
}

func waitFor(ctx context.Context, wait time.Duration, again <-chan struct{}) (context.Context, func()) {
	wctx, cancel := context.WithCancelCause(ctx)
	crash.Go("an MCP sign-in's wait", func() {
		t := time.NewTimer(wait)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				cancel(&mcp.SignInFailure{Kind: mcp.FailTimedOut, Wait: wait})
				return
			case <-again:
				t.Reset(wait)
			case <-wctx.Done():
				return
			}
		}
	})
	return wctx, func() { cancel(nil) }
}

func openSignInPage(open func(string) error, link string) string {
	if open == nil || open(link) != nil {
		return "The browser didn't open. Copy Link and paste it into one."
	}
	return ""
}

func (a *App) openSignInAgain(url string, run *mcpSignInRun) {
	link, gen, open := run.view.Link, run.gen, a.GitHub.OpenURL
	select {
	case run.again <- struct{}{}:
	default:
	}
	run.view.Opened, run.view.OpenErr = a.now(), ""
	a.background(func() {
		err := openSignInPage(open, link)
		a.post(func() { a.signInStep(url, gen, func(v *mcp.SignInRun) { v.OpenErr = err }) })
	})
}

func (a *App) signInStep(url string, gen int, change func(*mcp.SignInRun)) {
	if run := a.mcpRT().signing[url]; run != nil && run.gen == gen && run.view.Active() {
		change(&run.view)
	}
}

func (a *App) signInEnded(ctx context.Context, url string, gen int, name string, tok mcp.Token, err error) {
	if err == nil && ctx.Err() == nil {
		if serr := a.mcpRT().creds.Store.Set(url, mcp.Credential{OAuth: &tok}); serr != nil {
			err = &mcp.SignInFailure{Kind: mcp.FailLocal, Detail: "bento couldn't keep the sign-in in the Keychain: " + serr.Error()}
		}
	}
	a.post(func() {
		run := a.mcpRT().signing[url]
		if run == nil || run.gen != gen || !run.view.Active() {
			return
		}
		now := a.now()
		run.view.Ended = now
		if err != nil {
			var f *mcp.SignInFailure
			if !errors.As(err, &f) {
				f = &mcp.SignInFailure{Kind: mcp.FailLocal, Detail: err.Error()}
			}
			run.view.Step, run.view.Err = mcp.SignInFailed, f.Words(name)
			if f.Kind == mcp.FailTimedOut {
				run.view.Step = mcp.SignInTimedOut
			}
			a.apply(now, core.AddNotice{Notice: core.Notice{Title: name + "'s sign-in didn't finish", Body: run.view.Err}})
			a.wakeSignIns(url, "", errors.New(f.Told(name)), nil, nil)
			return
		}
		run.view.Step = mcp.SignInDone
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: "Signed in to " + name, Info: true, Until: now.Add(5 * time.Second)}})
		a.mcpSignedIn(url)
	})
}

func (a *App) signInLate(url string, gen int, name string) {
	run := a.mcpRT().signing[url]
	if run == nil || run.gen != gen || run.view.Step != mcp.SignInNone {
		return
	}
	run.view.Step, run.view.Ended = mcp.SignInCancelled, a.now()
	run.view.Err = (&mcp.SignInFailure{Kind: mcp.FailCancelled}).Words(name)
}

func (a *App) mcpServerName(url string) string {
	for _, w := range a.State.MCP.SignIns {
		if w.URL == url && w.Server != "" {
			return w.Server
		}
	}
	var names []string
	for _, sp := range a.State.Spaces {
		for _, wt := range sp.Worktrees {
			for _, t := range wt.Tabs {
				for _, p := range t.Panes {
					for _, x := range p.MCP {
						if x.URL == url && x.Name != "" {
							names = append(names, x.Name)
						}
					}
				}
			}
		}
	}
	for _, plan := range a.mcpv.spaces {
		for _, x := range plan.Uses {
			if x.URL == url && x.Name != "" {
				names = append(names, x.Name)
			}
		}
	}
	if len(names) > 0 {
		return slices.Min(names)
	}
	return mcp.Server{URL: url, Transport: mcp.HTTP}.Host()
}
