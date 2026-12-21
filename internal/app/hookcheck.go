package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

const hookCheckWait = 15 * time.Second

type hookCheckRun struct {
	eng       sandbox.Engine
	container string
	argv      []string
	env       []string
	server    agent.SessionController
}

func (a *App) hookCheckFor(pane core.ID) (hookCheckRun, error) {
	sp, wt, p, ok := a.State.Pane(pane)
	if !ok {
		return hookCheckRun{}, errors.New("its tab is gone")
	}
	if s := a.sessions.get(pane); s != nil && s.codex != nil {
		return hookCheckRun{server: s.codex}, nil
	}
	if why := a.State.WorktreePlace(wt).HookCheckWhy(); why != "" {
		return hookCheckRun{}, errors.New(why)
	}
	if c, ok := a.sbx.containers[pane]; ok {
		return hookCheckRun{eng: c.engine, container: c.id}, nil
	}
	if a.hooks == nil {
		return hookCheckRun{}, errors.New("bento isn't listening for hooks")
	}
	tok, ok := a.hooks.TokensOf(pane)
	if !ok {
		return hookCheckRun{}, errors.New("this tab has no hooks address: start its agent again")
	}
	base := a.hooks.Base()
	if p.HelperTerm != "" {
		if hb := a.helperBase(); hb != "" {
			base = hb
		}
	}
	env := []string{"BENTO_HOOK_URL=" + tok.HookURL(base)}
	if p.Sandbox.Type == core.SandboxMac {
		profile := filepath.Join(a.macDirs(sp.ID).profiles, strings.ToLower(string(pane))+".sb")
		return hookCheckRun{argv: []string{SandboxExec, "-f", profile, "/bin/sh", "-c", agent.MacHooks.Check()}, env: env}, nil
	}
	return hookCheckRun{argv: []string{"/bin/sh", "-c", a.hookTransport().Check()}, env: env}, nil
}

func (r hookCheckRun) run(ctx context.Context, programs Programs) error {
	ctx, cancel := context.WithTimeout(ctx, hookCheckWait)
	defer cancel()
	if r.server != nil {
		if _, err := r.server.BackgroundCommands(ctx); err != nil {
			return fmt.Errorf("its server didn't answer bento: %w", err)
		}
		return nil
	}
	if r.eng != nil {
		code, out, err := r.eng.Exec(ctx, r.container, "", []string{sandbox.Helper, agent.HelperCheck})
		if err != nil {
			return err
		}
		if code != 0 {
			return errors.New(hookCheckSaid(out, "bento-agent in the sandbox couldn't post it"))
		}
		return nil
	}
	cmd := programs.Command(ctx, r.argv[0], r.argv[1:]...)
	cmd.Env = append(cmd.Env, r.env...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return errors.New(hookCheckSaid(string(out), err.Error()))
	}
	return nil
}

func hookCheckSaid(out, or string) string {
	out = strings.TrimSpace(out)
	if i := strings.LastIndexByte(out, '\n'); i >= 0 {
		out = strings.TrimSpace(out[i+1:])
	}
	if out == "" {
		return or
	}
	return firstRunes(out, 200)
}

func (a *App) handleHookCheck(e core.Event) {
	ev, ok := e.(core.HookCheckRequested)
	if !ok {
		return
	}
	run, err := a.hookCheckFor(ev.PaneID)
	if err != nil {
		a.apply(a.now(), core.HookChecked{AgentID: ev.AgentID, Started: ev.Started, Err: err.Error()})
		return
	}
	a.background(func() {
		err := run.run(a.closing, a.programs())
		a.post(func() {
			a.apply(a.now(), core.HookChecked{AgentID: ev.AgentID, Started: ev.Started, Err: errText(err)})
		})
	})
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

type hookCheckOut struct {
	Agent string `json:"agent"`
	Reach bool   `json:"hooks_reach_bento"`
	Why   string `json:"why,omitempty"`
}

func (a *App) checkHooksTool(ctx context.Context, caller concierge.Caller, name string) (any, error) {
	var ag core.Agent
	var run hookCheckRun
	var refused, none error
	if err := a.onLoop(ctx, func() {
		if refused = a.notAnAgentTab(caller); refused != nil {
			return
		}
		sc := a.scopeOf(caller.ID)
		if ag, refused = a.findSeenAgent(sc, name); refused != nil {
			return
		}
		if !sc.allows(ag.SpaceID) {
			refused = errors.New("check_hooks checks your own space's agents only")
			return
		}
		run, none = a.hookCheckFor(ag.PaneID)
	}); err != nil {
		return nil, err
	}
	if refused != nil {
		return nil, refused
	}
	err := none
	if err == nil {
		err = run.run(ctx, a.programs())
	}
	_ = a.onLoop(ctx, func() {
		a.apply(a.now(), core.HookChecked{AgentID: ag.ID, Started: ag.StartedAt, Err: errText(err)})
	})
	return hookCheckOut{Agent: ag.Name, Reach: err == nil, Why: errText(err)}, nil
}
