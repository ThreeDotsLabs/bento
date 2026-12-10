package app

import (
	"context"
	"path/filepath"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

type sandboxSignIns struct {
	runners map[core.ID]SandboxClaude
	last    map[core.SandboxType]SandboxClaude
	picked  SandboxClaude
	looking bool
	read    bool
}

const sandboxSignInProbe = 5 * time.Second

func (a *App) noteSandboxClaude(paneID core.ID, r SandboxClaude) {
	if seam := a.Accounts.SandboxClaude; seam != nil {
		r = seam(r.Type())
		if r == nil {
			return
		}
	}
	sb := &a.signIns.sandboxes
	if sb.runners == nil {
		sb.runners = map[core.ID]SandboxClaude{}
	}
	if sb.last == nil {
		sb.last = map[core.SandboxType]SandboxClaude{}
	}
	sb.runners[paneID] = r
	if r.Type() != core.SandboxMac {
		sb.last[r.Type()] = r
	}
}

func (a *App) forgetSandboxClaude(paneID core.ID) {
	delete(a.signIns.sandboxes.runners, paneID)
}

func (a *App) sandboxClaudeFor(panes ...core.ID) SandboxClaude {
	for _, p := range panes {
		if r := a.signIns.sandboxes.runners[p]; r != nil {
			return r
		}
	}
	if seam := a.Accounts.SandboxClaude; seam != nil {
		for _, t := range []core.SandboxType{core.SandboxDocker, core.SandboxVM, core.SandboxMac} {
			if r := seam(t); r != nil {
				return r
			}
		}
		return nil
	}
	return a.signIns.sandboxes.picked
}

func (a *App) LookForSandboxSignIn() {
	sb := &a.signIns.sandboxes
	if seam := a.Accounts.SandboxClaude; seam != nil {
		var each []core.SandboxSignInWhere
		for _, t := range []core.SandboxType{core.SandboxDocker, core.SandboxVM, core.SandboxMac} {
			if seam(t) != nil {
				each = append(each, core.SandboxSignInWhere{Type: t})
			}
		}
		a.apply(a.now(), core.ReportSandboxSignIn{Where: core.PickSandboxSignIn(each)})
		return
	}
	if sb.looking {
		return
	}
	sb.looking = true
	last := map[core.SandboxType]SandboxClaude{}
	for t, r := range sb.last {
		last[t] = r
	}
	a.background(func() {
		runners := map[core.SandboxType]SandboxClaude{}
		var each []core.SandboxSignInWhere
		for _, t := range []core.SandboxType{core.SandboxDocker, core.SandboxVM} {
			r, off := a.containerCanSignIn(t, last[t])
			each = append(each, core.SandboxSignInWhere{Type: t, Off: off})
			runners[t] = r
		}
		mac, off := a.macCanSignIn()
		each = append(each, core.SandboxSignInWhere{Type: core.SandboxMac, Off: off})
		runners[core.SandboxMac] = mac
		where := core.PickSandboxSignIn(each)
		a.post(func() {
			sb.looking = false
			sb.picked = runners[where.Type]
			if where.Off != "" {
				sb.picked = nil
			}
			a.apply(a.now(), core.ReportSandboxSignIn{Where: where})
		})
	})
}

func (a *App) containerCanSignIn(t core.SandboxType, r SandboxClaude) (SandboxClaude, string) {
	c, ok := r.(containerClaude)
	if !ok {
		if t == core.SandboxVM {
			return nil, "Start an agent in a VM sandbox once to sign in for sandboxes on this Mac from there"
		}
		return nil, "Start an agent in a Docker sandbox once to sign in for sandboxes on this Mac"
	}
	ctx, cancel := context.WithTimeout(context.Background(), sandboxSignInProbe)
	defer cancel()
	if has, err := c.eng.ImageExists(ctx, c.image); err != nil || !has {
		if t == core.SandboxVM {
			return nil, "Start the space's VM to sign in for sandboxes on this Mac"
		}
		return nil, core.NoSandboxToSignIn
	}
	return c, ""
}

func (a *App) macCanSignIn() (SandboxClaude, string) {
	if _, err := a.Files.Stat(SandboxExec); err != nil {
		return nil, "The Mac sandbox runs on macOS only"
	}
	home, _ := a.Files.UserHomeDir()
	return a.macSignInRunner(home), ""
}

func (a *App) macSignInRunner(home string) seatbeltClaude {
	return seatbeltClaude{programs: a.programs(), fsys: a.Files, home: home,
		profiles: filepath.Join(a.sandboxCache(), "mac", "sign-in")}
}

func (a *App) containerSignIn(typ core.SandboxType, eng sandbox.Engine, image, user, claudeDir, owner string) containerClaude {
	return containerClaude{typ: typ, eng: eng, image: image, user: user, claudeDir: claudeDir, owner: owner, attach: a.signInBridge}
}

func (a *App) signInBridge(endpoint, id string) term.Options {
	t := SandboxTerminal{Endpoint: endpoint, Container: id}
	if a.Sandbox.Terminal != nil {
		return a.Sandbox.Terminal(t)
	}
	return term.Options{Command: a.SelfBinary, Args: bridgeArgs(t, ""), Dir: a.Files.TempDir()}
}

func agentPlaceStatus() []string {
	return []string{"sh", "-c", "CLAUDE_SECURESTORAGE_CONFIG_DIR=" + signInSessionsIn + " PATH=" + sandbox.ClaudeDir + ":$PATH exec claude auth status --json"}
}

func (a *App) agentPlaceReader(pane core.ID, place core.SignInPlace) (func() (core.SignInReading, error), bool) {
	if pane == "" || place != core.SignInSandboxes {
		return nil, false
	}
	c, ok := a.sbx.containers[pane]
	if !ok || c.engine == nil || c.id == "" {
		return nil, false
	}
	return func() (core.SignInReading, error) {
		ctx, cancel := context.WithTimeout(context.Background(), signInReadFor)
		defer cancel()
		code, out, err := c.engine.Exec(ctx, c.id, "", agentPlaceStatus())
		if err != nil {
			return core.SignInReading{}, err
		}
		return statusAnswer(code, out)
	}, true
}

func (a *App) readSandboxSignIns() {
	sb := &a.signIns.sandboxes
	if sb.read || a.ClaudeSignIns == nil || a.sandboxClaudeFor() == nil {
		return
	}
	sb.read = true
	for _, acc := range a.State.Settings.Accounts {
		if acc.SignsInItself() {
			a.readSignIn(acc, core.SignInSandboxes, nil)
		}
	}
}
