package ui

import (
	"cmp"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
)

func RemEnvPlansLine(h core.RemEnv) string {
	return "A Claude plan signs in on " + h.Name + " itself; an API key bento hands over."
}

type remEnvPlanButtons map[core.ID]*widget.Clickable

func (m remEnvPlanButtons) of(id core.ID) *widget.Clickable {
	c := m[id]
	if c == nil {
		c = &widget.Clickable{}
		m[id] = c
	}
	return c
}

func (u *UI) pagePlanRows(gtx layout.Context, b *settingsview.PageRows, h core.RemEnv) {
	b.Group("remenv-grants", remEnvKeysGroup, nil)
	b.Note(RemEnvPlansLine(h))
	s := u.remEnvTab(h.ID)
	if s.plans == nil {
		s.plans = remEnvPlanButtons{}
	}
	place := core.SignInOnRemEnv(h.ID)
	for _, acc := range u.state.Settings.Accounts {
		if !acc.SignsInItself() {
			continue
		}
		var row core.SignInRow
		for _, r := range u.state.SignInRows(acc.ID) {
			if r.Place == place {
				row = r
			}
		}
		if row.Place == "" {
			continue
		}
		l := settingsview.SignInRowLookOf(u.state, acc, row)
		c := s.plans.of(acc.ID)
		if u.remEnvPressed(gtx, c) && l.Button != "" && l.Off == "" {
			switch l.Button {
			case "Sign Out":
				u.sink.Push(core.SignOutPlan{Account: acc.ID, Place: place})
			case "Try Again":
				u.sink.Push(core.ReadPlanSignIn{Account: acc.ID, Place: place})
			default:
				u.sink.Push(core.SignInPlan{Account: acc.ID, Place: place, Asker: core.AskedInSettings})
			}
		}
		id := "remenv-page:plan:" + string(acc.ID)
		t := settingsview.Thing{ID: id, Tile: u.IconMark("user-circle"), Name: acc.Name, Line: l.Sub}
		t.State, t.StateUnder, t.Ink = l.State()
		if l.Button != "" {
			label, off := l.Button, cmp.Or(l.Off, u.remEnvSet.away)
			t.Actions = func(gtx layout.Context) layout.Dimensions {
				if off != "" {
					return u.DisabledRowButton(gtx, "btn:remenv-plan:"+string(acc.ID), label, off)
				}
				return u.RowButton(gtx, c, "btn:remenv-plan:"+string(acc.ID), label)
			}
		}
		b.Thing(t, "", acc.Name+"'s Claude plan, signed in on "+h.Name+" itself.")
	}
}
