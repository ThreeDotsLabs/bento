package findview

import (
	"image/color"

	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/highlight"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type FindView struct {
	*kit.Kit
	Host
	FindShown FindShown
	Find      FindState
	SearchSrc SearchSource
}

type Host interface {
	CodeInk(k highlight.Kind) color.NRGBA
	MenusOf() *menus.Menus
	CountUse(f func(*reportpb.Usage))
	ActiveSelectionLine() (string, bool)
	Chip(gtx layout.Context, c *widget.Clickable, id string, label string, on bool) layout.Dimensions
	ChipBox(gtx layout.Context, c *widget.Clickable, id string, on bool, content func(layout.Context, color.NRGBA) layout.Dimensions) layout.Dimensions
	ClearPopup()
	ComboBox(id string, c *kit.Combo, hint string) layout.Widget
	DockSpace() (core.Space, bool)
	DockWorktree() (core.Worktree, bool)
	Editor(ed *widget.Editor, hint string) material.EditorStyle
	EditorSrc() uiview.EditorSource
	Escape()
	FileIcon(label string, p string, size unit.Dp) layout.Widget
	FindOverlay(wt core.ID) map[string]string
	Icons() kit.IconSet
	PopupList() *uiview.PopupList
	PushCmd(cmd core.Command)
	SetFocusArea(a uiview.FocusArea)
	SetPopupList(l uiview.PopupList)
	SetRefocus()
	ShowToolWindow(id uiview.ToolWindowID)
	State() *core.State
	TextField(ed event.Tag, area uiview.FocusArea)
	ToolWindow(gtx layout.Context, title string, area uiview.FocusArea, toolbar layout.Widget, content layout.Widget) layout.Dimensions
	ToolWindowSub(gtx layout.Context, title string, sub layout.Widget, area uiview.FocusArea, toolbar layout.Widget, content layout.Widget) layout.Dimensions
	FocusToolWindowOf(gtx layout.Context, a uiview.FocusArea)
	ClickCount(gtx layout.Context, key string) int
	DisabledButton(gtx layout.Context, id, label, why string) layout.Dimensions
	OverviewOpen() bool
	LeaveOverview(away bool)
	FocusArea() uiview.FocusArea
	ToolWindowShown(id uiview.ToolWindowID) bool
}
