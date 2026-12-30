package ui

import (
	"slices"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

const (
	noFileInFront     = "No file in front: open one in the editor first"
	noMarkdownInFront = "No Markdown file in front: open one in the editor first"
	noDiffInFront     = "No diff in front: open a changed file from Commit or Branch first"
	noFilesToStep     = "No list of changed files to step through: open Commit or Branch first"
	overviewNotOpen   = "The Overview isn't open"
	nothingToCopy     = "Nothing in front to copy"
	nothingToSelect   = "Nothing in front to select"
	nothingToSearch   = "Nothing in front to search"
	notInFilters      = "The keyboard isn't in a list that filters: Commit, Branch, Pull Requests, Files, Spaces or Agents"
)

var scopeOf = func() map[keymap.Action]keymap.Scope {
	out := make(map[keymap.Action]keymap.Scope, len(keymap.Actions))
	for _, info := range keymap.Actions {
		out[info.ID] = info.Scope
	}
	return out
}()

var paneOnly = map[keymap.Action]bool{
	keymap.NextChange: true, keymap.PreviousChange: true, keymap.NextUnseen: true, keymap.PreviousUnseen: true,
	keymap.DiffExpandAll: true, keymap.CommentOnLines: true, keymap.DiffRevert: true, keymap.AgentBeside: true,
}

var notEditors = map[keymap.Action]bool{keymap.AgentInfoInEditor: true}

var terminalActions = map[keymap.Action]bool{
	keymap.TerminalCopy: true, keymap.TerminalPaste: true, keymap.TerminalSelAll: true, keymap.TerminalClear: true,
	keymap.TerminalFind: true, keymap.TerminalRerun: true, keymap.PromptKeys: true,
}

func (u *UI) frontTerminal() (pane core.ID, name uiview.Named, t uiview.Terminal) {
	if u.shells == nil {
		return "", name, nil
	}
	of := func(id core.ID) (core.ID, uiview.Named, uiview.Terminal) {
		name := uiview.ConciergeNamed
		if id != core.CallerConcierge {
			tab, ok := u.state.TabOfPane(id)
			if !ok {
				return "", uiview.Named{}, nil
			}
			name = uiview.NameOfTab(tab)
		}
		return id, name, u.shells(id)
	}
	tab, ok := u.state.ActiveTab()
	switch {
	case u.focusArea == uiview.AreaConcierge:
		return of(core.CallerConcierge)
	case u.focusArea == uiview.AreaTerminal:
		tab, ok = u.state.TerminalTabActive()
	case u.OverviewOpen() || u.Overview.Opening:
		if id := u.state.InFront(); id != "" {
			return of(id)
		}
		return "", name, nil
	default:
		if v, _, card, ship := u.ShipTabView(); ship && v == core.ShipViewTerminal {
			return of(card.Caller)
		}
	}
	if !ok || len(tab.Panes) == 0 || !core.Splittable(tab.Active().Kind) {
		return "", name, nil
	}
	return of(tab.Active().ID)
}

func (u *UI) terminalInPage() (pane core.ID, name uiview.Named, t uiview.Terminal) {
	if u.OverviewOpen() || u.Overview.Opening {
		return "", name, nil
	}
	return u.frontTerminal()
}

func (u *UI) runOnTerminal(gtx layout.Context, a keymap.Action) {
	pane, name, t := u.frontTerminal()
	if t == nil || u.Term.ActionWhy(&u.WindowView, pane, t, name, a) != "" {
		return
	}
	if a == keymap.PromptKeys {
		u.main.refocus, u.terminal.refocus = false, false
	}
	u.Term.RunIn(&u.WindowView, gtx, pane, t, a)
}

func (u *UI) viewWhy(a keymap.Action, t actionTarget, stays bool) (no core.Notice, its bool) {
	say := func(why string) (core.Notice, bool) { return core.Notice{Title: why}, true }
	switch a {
	case keymap.ShipApprove, keymap.ShipSendBack, keymap.ShipSendBackNote, keymap.ShipView, keymap.ShipNextStep, keymap.ShipPreviousStep:
		return say(u.shipWhy(a, t))
	case keymap.FilterFiles, keymap.FilterAgents:
		return say(u.filterWhy(stays))
	case keymap.EditCopy, keymap.EditSelectAll, keymap.FindInPage:
		return u.paneTextWhy(a, t), true
	}
	if terminalActions[a] {
		pane, name, term := u.frontTerminal()
		if term == nil {
			return say(noTerminalInFront)
		}
		return say(u.Term.ActionWhy(&u.WindowView, pane, term, name, a))
	}
	switch scopeOf[a] {
	case keymap.Overview:
		if !u.OverviewOpen() && !u.Overview.Opening {
			return say(overviewNotOpen)
		}
		return say(u.Overview.ActionWhy(&u.WindowView, a))
	case keymap.Editor, keymap.Markdown:
		if notEditors[a] {
			return core.Notice{}, false
		}
		return u.editorWhy(a), true
	case keymap.Diff:
		why, its := u.diffWhy(a, t)
		return core.Notice{Title: why}, its
	}
	return core.Notice{}, false
}

func (u *UI) editorWhy(a keymap.Action) core.Notice {
	if tab, ok := u.state.ActiveTab(); ok && a == keymap.EditorPinTab && tab.Kind() == core.PaneLogs {
		if tab.Active().Pinned {
			return core.Notice{Title: uiview.NameOfTab(tab).First + " is kept open already"}
		}
		return core.Notice{}
	}
	st, _, ok := u.ActiveEditor()
	switch {
	case scopeOf[a] == keymap.Markdown && (!ok || !core.IsMarkdownPath(st.Path)):
		return core.Notice{Title: noMarkdownInFront}
	case !ok:
		return core.Notice{Title: noFileInFront}
	}
	return u.Code.ActionWhy(&u.CodeView, st, a)
}

func (u *UI) diffWhy(a keymap.Action, t actionTarget) (why string, its bool) {
	if v, wt, card, ok := u.ShipTabView(); ok && !u.OverviewOpen() && uiview.ShipTabOpen(card) && v != core.ShipViewTerminal {
		if v != core.ShipViewChanges || u.ShipStepPaneShown(uiview.HomeShip, card) {
			switch {
			case a == keymap.MarkReviewed && v == core.ShipViewChanges:
				return "", true
			case a == keymap.CommentOnLines && u.GhSelectionPrev.Any():
				return "", true
			case a == keymap.CommentOnLines && core.IsShipCaller(card.Caller):
				return noAgentWaits(wt), true
			case a == keymap.CommentOnLines:
				return "", true
			}
			return noDiffInFront, true
		}
		if a == keymap.NextFile || a == keymap.PreviousFile || a == keymap.MarkReviewed {
			return "", true
		}
	}
	v, shown := u.diffHere()
	shown = shown && t.hasWt && v.Path != ""
	switch {
	case a == keymap.NextFile || a == keymap.PreviousFile:
		if _, files := u.Overview.FilesWorktree(&u.WindowView); files {
			return "", true
		}
		switch {
		case u.StepsFiles(t.wt):
			return "", true
		case shown:
			return noFilesToStep, true
		}
		return noDiffInFront, true
	case !paneOnly[a]:
		return "", false
	case !shown:
		return noDiffInFront, true
	}
	return v.ActionWhy(&u.CodeView, t.wt, a), true
}

func (u *UI) StepsFiles(wt core.Worktree) bool {
	if tab, ok := u.state.ActiveTab(); ok && tab.Kind() == core.PaneCommit {
		return len(u.CommitTreeFiles(tab.Active().Commit)) > 0
	}
	return u.HasFilesToStep(wt)
}

func (u *UI) paneTextWhy(a keymap.Action, t actionTarget) core.Notice {
	say := func(why string) core.Notice { return core.Notice{Title: why} }
	if pane, name, term := u.terminalInPage(); term != nil {
		return say(u.Term.ActionWhy(&u.WindowView, pane, term, name, a))
	}
	diff, shown := u.overviewDiff()
	if !shown {
		if st, _, ok := u.ActiveEditor(); ok {
			return u.Code.ActionWhy(&u.CodeView, st, a)
		}
		diff, shown = u.diffHere()
	}
	switch {
	case shown && diff.Path != "":
		return say(diff.ActionWhy(&u.CodeView, t.wt, a))
	case a == keymap.EditCopy:
		return say(nothingToCopy)
	case a == keymap.EditSelectAll:
		if u.md.AnyHovered() {
			return core.Notice{}
		}
		return say(nothingToSelect)
	case t.hasTab && len(t.tab.Panes) > 0 && u.pageFind(t.tab) != nil:
		return core.Notice{}
	}
	return say(nothingToSearch)
}

func (u *UI) filterWhy(stays bool) string {
	if _, _, ok := u.focusedTreeFilter(); ok && (u.focusArea != uiview.AreaOverview || stays) {
		return ""
	}
	if u.focusArea == uiview.AreaPulls && u.Prs.ListFrame == u.Prs.Frame {
		return ""
	}
	return notInFilters
}

func shipTabOf(wt core.Worktree) string { return wt.DisplayName() + "'s Ship tab" }

func noAgentWaits(wt core.Worktree) string {
	return "No agent waits on the proposal in " + shipTabOf(wt)
}

func (u *UI) shipWhy(a keymap.Action, t actionTarget) string {
	if a == keymap.ShipSendBackNote {
		if _, ok := u.sendBackCardHere(); ok {
			return ""
		}
	}
	steps := a == keymap.ShipNextStep || a == keymap.ShipPreviousStep
	if u.OverviewOpen() || u.Overview.Opening {
		_, files := u.Overview.FilesWorktree(&u.WindowView)
		switch {
		case steps && files:
			return ""
		case steps:
			return "No card's steps are in front in the Overview"
		case a == keymap.ShipApprove || a == keymap.ShipSendBack:
			if u.Overview.Decides(&u.WindowView, a == keymap.ShipSendBack) {
				if a == keymap.ShipSendBack {
					return u.cardSendWhy()
				}
				return ""
			}
			return "Nothing is waiting for an answer in the Overview"
		case u.OverviewInside() && a == keymap.ShipSendBackNote:
			return "No agent waits on the card in front in the Overview"
		case u.OverviewInside():
			if u.Overview.HasViews(&u.WindowView) {
				return ""
			}
			return windowview.OneView
		}
	}
	if !t.hasSpace {
		return NoSpaceWhy
	}
	if !t.hasWt {
		return "No worktree is open in " + t.sp.Name + ": open one in Spaces"
	}
	if !t.hasTab || t.tab.Kind() != core.PaneShip {
		if slices.ContainsFunc(t.wt.Tabs, func(tab core.Tab) bool { return tab.Kind() == core.PaneShip }) {
			return shipTabOf(t.wt) + " isn't in front"
		}
		return shipTabOf(t.wt) + " isn't open"
	}
	card, ok := u.state.ShipShown(t.wt.ID)
	if a == keymap.ShipView {
		if !ok {
			return shipTabOf(t.wt) + " has no proposal to show"
		}
		if len(u.ShipViews(card)) < 2 {
			return shipTabOf(t.wt) + " has one view"
		}
		return ""
	}
	if !ok || !card.Open() {
		return "Nothing is waiting for an answer in " + shipTabOf(t.wt)
	}
	if steps {
		if v, _, _, _ := u.ShipTabView(); v != core.ShipViewChanges {
			return shipTabOf(t.wt) + " shows the terminal: its steps are in the Steps view"
		}
		return ""
	}
	return u.shipAnswerWhy(a, t.wt, card)
}

func (u *UI) cardSendWhy() string {
	card, ok := u.Overview.NotesCard(&u.WindowView)
	if !ok {
		if u.McpWaitOf(u.state.InFront()) == uiview.McpWaitSignIn {
			return ""
		}
		return "The card in front in the Overview takes no notes"
	}
	_, notes := u.CardBatch(card)
	if open, _ := u.NoteComposer(); open || notes > 0 || card.IsShip() && shipview.ShipBypasses(card) {
		return ""
	}
	return noNotesInBatch
}

func (u *UI) shipAnswerWhy(a keymap.Action, wt core.Worktree, card core.ApprovalCard) string {
	own, notes := core.IsShipCaller(card.Caller), 0
	if !own {
		_, notes = u.CardBatch(card)
	}
	switch {
	case a == keymap.ShipSendBackNote && card.Revising():
		return uiview.UpperFirst(core.RevisingBlocked)
	case a == keymap.ShipSendBackNote:
		return noAgentWaits(wt)
	case notes > 0:
		return ""
	case a == keymap.ShipSendBack && !shipview.ShipBypasses(card):
		if own {
			return noAgentWaits(wt)
		}
		return noNotesInBatch
	}
	return uiview.UpperFirst(u.state.ShipBlocked(card))
}
