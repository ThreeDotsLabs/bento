package usage

import (
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"image/color"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type Usage struct {
	*kit.Kit
	Host

	split                        popupSplit
	accounts                     widget.List
	accountsKeys, accountsFollow int
	asking                       moveAsk
	newAgents                    menus.Menu
	openNewAgents                bool
}

type moveAsk struct{ pane, account core.ID }

type popupSplit struct {
	rev     uint64
	account core.ID
	limit   string
	end     time.Time
	split   core.UsageSplit
}

type Host interface {
	AccountKindTag(a core.Account) string
	AccountNoMeter(a core.Account, m core.AccountMeter, now time.Time) string
	AgentWorktree(ag core.Agent) string
	BadgeTip(gtx layout.Context, head string, lines []string, mono bool) layout.Dimensions
	ClosePopup()
	Escape()
	FocusArea() uiview.FocusArea
	Icons() kit.IconSet
	MenusOf() *menus.Menus
	Modal() string
	Now() time.Time
	OpenSettingsAt(p uiview.SettingsPage)
	OpenSettingsOn(p uiview.SettingsPage, section string)
	OpenWhileSheet()
	Pill(gtx layout.Context, bg color.NRGBA, fg color.NRGBA, s string) layout.Dimensions
	PopupColumn(gtx layout.Context, prefix string, title string, idx []int) layout.Dimensions
	PopupList() *uiview.PopupList
	PushCmd(cmd core.Command)
	SetFocusArea(a uiview.FocusArea)
	SetPopupList(l uiview.PopupList)
	SpaceConfigOf(sp core.Space, now time.Time) spaceconfig.Config
	State() *core.State
}
