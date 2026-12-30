package app

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

const (
	signInFor       = 10 * time.Minute
	signInDoneFor   = 3 * time.Second
	signInStopFor   = 5 * time.Second
	signInDirPrefix = "bento-sign-in-"
)

type sheetRun struct {
	id          core.ID
	view        core.SignInView
	session     *term.Session
	before      []core.ProviderConnection
	beforeRead  bool
	ended       *int
	dir         string
	running     bool
	cols        int
	draft       core.ID
	gen         uint64
	from        core.SignInFrom
	runs        int
	pastedLines int
	stopping    bool
	remEnv      core.ID
}

func (a *App) SignInSheet() (core.SignInView, bool) {
	r := a.signIn
	if r == nil || a.State.SignIn == "" || r.id != a.State.SignIn {
		return core.SignInView{}, false
	}
	v := r.view
	v.Running = r.running
	if acc, ok := a.State.Account(v.Account.ID); ok {
		v.Account = ownSignInNamed(acc)
	}
	return v, true
}

func (a *App) SignInScreen() string {
	if r := a.signIn; r != nil && r.session != nil {
		return strings.TrimRight(r.session.Text(false), " \n")
	}
	return ""
}

func (a *App) openSignIn(now time.Time, id core.ID, from core.SignInFrom, signOut bool, remEnv core.ID) {
	var h core.RemEnv
	if remEnv != "" {
		var ok bool
		if h, ok = a.State.RemEnv(remEnv); !ok || remEnvSignInTooOld(h) {
			if ok {
				a.offerRemEnvOpencodeUpdate(now, h)
			}
			if r := a.signIn; r != nil && r.id == id && r.remEnv == remEnv {
				return
			}
			a.apply(now, core.CloseSignIn{})
			return
		}
	}
	if r := a.signIn; r != nil && r.remEnv != remEnv {
		a.dropSignIn(now, r)
	}
	if r := a.signIn; r != nil {
		if r.id == id && r.view.SignOut != signOut && !a.signInRetrying {
			r.view.SignOut = signOut
			a.startSheetLogin(now, r)
			return
		}
		if r.id == id {
			if a.signInRetrying {
				return
			}
			if signInWorking(r.view.State) {
				r.view.FlashAt = now
				a.signInChanged()
				return
			}
			a.startSheetLogin(now, r)
			return
		}
		a.dropSignIn(now, r)
	}
	acc, adding, ok := a.addAccountOf(id)
	if !ok {
		a.apply(now, core.CloseSignIn{})
		return
	}
	acc = ownSignInNamed(acc)
	_, own := core.OwnProviderSignInOf(id)
	r := &sheetRun{id: id, cols: 100, from: from, remEnv: remEnv, view: core.SignInView{Account: acc, Program: acc.Agent.Display(), Mac: acc.Way == core.WayTerminal && remEnv == "", Adding: adding,
		SignOut: signOut, Terminal: own, RemEnv: h.Name}}
	if adding {
		r.draft = acc.ID
	}
	a.signIn = r
	a.startSheetLogin(now, r)
}

func signInWorking(s core.SignInState) bool {
	return s == core.SignInWaiting
}

func (a *App) startSheetLogin(now time.Time, r *sheetRun) {
	a.endSignInRun(r)
	a.signInGen++
	r.gen = a.signInGen
	acc := r.view.Account
	r.view = core.SignInView{Account: acc, Program: r.view.Program, Mac: r.view.Mac, Adding: r.view.Adding, Started: now, State: core.SignInWaiting,
		Concierge: a.conciergeWaitsOn(acc.ID) && r.remEnv == "", Phase: core.PhaseStarting, FlashAt: r.view.FlashAt, SignOut: r.view.SignOut, Terminal: r.view.Terminal,
		RemEnv: r.view.RemEnv}
	r.pastedLines, r.stopping = 0, false
	opts, err := a.signInOptions(r, acc)
	if err != nil {
		a.stopSignIn(now, r, signInNotReady(err))
		return
	}
	if r.remEnv != "" {
		a.makeOpencodeDraft(r, func() { a.runSheetLogin(a.clock(), r, opts) })
		return
	}
	a.runSheetLogin(now, r, opts)
}

func (a *App) runSheetLogin(now time.Time, r *sheetRun, opts term.Options) {
	acc := r.view.Account
	if a.StartTerminal == nil {
		a.stopSignIn(now, r, "terminals are off in this build")
		return
	}
	s, err := a.StartTerminal(opts)
	if err != nil && term.IsMissingProgram(err) {
		a.endSignInRun(r)
		r.view.State = core.SignInNoProgram
		a.countSignIn(r)
		a.apply(now, core.SignInEnded{AccountID: acc.ID})
		a.signInChanged()
		return
	}
	if err != nil {
		a.stopSignIn(now, r, strings.TrimSuffix(conciergeStartWords(acc.Agent, err), "."))
		return
	}
	r.session, r.running = s, true
	if r.view.Terminal && r.remEnv == "" {
		a.providerSignInStarted(r)
	}
	step := "started"
	if r.runs > 0 {
		step = "start again"
	}
	r.runs++
	a.logSignIn(now, r, step, "")
	a.signInChanged()
}

func (a *App) signInOptions(r *sheetRun, acc core.Account) (term.Options, error) {
	opts := term.Options{Cols: r.cols, Rows: 30, OnOutput: a.OnOutput, Dir: dirOrHome(a.Files, "")}
	env := withoutVars(a.Files.Environ(), "ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_BASE_URL",
		"CLAUDE_CODE_OAUTH_REFRESH_TOKEN", "CLAUDE_CODE_OAUTH_SCOPES", "OPENAI_API_KEY", "CODEX_API_KEY", "HTTPS_PROXY", "https_proxy", "NO_PROXY", "no_proxy")
	env = append(env, a.ExtraEnv...)
	if kind, own := core.OwnProviderSignInOf(acc.ID); own && r.remEnv != "" {
		f, _ := core.FactsOf(kind)
		if f.RemEnvLoginArgs == nil {
			return opts, errString(f.Display + " has no sign-in of a remote environment's own")
		}
		r.dir = a.remEnvOpencodeDraft(r.remEnv, r.gen)
		d := agent.OpencodeDraft(r.dir)
		opts.Command, opts.Args, opts.Env, opts.Dir = a.signInProgram(kind), f.RemEnvLoginArgs, d.Over(env), r.dir
		return opts, nil
	}
	if kind, own := core.OwnProviderSignInOf(acc.ID); own {
		f, _ := core.FactsOf(kind)
		args := f.ProviderLoginArgs
		if r.view.SignOut {
			args = f.ProviderLogoutArgs
		}
		opts.Command, opts.Args, opts.Env = a.signInProgram(kind), args, env
		return opts, nil
	}
	if acc.Agent.Name() != string(core.AgentCodex) {
		return opts, errString(acc.Name + " signs in with claude, from Settings › Accounts")
	}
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

func (a *App) signInProgram(kind core.AgentKind) string {
	if a.Accounts.SignInProgram != nil {
		return a.Accounts.SignInProgram(kind)
	}
	if kind == core.AgentCodex {
		return agent.ResolveCodex(a.Files)
	}
	if _, own := core.OwnProviderSignIn(kind); own {
		if f, ok := a.State.FoundAgentOf(string(kind)); ok && f.Installed() {
			return f.Path
		}
		return string(kind)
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

func signInNotReady(err error) string {
	var own errString
	if errors.As(err, &own) {
		return string(own)
	}
	return "bento couldn't prepare the sign-in: " + said.Of(err)
}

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
	if r.stopping {
		if _, ok := r.session.ExitCode(); ok || now.Sub(r.view.Started) > signInStopFor {
			r.stopping, r.running = false, false
			a.startSheetLogin(now, r)
		}
		return
	}
	if r.running {
		if code, ok := r.session.ExitCode(); ok {
			a.signInExited(now, r, code)
		}
	}
	if r.view.State == core.SignInWaiting && r.running && (r.view.Phase == core.PhasePasted || r.view.Phase == core.PhaseBadCode) {
		if line, again := codeRefused(r.session.Text(false), r.pastedLines); again && (r.view.Phase != core.PhaseBadCode || line != r.view.ClaudeLine) {
			r.view.Phase, r.view.ClaudeLine = core.PhaseBadCode, line
			a.logSignIn(now, r, "code refused", line)
			a.signInChanged()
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
			if r.view.Phase == core.PhaseStarting {
				r.view.Phase = core.PhaseOpened
			}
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
		a.countSignIn(r)
		a.apply(now, core.SignInEnded{AccountID: r.view.Account.ID})
		a.signInChanged()
	}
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
	}
	if r.stopping {
		at = a.clock().Add(50 * time.Millisecond)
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
		a.countSignIn(r)
		a.apply(now, core.SignInEnded{AccountID: r.view.Account.ID})
		a.signInChanged()
		return
	}
	text := s.Text(false)
	if _, own := core.OwnProviderSignInOf(r.view.Account.ID); own && r.remEnv != "" {
		a.remEnvOpencodeSignInEnded(r, code)
		return
	}
	if _, own := core.OwnProviderSignInOf(r.view.Account.ID); own {
		a.providerSignInEnded(r, code)
		return
	}
	if r.view.Mac && code == 0 {
		a.macSignInEnded(r)
		return
	}
	if r.view.Account.Agent.Name() == string(core.AgentCodex) && r.dir != "" && codexSignedIn(a.Files, r.dir) {
		a.codexSignInWritten(now, r)
		return
	}
	a.loginEnded(now, r, text)
}

func (a *App) loginEnded(now time.Time, r *sheetRun, text string) {
	a.endSignInRun(r)
	r.view.State, r.view.EndedAt = core.SignInStopped, now
	r.view.Ending, r.view.ClaudeLine = loginEnding(text)
	r.view.Why = firstNonEmpty(r.view.ClaudeLine, "the sign-in ended without signing in")
	a.countSignIn(r)
	a.apply(now, core.SignInEnded{AccountID: r.view.Account.ID})
	a.signInChanged()
}

func loginEnding(text string) (core.SignInEnding, string) {
	lines := strings.Split(strings.TrimRight(text, " \n"), "\n")
	for i := len(lines) - 1; i >= 0 && i >= len(lines)-4; i-- {
		l := strings.TrimSpace(lines[i])
		low := strings.ToLower(l)
		switch {
		case l == "":
			continue
		case strings.Contains(low, "status code 5"), strings.Contains(low, "etimedout"), strings.Contains(low, "enotfound"),
			strings.Contains(low, "econnreset"), strings.Contains(low, "socket hang up"), strings.Contains(low, "network"):
			return core.EndedAnthropic, safeScreenLine(l)
		case strings.Contains(low, "error"), strings.Contains(low, "couldn't log in"), strings.Contains(low, "failed"):
			return core.EndedError, safeScreenLine(l)
		}
	}
	return core.EndedPlain, ""
}

func codeRefused(text string, after int) (string, bool) {
	lines := strings.Split(strings.TrimRight(text, " \n"), "\n")
	if len(lines) == 0 || !strings.Contains(lines[len(lines)-1], "prompted >") {
		return "", false
	}
	for i := len(lines) - 2; i >= 0 && i >= after-1; i-- {
		if l := strings.TrimSpace(lines[i]); strings.Contains(strings.ToLower(l), "error") {
			return safeScreenLine(l), true
		}
	}
	return "", false
}

func (a *App) macSignInEnded(r *sheetRun) {
	gen := r.gen
	home := a.terminalCodexHome()
	a.background(func() {
		hidden, problem := a.codexSignInProblem()
		email := codexEmail(a.Files, filepath.Join(home, "auth.json"))
		a.post(func() {
			if a.signIn != r || r.gen != gen || r.view.State != core.SignInWaiting {
				return
			}
			if problem != nil {
				why := "Codex ended without a sign-in · nothing changed"
				if hidden {
					why = problem.Error()
				}
				a.stopSignIn(a.clock(), r, why)
				return
			}
			a.signedIn(a.clock(), r, email)
		})
	})
}

func (a *App) codexSignInWritten(now time.Time, r *sheetRun) {
	if r.view.Adding {
		draft := r.dir
		acc, err := a.addSignedIn(now, r, func(acc core.Account) error { return a.adoptCodexDraft(draft, acc.ID) })
		if err != nil {
			a.stopSignIn(now, r, signInNotKept(err))
			return
		}
		r.dir = ""
		a.signedIn(now, r, codexEmail(a.Files, filepath.Join(a.Accounts.CodexHomes, string(acc.ID), "auth.json")))
		return
	}
	acc := r.view.Account
	home, err := a.codexHomeOf(acc.ID)
	if err == nil {
		err = a.Files.Rename(filepath.Join(r.dir, "auth.json"), filepath.Join(home, "auth.json"))
	}
	if err != nil {
		a.stopSignIn(now, r, "bento couldn't keep Codex's sign-in. "+sentenceCase(saveWords(err)))
		return
	}
	a.signedIn(now, r, codexEmail(a.Files, filepath.Join(home, "auth.json")))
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

func (a *App) signInWorks(acc core.Account) error {
	if acc.SignsInItself() {
		if a.ClaudeSignIns == nil {
			return nil
		}
		read := a.readSignInNow(acc, core.SignInThisMac, nil, false)
		if read.err != nil || read.trouble != nil || read.reading.SignedIn {
			return nil
		}
		return signInMissing(acc.SignInName() + oswords.Say(" isn't signed in on this Mac"))
	}
	if acc.Agent.Name() == string(core.AgentCodex) && acc.Way == core.WayTerminal {
		hidden, why := a.codexSignInProblem()
		if hidden {
			return signInUnread{why}
		}
		return why
	}
	return nil
}

func (a *App) signedIn(now time.Time, r *sheetRun, email string) {
	acc := r.view.Account
	a.endSignInRun(r)
	a.forgetKey(acc.ID)
	a.keys.mu.Lock()
	delete(a.keys.failed, acc.ID)
	a.keys.mu.Unlock()
	r.view.State, r.view.Email = core.SignInDone, email
	r.view.Agents = a.agentsOn(acc.ID)
	r.view.CloseAt = now.Add(signInDoneFor)
	a.countSignIn(r)
	a.apply(now, core.SignInEnded{AccountID: acc.ID, Signed: true})
	a.ownSignInRead(acc.ID, false)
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

func (a *App) countSignIn(r *sheetRun) {
	result := signInStateWords(r.view.State)
	if r.view.Why != "" {
		result += ": " + r.view.Why
	}
	a.logSignIn(a.clock(), r, "ended", result)
	you := analytics.WithActor(context.Background(), analytics.You)
	failed := func(why func(*reportpb.Usage)) {
		a.Analytics.Error(you, analytics.NewFailure(cmp.Or(r.view.Why, "the sign-in ended without one"), why))
	}
	switch r.view.State {
	case core.SignInDone:
		if f := signedInFrom(r.from); f != nil {
			a.Analytics.CountBy(analytics.You, f)
		}
	case core.SignInWaiting:
		a.Analytics.CountBy(analytics.You, func(u *reportpb.Usage) { u.AgentAccounts.SignIn.Cancelled++ })
	case core.SignInNoProgram:
		failed(func(u *reportpb.Usage) { u.AgentAccounts.SignIn.Failed.AgentNotInstalled++ })
	case core.SignInTimedOut:
		failed(func(u *reportpb.Usage) { u.AgentAccounts.SignIn.Failed.TimedOut++ })
	case core.SignInStopped:
		failed(func(u *reportpb.Usage) { u.AgentAccounts.SignIn.Failed.Other++ })
	default:
		a.Analytics.Bug()
	}
}

func signedInFrom(from core.SignInFrom) func(*reportpb.Usage) {
	switch from {
	case core.SignInFromAccounts:
		return func(u *reportpb.Usage) { u.AgentAccounts.SignIn.SignedInFrom.SettingsAccounts++ }
	case core.SignInFromBalloon:
		return func(u *reportpb.Usage) { u.AgentAccounts.SignIn.SignedInFrom.FailureBalloon++ }
	case core.SignInFromNewSpace:
		return func(u *reportpb.Usage) { u.AgentAccounts.SignIn.SignedInFrom.NewSpaceSheet++ }
	case core.SignInFromConcierge:
		return func(u *reportpb.Usage) { u.AgentAccounts.SignIn.SignedInFrom.ConciergeError++ }
	case core.SignInFromStartScreen:
		return func(u *reportpb.Usage) { u.AgentAccounts.SignIn.SignedInFrom.StartScreen++ }
	case core.SignInFromUnsaid:
		return nil
	}
	return nil
}

func (a *App) stopSignIn(now time.Time, r *sheetRun, why string) {
	a.endSignInRun(r)
	r.view.State, r.view.Why, r.view.Ending, r.view.EndedAt = core.SignInStopped, why, core.EndedBento, now
	a.countSignIn(r)
	a.apply(now, core.SignInEnded{AccountID: r.view.Account.ID})
	a.signInChanged()
}

func (a *App) endSignInRun(r *sheetRun) {
	if r.session != nil && r.running {
		r.running = false
		r.session.Kill()
	}
	if r.dir == "" {
		return
	}
	dir := r.dir
	r.dir = ""
	remove := func() { _ = a.Files.RemoveAll(dir) }
	if r.remEnv != "" {
		a.background(remove)
		return
	}
	remove()
}

func (a *App) closeSignIn() {
	if r := a.signIn; r != nil {
		r.remEnv = ""
		a.endSignInRun(r)
	}
}

func (a *App) dropSignIn(now time.Time, r *sheetRun) {
	waiting := r.view.State == core.SignInWaiting
	if waiting {
		a.countSignIn(r)
	}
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
	if r == nil || r.stopping {
		return
	}
	now := a.clock()
	if r.draft == "" {
		a.signInRetrying = true
		err := a.applyOne(now, core.SignInAgain{AccountID: r.view.Account.ID})
		a.signInRetrying = false
		if err != nil {
			return
		}
	}
	if r.running {
		r.session.Kill()
		r.stopping = true
		r.view.Phase, r.view.Started = core.PhaseStopping, now
		a.logSignIn(now, r, "start again", "stopping the old login")
		a.signInChanged()
		return
	}
	if r.view.State == core.SignInNoProgram {
		r.view.State, r.view.Phase, r.view.Started = core.SignInWaiting, core.PhaseStarting, now
		a.signInChanged()
		gen := a.signInGen
		a.rereadShellEnv(func() {
			a.RefreshInstalledAgents()
			if a.signIn == r && a.signInGen == gen && !r.running {
				a.startSheetLogin(a.clock(), r)
			}
		})
		return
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
	r := a.signIn
	if r == nil || code == "" {
		return
	}
	now := a.clock()
	if !r.running {
		a.logSignIn(now, r, "paste", strconv.Itoa(len(code))+" characters, the login had ended")
		if r.view.State == core.SignInStopped && r.view.Ending != core.EndedPlain {
			return
		}
		if r.view.EndedAt.IsZero() {
			r.view.EndedAt = now
		}
		r.view.State, r.view.Ending = core.SignInStopped, core.EndedPlain
		a.signInChanged()
		return
	}
	r.pastedLines = len(strings.Split(strings.TrimRight(r.session.Text(false), " \n"), "\n"))
	_ = r.session.Write([]byte(code + "\r"))
	r.view.Phase, r.view.ClaudeLine = core.PhasePasted, ""
	a.logSignIn(now, r, "paste", strconv.Itoa(len(code))+" characters")
	a.signInChanged()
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

func (a *App) sweepSignInDirs() {
	for _, root := range []string{a.Accounts.CodexHomes, a.Accounts.SignInDir} {
		if root == "" {
			continue
		}
		entries, _ := a.Files.ReadDir(root)
		for _, e := range entries {
			if e.IsDir() && strings.HasPrefix(e.Name(), signInDirPrefix) {
				_ = a.Files.RemoveAll(filepath.Join(root, e.Name()))
			}
		}
	}
}

type signInUnread struct{ error }

type signInMissing string

func (e signInMissing) Error() string { return string(e) }

func isSignInMissing(err error) bool {
	var m signInMissing
	return errors.As(err, &m)
}

func tildeHome(fsys files.FS, path string) string {
	if home, err := fsys.UserHomeDir(); err == nil && home != "" && strings.HasPrefix(path, home) {
		return "~" + strings.TrimPrefix(path, home)
	}
	return path
}
