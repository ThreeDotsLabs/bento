package ui

import (
	"gioui.org/io/event"
	"gioui.org/io/key"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type readingView struct {
	scroll func(key.Event) bool
	typing bool
}

func (u *UI) readingFront() (readingView, bool) {
	if u.focusArea != uiview.AreaPane || u.Modal() != "" || u.OverviewOpen() || u.AnyMenuOpen() {
		return readingView{}, false
	}
	if v, ok := u.diffHere(); ok {
		return readingView{scroll: v.ReadKey, typing: v.ReadingTyping()}, true
	}
	tab, ok := u.state.ActiveTab()
	if !ok {
		return readingView{}, false
	}
	switch tab.Kind() {
	case core.PanePR:
		return readingView{scroll: u.PrTab.ReadKey}, true
	case core.PaneUsage:
		return readingView{scroll: u.usageTab.ReadKey}, true
	case core.PaneWhatsNew:
		return readingView{scroll: func(e key.Event) bool { return u.whatsNewRead.Key(&u.whatsNew.list.List, e) }}, true
	case core.PanePerf:
		return readingView{scroll: u.readPerf}, true
	case core.PaneShip:
		if v, _, _, ok := u.ShipTabView(); ok && v != core.ShipViewTerminal {
			return readingView{scroll: u.ShipView.ReadShipTab}, true
		}
	}
	return readingView{}, false
}

func (u *UI) readingFilters() []event.Filter {
	r, ok := u.readingFront()
	if !ok {
		return nil
	}
	return kit.ReadingFilters(&u.rootTag, r.typing)
}

func (u *UI) readKey(e key.Event) bool {
	r, ok := u.readingFront()
	return ok && r.scroll(e)
}

func (u *UI) DiffTakesTyping() (file string, ok bool) {
	if u.Modal() != "" || u.OverviewOpen() || u.AnyMenuOpen() {
		return "", false
	}
	v, ok := u.diffHere()
	if !ok {
		return "", false
	}
	return v.TakesTyping(&u.CodeView)
}
