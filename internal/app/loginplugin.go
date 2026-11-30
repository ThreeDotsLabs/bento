package app

import (
	"log/slog"
	"path/filepath"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
)

func (a *App) writePlugin() {
	dir := a.PluginDir
	if dir == "" {
		return
	}
	crash.Go("writing bento's Claude Code plugin", func() {
		if err := writePluginFiles(a.Files, dir); err != nil {
			slog.Warn("bento's Claude Code plugin wasn't written: /login in claude won't open bento's sign-in", "dir", dir, "err", err)
			return
		}
		a.pluginReady.Store(true)
	})
}

func writePluginFiles(fsys files.FS, dir string) error {
	for name, text := range agent.PluginFiles() {
		path := filepath.Join(dir, name)
		if err := fsys.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := fsys.WriteFile(path, []byte(text), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) pluginDir() string {
	if a.pluginReady.Load() {
		return a.PluginDir
	}
	return ""
}

func (a *App) loginTyped(paneID core.ID) {
	a.post(func() { a.openLoginFor(a.now(), paneID) })
}

func (a *App) openLoginFor(now time.Time, paneID core.ID) {
	acc, ok := a.paneAccount(paneID)
	if !ok {
		return
	}
	if !acc.BrowserSignIn() {
		a.apply(now, core.AddNotice{Notice: core.Notice{Title: acc.Name + " has no sign-in to renew", Info: true,
			Body:    "Its key comes from Settings › Accounts › " + acc.Name + ": /login changes nothing there.",
			Actions: []core.NoticeAction{{Label: "Open Accounts…", Cmd: core.OpenAccountsSettings{}}}}})
		return
	}
	from := core.SignInFromAgentLogin
	if paneID == core.CallerConcierge {
		from = core.SignInFromConciergeLogin
	}
	a.apply(now, core.SignInAgain{AccountID: acc.ID, Typed: true, From: from})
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

func pluginBootFiles() []sandbox.BootFile {
	var out []sandbox.BootFile
	for name, text := range agent.PluginFiles() {
		out = append(out, sandbox.BootFile{Path: filepath.Join(agent.SandboxPluginDir, name), Mode: 0o644, Content: text})
	}
	return out
}

func (a *App) macSandboxPlugin(spaceID core.ID) string {
	return filepath.Join(a.macDirs(spaceID).root, "claude-plugin")
}
