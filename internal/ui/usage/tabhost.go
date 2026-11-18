package usage

import (
	"time"

	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type Tab struct {
	*kit.Kit
	TabHost

	view           tabView
	sheet          *whileSheet
	status         widget.Clickable
	statusWords    whileWords
	SettingsButton widget.Clickable
}

type TabHost interface {
	State() *core.State
	Now() time.Time
	PushCmd(cmd core.Command)
	Modal() string
	DotSized(gtx layout.Context, s core.Status, none bool, size unit.Dp) layout.Dimensions
	OpenSettingsOn(p uiview.SettingsPage, section string)
	AgentMenuItems(ag core.Agent) []menus.MenuItem
	SpaceMenuItems(id core.ID) []menus.MenuItem
	WorktreeMenuItems(gtx layout.Context, id core.ID) []menus.MenuItem
	TabMenus() *menus.Menus
	ChordButton(gtx layout.Context, c *widget.Clickable, id, label, hint string, primary bool) layout.Dimensions
	Editor(ed *widget.Editor, hint string) material.EditorStyle
	TextField(ed event.Tag, area uiview.FocusArea)
	SheetTop() int
	CopyText(gtx layout.Context, text string)
}
