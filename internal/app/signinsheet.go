package app

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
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
	signInLookEvery = 5 * time.Second
	signInDirPrefix = "bento-sign-in-"
)

type sheetRun struct {
	id             core.ID
	view           core.SignInView
	session        *term.Session
	dir            string
	binding        core.ID
	running        bool
	cols           int
	draft          core.ID
	gen            uint64
	lookAt         time.Time
	looking, first bool
	before         string
	seen           bool
}

func (a *App) SignInSheet() (core.SignInView, bool) {
	r := a.signIn
	if r == nil || a.State.SignIn == "" || r.id != a.State.SignIn {
		return core.SignInView{}, false
	}
	v := r.view
	if acc, ok := a.State.Account(v.Account.ID); ok {
		v.Account = acc
	}
	return v, true
}

func (a *App) SignInScreen() string {
	if r := a.signIn; r != nil && r.session != nil {
		return strings.TrimRight(r.session.Text(false), " \n")
	}
	return ""
}

func (a *App) openSignIn(now time.Time, id core.ID, typed bool) {
	if r := a.signIn; r != nil {
		if r.id == id {
			return
		}
		a.dropSignIn(now, r)
	}
	acc, adding, ok := a.addAccountOf(id)
	if !ok {
		a.apply(now, core.CloseSignIn{})
		return
	}
	r := &sheetRun{id: id, cols: 100, view: core.SignInView{Account: acc, Program: acc.Agent.Display(), Mac: acc.Way == core.WayTerminal, Adding: adding}}
	if adding {
		r.draft = acc.ID
	}
	a.signIn = r
	if typed {
		a.checkSignInFirst(r)
		return
	}
	a.startSheetLogin(now, r)
}

func (a *App) checkSignInFirst(r *sheetRun) {
	a.signInGen++
	r.gen = a.signInGen
	r.view.State = core.SignInChecking
	acc, gen := r.view.Account, r.gen
	a.background(func() {
		email, plan, err := a.signInWorksFor(acc)
		a.post(func() {
			if a.signIn != r || r.gen != gen || r.view.State != core.SignInChecking {
				return
			}
			if err != nil {
				a.startSheetLogin(a.clock(), r)
				return
			}
			r.view.State, r.view.Email, r.view.Plan = core.SignInAlready, email, plan
			a.apply(a.clock(), core.SignInEnded{AccountID: acc.ID})
			a.signInChanged()
		})
	})
}

func (a *App) startSheetLogin(now time.Time, r *sheetRun) {
	a.endSignInRun(r)
	a.signInGen++
	r.gen = a.signInGen
	acc := r.view.Account
	r.view = core.SignInView{Account: acc, Program: r.view.Program, Mac: r.view.Mac, Adding: r.view.Adding, Started: now, State: core.SignInWaiting,
		Concierge: a.conciergeWaitsOn(acc.ID)}
	r.lookAt, r.looking, r.first, r.before, r.seen = now, false, false, "", false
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
	if err != nil && term.IsMissingProgram(err) {
		a.endSignInRun(r)
		r.view.State = core.SignInNoProgram
		a.apply(now, core.SignInEnded{AccountID: acc.ID})
		a.signInChanged()
		return
	}
	if err != nil {
		a.stopSignIn(now, r, err.Error())
		return
	}
	r.session, r.running = s, true
	a.signInChanged()
}

func (a *App) signInOptions(r *sheetRun, acc core.Account) (term.Options, error) {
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
	r := a.signIn
	if r == nil {
		return
	}
	if r.id != a.State.SignIn {
		a.dropSignIn(now, r)
		return
	}
	if r.running {
		if code, ok := r.session.ExitCode(); ok {
			a.signInExited(now, r, code)
		}
	}
	switch r.view.State {
	case core.SignInDone:
		if !r.view.CloseAt.IsZero() && !now.Before(r.view.CloseAt) {
			a.apply(now, core.CloseSignIn{})
		}
		return
	case core.SignInWaiting:
	default:
		return
	}
	if r.session != nil {
		if link := linkOnScreen(r.session.Text(false), r.cols); link != "" && link != r.view.Link {
			r.view.Link = link
			a.signInChanged()
		}
	}
	if r.view.Account.Agent.Name() == string(core.AgentCodex) && r.dir != "" && codexSignedIn(a.Files, r.dir) {
		a.codexSignInWritten(now, r)
		return
	}
	if now.Sub(r.view.Started) >= signInFor {
		a.endSignInRun(r)
		r.view.State = core.SignInTimedOut
		a.apply(now, core.SignInEnded{AccountID: r.view.Account.ID})
		a.signInChanged()
		return
	}
	a.lookForMacSignIn(now, r)
}

func (a *App) lookForMacSignIn(now time.Time, r *sheetRun) {
	if !r.view.Mac || r.view.Account.Agent.Name() != string(core.AgentClaude) || r.looking || now.Before(r.lookAt) {
		return
	}
	r.looking = true
	gen := r.gen
	a.background(func() {
		si, err := a.keySources().Terminal(core.AgentClaude)
		print, works := "", err == nil && signInWorksAt(si, a.clock())
		if works {
			print = fingerprint(si.AccessToken.Reveal())
		}
		email := ""
		if works {
			email = macClaudeEmail(a.Files)
		}
		a.post(func() {
			if a.signIn != r || r.gen != gen || r.view.State != core.SignInWaiting {
				return
			}
			now := a.clock()
			r.looking, r.lookAt = false, now.Add(signInLookEvery)
			if !r.first {
				r.first, r.before = true, print
				return
			}
			if print == "" || print == r.before {
				return
			}
			if r.running && !r.seen {
				r.seen = true
				return
			}
			r.view.Outside = true
			a.forgetMacSignIn()
			a.signedIn(now, r, email, "", planName(si.SubscriptionType))
		})
	})
}

func (a *App) signInWake() (time.Time, bool) {
	r := a.signIn
	if r == nil {
		return time.Time{}, false
	}
	var at time.Time
	switch r.view.State {
	case core.SignInDone:
		at = r.view.CloseAt
	case core.SignInWaiting:
		at = r.view.Started.Add(signInFor)
		if r.view.Mac && !r.looking && !r.lookAt.IsZero() && r.lookAt.Before(at) {
			at = r.lookAt
		}
	}
	return at, !at.IsZero()
}

func (a *App) signInExited(now time.Time, r *sheetRun, code int) {
	s := r.session
	r.running = false
	if r.view.State != core.SignInWaiting {
		return
	}
	if s.ProgramMissing() {
		a.endSignInRun(r)
		r.view.State = core.SignInNoProgram
		a.apply(now, core.SignInEnded{AccountID: r.view.Account.ID})
		a.signInChanged()
		return
	}
	text := s.Text(false)
	if r.view.Mac && code == 0 {
		a.macSignInEnded(r)
		return
	}
	if r.view.Account.Agent.Name() == string(core.AgentCodex) && r.dir != "" && codexSignedIn(a.Files, r.dir) {
		a.codexSignInWritten(now, r)
		return
	}
	a.stopSignIn(now, r, firstNonEmpty(lastScreenLine(text), "the sign-in ended without signing in")+" · nothing kept")
}

func (a *App) macSignInEnded(r *sheetRun) {
	kind := r.view.Account.Agent
	gen := r.gen
	if kind.Name() == string(core.AgentCodex) {
		home := a.terminalCodexHome()
		a.background(func() {
			ok := codexSignedIn(a.Files, home)
			email := codexEmail(a.Files, filepath.Join(home, "auth.json"))
			a.post(func() {
				if a.signIn != r || r.gen != gen || r.view.State != core.SignInWaiting {
					return
				}
				if !ok {
					a.stopSignIn(a.clock(), r, "Codex ended without a sign-in · nothing changed")
					return
				}
				a.signedIn(a.clock(), r, email, "", "")
			})
		})
		return
	}
	a.background(func() {
		a.keys.signInMu.Lock()
		delete(a.keys.signIns, core.AgentClaude)
		a.keys.signInMu.Unlock()
		si, err := a.keySources().Terminal(core.AgentClaude)
		email := ""
		if err == nil {
			email = macClaudeEmail(a.Files)
		}
		a.post(func() {
			if a.signIn != r || r.gen != gen || r.view.State != core.SignInWaiting {
				return
			}
			now := a.clock()
			if err != nil || si.AccessToken.Empty() {
				a.endSignInRun(r)
				r.view.State = core.SignInKeychain
				if err != nil {
					r.view.Why = firstLine(err.Error())
				}
				a.apply(now, core.SignInEnded{AccountID: r.view.Account.ID})
				a.signInChanged()
				return
			}
			a.signedIn(now, r, email, "", planName(si.SubscriptionType))
		})
	})
}

func (a *App) codexSignInWritten(now time.Time, r *sheetRun) {
	if r.view.Adding {
		draft := r.dir
		acc, err := a.addSignedIn(now, r, func(acc core.Account) error { return a.adoptCodexDraft(draft, acc.ID) })
		if err != nil {
			a.stopSignIn(now, r, firstLine(err.Error())+" · nothing kept")
			return
		}
		r.dir = ""
		a.signedIn(now, r, codexEmail(a.Files, filepath.Join(a.Accounts.CodexHomes, string(acc.ID), "auth.json")), "", "")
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
	a.signedIn(now, r, codexEmail(a.Files, filepath.Join(home, "auth.json")), "", "")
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

func macClaudeEmail(fsys files.FS) string {
	path := ""
	if dir := fsys.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
		path = filepath.Join(dir, ".claude.json")
	} else if home, err := fsys.UserHomeDir(); err == nil {
		path = filepath.Join(home, ".claude.json")
	}
	b, err := fsys.ReadFile(path)
	if err != nil {
		return ""
	}
	var c struct {
		OAuth struct {
			Email string `json:"emailAddress"`
		} `json:"oauthAccount"`
	}
	_ = json.Unmarshal(b, &c)
	return c.OAuth.Email
}

func planName(subscription string) string {
	switch strings.ToLower(subscription) {
	case "max":
		return "Claude Max"
	case "pro":
		return "Claude Pro"
	case "team":
		return "Claude Team"
	case "enterprise":
		return "Claude Enterprise"
	}
	return ""
}

func signInWorksAt(si TerminalSignIn, now time.Time) bool {
	if si.AccessToken.Empty() {
		return false
	}
	return si.ExpiresAt.IsZero() || now.Before(si.ExpiresAt) || !si.RefreshToken.Empty()
}

func fingerprint(token string) string {
	if token == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:8])
}

func (a *App) signInWorks(ctx context.Context, acc core.Account) (email, plan string, err error) {
	if !acc.BrowserSignIn() || acc.Agent.Name() != string(core.AgentClaude) {
		if acc.Agent.Name() == string(core.AgentCodex) && acc.Way == core.WayTerminal && !codexSignedIn(a.Files, a.terminalCodexHome()) {
			return "", "", signInMissing("Codex isn't signed in on this Mac")
		}
		return "", "", nil
	}
	if acc.Way == core.WayTerminal {
		si, err := a.terminalSignIn(ctx, core.AgentClaude)
		if err != nil {
			return "", "", err
		}
		return macClaudeEmail(a.Files), planName(si.SubscriptionType), nil
	}
	if _, err := a.accountKey(ctx, keyBinding{account: acc}, false); err != nil {
		return "", "", err
	}
	held, _ := a.heldSignInOf(acc.ID)
	return held.Email, "", nil
}

func (a *App) signedIn(now time.Time, r *sheetRun, email, org, plan string) {
	acc := r.view.Account
	a.endSignInRun(r)
	a.forgetKey(acc.ID)
	a.keys.mu.Lock()
	delete(a.keys.failed, acc.ID)
	a.keys.mu.Unlock()
	r.view.State, r.view.Email, r.view.Org, r.view.Plan = core.SignInDone, email, org, plan
	r.view.Agents = a.agentsOn(acc.ID)
	r.view.CloseAt = now.Add(signInDoneFor)
	a.apply(now, core.SignInEnded{AccountID: acc.ID, Signed: true})
	a.signInCame(now)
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

func (a *App) stopSignIn(now time.Time, r *sheetRun, why string) {
	a.endSignInRun(r)
	r.view.State, r.view.Why = core.SignInStopped, why
	a.apply(now, core.SignInEnded{AccountID: r.view.Account.ID})
	a.signInChanged()
}

func (a *App) endSignInRun(r *sheetRun) {
	if r.session != nil && r.running {
		r.running = false
		r.session.Kill()
	}
	a.untapSignIn(r)
	if r.dir != "" {
		dir, claude := r.dir, r.view.Account.Agent.Name() == string(core.AgentClaude)
		_ = a.Files.RemoveAll(dir)
		a.background(func() { a.forgetSignInKeychain(dir, claude) })
		r.dir = ""
	}
}

func (a *App) closeSignIn() {
	r := a.signIn
	if r == nil {
		return
	}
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

func (a *App) forgetMacSignIn() {
	a.background(func() {
		a.keys.signInMu.Lock()
		delete(a.keys.signIns, core.AgentClaude)
		a.keys.signInMu.Unlock()
	})
}

func (a *App) dropSignIn(now time.Time, r *sheetRun) {
	waiting := r.view.State == core.SignInWaiting || r.view.State == core.SignInChecking
	a.endSignInRun(r)
	r.gen = 0
	if a.signIn == r {
		a.signIn = nil
	}
	delete(a.addDrafts, r.draft)
	if waiting {
		a.apply(now, core.SignInEnded{AccountID: r.view.Account.ID})
	}
	a.signInChanged()
}

func (a *App) CancelSignInSheet() {
	if a.signIn != nil {
		a.apply(a.clock(), core.CloseSignIn{})
	}
}

func (a *App) CloseSignInSheet() { a.CancelSignInSheet() }

func (a *App) RetrySignIn() {
	r := a.signIn
	if r == nil {
		return
	}
	now := a.clock()
	if r.draft == "" {
		if err := a.applyOne(now, core.SignInAgain{AccountID: r.view.Account.ID}); err != nil {
			return
		}
	}
	a.startSheetLogin(now, r)
}

func (a *App) OpenSignInLink() {
	if r := a.signIn; r != nil && r.view.Link != "" {
		a.OpenURL(r.view.Link)
	}
}

func (a *App) SignInCode(code string) {
	code = strings.TrimSpace(code)
	if r := a.signIn; r != nil && r.running && code != "" {
		_ = r.session.Write([]byte(code + "\r"))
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

type signInMissing string

func (e signInMissing) Error() string { return string(e) }

func isSignInMissing(err error) bool {
	var m signInMissing
	return errors.As(err, &m)
}

const signInLookFor = 30 * time.Second

func (a *App) signInWorksFor(acc core.Account) (email, plan string, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), signInLookFor)
	defer cancel()
	return a.signInWorks(ctx, acc)
}
