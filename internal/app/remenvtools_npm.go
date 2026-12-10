package app

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/tools"
)

func remEnvInstallScriptAsk(name string, e tools.Entry, remEnv string) string {
	text := tools.InstallScriptAsk(name, e)
	if text == "" {
		return ""
	}
	return text + ", on " + remEnv
}

type remEnvScripts struct {
	names, allowed []string
	ask            []core.GrantItem
	said           []string
}

func remEnvNpmScripts(remEnv string, sp core.Space, settings core.SandboxSettings, lock tools.Lock, names []string, canAsk bool) remEnvScripts {
	out := remEnvScripts{names: slices.Clone(names)}
	withGo := slices.ContainsFunc(names, func(n string) bool { return tools.IsGo(n) && lock[n].Own == nil })
	drop := func(n string) { out.names = slices.DeleteFunc(out.names, func(m string) bool { return m == n }) }
	for _, n := range names {
		e := lock[n]
		text := remEnvInstallScriptAsk(n, e, remEnv)
		if text == "" {
			continue
		}
		switch {
		case settings.Granted(core.GrantCommand, sp.ID, sp.Repo(), text), slices.Contains(settings.Once, strings.TrimSpace(text)):
			out.allowed = append(out.allowed, n)
		case settings.Refusal(sp.Repo(), core.ScriptSandbox, text).Never, slices.Contains(settings.Skip, strings.TrimSpace(text)):
			drop(n)
			out.said = append(out.said, core.RemEnvScriptLeftOut(n, remEnv))
		case !canAsk:
			drop(n)
			out.said = append(out.said, core.RemEnvScriptUnasked(n, sp.Name, remEnv))
		default:
			out.ask = append(out.ask, core.RemEnvInstallScriptItem(remEnv, n, e.Graph.Script, text, withGo))
		}
	}
	return out
}

type remEnvScriptAsk struct{ items []core.GrantItem }

func (remEnvScriptAsk) Error() string {
	return "a tool's install script waits for your answer before it runs in the remote environment"
}

func (a *App) askRemEnvScripts(paneID core.ID, err error, stepped bool) {
	var ask remEnvScriptAsk
	if errors.As(err, &ask) {
		a.post(func() { a.remEnvScriptsAsked(a.now(), paneID, ask.items) })
		return
	}
	if stepped {
		return
	}
	var ts remEnvToolsStop
	install := errors.As(err, &ts)
	a.post(func() { a.remEnvToolsStopped(a.now(), paneID, didntStartWords(err), install) })
}

func (a *App) remEnvToolsStopped(now time.Time, paneID core.ID, why string, install bool) {
	if _, _, _, ok := a.State.Pane(paneID); !ok {
		return
	}
	a.apply(now, core.SetPaneStart{PaneID: paneID, Error: why, Tools: install})
}

func (a *App) remEnvScriptsAsked(now time.Time, paneID core.ID, items []core.GrantItem) {
	if _, _, _, ok := a.State.Pane(paneID); !ok {
		return
	}
	if _, ok := a.sessions.lookup(paneID); ok {
		a.closeSession(paneID)
	}
	a.closeRemEnvPaneTerm(paneID)
	a.apply(now, core.SetPaneSandbox{PaneID: paneID, Sandbox: core.PaneSandbox{Phase: core.PhaseNeedsGrant, Pending: items, Began: a.readAt(paneID, now)}})
	a.giveBackTask(paneID, "answer whether a tool's install script runs in its remote environment")
}
