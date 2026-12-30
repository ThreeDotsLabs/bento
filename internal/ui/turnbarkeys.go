package ui

import (
	"image"
	"slices"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type turnBarKeys struct {
	on      core.ID
	stops   []event.Tag
	order   []event.Tag
	filters []event.Filter
}

func turnBarPart(pane core.ID) string     { return "turn-bar-keys:" + string(pane) }
func turnBarLinePart(pane core.ID) string { return "turn-bar-line-keys:" + string(pane) }

func (u *UI) turnBarTakesKeys(gtx layout.Context, pane core.ID) bool {
	if !u.turnBarWouldTake(pane) {
		return false
	}
	ag, _ := u.state.AgentForPane(pane)
	st := u.turnBarOf(ag.ID)
	slot := &u.Term.State(pane).Slot
	if slot.Front != uiview.SlotTurnBar {
		slot.Opened, slot.Open, st.comes = true, uiview.SlotTurnBar, true
		u.WakeAt(gtx.Now)
		return true
	}
	if st.main == nil {
		return false
	}
	u.turnBarKeys.on = pane
	if slot.KeyedFolded {
		gtx.Execute(key.FocusCmd{Tag: &slot.BarMore})
	} else {
		gtx.Execute(key.FocusCmd{Tag: st.main})
	}
	u.WakeAt(gtx.Now)
	return true
}

func (u *UI) turnBarKeysCome(gtx layout.Context, pane, agent core.ID) {
	st := u.turnBarOf(agent)
	if !st.comes || st.main == nil {
		return
	}
	st.comes = false
	u.turnBarKeys.on = pane
	gtx.Execute(key.FocusCmd{Tag: st.main})
	u.WakeAt(gtx.Now)
}

func (u *UI) turnBarNameKey(gtx layout.Context, pane core.ID, id string, size image.Point) {
	if at, ok := u.keyboardPane(); ok && at == pane && u.turnBarWouldTake(pane) {
		u.HeldKey(gtx, id, keymap.PromptKeys, size, kit.KeyOnTopRight)
	}
}

func (u *UI) turnBarInRow(pane core.ID, ag core.Agent) bool {
	if u.OverviewOpen() || u.Modal() != "" || u.askInFront(pane) {
		return false
	}
	bar, stands := u.TurnBarOf(ag)
	return stands && bar.Acts() && u.Term.State(pane).Slot.TurnBar
}

func (u *UI) turnBarKeysRead(gtx layout.Context, pane core.Pane, ag core.Agent, hasAgent bool) {
	k := &u.turnBarKeys
	if !hasAgent || k.on != pane.ID && !u.turnBarInRow(pane.ID, ag) {
		return
	}
	k.order = gtx.Source.FocusOrder(k.order[:0])
	k.stops = append(append(k.stops[:0], u.PartStops(turnBarPart(pane.ID), k.order)...), u.PartStops(turnBarLinePart(pane.ID), k.order)...)
	at := slices.IndexFunc(k.stops, func(t event.Tag) bool { return gtx.Focused(t) })
	menu := &u.Term.State(pane.ID).Slot
	closeIts := func() {
		if menu.Open == uiview.SlotTurnBar {
			menu.Opened = false
		}
	}
	if at >= 0 {
		k.on = pane.ID
	} else if k.on == pane.ID {
		switch {
		case menu.BarMenu.Area.Active(), menu.MoreMenu.Area.Active():
		case u.KeyboardNowhere(gtx):
			k.on = ""
			closeIts()
			u.Term.Refocus = pane.ID
			u.WakeAt(gtx.Now)
		default:
			k.on = ""
		}
	}
	chord := u.Km().Chord(keymap.PromptKeys)
	k.filters = k.filters[:0]
	for _, t := range k.stops {
		k.filters = append(k.filters,
			key.Filter{Focus: t, Name: key.NameTab, Optional: key.ModShift},
			key.Filter{Focus: t, Name: key.NameLeftArrow},
			key.Filter{Focus: t, Name: key.NameRightArrow},
			key.Filter{Focus: t, Name: key.NameEscape},
		)
		if t == event.Tag(&menu.BarMore) {
			k.filters = append(k.filters, key.Filter{Focus: t, Name: key.NameReturn}, key.Filter{Focus: t, Name: key.NameSpace})
		}
		for _, f := range chord.Filters() {
			f.Focus = t
			k.filters = append(k.filters, f)
		}
	}
	if len(k.filters) == 0 {
		return
	}
	for {
		ev, ok := gtx.Event(k.filters...)
		if !ok {
			return
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press || at < 0 {
			continue
		}
		step := 0
		switch {
		case chord.Matches(e):
			if !e.Repeat {
				u.CountAction(keymap.PromptKeys, analytics.Shortcut)
				closeIts()
				u.goToBalloon(gtx)
			}
			return
		case e.Name == key.NameEscape:
			k.on = ""
			closeIts()
			u.Term.Refocus = pane.ID
			u.WakeAt(gtx.Now)
			return
		case e.Name == key.NameReturn, e.Name == key.NameSpace:
			menu.BarMenu.OpenByKey(gtx, &u.Menus, &menu.BarMore)
			u.WakeAt(gtx.Now)
			return
		case e.Name == key.NameTab && !e.Modifiers.Contain(key.ModShift), e.Name == key.NameRightArrow:
			step = 1
		default:
			step = -1
		}
		at = (at + step + len(k.stops)) % len(k.stops)
		gtx.Execute(key.FocusCmd{Tag: k.stops[at]})
	}
}

func (u *UI) turnBarWouldTake(pane core.ID) bool {
	ag, ok := u.state.AgentForPane(pane)
	return ok && u.turnBarKeys.on != pane && u.turnBarInRow(pane, ag)
}
