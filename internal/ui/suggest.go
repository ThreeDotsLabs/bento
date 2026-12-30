package ui

import (
	"slices"
	"time"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/keytally"
)

const suggestStill = 3 * time.Second

func (u *UI) suggestionMoment(gtx layout.Context, id string) bool {
	if u.Quiet || u.state.DemoPlaying || u.state.WindowAway || !u.state.SuggestionMayShow(id) {
		return false
	}
	if next := u.suggestSent.Add(suggestStill); gtx.Now.Before(next) {
		u.WakeAt(next)
		return false
	}
	sg, _ := u.state.SuggestionOf(id)
	if still := u.HandsAt().Add(suggestStill); !sg.AtOnce && gtx.Now.Before(still) {
		u.WakeAt(still)
		return false
	}
	if up, _ := u.AskCardsUp(); up {
		return false
	}
	if _, up := u.shipCardInFront(); up && !sg.Own {
		return false
	}
	return u.Buttons() == 0 && !u.AnyMenuOpen() && u.Modal() == "" && !u.balloonUp(id) && !u.wordsInField(gtx)
}

func (u *UI) balloonUp(id string) bool {
	var due core.SuggestionDue
	if i := slices.IndexFunc(u.state.SuggestDue, func(d core.SuggestionDue) bool { return d.ID == id }); i >= 0 {
		due = u.state.SuggestDue[i]
	}
	for _, n := range u.state.Notices {
		if !n.Hidden && !u.state.SuggestionReplaces(due, n) {
			return true
		}
	}
	return false
}

func (u *UI) wordsInField(gtx layout.Context) bool {
	for ed := range u.editorsPrev {
		if ed.Len() > 0 && gtx.Source.Focused(ed) {
			return true
		}
	}
	return u.Term.Drafting(&u.WindowView, gtx)
}

func (u *UI) suggestionAhead(now time.Time, id string) bool {
	own, _ := u.state.SuggestionOf(id)
	return slices.ContainsFunc(u.state.SuggestionsDue(now), func(d core.SuggestionDue) bool {
		sg, _ := u.state.SuggestionOf(d.ID)
		return sg.Rank < own.Rank && u.suggestionHolds(d)
	})
}

func (u *UI) bringSuggestion(gtx layout.Context) {
	u.noteKeyTip()
	for _, d := range u.state.SuggestionsDue(gtx.Now) {
		if !u.suggestionHolds(d) {
			continue
		}
		if !u.suggestionMoment(gtx, d.ID) {
			return
		}
		if sg, _ := u.state.SuggestionOf(d.ID); !sg.PerSpace {
			u.suggestSent = gtx.Now
		}
		u.sink.Push(core.ShowSuggestion{ID: d.ID})
		return
	}
}

func (u *UI) suggestionHolds(d core.SuggestionDue) bool {
	if sg, _ := u.state.SuggestionOf(d.ID); !sg.Own {
		if sg.AtOnce {
			return true
		}
		return u.SetUpWhy() == "" && (d.ID != core.SuggestSandbox || u.state.SandboxRuns != core.SandboxRunsUnknown)
	}
	return d.ID != core.SuggestKeyTip || !u.state.Settings.KeyTipsOff
}

func (u *UI) offerKeyTip(km keymap.Keymap, a keymap.Action) {
	n := keyTipNotice(km, a)
	u.sink.Push(core.OfferSuggestion{Due: core.SuggestionDue{ID: core.SuggestKeyTip, Notice: &n, For: core.KeyTipFor,
		Subject: core.SuggestionSubject{Key: string(a)}}})
}

func (u *UI) noteKeyTip() {
	for _, n := range u.state.Notices {
		if n.Suggestion == core.SuggestKeyTip && n.ID != u.keyTipNoted {
			u.keyTipNoted = n.ID
			u.keyTipShown(keymap.Action(u.state.Settings.Suggestions.ByID[core.SuggestKeyTip].Subject.Key))
		}
	}
}

func (u *UI) keyTipShown(a keymap.Action) {
	if err := u.keys.Change(func(t *keytally.Tally) { keytally.Tipped(t, a, u.now) }); err != nil {
		u.keysErr = err
	}
}

func (u *UI) keyTipKnown(a keymap.Action) {
	for _, d := range u.state.SuggestDue {
		if d.ID == core.SuggestKeyTip && keytally.Family(keymap.Action(d.Subject.Key)) == keytally.Family(a) {
			u.sink.Push(core.RetireSuggestion{ID: core.SuggestKeyTip})
		}
	}
}
