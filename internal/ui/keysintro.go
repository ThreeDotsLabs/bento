package ui

import (
	"slices"
	"strings"
	"time"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

const keysIntroWait = 3 * time.Second

const keysIntroTitle = "bento works without the pointer"

type keysIntro struct {
	on         bool
	quietSince time.Time
	asked      bool
	shown      bool
}

func (u *UI) EnableKeysIntro() { u.keysIntro.on = true }

func (u *UI) keysIntroWords() (body string, buttons []core.NoticeAction) {
	km := u.Km()
	sentences := []string{keymap.Spell("⇧⇧") + " finds anything"}
	buttons = []core.NoticeAction{{Label: "Search Everywhere", Cmd: core.RunKeyAction{Action: string(keymap.SearchEverywhere)}, Plain: true}}
	if k := km.Hint(keymap.KeyboardShortcuts); k != "" {
		sentences = append(sentences, k+" lists every key")
		buttons = append(buttons, core.NoticeAction{Label: "Keyboard Shortcuts", Cmd: core.RunKeyAction{Action: string(keymap.KeyboardShortcuts)}, Plain: true})
	}
	sentences = append(sentences, "Hold "+keymap.HeldWord()+" to see the keys")
	return strings.Join(sentences, ". ") + ".", buttons
}

func (u *UI) keysIntroNotice() core.Notice {
	body, buttons := u.keysIntroWords()
	return core.Notice{Kind: core.KeysIntroKind, Suggestion: core.SuggestKeysIntro, Title: keysIntroTitle, Body: body, Info: true, Line: core.NoticeLinePlain, NoNotNow: true, Actions: buttons}
}

func (u *UI) keysIntroKnown() bool { return u.KeysHeld }

func (u *UI) keysIntroUsed() bool {
	t := u.keys.Tally()
	return slices.ContainsFunc(append([]keymap.Action{keymap.SearchEverywhere}, keysListActions...), func(a keymap.Action) bool { return t.Of(a).Count > 0 })
}

func (u *UI) knowsKeys(a keymap.Action) {
	if u.keysIntro.on && (a == keymap.SearchEverywhere || slices.Contains(keysListActions, a)) {
		u.sink.Push(core.KeysIntroSeen{})
	}
}

func (u *UI) keysIntroQuiet() bool {
	if u.Quiet || u.state.DemoPlaying || len(u.state.Spaces) == 0 || u.Modal() != "" || len(u.state.Notices) > 0 {
		return false
	}
	for _, w := range u.Asks {
		if w != nil && len(w.Items) > 0 {
			return false
		}
	}
	return true
}

func (u *UI) keysIntroFrame(gtx layout.Context) {
	i := &u.keysIntro
	if !i.on || u.state.Settings.KeysIntroSeen {
		return
	}
	if i.asked {
		for _, n := range u.state.Notices {
			if n.Kind == core.KeysIntroKind {
				i.shown = true
				return
			}
		}
		if i.shown {
			u.sink.Push(core.KeysIntroSeen{})
		}
		return
	}
	if u.keysIntroKnown() {
		u.sink.Push(core.KeysIntroSeen{})
		return
	}
	if !u.keysIntroQuiet() {
		i.quietSince = time.Time{}
		return
	}
	if i.quietSince.IsZero() {
		i.quietSince = gtx.Now
	}
	if due := i.quietSince.Add(keysIntroWait); gtx.Now.Before(due) {
		u.WakeAt(due)
		return
	}
	if u.suggestionAhead(gtx.Now, core.SuggestKeysIntro) || !u.suggestionMoment(gtx, core.SuggestKeysIntro) {
		return
	}
	if u.keysIntroUsed() {
		u.sink.Push(core.KeysIntroSeen{})
		return
	}
	i.asked, u.suggestSent = true, gtx.Now
	u.sink.Push(core.AddNotice{Notice: u.keysIntroNotice()})
}

func (u *UI) RunKeyAction(a keymap.Action) {
	u.CountAction(a, analytics.Click)
	switch a {
	case keymap.SearchEverywhere:
		u.openSearch()
	case keymap.KeyboardShortcuts:
		u.openKeyboardShortcuts()
	case keymap.ToggleOverview:
		if !u.OverviewOpen() {
			u.ToggleOverview()
		}
	}
}
