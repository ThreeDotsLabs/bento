package ui

import (
	"slices"

	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/keymap"
)

func balloonLineTitle(*UI) string { return "Balloon" }

func balloonLineKey(u *UI, gtx layout.Context, k key.Name) {
	u.balloonKey(gtx, u.Km(), key.Event{Name: k, State: key.Press})
}

func (u *UI) balloonLine() []lineEntry {
	bk := &u.balloonKeys
	s, ok := bk.stop(bk.on)
	if !ok {
		return nil
	}
	km := u.Km()
	keys, _ := u.balloonKeyWords(s.btns)
	deaf, _ := bk.deaf(s.since, u.now)
	answers := func(*UI) bool { return !deaf }
	no := func(*UI) bool { return false }
	out := make([]lineEntry, 0, len(s.btns)+6)
	for i, b := range s.btns {
		switch {
		case keys[i] == "" || b.word == "":
		case b.danger:
			chord := km.Chord(keymap.TerminalRerun)
			out = append(out, lineEntry{id: "press:chord", action: keymap.TerminalRerun, word: b.word, name: b.word, lit: answers,
				press: func(u *UI, gtx layout.Context, _ key.Name) {
					u.balloonKey(gtx, u.Km(), key.Event{Name: chord.Name, Modifiers: chord.Mods, State: key.Press})
				}})
		default:
			out = append(out, lineEntry{id: "press:" + keys[i], keys: []key.Name{key.Name(keys[i])}, word: b.word, name: b.word, lit: answers, press: balloonLineKey})
		}
	}
	move := lineEntry{id: "move", keys: []key.Name{key.NameLeftArrow, key.NameRightArrow}, word: "Move", name: "Move Between Its Buttons", press: balloonLineKey}
	if len(s.btns) < 2 {
		move.lit = no
	}
	out = append(out, move)

	ret := lineEntry{id: "ringed", keys: []key.Name{key.NameReturn}, word: "Press", name: "Press the Button That Has the Ring", lit: no, press: balloonLineKey}
	if at := slices.IndexFunc(s.btns, func(b balloonBtn) bool { return b.id == bk.sel && bk.sel != "" }); at >= 0 {
		b := s.btns[at]
		if b.word != "" {
			ret.word = b.word
		}
		switch {
		case b.menu != nil:
			ret.lit = nil
		case b.danger && !bk.walked:
		default:
			ret.lit = answers
		}
	}
	out = append(out, ret)

	at := slices.IndexFunc(bk.stops, func(o balloonStop) bool { return o.id == s.id })
	other := lineEntry{id: "other", keys: []key.Name{key.NameUpArrow, key.NameDownArrow}, word: "Move", name: "Go to the Balloon Above or Below", press: balloonLineKey}
	if at < 0 || (at == 0 && at+1 >= len(bk.stops)) {
		other.lit = no
	}
	dismiss := lineEntry{id: "dismiss", keys: keymap.DismissKeys(), sep: ", ", word: "Dismiss", name: "Dismiss the Balloon", press: balloonLineKey}
	if s.dismiss == nil {
		dismiss.lit = no
	}
	back := lineEntry{id: entryBack.id, keys: []key.Name{key.NameEscape}, word: "Back", name: "Back to Where the Keyboard Was", press: balloonLineKey}
	if bk.pane != "" {
		back.wordOf = (*UI).backToWords
	}
	return append(out, other, dismiss, back)
}
