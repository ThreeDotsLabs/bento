package app

import (
	"encoding/base64"
	"encoding/json"
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

const (
	signInFor       = 10 * time.Minute
	signInDoneFor   = 3 * time.Second
	signInDirPrefix = "bento-sign-in-"
)

type signInRunTab struct {
	pane    core.ID
	view    core.SignInTabView
	session *term.Session
	dir     string
	binding core.ID
	running bool
	cols    int
	draft   core.ID
}

type signInTabs map[core.ID]*signInRunTab

func (a *App) SignInTab(paneID core.ID) (core.SignInTabView, bool) {
	r, ok := a.signIns[paneID]
	if !ok {
		return core.SignInTabView{}, false
	}
	v := r.view
	if acc, ok := a.State.Account(v.Account.ID); ok {
		v.Account = acc
	}
	return v, true
}

func (a *App) startSignInTab(now time.Time, paneID core.ID) {
	_, _, p, ok := a.State.Pane(paneID)
	if !ok || p.Kind != core.PaneSignIn {
		return
	}
	acc, adding, ok := a.addAccountOf(p.SignIn)
	if !ok {
		return
	}
	if a.signIns == nil {
		a.signIns = signInTabs{}
	}
	if old, ok := a.signIns[paneID]; ok {
		a.endSignInRun(old)
	}
	codex := acc.Agent.Name() == string(core.AgentCodex)
	r := &signInRunTab{pane: paneID, cols: 100, view: core.SignInTabView{
		Account: acc, Program: "Claude Code", Mac: acc.Way == core.WayTerminal, Adding: adding, Started: now, State: core.SignInWaiting,
	}}
	if adding {
		r.draft = acc.ID
	}
	if codex {
		r.view.Program = "Codex"
	}
	a.signIns[paneID] = r
	opts, err := a.signInOptions(r, acc)
	if err != nil {
		a.stopSignIn(now, r, err.Error())
		return
	}
	if a.StartTerminal == nil {
		a.stopSignIn(now, r, "terminals are off in this build")
		return
	}
	s, err := a.StartTerminal(opts)
	if err != nil {
		a.stopSignIn(now, r, err.Error())
		return
	}
	r.session, r.running = s, true
	a.sessions[paneID] = &session{term: s, started: now}
	a.tasks[paneID] = func(now time.Time, code int) { a.signInExited(now, paneID, s, code) }
}

func (a *App) signInOptions(r *signInRunTab, acc core.Account) (term.Options, error) {
	opts := term.Options{Cols: r.cols, Rows: 30, OnOutput: a.OnOutput, Dir: dirOrHome(a.Files, "")}
	env := withoutVars(a.Files.Environ(), "ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_BASE_URL",
		"CLAUDE_CODE_OAUTH_REFRESH_TOKEN", "CLAUDE_CODE_OAUTH_SCOPES", "OPENAI_API_KEY", "CODEX_API_KEY", "HTTPS_PROXY", "https_proxy", "NO_PROXY", "no_proxy")
	env = append(env, a.ExtraEnv...)
	if acc.Agent.Name() == string(core.AgentCodex) {
		opts.Command, opts.Args = a.signInProgram(core.AgentCodex), []string{"login"}
		if acc.Way == core.WayTerminal {
			opts.Env = env
			return opts, nil
		}
		if a.Accounts.CodexHomes == "" {
			return opts, errString("Codex sign-ins are off in this build")
		}
		r.dir = filepath.Join(a.Accounts.CodexHomes, signInDirPrefix+string(acc.ID))
		_ = a.Files.RemoveAll(r.dir)
		if err := a.Files.MkdirAll(r.dir, 0o700); err != nil {
			return opts, err
		}
		opts.Env = append(withoutVar(env, "CODEX_HOME"), "CODEX_HOME="+r.dir)
		return opts, nil
	}
	opts.Command, opts.Args = a.signInProgram(core.AgentClaude), []string{"auth", "login"}
	if acc.Way == core.WayTerminal {
		opts.Env = env
		return opts, nil
	}
	opts.Args = append(opts.Args, "--claudeai")
	email := a.addDrafts[r.draft].email
	if held, ok := a.heldSignInOf(acc.ID); ok && held.Email != "" && r.draft == "" {
		email = held.Email
	}
	if email != "" {
		opts.Args = append(opts.Args, "--email", email)
	}
	dir, err := a.Files.MkdirTemp(a.signInRoot(), signInDirPrefix)
	if err != nil {
		return opts, err
	}
	r.dir = dir
	https, err := a.tapSignIn(r, acc)
	if err != nil {
		return opts, err
	}
	opts.Env = append(withoutVar(env, "CLAUDE_CONFIG_DIR"), "CLAUDE_CONFIG_DIR="+dir)
	opts.Env = append(opts.Env, https...)
	return opts, nil
}

func (a *App) signInProgram(kind core.AgentKind) string {
	if a.Accounts.SignInProgram != nil {
		return a.Accounts.SignInProgram(kind)
	}
	if kind == core.AgentCodex {
		return agent.ResolveCodex(a.Files)
	}
	return agent.ResolveClaude(a.Files)
}

func (a *App) signInRoot() string {
	if a.Accounts.SignInDir != "" {
		_ = a.Files.MkdirAll(a.Accounts.SignInDir, 0o700)
		return a.Accounts.SignInDir
	}
	return a.Files.TempDir()
}

type errString string

func (e errString) Error() string { return string(e) }

func (a *App) tickSignIns(now time.Time) {
	for id, r := range a.signIns {
		_, _, p, open := a.State.Pane(id)
		if !open || p.Kind != core.PaneSignIn {
			if r.view.State == core.SignInWaiting {
				a.apply(now, core.SignInEnded{AccountID: r.view.Account.ID})
			}
			a.endSignInRun(r)
			delete(a.signIns, id)
			delete(a.addDrafts, r.draft)
			continue
		}
		switch r.view.State {
		case core.SignInDone:
			if !r.view.CloseAt.IsZero() && !now.Before(r.view.CloseAt) {
				if tab, ok := a.State.TabOfPane(id); ok {
					a.apply(now, core.CloseTab{ID: tab.ID})
				}
			}
			continue
		case core.SignInWaiting:
		default:
			continue
		}
		if r.session != nil {
			if link := linkOnScreen(r.session.Text(false), r.cols); link != "" && link != r.view.Link {
				r.view.Link = link
				a.signInChanged()
			}
		}
		if r.view.Account.Agent.Name() == string(core.AgentCodex) && r.dir != "" && codexSignedIn(a.Files, r.dir) {
			a.codexSignInWritten(now, r)
			continue
		}
		if now.Sub(r.view.Started) >= signInFor {
			a.stopSignIn(now, r, "The browser didn't come back in 10 min · nothing kept")
		}
	}
}

func (a *App) signInWake() (time.Time, bool) {
	var at time.Time
	for _, r := range a.signIns {
		var t time.Time
		switch r.view.State {
		case core.SignInDone:
			t = r.view.CloseAt
		case core.SignInWaiting:
			t = r.view.Started.Add(signInFor)
		}
		if !t.IsZero() && (at.IsZero() || t.Before(at)) {
			at = t
		}
	}
	return at, !at.IsZero()
}

func (a *App) signInExited(now time.Time, paneID core.ID, s *term.Session, code int) {
	r, ok := a.signIns[paneID]
	if !ok || r.session != s || !r.running {
		return
	}
	r.running = false
	if r.view.State != core.SignInWaiting {
		return
	}
	text := s.Text(false)
	if r.view.Mac && code == 0 {
		a.macSignInEnded(now, r)
		return
	}
	if r.view.Account.Agent.Name() == string(core.AgentCodex) && r.dir != "" && codexSignedIn(a.Files, r.dir) {
		a.codexSignInWritten(now, r)
		return
	}
	a.stopSignIn(now, r, firstNonEmpty(lastScreenLine(text), "the sign-in ended without signing in")+" · nothing kept")
}

func (a *App) macSignInEnded(now time.Time, r *signInRunTab) {
	kind := r.view.Account.Agent
	if kind.Name() == string(core.AgentCodex) {
		if !codexSignedIn(a.Files, a.terminalCodexHome()) {
			a.stopSignIn(now, r, "Codex ended without a sign-in · nothing changed")
			return
		}
		a.signedIn(now, r, codexEmail(a.Files, filepath.Join(a.terminalCodexHome(), "auth.json")), "")
		return
	}
	a.keys.signInMu.Lock()
	delete(a.keys.signIns, core.AgentClaude)
	a.keys.signInMu.Unlock()
	si, err := a.keySources().Terminal(core.AgentClaude)
	if err != nil || si.AccessToken.Empty() {
		why := "Claude Code ended without a sign-in"
		if err != nil {
			why = firstLine(err.Error())
		}
		a.stopSignIn(now, r, why+" · nothing changed")
		return
	}
	a.signedIn(now, r, "", "")
}

func (a *App) codexSignInWritten(now time.Time, r *signInRunTab) {
	if r.view.Adding {
		draft := r.dir
		acc, err := a.addSignedIn(now, r, func(acc core.Account) error { return a.adoptCodexDraft(draft, acc.ID) })
		if err != nil {
			a.stopSignIn(now, r, firstLine(err.Error())+" · nothing kept")
			return
		}
		r.dir = ""
		a.signedIn(now, r, codexEmail(a.Files, filepath.Join(a.Accounts.CodexHomes, string(acc.ID), "auth.json")), "")
		return
	}
	acc := r.view.Account
	home, err := a.codexHomeOf(acc.ID)
	if err == nil {
		err = a.Files.Rename(filepath.Join(r.dir, "auth.json"), filepath.Join(home, "auth.json"))
	}
	if err != nil {
		a.stopSignIn(now, r, "bento couldn't keep Codex's sign-in: "+firstLine(err.Error()))
		return
	}
	a.signedIn(now, r, codexEmail(a.Files, filepath.Join(home, "auth.json")), "")
}

func codexEmail(fsys files.FS, path string) string {
	b, err := fsys.ReadFile(path)
	if err != nil {
		return ""
	}
	var auth struct {
		Tokens struct {
			ID string `json:"id_token"`
		} `json:"tokens"`
	}
	if json.Unmarshal(b, &auth) != nil {
		return ""
	}
	parts := strings.Split(auth.Tokens.ID, ".")
	if len(parts) != 3 {
		return ""
	}
	claims, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var c struct {
		Email string `json:"email"`
	}
	_ = json.Unmarshal(claims, &c)
	return c.Email
}

func (a *App) signedIn(now time.Time, r *signInRunTab, email, org string) {
	acc := r.view.Account
	a.endSignInRun(r)
	a.forgetKey(acc.ID)
	a.keys.mu.Lock()
	delete(a.keys.failed, acc.ID)
	a.keys.mu.Unlock()
	r.view.State, r.view.Email, r.view.Org = core.SignInDone, email, org
	r.view.Agents = a.agentsOn(acc.ID)
	r.view.CloseAt = now.Add(signInDoneFor)
	a.apply(now, core.SignInEnded{AccountID: acc.ID, Signed: true})
	a.signInChanged()
}

func (a *App) agentsOn(id core.ID) []string {
	var out []string
	for _, ag := range a.State.Agents {
		if _, _, p, ok := a.State.Pane(ag.PaneID); ok && p.AccountRan == id {
			out = append(out, agentInWorktree(a.State, ag.PaneID, ag.Name))
		}
	}
	return out
}

func (a *App) stopSignIn(now time.Time, r *signInRunTab, why string) {
	a.endSignInRun(r)
	r.view.State, r.view.Why = core.SignInStopped, why
	a.apply(now, core.SignInEnded{AccountID: r.view.Account.ID})
	a.signInChanged()
}

func (a *App) endSignInRun(r *signInRunTab) {
	if r.session != nil && r.running {
		r.running = false
		r.session.Kill()
	}
	a.untapSignIn(r)
	if r.dir != "" {
		a.removeSignInDir(r.dir, r.view.Account.Agent.Name() == string(core.AgentClaude))
		r.dir = ""
	}
}

func (a *App) CancelSignInTab(paneID core.ID) {
	if r, ok := a.signIns[paneID]; ok && r.view.State == core.SignInWaiting {
		a.stopSignIn(a.clock(), r, "Cancelled · nothing kept")
	}
}

func (a *App) RetrySignInTab(paneID core.ID) {
	if r, ok := a.signIns[paneID]; ok {
		now := a.clock()
		if r.draft == "" {
			a.apply(now, core.SignInAgain{AccountID: r.view.Account.ID})
		}
		a.startSignInTab(now, paneID)
		a.signInChanged()
	}
}

func (a *App) KeepSignInTabOpen(paneID core.ID) {
	if r, ok := a.signIns[paneID]; ok {
		r.view.CloseAt = time.Time{}
		a.signInChanged()
	}
}

func (a *App) signInChanged() {
	if a.OnOutput != nil {
		a.OnOutput()
	}
}

func (a *App) closeLeftSignIns(now time.Time) {
	for _, sp := range a.State.Spaces {
		for _, wt := range sp.Worktrees {
			for _, t := range wt.Tabs {
				if t.Kind() == core.PaneSignIn {
					a.apply(now, core.CloseTab{ID: t.ID, Now: true})
				}
			}
		}
	}
	a.sweepSignInDirs()
}
