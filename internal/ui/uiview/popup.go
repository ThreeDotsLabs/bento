package uiview

import (
	"gioui.org/io/key"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
)

type PopupKind int

const (
	PopupNone PopupKind = iota
	PopupSwitcher
	PopupSearch
	PopupNewTab
	PopupUsage
	PopupSubmitReview
	PopupRecent
	PopupBatch
	PopupOutbox
	PopupBatchHelp
	PopupGotoFile
	PopupGotoLine
	PopupFindInFiles
	PopupScratch
	PopupNavChooser
	PopupLinkPick
	PopupSymbols
	PopupVimHelp
	PopupHistory
	PopupNew
	PopupNewName
	PopupCPU
	PopupOverviewNew
	PopupInfo
	PopupBudget
	PopupKeys
	PopupForwards
)

type PopupList struct {
	Kind     PopupKind
	Tag      int
	Entries  []SwitcherEntry
	Selected int
	Hovered  string
	Focused  bool
	Clicks   []widget.Clickable
	RowMenus map[string]*menus.Menu
	Why      map[core.ID]*[2]widget.Clickable
	Query    widget.Editor
	Rows     kit.ListScroll
	Scroll   int
	PickNow  bool
	Origin   FocusArea
}

func RecentNumberMods() key.Modifiers { return keymap.Shortcut() }

const SwitcherNumberMods = key.ModCtrl

var PopupIDs = map[PopupKind]string{
	PopupSwitcher:     "popup:switcher",
	PopupSearch:       "popup:search",
	PopupNewTab:       "popup:newtab",
	PopupUsage:        "popup:usage",
	PopupCPU:          "popup:cpu",
	PopupRecent:       "popup:recent",
	PopupBatch:        "popup:batch",
	PopupOutbox:       "popup:outbox",
	PopupBatchHelp:    "popup:batch-help",
	PopupSubmitReview: "popup:submit-review",
	PopupGotoFile:     "popup:gotofile",
	PopupGotoLine:     "popup:gotoline",
	PopupFindInFiles:  "popup:find-in-files",
	PopupScratch:      "popup:scratch",
	PopupNavChooser:   "popup:nav",
	PopupLinkPick:     "popup:link-pick",
	PopupSymbols:      "popup:symbols",
	PopupVimHelp:      "popup:vim-help",
	PopupHistory:      "popup:history",
	PopupNew:          "popup:new",
	PopupNewName:      "popup:new-name",
	PopupOverviewNew:  "popup:ovnew",
	PopupInfo:         "popup:info",
	PopupBudget:       "popup:budget",
	PopupKeys:         "popup:keys",
	PopupForwards:     "popup:forwarding",
}
