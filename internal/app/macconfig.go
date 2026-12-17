package app

import (
	"path/filepath"

	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/sandbox/inspect"
)

type macConfigRead struct {
	cfg                   sandbox.MacConfig
	known, reading, again bool
}

func (a *App) MacConfig() (sandbox.MacConfig, bool) {
	if !a.macCfg.known && !a.macCfg.reading {
		a.RefreshMacConfig()
	}
	return a.macCfg.cfg, a.macCfg.known
}

func (a *App) RefreshMacConfig() {
	if a.macCfg.reading {
		a.macCfg.again = true
		return
	}
	a.macCfg.reading = true
	claudeHome, _ := a.macClaudeHome()
	codexHome := a.terminalCodexHome()
	macHome, _ := a.Files.UserHomeDir()
	shared, states, macBox := a.sharedDir(), filepath.Join(a.sandboxCache(), "codex-state"), filepath.Join(a.sandboxCache(), "mac")
	a.background(func() {
		cfg := inspect.ReadMacConfig(a.Files, claudeHome, codexHome, macHome)
		cfg.SkillLinks = macSkillLinks(a.Files, claudeHome, codexHome, macHome)
		if shared != "" {
			cfg.SharedFolder = inspect.Tilde(macHome, shared)
			cfg.Copy = a.copyLine()
		}
		cfg.CodexStates = inspect.Tilde(macHome, states)
		cfg.MacSandbox = inspect.Tilde(macHome, macBox)
		a.post(func() {
			a.macCfg.cfg, a.macCfg.known, a.macCfg.reading = cfg, true, false
			if a.macCfg.again {
				a.macCfg.again = false
				a.RefreshMacConfig()
			}
		})
	})
}

func (a *App) copyLine() sandbox.CopyLine {
	var c sandbox.CopyLine
	if _, err := a.Files.Lstat(filepath.Join(a.Sandbox.SharedConfig, sharedName+".ready")); err != nil {
		return c
	}
	c.Filled = true
	if l, ok := a.sharedStatusLine(); ok {
		c.Recorded, c.Command, c.Scripts = true, l.Command, l.Scripts
	}
	return c
}
