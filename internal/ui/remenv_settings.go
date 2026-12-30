package ui

import (
	"slices"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/lang/server"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

func (u *UI) ConciergeOpen() bool { return u.docks.shown(uiview.TwConcierge) }

func (u *UI) DrawConciergeTerm(gtx layout.Context, t uiview.Terminal) layout.Dimensions {
	return u.Term.Layout(&u.WindowView, gtx, core.Pane{ID: core.CallerConcierge, Kind: core.PaneConcierge}, t)
}

func (u *UI) RefocusConcierge() { u.Term.Refocus = core.CallerConcierge }

func (u *UI) ConciergeKeysAsked() bool {
	if u.Term.Refocus != core.CallerConcierge || u.focusArea != uiview.AreaConcierge || u.Modal() != "" {
		return false
	}
	u.Term.Refocus = ""
	return true
}

func (u *UI) SuggestionsKey() string {
	if u.focusArea != uiview.AreaConcierge || len(u.balloonKeys.stops) > 0 || u.Concierge.SuggestionsKeyed() {
		return ""
	}
	a := u.balloonChordAction()
	if a == "" {
		return ""
	}
	return u.Hint(a)
}

func (u *UI) PaneAskCount(paneID core.ID, home uiview.PromptHome) int {
	return len(u.PaneAsksOf(paneID, home).Items)
}

func (u *UI) PaneAskDrawnLast(paneID core.ID, home uiview.PromptHome) bool {
	w := u.PaneAsksOf(paneID, home)
	return len(w.Items) > 0 && w.Frame+1 >= u.frameN
}

func (u *UI) OverviewArrivalHolds(paneID core.ID, home uiview.PromptHome) bool {
	if g, _ := u.Overview.Arrival.Guarding(paneID, u.now); g && u.PaneAskCount(paneID, home) > 0 {
		u.Overview.Arrival.HeldAt = u.now
		return true
	}
	return false
}

func (u *UI) DisabledButtonFace(gtx layout.Context) layout.Dimensions {
	return disabledFace(u)(gtx)
}

func (u *UI) WalkConciergeAsks(gtx layout.Context) (asked int, folded bool) {
	asks := u.WalkAsks(gtx, uiview.ConciergePane, core.Agent{}, false, [uiview.SlotKinds]int8{}, uiview.PromptColumn)
	return len(asks.Items), asks.Folded
}

func (u *UI) ShownDialog() settingsview.SettingsDialog {
	if u.dialog == nil {
		return nil
	}
	return u.dialog
}

func (u *UI) SetDialog(d settingsview.SettingsDialog) {
	u.dialog = d.(*dialogState)
	if u.dialog.kind == uiview.DialogNone {
		u.stacked = slices.DeleteFunc(u.stacked, func(s stackedDialog) bool { return s.d.isDraft() })
	}
}

func (u *UI) NewDialog(kind uiview.DialogKind, target core.ID) settingsview.SettingsDialog {
	return &dialogState{kind: kind, target: target}
}

func (d *dialogState) isDraft() bool { return d != nil && d.draft != nil }

func (d *dialogState) IsDraft() bool { return d.isDraft() }

func (d *dialogState) inSheet() bool  { return settingsview.InSheetOf(d) }
func (d *dialogState) followSaveFor() { settingsview.FollowSaveForOf(d) }

func (d *dialogState) Kind() uiview.DialogKind                { return d.kind }
func (d *dialogState) SetKind(v uiview.DialogKind)            { d.kind = v }
func (d *dialogState) Target() core.ID                        { return d.target }
func (d *dialogState) SetTarget(v core.ID)                    { d.target = v }
func (d *dialogState) SpaceTab() uiview.SpaceTab              { return d.spaceTab }
func (d *dialogState) SetSpaceTab(v uiview.SpaceTab)          { d.spaceTab = v }
func (d *dialogState) Focused() bool                          { return d.focused }
func (d *dialogState) SetFocused(v bool)                      { d.focused = v }
func (d *dialogState) Unsaved() bool                          { return d.unsaved }
func (d *dialogState) SetUnsaved(v bool)                      { d.unsaved = v }
func (d *dialogState) Heading() string                        { return d.heading }
func (d *dialogState) SetHeading(v string)                    { d.heading = v }
func (d *dialogState) PlanText() string                       { return d.planText }
func (d *dialogState) SetPlanText(v string)                   { d.planText = v }
func (d *dialogState) CheckedPath() string                    { return d.checkedPath }
func (d *dialogState) SetCheckedPath(v string)                { d.checkedPath = v }
func (d *dialogState) RepoErr() string                        { return d.repoErr }
func (d *dialogState) SetRepoErr(v string)                    { d.repoErr = v }
func (d *dialogState) AgentToolsWas() bool                    { return d.agentToolsWas }
func (d *dialogState) SetAgentToolsWas(v bool)                { d.agentToolsWas = v }
func (d *dialogState) Draft() *settingsview.NewSpaceDraft     { return d.draft }
func (d *dialogState) SetDraft(v *settingsview.NewSpaceDraft) { d.draft = v }

func (d *dialogState) NameField() *widget.Editor              { return &d.name }
func (d *dialogState) PathField() *widget.Editor              { return &d.path }
func (d *dialogState) BodyList() *widget.List                 { return &d.bodyList }
func (d *dialogState) Repo() *worktree.Repo                   { return &d.repo }
func (d *dialogState) SaveFor() *uiview.SaveForChoice         { return &d.saveFor }
func (d *dialogState) Agent() *settingsview.AgentForm         { return &d.agent }
func (d *dialogState) AgentTools() *widget.Bool               { return &d.agentTools }
func (d *dialogState) Sandbox() *settingsview.SandboxForm     { return &d.sandbox }
func (d *dialogState) SandboxList() *widget.List              { return &d.sandboxList }
func (d *dialogState) Review() *settingsview.SpaceReviewForm  { return &d.review }
func (d *dialogState) MCP() *settingsview.SpaceMCPForm        { return &d.mcp }
func (d *dialogState) GitHub() *settingsview.SpaceGitHubForm  { return &d.github }
func (d *dialogState) Worktrees() *settingsview.WorktreesForm { return &d.worktrees }
func (d *dialogState) Move() *settingsview.MoveSpec           { return &d.move }

func (u *UI) SpaceTeamWaitLine(gtx layout.Context, d settingsview.SettingsDialog, sp core.Space) layout.Dimensions {
	return u.teamWaitLine(gtx, d.(*dialogState), sp)
}

func (u *UI) ConciergeInColumn() bool { return u.columnOf(uiview.TwConcierge) != nil }

func (u *UI) ReposKnown() bool { return u.repos != nil }

func (u *UI) InspectRepoAt(path string) (worktree.Repo, error) {
	repo, err := u.repos.Inspect(path)
	if err == nil && u.fsys != nil && worktree.IsHome(u.fsys, path, repo.Real) {
		return worktree.Repo{}, worktree.ErrHome
	}
	return repo, err
}

func (u *UI) AgentSourceSet() bool { return u.agentSrc != nil }

func (u *UI) InstalledAgentList() (list []core.FoundAgent, looked bool) {
	return u.agentSrc.InstalledAgents()
}

func (u *UI) RefreshInstalledAgents() {
	u.agentSrc.RefreshInstalledAgents()
	u.agentsLooked = u.now
}

func (u *UI) LangSourceSet() bool { return u.LangSrc != nil }

func (u *UI) SettingsLangStatus(wt core.ID, path string) lang.Status {
	return u.LangSrc.LangStatus(wt, path)
}

func (u *UI) InstallLangServer(langID string) { u.LangSrc.InstallServer(langID) }

func (u *UI) CheckLangServer(langID string) { u.LangSrc.CheckServer(langID) }

func (u *UI) LangDownloads() []lang.Download      { return u.LangSrc.LangRuntimes() }
func (u *UI) RemoveLangDownload(r server.Runtime) { u.LangSrc.RemoveRuntime(r) }

var toolSections = []rowSection{
	{name: "source", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine { return settingsview.ToolSourceLines(x) }},
	{name: "reach", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine { return u.ToolReachLines(x) }},
	{name: "why", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine { return u.ToolWhyLines(x) }},
}

func (u *UI) SetAccounts(s uiview.AccountsSource) { u.accountsSrc = s }

func (u *UI) SetSandbox(s settingsview.SandboxSource) { u.sandbox = s }

func (u *UI) SetSpaceConfig(s settingsview.SpaceConfigSource) { u.spaceConfig = s }

func (u *UI) SetSpaceSettings(s uiview.SpaceSettingsSource) { u.spaceSettings = s }

func (u *UI) NoteNetworkShut(pane core.ID, total int) {
	if u.networkShut == nil {
		u.networkShut = map[core.ID]int{}
	}
	u.networkShut[pane] = total
}

func (u *UI) WithStateOver(st *core.State, fn func()) {
	real := u.state
	u.state = st
	defer func() { u.state = real }()
	fn()
}

func (u *UI) WhileSettingsButton() *widget.Clickable { return &u.usageTab.SettingsButton }
