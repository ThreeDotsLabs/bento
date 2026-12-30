package windowview

import (
	"fmt"
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const nothingInTerminal = "Nothing selected in the terminal"

func (v *TermPane) RunIn(u *WindowView, gtx layout.Context, pane core.ID, t uiview.Terminal, a keymap.Action) {
	st := v.State(pane)
	switch a {
	case keymap.TerminalCopy, keymap.EditCopy:
		v.copyOrAsk(gtx, st, t)
	case keymap.TerminalPaste:
		v.pasteChosen(gtx, st)
	default:
		v.runAction(u, gtx, st, t, a)
	}
}

func (v *TermPane) pasteChosen(gtx layout.Context, st *TermTag) {
	v.requestPaste(gtx, st)
	st.pasteSays = true
}

func (v *TermPane) ActionWhy(u *WindowView, pane core.ID, t uiview.Terminal, name uiview.Named, a keymap.Action) string {
	switch a {
	case keymap.TerminalCopy, keymap.EditCopy:
		if text, ok := t.SelectionText(); (!ok || text == "") && !t.Modes().MouseReport {
			return nothingInTerminal
		}
	case keymap.TerminalClear:
		if t.Modes().AltScreen {
			return "The program in " + name.In + " fills the screen: there is no buffer to clear"
		}
	case keymap.TerminalRerun:
		return v.barWhy(u, pane, t, name)
	case keymap.PromptKeys:
		if !v.State(pane).PasteAsk.shown() && u.askCount(pane) == 0 {
			return "No permission prompt is waiting in " + name.In
		}
	}
	return ""
}

func (v *TermPane) barWhy(u *WindowView, pane core.ID, t uiview.Terminal, name uiview.Named) string {
	st := v.State(pane)
	if _, _, p, ok := u.State().PaneHome(pane); ok {
		switch {
		case rerunShown(*p, t) && st.Rerun.line == p.Rerun.Line:
			if p.PasswordPrompt {
				return name.First + " waits for the password prompt to end"
			}
			return ""
		case pastBentoShown(*p) && primaryOf(*p.PastBento) != pastBentoNone:
			return ""
		}
	}
	if st.LineTyped && u.PromptInFront(pane) {
		return "A line is typed in " + name.In + ": use Answer the Permission Prompt with the Keyboard"
	}
	if u.BarTakesReturn(pane) || pane == u.State().InFront() && u.Overview.doneWould(u, pane) {
		return ""
	}
	return "No bar with a button is waiting in " + name.In
}

const (
	noCardInFront = "No card is in front in the Overview"
	cardInFront   = "A card is in front in the Overview: put it back with Back to Board first"
	noTileChosen  = "Nothing is selected in the Overview: select a tile first"
)

func (v *OverviewView) ActionWhy(u *WindowView, a keymap.Action) string {
	inside := u.OverviewInside()
	switch a {
	case keymap.OverviewStepIn:
		_, tile := v.Board.selectedTile(u)
		switch {
		case inside && !v.Deck.pausing(u.State().InFront()) && !u.ReplyWaitsForReturn():
			return "A card is in front in the Overview already"
		case !inside && !tile && !v.Board.onStack(u):
			return v.noTileWhy()
		}
	case keymap.OverviewPutDown, keymap.OverviewPrevious, keymap.OverviewPreviousPrefix, keymap.PreviousBlocked:
		if !inside {
			return noCardInFront
		}
	case keymap.OverviewNext, keymap.OverviewNextPrefix, keymap.NextBlocked:
		if !inside && !v.stack.shows(u, v) {
			return "No card waits in the Overview"
		}
	case keymap.OverviewOpenTab, keymap.OverviewHide, keymap.OverviewClose:
		switch v.target(u) {
		case "":
			return v.noTileWhy()
		case core.CallerConcierge:
			return "The Concierge is in front in the Overview: it has no tab and no tile"
		}
	case keymap.OverviewDone:
		return v.doneWhy(u)
	case keymap.OverviewDoneAll:
		if len(v.finished(u)) == 0 {
			return "No finished agent waits in the Overview"
		}
	case keymap.OverviewResumeAll:
		var cut []core.Agent
		for _, ag := range u.State().Agents {
			if _, didnt := u.State().DidntStart(ag.PaneID); ag.Status == core.Interrupted && !ag.Resuming && !didnt {
				cut = append(cut, ag)
			}
		}
		if len(cut) == 0 {
			return "No interrupted agent to resume"
		}
		return uiview.ResumeOff(u.State(), cut)
	case keymap.OverviewQuickLook:
		_, shown := v.ShownOf(u.State().Overview.Selected)
		switch {
		case inside:
			return cardInFront
		case !v.Look.open() && !shown && !u.OverviewFilter().Active():
			return v.noTileWhy()
		}
	case keymap.OverviewFilter:
		if inside {
			return cardInFront
		}
	case keymap.OverviewUndo:
		if v.Undo.Next(u) == "" {
			return "Nothing to undo in the Overview"
		}
	case keymap.OverviewPin:
		if v.Balloons.toPin() == nil {
			return "No balloon of a sent message to pin in the Overview"
		}
	case keymap.OverviewZoomReset:
		return uiview.DefaultSizeWhy(u.State(), a)
	case keymap.OverviewView:
		switch {
		case !inside:
			return noCardInFront
		case !v.HasViews(u):
			return OneView
		}
	}
	return ""
}

const OneView = "The card in front in the Overview has one view"

func (v *OverviewView) noTileWhy() string {
	if len(v.Board.Shown) == 0 {
		return "No tile is on the Overview's board"
	}
	return noTileChosen
}

func (v *OverviewView) doneWhy(u *WindowView) string {
	front := u.State().InFront()
	switch _, agent := u.State().AgentForPane(front); {
	case front == "":
		return noCardInFront
	case v.FrontAsks(u) || v.doneWould(u, front):
		return ""
	case front == core.CallerConcierge:
		return "The Concierge has no finished turn to put away"
	case agent:
		return "The agent in front in the Overview has no finished turn to put away"
	}
	return "The shell in front in the Overview has no ended command to put away"
}

func (v *OverviewView) NotesCard(u *WindowView) (core.ApprovalCard, bool) {
	switch v.Cur.kind {
	case ovKindShip, ovKindCard, ovKindConcierge:
		return v.Cur.Card, !v.shipPRShows(u)
	}
	return core.ApprovalCard{}, false
}

func (v *OverviewView) doneWould(u *WindowView, pane core.ID) bool {
	if ag, ok := u.State().AgentForPane(pane); ok {
		_, result := u.State().ResultOf(ag.ID)
		return result
	}
	_, _, p, ok := u.State().Pane(pane)
	return ok && p.Ended.Mark()
}

func (u *WindowView) askHome(pane core.ID) uiview.PromptHome {
	if pane != core.CallerConcierge && u.OverviewInside() && u.State().InFront() == pane {
		return uiview.PromptOverview
	}
	return uiview.PromptHomeOf(pane)
}

func (u *WindowView) askCount(pane core.ID) int {
	w := u.Asks[uiview.PromptKey{Caller: pane, Home: u.askHome(pane)}]
	if w == nil {
		return 0
	}
	return len(w.Items)
}

func (u *WindowView) AskTakesReturn(pane core.ID) bool {
	home := u.askHome(pane)
	w := u.Asks[uiview.PromptKey{Caller: pane, Home: home}]
	if w == nil || len(w.Items) == 0 {
		return false
	}
	if w.Folded && !w.judgeable {
		return true
	}
	front := w.frontItem()
	switch front.Kind {
	case uiview.SlotPrompt:
		p, ok := u.PromptOf(pane, home, u.Now())
		return ok && !p.Leaks
	case uiview.SlotMCPNew, uiview.SlotScript:
		return true
	case uiview.SlotApproval:
		if card, ok := u.itemCard(front); ok && u.ApprovesOnAsk(card) {
			return true
		}
	case uiview.SlotRestart:
		if !w.Folded && !strings.HasPrefix(front.key, mcpRestartKey) && !u.Term.State(pane).KeepsRun() {
			return true
		}
	}
	_, _, p, ok := u.State().Pane(pane)
	if !ok {
		return false
	}
	ag, _ := u.State().AgentForPane(pane)
	main, ok := askMain(u.askViewOf(layout.Context{Now: u.Now()}, p, ag, front))
	return ok && main.Chord != "" && !main.Busy
}

func (u *WindowView) HoldBarTakesReturn(pane core.Pane, ag core.Agent) bool {
	for _, a := range u.holdBar(pane, ag).Actions {
		if a.Chord != "" {
			return true
		}
	}
	return false
}

func (st *TermTag) MarkForTest() string {
	return fmt.Sprint(st.Find.Open, st.pasteWait)
}

func (v *OverviewView) MarkForTest(u *WindowView) string {
	return fmt.Sprint(v.Look.Pane, len(v.Undo.steps), len(v.Balloons.List), v.Cards.view, v.Arrival.HeldAt, u.OverviewFilter().Open, u.Term.Refocus, u.AgentsSel.openAccounts)
}
