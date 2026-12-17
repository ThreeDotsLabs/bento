package ui

import (
	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) notePaneCame() {
	was := u.areaWas
	u.areaWas = u.focusArea
	if was == u.focusArea || u.focusArea != uiview.AreaPane {
		return
	}
	u.paneFrom = windowOfArea(was)
	tab, _ := u.state.ActiveTab()
	u.paneFromTab = tab.ID
}

func (u *UI) paneBackTo() uiview.ToolWindowID {
	if u.focusArea != uiview.AreaPane || u.OverviewOpen() {
		return uiview.TwNone
	}
	if tab, ok := u.state.ActiveTab(); !ok || tab.ID != u.paneFromTab {
		return uiview.TwNone
	}
	switch id := u.paneFrom; id {
	case uiview.TwSpaces, uiview.TwAgents, uiview.TwCommit, uiview.TwPulls, uiview.TwBranch, uiview.TwFiles, uiview.TwCompose, uiview.TwFind:
		if u.docks.shown(id) {
			return id
		}
	}
	return uiview.TwNone
}

func (u *UI) LeaveDiffCaret(gtx layout.Context) {
	if id := u.paneBackTo(); id != uiview.TwNone {
		u.FocusToolWindow(gtx, id)
		return
	}
	gtx.Execute(key.FocusCmd{Tag: &u.rootTag})
}

func (u *UI) diffBackWords() string {
	if v, ok := u.diffHere(); ok {
		switch v.EscNext(&u.CodeView) {
		case codeview.EscCarets:
			return "One Caret"
		case codeview.EscFind:
			return "Close Find"
		case codeview.EscSelection:
			return "Clear Selection"
		case codeview.EscComment:
			return "Close Comment"
		}
	}
	if id := u.paneBackTo(); id != uiview.TwNone {
		return "Back to " + toolWindows[id].title
	}
	return "Stop Typing"
}

func (u *UI) pressDiffBack(gtx layout.Context) {
	if v, ok := u.diffHere(); ok {
		v.EscapeCaret(&u.CodeView, gtx)
		return
	}
	u.LeaveDiffCaret(gtx)
}

func (u *UI) editorBackWords() string {
	step, _ := u.EditorEscNext()
	switch step {
	case codeview.EscVim:
		return "Normal Mode"
	case codeview.EscPopover:
		return "Close Details"
	case codeview.EscCarets:
		return "One Caret"
	case codeview.EscFind:
		return "Close Find"
	case codeview.EscSelection:
		return "Clear Selection"
	case codeview.EscRevision:
		return "Current File"
	}
	if step == codeview.EscStay {
		return ""
	}
	if id := u.paneBackTo(); id != uiview.TwNone {
		return "Back to " + toolWindows[id].title
	}
	return ""
}

func (u *UI) paneEscNow() string {
	if d := u.DiffPaneHere(); d.TextSel.On || d.Md.TextSel.On {
		return "Clear Selection"
	}
	if u.findBarOpen() {
		return "Close Find"
	}
	return ""
}

func (u *UI) paneBackWords() string {
	if w := u.paneEscNow(); w != "" {
		return w
	}
	if id := u.paneBackTo(); id != uiview.TwNone {
		return "Back to " + toolWindows[id].title
	}
	return "Back"
}
