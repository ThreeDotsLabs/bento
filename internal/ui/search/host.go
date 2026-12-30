package search

import (
	"image/color"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/localcmd"
	"github.com/ThreeDotsLabs/bento/internal/settingsreader"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/usage"
)

type Search struct {
	*kit.Kit
	Host
	Reader         *localcmd.Reader
	Command        CommandRead
	SettingsReader *settingsreader.Reader
	Setting        SettingRead
}

type Host interface {
	AccountGroups() []core.AgentKind
	ActionOn(act keymap.Action) bool
	ActionWhy(act keymap.Action) string
	AgentActions() []SearchItem
	AgentTitle(ag *core.Agent) string
	Beta(f core.BetaFeature) bool
	Changes() uiview.ChangesSource
	ChecksWords(pr forge.PR) string
	CloseAgents(sel []core.Agent)
	ClosePopup()
	CloseTab(tab core.Tab)
	CommandTitle(c localcmd.Call) string
	ConfirmRemoveWorktrees(title string, sel []uiview.Selected)
	DiffFontSize() unit.Sp
	DockWorktree() (core.Worktree, bool)
	Dot(gtx layout.Context, s core.Status, none bool) layout.Dimensions
	Editor(ed *widget.Editor, hint string) material.EditorStyle
	EditorFontSize() unit.Sp
	EditorSrc() uiview.EditorSource
	FreshnessOf(wt core.ID) (core.Freshness, bool)
	Hint(a keymap.Action) string
	Icons() kit.IconSet
	Keycap(gtx layout.Context, s string) layout.Dimensions
	Km() keymap.Keymap
	McpActions() []SearchItem
	MergedShown(wt core.ID) bool
	NewAgentTabLabel(sp core.Space) string
	Now() time.Time
	OpenSettings()
	OpenTypedPR(wt core.Worktree, c localcmd.Call)
	OpenTypedIssue(wt core.Worktree, title string)
	Pill(gtx layout.Context, bg color.NRGBA, fg color.NRGBA, s string) layout.Dimensions
	Pulls() uiview.PullSource
	PushCmd(cmd core.Command)
	RemoveWorktree(sp core.Space, wt core.Worktree)
	Restart(panes []core.ID, how core.PendingRestart)
	SearchRef() SearchRef
	SetFocusArea(a uiview.FocusArea)
	Shells() uiview.ShellLookup
	SetUpWhy() string
	ShowSettingRow(ch core.SettingChange)
	ShowToolWindow(id uiview.ToolWindowID)
	SmallButton(gtx layout.Context, c *widget.Clickable, id string, label string, primary bool) layout.Dimensions
	SourceTag(gtx layout.Context, id string, s spacesettings.Source) layout.Dimensions
	SpaceSettings() uiview.SpaceSettingsSource
	State() *core.State
	Struck(text string, c kit.Colour) layout.Widget
	TerminalFontSize() unit.Sp
	Uncommitted(wt core.ID) int
	TypedCommit(wt core.Worktree, message string) CommitReady
	TypedPort(wt core.Worktree, port int) PortReady
	TypedStart(sp core.Space, wt core.Worktree, c localcmd.Call) Start
	TypedWork(sp core.Space, c localcmd.Call, w Work) Start
	UsageAccountRows() []usage.AccountRow
	UsageAgent() (core.Agent, bool)
	MovePlaceRows(pane core.ID) []MovePlace
}

type MovePlace struct {
	RemEnv core.ID
	Place  string
	Open   func()
	Start  bool
}
