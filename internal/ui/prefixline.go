package ui

import (
	"slices"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

var prefixShort = map[keymap.Action]string{
	keymap.ZoomPane:   "Zoom",
	keymap.LastPane:   "Last Pane",
	keymap.SendPrefix: "Send It",
	keymap.ResizeMode: "Resize",
}

func (u *UI) prefixSays(gtx layout.Context) bool {
	p := &u.prefix
	if p.armed {
		return true
	}
	if p.miss == "" {
		return false
	}
	if !gtx.Now.Before(p.missUntil) {
		p.miss = ""
		return false
	}
	gtx.Execute(op.InvalidateCmd{At: p.missUntil})
	return true
}

func (u *UI) prefixLine() (lineHead, []lineEntry) {
	p := &u.prefix
	if !p.armed {
		miss := p.miss
		return lineHead{words: miss, chip: true, id: "status:prefix-miss"}, []lineEntry{{
			id: "prefix-miss", name: "Bound to Nothing", word: "nothing",
			says: func(*UI) (string, string) { return "does nothing here", "" },
		}}
	}
	return lineHead{words: u.Km().PrefixChord().String(), chip: true, id: "status:prefix"}, u.prefixEntries(p.scopes)
}

var prefixFirst = []string{
	"prefix:panes",
	"prefix:" + string(keymap.NextPane),
	"prefix:" + string(keymap.ZoomPane),
	"prefix:" + string(keymap.ClosePane),
	"prefix:" + string(keymap.SplitRight),
	"prefix:" + string(keymap.SplitDown),
	"prefix:" + string(keymap.ResizeMode),
}

func prefixRank(e lineEntry) int {
	if i := slices.Index(prefixFirst, e.id); i >= 0 {
		return i
	}
	return len(prefixFirst)
}

var prefixHome = []keymap.Scope{keymap.Terminal, keymap.Pane}

func (u *UI) prefixEntries(scopes []keymap.Scope) []lineEntry {
	km := u.Km()
	taken := map[keymap.Chord]bool{}
	var out []lineEntry
	arrows := -1
	armed := append(append([]keymap.Scope{}, scopes...), keymap.Global)
	add := func(info keymap.Info, lit func(*UI) bool) {
		c := km.Chord(info.ID)
		if !c.Prefix || c.IsZero() {
			return
		}
		second := keymap.Chord{Mods: c.Mods, Name: c.Name}
		if taken[second] {
			return
		}
		taken[second] = true
		if focusArrow(info.ID) && second.Mods == 0 && isArrow(second.Name) {
			if arrows < 0 {
				arrows = len(out)
				out = append(out, lineEntry{id: "prefix:panes", word: "Pane", name: "Go to the Pane on That Side", press: pressPrefixArrow, lit: lit})
			}
			out[arrows].keys = append(out[arrows].keys, second.Name)
			return
		}
		word := info.Label
		if short, ok := prefixShort[info.ID]; ok {
			word = short
		}
		out = append(out, lineEntry{id: "prefix:" + string(info.ID), action: info.ID, keyText: second.String(), word: word, name: info.Label, lit: lit})
	}
	for _, s := range armed {
		for _, info := range keymap.Actions {
			if info.Scope == s {
				add(info, nil)
			}
		}
	}
	for _, info := range keymap.Actions {
		if slices.Contains(prefixHome, info.Scope) && !slices.Contains(armed, info.Scope) {
			add(info, notHere)
		}
	}
	slices.SortStableFunc(out, func(a, b lineEntry) int { return prefixRank(a) - prefixRank(b) })
	return out
}

func notHere(*UI) bool { return false }

func focusArrow(a keymap.Action) bool {
	switch a {
	case keymap.FocusLeft, keymap.FocusRight, keymap.FocusUp, keymap.FocusDown:
		return true
	}
	return false
}

func pressPrefixArrow(u *UI, gtx layout.Context, k key.Name) {
	u.prefix.armed = false
	if a, ok := u.Km().MatchPrefixed(key.Event{Name: k, State: key.Press}, u.prefix.scopes...); ok {
		u.RunAction(gtx, a, analytics.Click)
	}
}
