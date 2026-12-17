package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/claudesignin"
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/claudebin"
)

type ClaudeSignIns interface {
	ReadSignIn(ctx context.Context, configDir, sessionsDir string) (core.SignInReading, error)
}

const signInReadFor = 60 * time.Second

type signInReason struct {
	cause  core.SignInCause
	pane   core.ID
	runner SandboxClaude
}

var errNoSandboxRead = errors.New("no sandbox of this Mac can read it now")

func (a *App) readSignIn(acc core.Account, place core.SignInPlace, done func(error)) {
	a.readSignInAs(acc, place, signInReason{}, done)
}

func (a *App) readSignInAs(acc core.Account, place core.SignInPlace, why signInReason, done func(error)) {
	finish := func(err error) {
		if done != nil {
			done(err)
		}
	}
	if !acc.SignsInItself() {
		finish(fmt.Errorf("%s isn't a Claude plan: it signs in with no claude of its own", acc.Name))
		return
	}
	if a.ClaudeSignIns == nil {
		finish(errors.New("this world reads no Claude sign-in"))
		return
	}
	inAgent, agentPlace := a.agentPlaceReader(why.pane, place)
	if place == core.SignInSandboxes && why.runner == nil {
		why.runner = a.sandboxClaudeFor(why.pane)
		if why.runner == nil && !agentPlace {
			finish(fmt.Errorf("reading %s's sign-in for sandboxes: %w", acc.Name, errNoSandboxRead))
			return
		}
	}
	last, read := a.State.SignInAt(acc.ID, place)
	if id, remote := place.RemEnv(); remote {
		h, found := a.State.RemEnv(id)
		if why := a.State.SignInPlaceOff(place); why != "" || !found {
			finish(fmt.Errorf("reading %s's sign-in: %s", acc.Name, firstWords(why, "that remote environment is no longer in bento")))
			return
		}
		a.background(func() {
			ctx, cancel := context.WithTimeout(context.Background(), signInReadFor)
			defer cancel()
			r, err := a.readRemEnvPlan(ctx, h, acc)
			got := signInRead{reading: r}
			if err != nil {
				got = a.readTrouble(signInRead{err: fmt.Errorf("reading %s's sign-in on %s: %w", acc.Name, h.Name, err)}, err)
			}
			a.post(func() { a.keepSignInRead(acc, place, why, got, finish) })
		})
		return
	}
	a.background(func() {
		var got signInRead
		if agentPlace {
			if r, err := inAgent(); err == nil {
				got.reading = r
				a.keepSessionsInStep(acc, r)
			} else {
				agentPlace = false
			}
		}
		if !agentPlace {
			got = a.readSignInNow(acc, place, why.runner, last.SignedIn && read)
		}
		a.post(func() { a.keepSignInRead(acc, place, why, got, finish) })
	})
}

func (a *App) keepSignInRead(acc core.Account, place core.SignInPlace, why signInReason, got signInRead, finish func(error)) {
	if got.trouble != nil && got.err != nil {
		a.apply(a.now(), core.ReportSignInTrouble{AccountID: acc.ID, Place: place, Trouble: *got.trouble})
	}
	if got.err == nil {
		got.reading.At = a.now()
		a.apply(a.now(), core.ReportSignIn{AccountID: acc.ID, Place: place, Reading: got.reading, Cause: why.cause, Pane: why.pane})
		a.pokeSetupSignedIn(acc.ID, place)
		if got.trouble != nil {
			a.apply(a.now(), core.ReportSignInTrouble{AccountID: acc.ID, Place: place, Trouble: *got.trouble})
		}
	}
	finish(got.err)
}

type signInRead struct {
	reading core.SignInReading
	trouble *core.SignInReadTrouble
	err     error
}

func (a *App) readSignInNow(acc core.Account, place core.SignInPlace, runner SandboxClaude, wasIn bool) signInRead {
	ctx, cancel := context.WithTimeout(context.Background(), signInReadFor)
	defer cancel()
	failed := func(err error) signInRead {
		return signInRead{err: fmt.Errorf("reading %s's sign-in: %w", acc.Name, err)}
	}
	if place == core.SignInSandboxes {
		if a.Accounts.ClaudeSessions == "" {
			return failed(errors.New("Claude accounts' session folders are off in this world"))
		}
		dir := filepath.Join(a.Accounts.ClaudeSessions, string(acc.SignInFolder(place)))
		var gone *core.SignInReadTrouble
		if _, err := a.Files.Stat(dir); errors.Is(err, fs.ErrNotExist) && wasIn {
			gone = &core.SignInReadTrouble{Kind: core.SignInFolderGone, Path: dir}
		}
		made, err := a.claudeSessionsOf(acc.SignInFolder(place))
		if err != nil {
			return signInRead{trouble: &core.SignInReadTrouble{Kind: core.SignInFolderUnreadable, Path: dir, Line: err.Error()}}
		}
		if gone != nil {
			return signInRead{trouble: gone}
		}
		if runner == nil {
			return failed(errNoSandboxRead)
		}
		r, err := runner.ReadSignIn(ctx, made)
		if err != nil {
			return a.readTrouble(failed(err), err)
		}
		return signInRead{reading: r}
	}
	config, sessions, err := a.signInFolders(acc, place)
	if err != nil {
		return failed(err)
	}
	r, err := a.ClaudeSignIns.ReadSignIn(ctx, config, sessions)
	if err != nil {
		return a.readTrouble(failed(err), err)
	}
	return signInRead{reading: r}
}

func (a *App) readTrouble(r signInRead, err error) signInRead {
	low := strings.ToLower(err.Error())
	switch {
	case errors.Is(err, claudesignin.ErrUnreadable):
		r.trouble = &core.SignInReadTrouble{Kind: core.SignInUnreadable, Version: a.claudeVersion(), Line: err.Error()}
	case strings.Contains(low, "keychain") && strings.Contains(low, "locked"):
		r.trouble = &core.SignInReadTrouble{Kind: core.SignInKeychainLocked, Line: err.Error()}
	}
	return r
}

func (a *App) claudeVersion() string {
	if v := a.Sandbox.ClaudeVersion; v != "" {
		return v
	}
	if a.Accounts.SignInProgram != nil {
		return ""
	}
	return claudebin.ParseVersion(agent.CheckClaude(a.Files, "claude").Version)
}

func (a *App) signInFolders(acc core.Account, place core.SignInPlace) (config, sessions string, err error) {
	if _, remote := place.RemEnv(); remote {
		return "", "", errors.New("a remote environment's sign-in is read by bento's server there, never by this Mac's claude")
	}
	switch place {
	case core.SignInThisMac:
		if acc.ID == core.TerminalAccountID(core.AgentClaude) {
			return "", "", nil
		}
		home, err := a.claudeHomeOf(acc.SignInFolder(place))
		return home, "", err
	case core.SignInSandboxes:
		return "", "", errors.New("the sandboxes' sign-in is read in a sandbox, never by this Mac's claude")
	}
	return "", "", fmt.Errorf("no place %q", place)
}

func (a *App) keepSessionsInStep(acc core.Account, r core.SignInReading) {
	if a.Accounts.ClaudeSessions == "" || !r.SignedIn {
		return
	}
	dir, err := a.claudeSessionsOf(acc.SignInFolder(core.SignInSandboxes))
	if err != nil {
		return
	}
	m, err := openMacFolder(a.Files, a.Accounts.ClaudeSessions)
	if err != nil {
		return
	}
	defer m.Close()
	path := filepath.Join(dir, ".claude.json")
	old, err := m.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return
	}
	b, err := withSignIn(old, r)
	if err != nil {
		return
	}
	_ = m.WriteFile(path, b)
}
