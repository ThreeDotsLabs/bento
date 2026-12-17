package ui

import (
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func remindButton() (asksheet.Button, []asksheet.Item) {
	items := make([]asksheet.Item, 0, len(core.RemindChoices))
	for _, w := range core.RemindChoices {
		items = append(items, asksheet.Item{ID: remindItemID(w), Label: w.Label()})
	}
	return asksheet.Button{Label: core.RemindMeLabel}, items
}

func hideRemindItems() []asksheet.Item {
	items := make([]asksheet.Item, 0, len(core.RemindChoices))
	for _, w := range core.RemindChoices {
		items = append(items, asksheet.Item{ID: remindItemID(w), Label: w.HideLabel()})
	}
	return items
}

func remindItemID(w core.RemindWhen) string { return core.RemindItemID(w) }

func remindWhenOf(id string) core.RemindWhen {
	for _, w := range core.RemindChoices {
		if remindItemID(w) == id {
			return w
		}
	}
	return 0
}

func (u *UI) remindLater(n core.Notice, id string) {
	w := remindWhenOf(id)
	if n.Remind == nil || w == 0 {
		return
	}
	u.sink.Push(core.RemindLater{Of: *n.Remind, When: w, NoticeID: n.ID})
}

func (u *UI) withDueLine(words layout.Widget, id, due string) layout.Widget {
	line := func(gtx layout.Context) layout.Dimensions {
		return u.Area(id, u.Label(theme.FontUI, theme.TextSize, theme.Batch, due).Layout)(gtx)
	}
	if words == nil {
		return line
	}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(line),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 4}.Layout(gtx, words)
			}))
	}
}

func (u *UI) offerOff(n core.Notice) string {
	if n.Kind != core.RemEnvUpdateOfferKind || u.remEnvSrc == nil {
		return ""
	}
	l, ok := u.remEnvSrc.RemEnvLive(n.RemEnvID)
	if !ok || l.Problem == "" {
		return ""
	}
	return u.state.PlaceName(n.RemEnvID) + " doesn't answer now"
}

func (u *UI) remindsWords(kind core.ReminderKind, subject core.ID) string {
	r, ok := u.state.ReminderOf(kind, subject)
	if !ok {
		return ""
	}
	return core.RemindsWords(r.Due, u.now)
}

func (u *UI) bringReminders(gtx layout.Context) {
	at, ok := u.state.NextReminder()
	if !ok {
		return
	}
	if gtx.Now.Before(at) {
		u.WakeAt(at)
		return
	}
	if still := u.HandsAt().Add(uiview.GuardStill); gtx.Now.Before(still) {
		u.WakeAt(still)
		return
	}
	if u.Buttons() != 0 || u.AnyMenuOpen() || u.Modal() != "" {
		return
	}
	for _, r := range u.state.RemindersDue(gtx.Now) {
		u.sink.Push(core.BringReminder{Key: r.Key})
	}
}
