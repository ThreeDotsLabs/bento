package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/adapters/httpsroute"
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

const limitsAskFor = 60 * time.Second

var limitsAskArgs = []string{"-p", "quota", "--model", "haiku", "--tools", "", "--system-prompt", "Reply ok.",
	"--no-session-persistence", "--strict-mcp-config", "--disable-slash-commands"}

func (a *App) askPlanLimits(now time.Time, ev core.PlanLimitsAsked) {
	failed := func(why string) { a.apply(now, core.PlanLimitsAnswered{Account: ev.Account, Failed: why}) }
	acc, ok := a.State.Account(ev.Account)
	switch {
	case !ok:
		failed("the account is gone")
		return
	case ev.Place != core.SignInThisMac:
		failed("only This Mac is asked")
		return
	case a.hooks == nil:
		failed("bento's HTTPS proxy is off in this build")
		return
	}
	binding := a.limitsAskBinding()
	a.bindKey(binding, keyBinding{account: acc, proxy: true, passive: true, ask: true, net: httpsroute.Anywhere})
	hook := a.hooks.Issue(binding, false).HookURL(a.hooks.Base())
	claude := a.testProgram(acc.Agent)
	key := a.ownSignInKey(acc)
	run := a.Background
	if run == nil {
		run = func(f func()) { go f() }
	}
	run(func() {
		defer func() {
			a.unbindKey(binding)
			a.hooks.Unregister(binding)
		}()
		why := ""
		if err := a.runLimitsAsk(acc, claude, agent.Launch{Key: key, HookURL: hook}.MacKey()); err != nil {
			why = said.Of(err)
		}
		a.post(func() { a.apply(a.now(), core.PlanLimitsAnswered{Account: acc.ID, Failed: why}) })
	})
}

func (a *App) runLimitsAsk(acc core.Account, claude string, k agent.AccountKey) error {
	ctx, cancel := context.WithTimeout(context.Background(), limitsAskFor)
	defer cancel()
	config, sessions, err := a.signInFolders(acc, core.SignInThisMac)
	if err != nil {
		return err
	}
	cmd := a.programs().Command(ctx, claude, limitsAskArgs...)
	cmd.Env = limitsAskEnv(a.Files.Environ(), k, config, sessions)
	cmd.Stdin = nil
	cmd.WaitDelay = 2 * time.Second
	var errOut strings.Builder
	cmd.Stderr = &errOut
	if err := cmd.Run(); err != nil {
		if line := strings.TrimSpace(errOut.String()); line != "" {
			return fmt.Errorf("%w: %s", err, line)
		}
		return err
	}
	return nil
}

func limitsAskEnv(env []string, k agent.AccountKey, config, sessions string) []string {
	drop := append([]string{"CLAUDE_CONFIG_DIR", "CLAUDE_SECURESTORAGE_CONFIG_DIR"}, k.Clear...)
	for _, kv := range k.Env {
		name, _, _ := strings.Cut(kv, "=")
		drop = append(drop, name)
	}
	out := withoutVars(env, drop...)
	if config != "" {
		out = append(out, "CLAUDE_CONFIG_DIR="+config)
	}
	if sessions != "" {
		out = append(out, "CLAUDE_SECURESTORAGE_CONFIG_DIR="+sessions)
	}
	return append(out, k.Env...)
}

func (a *App) limitsAskBinding() core.ID {
	a.accts.mu.Lock()
	defer a.accts.mu.Unlock()
	a.accts.testRuns++
	return core.ID(fmt.Sprintf("limits-ask-%d", a.accts.testRuns))
}
