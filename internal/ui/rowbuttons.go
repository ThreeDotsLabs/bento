package ui

import (
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

func (u *UI) rowList() string {
	if u.Modal() != "" || u.OverviewInside() || u.PanelInOverview() {
		return ""
	}
	switch u.focusArea {
	case uiview.AreaAgents:
		return windowview.AgentsList
	case uiview.AreaSpaces:
		return windowview.SpacesList
	case uiview.AreaCommit:
		return shipview.CommitList
	case uiview.AreaPulls, uiview.AreaBranch:
		return shipview.PullsList
	}
	return ""
}

func (u *UI) rowButtonKeys(gtx layout.Context) bool {
	list := u.rowList()
	if list == "" {
		return false
	}
	k, on := u.RowButtonKey(gtx, list)
	if !on {
		return false
	}
	switch k {
	case kit.RowKeyBack:
		gtx.Execute(key.FocusCmd{Tag: &u.rootTag})
	case kit.RowKeyUp, kit.RowKeyDown:
		gtx.Execute(key.FocusCmd{Tag: &u.rootTag})
		name := key.NameUpArrow
		if k == kit.RowKeyDown {
			name = key.NameDownArrow
		}
		if u.focusArea == uiview.AreaAgents {
			u.Agents.KeyUsed(gtx.Now)
		}
		u.navigate(key.Event{Name: name, State: key.Press})
	case kit.RowKeyTab, kit.RowKeyBackTab:
		stops := u.twTab.Stops()
		switch {
		case len(stops) == 0:
			gtx.Execute(key.FocusCmd{Tag: &u.rootTag})
		case k == kit.RowKeyTab:
			gtx.Execute(key.FocusCmd{Tag: stops[0]})
		default:
			gtx.Execute(key.FocusCmd{Tag: stops[len(stops)-1]})
		}
	}
	return true
}

func (u *UI) RowButtonsHere(gtx layout.Context) (names []string, on int) {
	list := u.rowList()
	if list == "" {
		return nil, -1
	}
	return u.RowButtonNames(list), u.RowButtonAt(gtx, list)
}

func (u *UI) popupRowButtonKeys(gtx layout.Context, list string, row event.Tag, step func(dir int)) bool {
	k, on := u.RowButtonKey(gtx, list)
	switch k {
	case kit.RowKeyBack:
		u.FocusAtFramesEnd(row)
	case kit.RowKeyUp:
		u.FocusAtFramesEnd(row)
		step(-1)
	case kit.RowKeyDown:
		u.FocusAtFramesEnd(row)
		step(1)
	case kit.RowKeyTab, kit.RowKeyBackTab:
		if !u.LeaveRowButtons(gtx, k == kit.RowKeyBackTab) {
			u.FocusAtFramesEnd(row)
		}
	}
	return on
}

var popupRowLists = map[uiview.PopupKind]string{
	uiview.PopupForwards: forwardsList,
	uiview.PopupHistory:  historyList,
}

func (u *UI) leaveRowButton() bool {
	list, ok := popupRowLists[u.popup.Kind]
	if !ok || !u.RowButtonOn(list) {
		return false
	}
	u.FocusAtFramesEnd(&u.popup.Tag)
	return true
}
