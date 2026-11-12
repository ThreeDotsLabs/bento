package ui

import (
	"strconv"
	"strings"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) signInOf(pane core.ID) (core.MCPSignIn, bool) {
	for _, w := range u.state.MCP.SignIns {
		if w.Caller == pane {
			return w, true
		}
	}
	return core.MCPSignIn{}, false
}

func (u *UI) readsOf(pane core.ID) []core.GitHubRead {
	var out []core.GitHubRead
	for _, r := range u.state.MCP.GitHubReads {
		if r.Caller == pane {
			out = append(out, r)
		}
	}
	return out
}

func (u *UI) barChord() string { return u.hint(keymap.TerminalRerun) }

func (u *UI) signInBar(pane core.Pane, ag core.Agent, where string) slotView {
	w, _ := u.signInOf(pane.ID)
	id := "mcp-sign-in-bar:" + string(pane.ID)
	who := ag.Name
	if who == "" {
		who = "the agent"
	}
	call := who + "'s call waits."
	if w.CallGone {
		call = who + "'s call ended: your answer goes to it as a message."
	}
	v := slotView{strip: id, accent: theme.Batch, icon: u.icons.lock, iconInk: theme.Batch, textID: id,
		text: w.Server + " needs a sign-in to bento. " + call, ink: theme.Text}
	again := ""
	if w.Again {
		v.text, again = w.Server+" needs a sign-in again. "+call, "the one bento kept couldn't be renewed"
	}
	waits := who + "'s call waits"
	if w.CallGone {
		waits = who + "'s call ended"
	}
	n := 0
	for _, x := range u.state.MCP.SignIns {
		if x.Caller == pane.ID {
			n++
		}
	}
	more := ""
	if n > 1 {
		more = plural(n-1, "another server waits too", "more servers wait too")
	}
	v.note = joinNonEmpty(" · ", again, u.askedAgo(w.At), more)
	run := u.signInViewOf(w.URL, w.Server, u.now)
	ctl := u.signInControlsOf(where + string(pane.ID) + " " + w.URL)
	ctl.note(u.now, run.main)
	main := stripAction{id: "btn:mcp-bar-sign-in:" + w.Server, label: run.main, primary: true, chord: u.barChord(), tip: signInTip, busy: run.busy, keeps: true, do: func() {
		u.signInPress(ctl, run, u.now)
	}}
	switch run.run.Step {
	case mcp.SignInFinding, mcp.SignInWaiting:
		v.loading, v.text = true, run.words
		v.note = joinNonEmpty(" · ", run.detail, waits, more)
		if run.run.OpenErr != "" {
			v.noteInk = sbAmber()
		}
		v.keeps = true
		v.menuID = "mcp-sign-in-more:" + string(pane.ID)
		v.menu = func() []menuItem {
			return []menuItem{{id: "mcp-bar-cancel-sign-in:" + w.Server, label: cancelSignInLabel, action: func() {
				if u.mcpSrc != nil {
					u.mcpSrc.CancelMCPSignIn(w.URL)
					u.wakeAt(u.now)
				}
			}}}
		}
	case mcp.SignInFailed:
		v.text, v.iconInk, v.accent = w.Server+"'s sign-in didn't finish: "+lowerFirst(run.run.Err), sbRed(), sbRed()
		v.note = joinNonEmpty(" · ", who+" was told why", more)
	case mcp.SignInTimedOut:
		v.text, v.iconInk, v.accent = run.run.Err, sbAmber(), sbAmber()
		v.note = joinNonEmpty(" · ", who+" was told why", more)
	case mcp.SignInCancelled:
		v.text = run.run.Err + " " + w.Server + " still needs a sign-in; " + waits + "."
	}
	if run.run.Step == mcp.SignInWaiting {
		main.id, main.tip = "btn:mcp-bar-open-again:"+w.Server, openAgainTip
	}
	dontUse := stripAction{id: "btn:mcp-dont-use:" + w.Server, label: "Don't Use It", tip: "The call goes on without " + w.Server + "; the next call asks again.", do: func() {
		u.sink.Push(core.DismissMCPSignIn{Caller: pane.ID, URL: w.URL})
	}}
	v.actions = []stripAction{dontUse, main}
	if run.link != "" {
		copyLink := stripAction{id: "btn:mcp-bar-copy-link:" + w.Server, label: u.copyLinkWords(ctl, u.now), tip: copyLinkTip, keeps: true, do: func() {
			u.pendingCopy, ctl.copied = run.link, u.now
			u.wakeAt(u.now)
		}}
		v.actions = []stripAction{copyLink, dontUse, main}
	}
	return v
}

func (u *UI) askedAgo(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	d := u.now.Sub(at)
	step := agoStep(d)
	u.wakeAt(at.Add((d/step + 1) * step))
	return "asked " + agoWords(d)
}

func (u *UI) callGoneWords(r core.GitHubRead) string {
	if !r.CallGone {
		return ""
	}
	if r.Caller == core.CallerConcierge {
		return "its call ended: its next call gets your answer"
	}
	return "its call ended: your answer goes to " + cmpOr(u.paneAgentName(core.Pane{ID: r.Caller}), "the agent") + " as a message"
}

func joinNonEmpty(sep string, parts ...string) string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, sep)
}

func (u *UI) signInFromBar(w core.MCPSignIn) {
	if u.mcpSrc != nil {
		u.mcpSrc.SignInMCP(w.URL)
	}
}

func readWords(r core.GitHubRead) string {
	return "Read " + r.Area.Reading() + " of " + r.What
}

func readFacts(r core.GitHubRead) string {
	if !r.Seen {
		return ""
	}
	w := "public"
	if r.Private {
		w = "private"
	}
	if r.SameOwner() {
		w += " · same owner as this space"
	}
	return w
}

func leakWords(r core.GitHubRead) string {
	return "private · could reach a public PR (" + r.Target + ")"
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func (u *UI) barPrimary(paneID core.ID) bool {
	if paneID == core.CallerConcierge {
		return u.mcpPrimary(paneID, promptColumn)
	}
	_, _, pane, ok := u.state.Pane(paneID)
	if !ok {
		return false
	}
	ag, hasAgent := u.state.AgentForPane(paneID)
	urg, _ := u.slotBars(u.now, pane, ag, hasAgent)
	switch u.term.state(paneID).slot.pick(urg) {
	case slotSignIn:
		if w, ok := u.signInOf(paneID); ok {
			u.signInFromBar(w)
			return true
		}
	case slotPrompt:
		return u.promptAllowOnce(paneID, promptPane)
	}
	return false
}

func (u *UI) promptInFront(paneID core.ID) bool {
	if paneID == core.CallerConcierge {
		return u.mcpWaitOf(paneID) == mcpWaitPrompt
	}
	_, _, pane, ok := u.state.Pane(paneID)
	if !ok {
		return false
	}
	ag, hasAgent := u.state.AgentForPane(paneID)
	urg, _ := u.slotBars(u.now, pane, ag, hasAgent)
	return u.term.state(paneID).slot.pick(urg) == slotPrompt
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

func agoWords(d time.Duration) string {
	switch {
	case d < 10*time.Second:
		return "just now"
	case d < time.Minute:
		return strconv.Itoa(int(d/(10*time.Second))*10) + " s ago"
	case d < time.Hour:
		return strconv.Itoa(int(d/time.Minute)) + " min ago"
	}
	return strconv.Itoa(int(d/time.Hour)) + " h ago"
}
