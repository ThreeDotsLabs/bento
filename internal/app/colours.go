package app

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/files"
	"github.com/ThreeDotsLabs/bento/internal/term"
)

const ClaudeThemeNoticeKind = "claude-theme"

type terminalLook struct {
	light   bool
	checked bool
}

func (a *App) SetTerminalColours(c term.Colours) {
	a.look.light = !c.Dark
	for _, s := range a.sessions.each() {
		if t := s.terminal(); t != nil && !s.exited {
			t.SetColours(c)
		}
	}
	if s := a.conc.session; s != nil && !s.exited {
		if t := s.terminal(); t != nil {
			t.SetColours(c)
		}
	}
}

func (a *App) claudeThemeNotice(now time.Time) {
	if !a.look.light || a.look.checked || a.ClaudeConfig == "" || a.State.Settings.ClaudeThemeHintOff {
		return
	}
	agentRuns := false
	for _, s := range a.sessions.each() {
		agentRuns = agentRuns || s.agent && !s.exited
	}
	if !agentRuns {
		return
	}
	a.look.checked = true
	if !claudeThemeDark(a.Files, a.ClaudeConfig) {
		return
	}
	a.apply(now, core.AddNotice{Notice: core.Notice{
		Kind:    ClaudeThemeNoticeKind,
		Title:   "Claude Code draws its own colours",
		Body:    "Your Claude theme stays dark in a light terminal. Run /theme in Claude and pick a light one, or Auto to follow bento's appearance.",
		Info:    true,
		Actions: []core.NoticeAction{{Label: "Turn Off This Hint", Cmd: core.HideClaudeThemeHint{}, Quiet: true}},
	}})
}

func claudeThemeDark(fsys files.FS, path string) bool {
	var cfg struct {
		Theme string `json:"theme"`
	}
	if b, err := fsys.ReadFile(path); err == nil {
		if json.Unmarshal(b, &cfg) != nil {
			return false
		}
	}
	return strings.HasPrefix(cfg.Theme, "dark-")
}
