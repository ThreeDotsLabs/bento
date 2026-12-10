package ui

import (
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) controlStop(gtx layout.Context) (event.Tag, bool) {
	if u.Modal() != "" || u.AnyMenuOpen() || u.menuOver || u.OverviewOpen() || u.balloonKeys.holds() {
		return nil, false
	}
	if u.focusArea == uiview.AreaPane {
		if keyPlaces[u.panePlaceNow()].none != "" {
			return nil, false
		}
	} else if p, ok := areaPlaces[u.focusArea]; !ok || keyPlaces[p].none != "" {
		return nil, false
	}
	tag := u.FocusedTag(gtx)
	if tag == nil || tag == &u.rootTag || u.EditorFocused() || u.DiffEditFocused() || u.DiffPaneHere().CaretHasKeys(gtx.Source) || u.TextHasKeys(gtx.Source) {
		return nil, false
	}
	if _, onList := u.ListStop(gtx); onList {
		return nil, false
	}
	if field, _ := u.focusedField(gtx); field != nil {
		return nil, false
	}
	if list := u.rowList(); list != "" && u.RowButtonAt(gtx, list) >= 0 {
		return nil, false
	}
	return tag, true
}

func (u *UI) keyControlEsc(gtx layout.Context) {
	tag, ok := u.controlStop(gtx)
	if !ok || u.focusArea != uiview.AreaPane {
		return
	}
	for {
		ev, more := gtx.Event(key.Filter{Focus: tag, Name: key.NameEscape})
		if !more {
			return
		}
		if k, isKey := ev.(key.Event); isKey && k.State == key.Press {
			u.backFromControl()
		}
	}
}

func (u *UI) backFromControl() {
	u.leaveField = true
	u.main.focusedTab = ""
}
