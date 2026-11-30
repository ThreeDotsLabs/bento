package app

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/claudestore"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/secrets"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

const (
	signInFor           = 10 * time.Minute
	signInDoneFor       = 3 * time.Second
	signInLookEvery     = 5 * time.Second
	signInStopFor       = 5 * time.Second
	signInKeychainAfter = time.Second
	signInDirPrefix     = "bento-sign-in-"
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
	from           core.SignInFrom
	lookAt         time.Time
	runs           int
	pastedLines    int
	stopping       bool
	alone          core.ID
	readingSince   time.Time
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
	v.Running = r.running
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

func (a *App) openSignIn(now time.Time, id core.ID, typed bool, from core.SignInFrom) {
	if r := a.signIn; r != nil {
		if r.id == id {
			if a.signInRetrying {
				return
			}
			if signInWorking(r.view.State) || typed {
				r.view.FlashAt = now
				a.signInChanged()
				return
			}
			a.startSheetLoginFirst(now, r)
			return
		}
		a.dropSignIn(now, r)
	}
	acc, adding, ok := a.addAccountOf(id)
	if !ok {
		a.apply(now, core.CloseSignIn{})
		return
	}
	r := &sheetRun{id: id, cols: 100, from: from, view: core.SignInView{Account: acc, Program: acc.Agent.Display(), Mac: acc.Way == core.WayTerminal, Adding: adding}}
	if adding {
		r.draft = acc.ID
	}
	a.signIn = r
	if typed {
		a.checkSignInFirst(r)
		return
	}
	a.startSheetLoginFirst(now, r)
}

func signInWorking(s core.SignInState) bool {
	return s == core.SignInWaiting || s == core.SignInChecking || s == core.SignInVerifying
}

func (a *App) startSheetLoginFirst(now time.Time, r *sheetRun) {
	if !r.view.Mac || r.view.Account.Agent.Name() != string(core.AgentClaude) {
		a.startSheetLogin(now, r)
		return
	}
	a.endSignInRun(r)
	a.signInGen++
	r.gen = a.signInGen
	r.view.State, r.view.Phase, r.view.Started = core.SignInWaiting, core.PhaseStarting, now
	gen := r.gen
	a.signInChanged()
	a.background(func() {
		_, err := a.keySources().Terminal(core.AgentClaude)
		a.post(func() {
			if a.signIn != r || r.gen != gen || r.view.State != core.SignInWaiting {
				return
			}
			now := a.clock()
			if t := macSignInTrouble(err); t.Keychain == core.KeychainLocked {
				r.view.State, r.view.Trouble, r.view.Why = core.SignInKeychain, t, firstLine(err.Error())
				a.countSignIn(r)
				a.apply(now, core.SignInEnded{AccountID: r.view.Account.ID})
				a.signInChanged()
				return
			}
			a.startSheetLogin(now, r)
		})
	})
}

func (a *App) checkSignInFirst(r *sheetRun) {
	a.signInGen++
	r.gen = a.signInGen
	r.view.State = core.SignInChecking
	acc, gen := r.view.Account, r.gen
	a.background(func() {
		email, plan, err := a.signInWorksNow(acc)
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
		Concierge: a.conciergeWaitsOn(acc.ID), Phase: core.PhaseStarting, FlashAt: r.view.FlashAt}
	r.pastedLines, r.stopping, r.readingSince = 0, false, time.Time{}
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
		a.countSignIn(r)
		a.apply(now, core.SignInEnded{AccountID: acc.ID})
		a.signInChanged()
		return
	}
	if err != nil {
		a.stopSignIn(now, r, err.Error())
		return
	}
	r.session, r.running = s, true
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
	opts.Command, opts.Args = a.signInProgram(core.AgentClaude), []string{"auth", "login", "--claudeai"}
	if acc.Way == core.WayTerminal {
		opts.Env = env
		return opts, nil
	}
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
	if r.view.State == core.SignInWaiting && !r.readingSince.IsZero() && r.view.Phase != core.PhaseKeychainWait && now.Sub(r.readingSince) >= signInKeychainAfter {
		r.view.Phase = core.PhaseKeychainWait
		a.signInChanged()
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
			a.verifySignIn(now, r, si.AccessToken, signInWho{email: email, plan: planName(si.SubscriptionType)}, core.SignInTrouble{Place: si.Place.String()})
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
		if k := r.readingSince.Add(signInKeychainAfter); !r.readingSince.IsZero() && k.Before(at) {
			at = k
		}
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
	r.readingSince = a.clock()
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
			r.readingSince = time.Time{}
			trouble := macSignInTrouble(err)
			switch {
			case err != nil && trouble.Keychain != core.KeychainRead:
				a.endSignInRun(r)
				r.view.State, r.view.Trouble, r.view.SignedAt = core.SignInKeychain, trouble, now
				r.view.Why = firstLine(err.Error())
				a.countSignIn(r)
				a.apply(now, core.SignInEnded{AccountID: r.view.Account.ID})
				a.signInChanged()
			case err != nil || si.AccessToken.Empty():
				if trouble.Place == "" {
					trouble.Place = claudestore.PlaceOf(err).String()
				}
				a.notReached(now, r, trouble)
			case !si.ExpiresAt.IsZero() && !now.Before(si.ExpiresAt):
				a.notReached(now, r, core.SignInTrouble{Place: si.Place.String(), RanOut: si.ExpiresAt})
			default:
				a.verifySignIn(now, r, si.AccessToken, signInWho{email: email, plan: planName(si.SubscriptionType)}, core.SignInTrouble{Place: si.Place.String()})
			}
		})
	})
}

type signInWho struct{ email, org, plan string }

func (a *App) verifySignIn(now time.Time, r *sheetRun, token secrets.Value, who signInWho, read core.SignInTrouble) {
	r.view.State, r.view.SignedAt = core.SignInVerifying, now
	gen, acc := r.gen, r.view.Account
	a.signInChanged()
	a.background(func() {
		c := a.checkSignIn(context.Background(), acc, token)
		a.post(func() {
			if a.signIn != r || r.gen != gen || r.view.State != core.SignInVerifying {
				return
			}
			now := a.clock()
			if c.said == core.CheckRefused {
				a.notReached(now, r, read)
				return
			}
			r.view.Checked, r.view.Limit, r.view.LimitResets = c.said, c.limit, c.resets
			if c.said == core.CheckCouldnt {
				r.view.Why = c.why
			}
			a.signedIn(now, r, who.email, who.org, who.plan)
		})
	})
}

func (a *App) notReached(now time.Time, r *sheetRun, read core.SignInTrouble) {
	a.endSignInRun(r)
	if r.view.SignedAt.IsZero() {
		r.view.SignedAt = now
	}
	r.view.State, r.view.Trouble = core.SignInNotReached, read
	r.view.Trouble.SignedAt = r.view.SignedAt
	r.view.Agents = a.agentsOn(r.view.Account.ID)
	if r.view.Mac {
		r.view.Email = macClaudeEmail(a.Files)
		r.view.ConfigDir = tildeHome(a.Files, claudestore.ConfigDir(a.Files))
	}
	r.view.Details = notReachedDetails(r.view)
	a.keys.mu.Lock()
	if a.keys.signedAt == nil {
		a.keys.signedAt = map[core.ID]time.Time{}
	}
	a.keys.signedAt[r.view.Account.ID] = r.view.SignedAt
	a.keys.mu.Unlock()
	a.countSignIn(r)
	a.apply(now, core.SignInEnded{AccountID: r.view.Account.ID})
	a.signInChanged()
}

func notReachedDetails(v core.SignInView) string {
	lines := []string{v.Program + " said it signed in at " + v.SignedAt.Format(time.RFC3339) + "."}
	if v.Trouble.Place != "" {
		lines = append(lines, "bento read: "+v.Trouble.Place)
	} else {
		lines = append(lines, "bento read: nothing")
	}
	if !v.Trouble.RanOut.IsZero() {
		lines = append(lines, "That sign-in ran out at "+v.Trouble.RanOut.Format(time.RFC3339)+".")
	} else {
		lines = append(lines, "Anthropic refused that sign-in (401).")
	}
	return strings.Join(lines, "\n")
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
	delete(a.keys.signedAt, acc.ID)
	a.keys.mu.Unlock()
	r.view.State, r.view.Email, r.view.Org, r.view.Plan = core.SignInDone, email, org, plan
	r.view.Agents = a.agentsOn(acc.ID)
	if r.alone != "" {
		r.view.Agents = a.moveAlone(now, r.alone, acc.ID)
	}
	r.view.CloseAt = now.Add(signInDoneFor)
	a.countSignIn(r)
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
	case core.SignInWaiting, core.SignInChecking, core.SignInVerifying:
		a.Analytics.CountBy(analytics.You, func(u *reportpb.Usage) { u.AgentAccounts.SignIn.Cancelled++ })
	case core.SignInNoProgram:
		failed(func(u *reportpb.Usage) { u.AgentAccounts.SignIn.Failed.AgentNotInstalled++ })
	case core.SignInKeychain:
		failed(func(u *reportpb.Usage) { u.AgentAccounts.SignIn.Failed.KeychainDenied++ })
	case core.SignInOther:
		failed(func(u *reportpb.Usage) { u.AgentAccounts.SignIn.Failed.OtherAccountSignedIn++ })
	case core.SignInTimedOut:
		failed(func(u *reportpb.Usage) { u.AgentAccounts.SignIn.Failed.TimedOut++ })
	case core.SignInStopped, core.SignInUnread, core.SignInNotReached:
		failed(func(u *reportpb.Usage) { u.AgentAccounts.SignIn.Failed.Other++ })
	case core.SignInAlready:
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
	case core.SignInFromConciergeLogin:
		return func(u *reportpb.Usage) { u.AgentAccounts.SignIn.SignedInFrom.LoginInConcierge++ }
	case core.SignInFromAgentLogin:
		return func(u *reportpb.Usage) { u.AgentAccounts.SignIn.SignedInFrom.LoginInAgentTab++ }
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
	waiting := r.view.State == core.SignInWaiting || r.view.State == core.SignInChecking || r.view.State == core.SignInVerifying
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
	if r.view.State == core.SignInNotReached || r.view.State == core.SignInKeychain && !r.view.SignedAt.IsZero() {
		a.recheckSignIn(now, r)
		return
	}
	if r.running && r.view.Account.Agent.Name() == string(core.AgentCodex) {
		r.session.Kill()
		r.stopping = true
		r.view.Phase, r.view.Started = core.PhaseStopping, now
		a.logSignIn(now, r, "start again", "stopping the old login")
		a.signInChanged()
		return
	}
	a.startSheetLoginFirst(now, r)
}

func (a *App) recheckSignIn(now time.Time, r *sheetRun) {
	a.signInGen++
	r.gen = a.signInGen
	r.view.State = core.SignInWaiting
	a.signInChanged()
	a.macSignInEnded(r)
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

type signInMissing string

func (e signInMissing) Error() string { return string(e) }

func isSignInMissing(err error) bool {
	var m signInMissing
	return errors.As(err, &m)
}

const signInFirstFor = 3 * time.Second

func (a *App) signInWorksNow(acc core.Account) (email, plan string, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), signInFirstFor)
	defer cancel()
	if !acc.BrowserSignIn() || acc.Agent.Name() != string(core.AgentClaude) {
		return a.signInWorks(ctx, acc)
	}
	var token secrets.Value
	if acc.Way == core.WayTerminal {
		si, err := a.keySources().Terminal(core.AgentClaude)
		if err != nil {
			return "", "", err
		}
		token, email, plan = si.AccessToken, macClaudeEmail(a.Files), planName(si.SubscriptionType)
	} else {
		held, ok := a.heldSignInOf(acc.ID)
		if !ok {
			return "", "", signInMissing("bento holds no sign-in for it")
		}
		token, email = secrets.NewValue(held.AccessToken), held.Email
	}
	if token.Empty() {
		return "", "", signInMissing("it isn't signed in")
	}
	switch c := a.checkSignIn(ctx, acc, token); c.said {
	case core.CheckWorks, core.CheckAtLimit:
		return email, plan, nil
	default:
		return "", "", errors.New(c.why)
	}
}

const signInLookFor = 30 * time.Second

func (a *App) signInWorksFor(acc core.Account) (email, plan string, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), signInLookFor)
	defer cancel()
	return a.signInWorks(ctx, acc)
}

func (a *App) SignInAlone() {
	r := a.signIn
	if r == nil || r.view.State != core.SignInNotReached {
		return
	}
	from := r.view.Account.ID
	name := firstNonEmpty(r.view.Email, "Claude for bento")
	for i := 2; ; i++ {
		if _, taken := a.State.AccountNamed("", core.AgentClaude, name); !taken {
			break
		}
		name = firstNonEmpty(r.view.Email, "Claude for bento") + " " + strconv.Itoa(i)
	}
	acc := core.Account{Name: name, Agent: core.AgentClaude, Kind: core.AccountPlan, Way: core.WayBrowser}
	if err := a.AddAccountSignIn(a.clock(), acc, r.view.Email); err != nil {
		a.apply(a.clock(), core.AddNotice{Notice: core.Notice{Title: "bento couldn't start a sign-in of its own", Body: err.Error(), Info: true}})
		return
	}
	if n := a.signIn; n != nil && n != r {
		n.alone = from
		n.view.Alone = true
		a.signInChanged()
	}
}

func (a *App) moveAlone(now time.Time, from, to core.ID) []string {
	var panes []core.ID
	var names []string
	for _, ag := range a.State.Agents {
		if _, _, p, ok := a.State.Pane(ag.PaneID); ok && p.AccountRan == from {
			panes = append(panes, ag.PaneID)
			names = append(names, agentInWorktree(a.State, ag.PaneID, ag.Name))
		}
	}
	if len(panes) > 0 {
		a.apply(now, core.RestartOnAccount{PaneIDs: panes, AccountID: to, From: core.ChoiceFromOther})
	}
	if def, ok := a.State.DefaultAccount(core.AgentClaude); ok && def.ID == from {
		a.apply(now, core.SetDefaultAccount{Agent: core.AgentClaude, ID: to, From: core.ChoiceFromOther})
	}
	return names
}

func tildeHome(fsys files.FS, path string) string {
	if home, err := fsys.UserHomeDir(); err == nil && home != "" && strings.HasPrefix(path, home) {
		return "~" + strings.TrimPrefix(path, home)
	}
	return path
}
