package settingsview

import (
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *SettingsView) SignInOf(pane core.ID) (core.MCPSignIn, bool) {
	for _, w := range u.State().MCP.SignIns {
		if w.Caller == pane {
			return w, true
		}
	}
	return core.MCPSignIn{}, false
}

func (u *SettingsView) ReadsOf(pane core.ID) []core.GitHubRead {
	var out []core.GitHubRead
	for _, r := range u.State().MCP.GitHubReads {
		if r.Caller == pane {
			out = append(out, r)
		}
	}
	return out
}

func (u *SettingsView) BarChord() string { return u.Hint(keymap.TerminalRerun) }

func (u *SettingsView) SignInBar(pane core.Pane, ag core.Agent, where string) uiview.SlotView {
	w, _ := u.SignInOf(pane.ID)
	return u.SignInBarOf(pane, ag, where, w)
}

func (u *SettingsView) SignInBarOf(pane core.Pane, ag core.Agent, where string, w core.MCPSignIn) uiview.SlotView {
	id := "mcp-sign-in-bar:" + string(pane.ID)
	who := ag.Name
	if who == "" {
		who = "the agent"
	}
	call := who + "'s call waits."
	if w.CallGone {
		call = who + "'s call ended: your answer goes to it as a message."
	}
	v := uiview.SlotView{Strip: id, Accent: theme.Batch, Icon: u.Icons().Lock, IconInk: theme.Batch, TextID: id,
		Text: w.Server + " needs a sign-in to bento. " + call, Ink: theme.Text}
	again := ""
	if w.Again {
		v.Text, again = w.Server+" needs a sign-in again. "+call, "the one bento kept couldn't be renewed"
	}
	waits := who + "'s call waits"
	if w.CallGone {
		waits = who + "'s call ended"
	}
	v.Note = uiview.JoinNonEmpty(" · ", again, u.AskedAgo(w.At))
	run := u.SignInViewOf(w.URL, w.Server, u.Now())
	ctl := u.SignInControlsOf(where + string(pane.ID) + " " + w.URL)
	ctl.Note(u.Now(), run.Main)
	main := uiview.StripAction{Id: "btn:mcp-bar-sign-in:" + w.Server, Label: run.Main, Primary: true, Chord: u.BarChord(), Tip: uiview.SignInTip, Busy: run.Busy, Keeps: true, Do: func() {
		u.SignInPress(ctl, run, u.Now())
	}}
	switch run.Run.Step {
	case mcp.SignInFinding, mcp.SignInWaiting:
		v.Loading, v.Text = true, run.Words
		v.Note = uiview.JoinNonEmpty(" · ", run.Detail, waits)
		if run.Run.OpenErr != "" {
			v.NoteInk = uiview.SbAmber()
		}
		v.Keeps = true
		v.MenuID = "mcp-sign-in-more:" + string(pane.ID)
		v.Menu = func() []menus.MenuItem {
			return []menus.MenuItem{{Id: "mcp-bar-cancel-sign-in:" + w.Server, Label: uiview.CancelSignInLabel, Action: func() {
				if u.McpSrc != nil {
					u.McpSrc.CancelMCPSignIn(w.URL)
					u.WakeAt(u.Now())
				}
			}}}
		}
	case mcp.SignInFailed:
		v.Text, v.IconInk, v.Accent = w.Server+"'s sign-in didn't finish: "+kit.LowerFirst(run.Run.Err), SbRed(), SbRed()
		v.Note = uiview.JoinNonEmpty(" · ", who+" was told why")
	case mcp.SignInTimedOut:
		v.Text, v.IconInk, v.Accent = run.Run.Err, uiview.SbAmber(), uiview.SbAmber()
		v.Note = uiview.JoinNonEmpty(" · ", who+" was told why")
	case mcp.SignInCancelled:
		v.Text = run.Run.Err + " " + w.Server + " still needs a sign-in; " + waits + "."
	}
	if run.Run.Step == mcp.SignInWaiting {
		main.Id, main.Tip = "btn:mcp-bar-open-again:"+w.Server, uiview.OpenAgainTip
	}
	dontUse := uiview.StripAction{Id: "btn:mcp-dont-use:" + w.Server, Label: "Don't Use It", Tip: "The call goes on without " + w.Server + "; the next call asks again.", Do: func() {
		u.Sink().Push(core.DismissMCPSignIn{Caller: pane.ID, URL: w.URL})
	}}
	if ask := u.appAsk(w.URL); ask.Needed {
		f := u.ownAppOf(ownAppAskKey+w.URL, ask)
		switch run.Run.Step {
		case mcp.SignInWaiting:
			if ask.Google {
				v.Rows = u.GoogleErrorRows(w.URL, ask, f)
			}
		case mcp.SignInFinding:
		default:
			v.Rows = u.OwnAppRows(w.URL, w.Server, who, ask, f)
			main.Label = ownAppSignInLabel(ask)
			main.Do = func() { u.signInWithApp(ctl, run, w.URL, f) }
		}
		dismiss := dontUse.Do
		dontUse.Do = func() {
			u.forgetOwnApp(ownAppAskKey + w.URL)
			dismiss()
		}
	}
	v.Actions = []uiview.StripAction{dontUse, main}
	if run.Link != "" {
		copyLink := uiview.StripAction{Id: "btn:mcp-bar-copy-link:" + w.Server, Label: u.CopyLinkWords(ctl, u.Now()), Tip: uiview.CopyLinkTip, Keeps: true, Do: func() {
			u.SetPendingCopy(run.Link)
			ctl.Copied = u.Now()
			u.WakeAt(u.Now())
		}}
		v.Actions = []uiview.StripAction{copyLink, dontUse, main}
	}
	return v
}

func (u *SettingsView) AskedAgo(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	d := u.Now().Sub(at)
	step := agoStep(d)
	u.WakeAt(at.Add((d/step + 1) * step))
	return "asked " + uiview.AgoWords(d)
}

func (u *SettingsView) CallGoneWords(r core.GitHubRead) string {
	if !r.CallGone {
		return ""
	}
	if r.Caller == core.CallerConcierge {
		return "its call ended: its next call gets your answer"
	}
	return "its call ended: your answer goes to " + kit.CmpOr(u.PaneAgentName(core.Pane{ID: r.Caller}), "the agent") + " as a message"
}

func (u *SettingsView) SignInFromBar(w core.MCPSignIn) {
	if u.McpSrc == nil {
		return
	}
	if ask := u.appAsk(w.URL); ask.Needed && !u.McpSrc.MCPSignIn(w.URL).Active() {
		u.McpSrc.SignInMCPWith(w.URL, u.ownAppOf(ownAppAskKey+w.URL, ask).app())
		return
	}
	u.McpSrc.SignInMCP(w.URL)
}

const ownAppAskKey = "ask:"

func (u *SettingsView) BarPrimary(paneID core.ID) bool {
	if paneID == core.CallerConcierge {
		if u.AskPrimary(paneID, uiview.PromptColumn) {
			return true
		}
		return u.McpPrimary(paneID, uiview.PromptColumn)
	}
	_, _, pane, ok := u.State().Pane(paneID)
	if !ok {
		return false
	}
	home := uiview.PromptPane
	if u.OverviewInside() && u.State().InFront() == paneID {
		home = uiview.PromptOverview
		if u.OverviewArrivalHolds(paneID, home) {
			return true
		}
	}
	if u.AskPrimary(paneID, home) {
		return true
	}
	if u.PaneAskCount(paneID, home) > 0 {
		if home == uiview.PromptPane {
			return true
		}
		ag, ok := u.State().AgentForPane(paneID)
		_, result := u.State().ResultOf(ag.ID)
		return !ok || ag.Status == core.Working || !result
	}
	ag, hasAgent := u.State().AgentForPane(paneID)
	urg, _ := u.SlotBars(u.Now(), pane, ag, hasAgent)
	var buf [uiview.SlotKinds]uiview.SlotKind
	order := u.RowOrder(pane, ag, urg, buf[:0])
	if len(order) == 0 {
		return false
	}
	switch order[0] {
	case uiview.SlotSignIn:
		if w, ok := u.SignInOf(paneID); ok {
			u.SignInFromBar(w)
			return true
		}
	case uiview.SlotHold:
		return u.HoldBarPrimary(pane, ag)
	}
	return false
}

func (u *SettingsView) PromptInFront(paneID core.ID) bool {
	if paneID == core.CallerConcierge {
		return u.McpWaitOf(paneID) == uiview.McpWaitPrompt
	}
	if u.OverviewInside() && u.State().InFront() == paneID {
		return false
	}
	return u.PaneAskDrawnLast(paneID, uiview.PromptPane)
}

func agoStep(d time.Duration) time.Duration {
	switch {
	case d < time.Minute:
		return 10 * time.Second
	case d < time.Hour:
		return time.Minute
	}
	return time.Hour
}
