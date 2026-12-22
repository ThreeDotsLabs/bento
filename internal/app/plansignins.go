package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

const (
	planSignInCols = 100
	planSignInRows = 30
)

const planRunTick = time.Second

type planRun struct {
	id               core.ID
	gen              uint64
	sess             *term.Session
	stop             func()
	place            core.SignInPlace
	config, sessions string
	runner           SandboxClaude
	readBeside       func(ctx context.Context) (core.SignInReading, error)
	fresh            bool
	reading          bool
	opened           bool
	remEnv           *core.RemEnv
	acc              core.Account
}

func (a *App) PlanSignInTerminal(id core.ID) *term.Session {
	if r := a.signIns.runs[id]; r != nil {
		return r.sess
	}
	return nil
}

func (a *App) startPlanRun(id core.ID) {
	p, ok := a.State.PlanSignInOf(id)
	if !ok || !p.Running() {
		return
	}
	a.stopPlanRun(id, false)
	a.signInGen++
	r := &planRun{id: id, gen: a.signInGen, place: p.Place, fresh: p.New}
	if a.signIns.runs == nil {
		a.signIns.runs = map[core.ID]*planRun{}
	}
	a.signIns.runs[id] = r
	ended := func(why string) {
		a.apply(a.now(), core.PlanSignInEnded{ID: id, Why: why})
	}
	if _, remote := p.Place.RemEnv(); a.StartTerminal == nil && !remote {
		ended("terminals are off in this build")
		return
	}
	args := []string{"auth", "login", "--claudeai"}
	if p.SignOut {
		args = []string{"auth", "logout"}
	}
	folder := p.Account
	if acc, ok := a.State.Account(p.Account); ok {
		folder = acc.SignInFolder(p.Place)
	}
	switch p.Place {
	case core.SignInThisMac:
		mac := p.Account == core.TerminalAccountID(core.AgentClaude)
		a.background(func() {
			config, err := "", error(nil)
			if !mac {
				config, err = a.claudeHomeOf(folder)
			}
			a.post(func() {
				if a.signIns.runs[id] != r {
					return
				}
				if err != nil {
					ended(signInNotReady(err))
					return
				}
				r.config = config
				a.runPlanTerminal(r, a.macPlanOptions(config, args), nil)
			})
		})
	case core.SignInSandboxes:
		runner := a.sandboxClaudeFor(p.Panes...)
		if runner == nil {
			why := a.State.SandboxSignIn.Off
			if why == "" {
				why = core.NoSandboxToSignIn
			}
			a.apply(a.now(), core.PlanSignInEnded{ID: id, NoSandbox: why})
			return
		}
		r.runner = runner
		a.background(func() {
			sessions, err := a.claudeSessionsOf(folder)
			var login signInTerminal
			if err == nil {
				ctx, cancel := context.WithTimeout(context.Background(), signInReadFor)
				login, err = runner.Terminal(ctx, sessions, args, planSignInCols, planSignInRows)
				cancel()
			}
			a.post(func() {
				if a.signIns.runs[id] != r {
					if login.stop != nil {
						a.background(login.stop)
					}
					return
				}
				if err != nil {
					ended(signInNotReady(err))
					return
				}
				r.sessions, r.readBeside = sessions, login.readBeside
				a.runPlanTerminal(r, login.opts, login.stop)
			})
		})
	default:
		id, remote := p.Place.RemEnv()
		h, found := a.State.RemEnv(id)
		acc, known := a.State.Account(p.Account)
		if why := a.State.SignInPlaceOff(p.Place); why != "" || !remote || !found || !known {
			ended(firstWords(why, "there is no such place to sign in"))
			return
		}
		r.acc = acc
		a.remEnvPlanRun(r, h, acc, p.SignOut)
	}
}

func (a *App) macPlanOptions(config string, args []string) term.Options {
	env := withoutVars(a.Files.Environ(), "ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_BASE_URL",
		"CLAUDE_CODE_OAUTH_REFRESH_TOKEN", "CLAUDE_CODE_OAUTH_SCOPES", "HTTPS_PROXY", "https_proxy", "NO_PROXY", "no_proxy", "CLAUDE_CONFIG_DIR")
	env = append(env, a.ExtraEnv...)
	if config != "" {
		env = append(env, "CLAUDE_CONFIG_DIR="+config)
	}
	return term.Options{Command: a.signInProgram(core.AgentClaude), Args: args, Env: env, Dir: dirOrHome(a.Files, ""),
		Cols: planSignInCols, Rows: planSignInRows, OnOutput: a.OnOutput}
}

func (a *App) runPlanTerminal(r *planRun, opts term.Options, stop func()) {
	if opts.OnOutput == nil {
		opts.OnOutput = a.OnOutput
	}
	s, err := a.StartTerminal(opts)
	if err != nil {
		if stop != nil {
			a.background(stop)
		}
		why := conciergeStartWords(core.AgentClaude, err)
		a.apply(a.now(), core.PlanSignInEnded{ID: r.id, Why: why})
		return
	}
	r.sess, r.stop = s, stop
}

func (a *App) stopPlanRun(id core.ID, drop bool) {
	r := a.signIns.runs[id]
	if r == nil {
		return
	}
	delete(a.signIns.runs, id)
	if r.sess != nil {
		r.sess.Kill()
	}
	stop := r.stop
	config, sessions := r.config, r.sessions
	fresh := r.fresh && drop
	a.background(func() {
		if stop != nil {
			stop()
		}
		if !fresh {
			return
		}
		if config != "" {
			_ = a.Files.RemoveAll(config)
			a.forgetSignInKeychain(config)
		}
		if sessions != "" {
			_ = a.Files.RemoveAll(sessions)
		}
	})
}

func (a *App) tickPlanSignIns(now time.Time) {
	for id, r := range a.signIns.runs {
		p, ok := a.State.PlanSignInOf(id)
		if !ok {
			a.stopPlanRun(id, false)
			continue
		}
		if !p.Running() {
			continue
		}
		if !r.reading && now.Sub(p.Began) >= core.PlanSignInTimeout {
			a.apply(now, core.PlanSignInEnded{ID: id, TimedOut: true})
			continue
		}
		if r.sess == nil || r.reading {
			continue
		}
		text := r.sess.Text(false)
		a.openPlanLink(r, p, text)
		_, exited := r.sess.ExitCode()
		succeeded := !p.SignOut && loginSucceeded(text)
		if succeeded {
			a.apply(now, core.PlanSignInSucceeded{ID: id})
		}
		if exited || succeeded {
			a.readPlanRun(r, succeeded)
		}
	}
}

func (a *App) openPlanLink(r *planRun, p core.PlanSignIn, text string) {
	if r.opened || p.Place == core.SignInThisMac || p.SignOut {
		return
	}
	if link := linkOnScreen(text, planSignInCols); link != "" {
		r.opened = true
		a.OpenURL(link)
	}
}

func loginSucceeded(text string) bool {
	for _, l := range strings.Split(text, "\n") {
		if strings.TrimSpace(l) == "Login successful." {
			return true
		}
	}
	return false
}

func (a *App) readPlanRun(r *planRun, succeeded bool) {
	r.reading = true
	_, screen := loginEnding(r.sess.Text(false))
	id, gen := r.id, r.gen
	place, config, sessions, runner, h, acc := r.place, r.config, r.sessions, r.runner, r.remEnv, r.acc
	beside := r.readBeside
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), signInReadFor)
		defer cancel()
		var got core.SignInReading
		var err error
		switch {
		case h != nil:
			got, err = a.readRemEnvPlan(ctx, *h, acc)
		case succeeded && beside != nil:
			got, err = beside(ctx)
		case place == core.SignInSandboxes && runner != nil:
			got, err = runner.ReadSignIn(ctx, sessions)
		case a.ClaudeSignIns != nil:
			got, err = a.ClaudeSignIns.ReadSignIn(ctx, config, "")
		default:
			err = errors.New("this world reads no Claude sign-in")
		}
		a.post(func() {
			if cur := a.signIns.runs[id]; cur == nil || cur.gen != gen {
				return
			}
			why := screen
			if err != nil {
				why = firstWords(screen, "bento couldn't read who is signed in: "+err.Error())
			}
			a.apply(a.now(), core.PlanSignInEnded{ID: id, Read: err == nil, Reading: got, Why: why})
			a.pokeSetupSignedIn(acc.ID, place)
		})
	})
}

func firstWords(ws ...string) string {
	for _, w := range ws {
		if w != "" {
			return w
		}
	}
	return ""
}

func (a *App) planSignInWake() (time.Time, bool) {
	for id := range a.signIns.runs {
		if p, ok := a.State.PlanSignInOf(id); !ok || p.Running() {
			return a.now().Add(planRunTick), true
		}
	}
	return time.Time{}, false
}

func (a *App) closePlanRuns() {
	for id, r := range a.signIns.runs {
		if r.sess != nil {
			r.sess.Kill()
		}
		if r.stop != nil {
			r.stop()
		}
		delete(a.signIns.runs, id)
	}
}

func (a *App) handSignIn(paneID core.ID) {
	_, _, p, ok := a.State.Pane(paneID)
	if !ok {
		return
	}
	acc, ok := a.State.Account(p.AccountRan)
	if !ok {
		return
	}
	a.keys.mu.Lock()
	defer a.keys.mu.Unlock()
	if b, bound := a.keys.panes[paneID]; bound && b.passive {
		b.account = acc
		a.keys.panes[paneID] = b
	}
}

const signInAfterPromptEvery = 30 * time.Second

func (a *App) readAfterPrompt(paneID core.ID) {
	a.readPaneSignIn(paneID, core.SignInAfterPrompt, true)
}

func (a *App) readPaneSignIn(paneID core.ID, cause core.SignInCause, throttled bool) bool {
	acc, ok := a.paneAccount(paneID)
	if !ok {
		return false
	}
	w, ok := a.passiveSignIn(paneID, acc, acc.Agent)
	if !ok {
		return false
	}
	now, k := a.now(), signInKey{account: w.Account, place: w.Place}
	if throttled {
		if at, ok := a.signIns.asked[k]; ok && now.Sub(at) < signInAfterPromptEvery {
			return true
		}
	}
	if a.signIns.asked == nil {
		a.signIns.asked = map[signInKey]time.Time{}
	}
	a.signIns.asked[k] = now
	a.readSignInAs(acc, w.Place, signInReason{cause: cause, pane: paneID}, nil)
	return true
}

func (a *App) planKeyRefused(acc core.Account, paneID core.ID) {
	if acc.SignsInItself() {
		a.postIfRoom(func() { a.readPaneSignIn(paneID, core.SignInAfterRefusal, false) })
		return
	}
	a.accountKeyRefused(acc, paneID)
}

func (a *App) planAnswered(paneID core.ID, org string) {
	acc, ok := a.paneAccount(paneID)
	if !ok {
		return
	}
	w, ok := a.passiveSignIn(paneID, acc, acc.Agent)
	if !ok {
		return
	}
	if r, read := a.State.SignInAt(w.Account, w.Place); read && (r.OrgID == "" || r.OrgID == org) {
		return
	}
	a.readPaneSignIn(paneID, core.SignInAfterPrompt, true)
}

func (a *App) limitsCount(account, paneID core.ID) bool {
	place, ok := a.State.SignInPlaceOfPane(paneID)
	if !ok {
		return true
	}
	return a.State.LimitsCountFrom(account, place)
}

func (a *App) paneAccount(paneID core.ID) (core.Account, bool) {
	if paneID == core.CallerConcierge {
		acc, err := a.conciergeAccount()
		return acc, err == nil
	}
	a.keys.mu.Lock()
	b, bound := a.keys.panes[paneID]
	a.keys.mu.Unlock()
	if bound {
		if acc, ok := a.State.Account(b.account.ID); ok {
			return acc, true
		}
	}
	if _, _, p, ok := a.State.Pane(paneID); ok && p.AccountRan != "" {
		return a.State.Account(p.AccountRan)
	}
	acc, _, ok := a.State.AccountFor(paneID, core.AgentClaude)
	return acc, ok
}
