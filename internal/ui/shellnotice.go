package ui

import (
	"image"
	"image/color"
	"slices"
	"strconv"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type shellNote struct {
	ed                 widget.Editor
	open, focus, fresh bool
	agent              core.ID
	to                 menu
	filled             string
	seq                int
	send, cancel, who  widget.Clickable
}

type shellButtons struct {
	sendTo, again, openTab widget.Clickable
}

func (u *UI) shellNoteOf(pane core.ID) *shellNote {
	if u.shellNotes == nil {
		u.shellNotes = map[core.ID]*shellNote{}
	}
	n, ok := u.shellNotes[pane]
	if !ok {
		n = &shellNote{}
		n.ed.Submit = false
		u.shellNotes[pane] = n
	}
	return n
}

func (u *UI) shellNoteOpen(pane core.ID, seq int) bool {
	n := u.shellNoteOf(pane)
	if n.open && n.seq != seq {
		n.open, n.filled = false, ""
		n.ed.SetText("")
	}
	return n.open
}

func (u *UI) shellButtonsOf(id core.ID) *shellButtons {
	if u.shellBtns == nil {
		u.shellBtns = map[core.ID]*shellButtons{}
	}
	b, ok := u.shellBtns[id]
	if !ok {
		b = &shellButtons{}
		u.shellBtns[id] = b
	}
	return b
}

func (u *UI) shellAgents(pane core.ID) []core.Agent {
	_, wt, _, ok := u.state.Pane(pane)
	if !ok {
		return nil
	}
	var out []core.Agent
	for _, ag := range u.state.Agents {
		if ag.WorktreeID == wt.ID && ag.PaneID != "" {
			out = append(out, ag)
		}
	}
	slices.SortStableFunc(out, func(a, b core.Agent) int { return b.TurnAt.Compare(a.TurnAt) })
	return out
}

func (u *UI) shellSendLabel(pane core.ID) (label string, start bool) {
	n := u.shellNoteOf(pane)
	ags := u.shellAgents(pane)
	if len(ags) == 0 || n.fresh {
		return "Start claude on It…", true
	}
	name := ags[0].Name
	if ag, ok := u.state.Agent(n.agent); ok && slices.ContainsFunc(ags, func(a core.Agent) bool { return a.ID == ag.ID }) {
		name = ag.Name
	}
	return "Send to " + name + "…", false
}

func (u *UI) shellAgentItems(gtx layout.Context, pane core.ID, news *core.ShellNews) []menuItem {
	_, wt, _, _ := u.state.Pane(pane)
	n := u.shellNoteOf(pane)
	current := reviewTarget{agent: n.agent, newAgent: n.agent == ""}
	pick := func(id core.ID, fresh bool) { u.pickShellTarget(pane, news, id, fresh) }
	items := []menuItem{{id: "shell-note-to-head", label: "Agents in " + wt.DisplayName(), disabled: true}}
	for _, ag := range u.shellAgents(pane) {
		items = append(items, u.agentItem(gtx, ag, current, pick))
	}
	return append(items, menuItem{id: "agent-new", label: checkMark(current.newAgent) + "New claude in " + wt.DisplayName(), action: func() { pick("", true) }})
}

func (u *UI) pickShellTarget(pane core.ID, news *core.ShellNews, id core.ID, fresh bool) {
	n := u.shellNoteOf(pane)
	n.agent, n.fresh = id, fresh
	if news != nil && n.ed.Text() == n.filled {
		text := core.ShellSendText(pane, *news, !fresh)
		n.ed.SetText(text)
		n.ed.SetCaret(0, 0)
		n.filled = text
	}
	n.focus = true
}

func (u *UI) openShellNote(pane core.ID, news *core.ShellNews) {
	n := u.shellNoteOf(pane)
	if ags := u.shellAgents(pane); len(ags) > 0 && !n.fresh {
		if !slices.ContainsFunc(ags, func(a core.Agent) bool { return a.ID == n.agent }) {
			n.agent = ags[0].ID
		}
	} else {
		n.agent = ""
	}
	if news != nil && (n.seq != news.End.Seq || n.ed.Text() == n.filled) {
		text := core.ShellSendText(pane, *news, n.agent != "")
		if n.ed.Text() == n.filled || n.seq != news.End.Seq {
			n.ed.SetText(text)
			n.ed.SetCaret(0, 0)
		}
		n.filled, n.seq = text, news.End.Seq
	}
	n.open, n.focus = true, true
}

func (u *UI) shellNoteGo(pane core.ID, news *core.ShellNews) bool {
	n := u.shellNoteOf(pane)
	text := strings.TrimSpace(n.ed.Text())
	if text == "" {
		return false
	}
	_, wt, _, ok := u.state.Pane(pane)
	if !ok {
		return false
	}
	if _, ok := u.state.Agent(n.agent); !ok || n.agent == "" {
		if news != nil {
			call := core.ShellOutputCall(pane, news.End.Seq)
			text = strings.TrimSpace(strings.Join(slices.DeleteFunc(strings.Split(text, "\n"), func(l string) bool { return strings.Contains(l, call) }), "\n"))
		}
		u.sink.Push(core.NewTab{WorktreeID: wt.ID, Kind: core.PaneAgent, Prompt: text})
	} else {
		u.sink.Push(core.QueuePrompt{AgentID: n.agent, Text: text, At: u.now})
		if news != nil {
			u.sink.Push(core.GrantShellOutput{Grant: core.ShellGrant{AgentID: n.agent, PaneID: pane, Seq: news.End.Seq, Line: news.End.Line, End: news.End.End}})
		}
	}
	n.open, n.fresh = false, false
	n.ed.SetText("")
	n.filled = ""
	u.refocus = true
	return true
}

func (u *UI) shellNewsOf(pane core.ID) (*core.ShellNews, bool) {
	for i := range u.state.Pings {
		if p := &u.state.Pings[i]; p.Kind == core.PingShell && p.PaneID == pane && p.Shell != nil {
			return p.Shell, true
		}
	}
	sp, wt, p, ok := u.state.Pane(pane)
	if !ok || p.Ended == nil {
		return nil, false
	}
	n := &core.ShellNews{End: *p.Ended, Worktree: wt.DisplayName(), Shell: p.Ended.Shell}
	if p.InSandbox {
		n.Sandbox = sp.Sandbox.Type.Name()
	}
	return n, true
}

func (u *UI) goToPane(pane core.ID) {
	if u.overviewOpen() {
		u.overview.open(u, pane)
		return
	}
	tab, ok := u.state.TabOfPane(pane)
	if !ok {
		return
	}
	u.sink.Push(core.SelectTab{ID: tab.ID})
	u.sink.Push(core.FocusPane{PaneID: pane})
}

func (u *UI) shellPingInput(gtx layout.Context, p core.Ping) bool {
	b := u.shellButtonsOf(p.ID)
	ping := u.pingButtons(p.ID)
	switch {
	case b.sendTo.Clicked(gtx):
		ping.open.Clicked(gtx)
		u.openShellNote(p.PaneID, p.Shell)
		u.sink.Push(core.HoverPing{ID: p.ID, Hover: true, At: gtx.Now})
		return true
	case b.again.Clicked(gtx):
		ping.open.Clicked(gtx)
		u.sink.Push(core.ShellRunAgain{PaneID: p.PaneID})
		u.sink.Push(core.DismissPing{ID: p.ID})
		return true
	case b.openTab.Clicked(gtx):
		ping.open.Clicked(gtx)
		u.sink.Push(core.DismissPing{ID: p.ID})
		u.sink.Push(core.ShellEndHandled{PaneID: p.PaneID})
		u.sink.Push(core.SeeHistoryOf{Stack: p.Stack()})
		u.goToPane(p.PaneID)
		return true
	}
	if u.shellNoteOpen(p.PaneID, p.Shell.End.Seq) {
		ping.open.Clicked(gtx)
		return true
	}
	return false
}

func shellEndColour(n *core.ShellNews) color.NRGBA {
	switch {
	case n.Wait != "":
		return theme.Batch
	case n.End.Kind.Failure():
		return theme.PRClosed
	case n.End.Kind == core.EndPassed:
		return theme.PROpen
	case n.End.Kind == core.EndUnknown:
		return theme.TextFaint
	}
	return theme.TextDim
}

func shellEndGlyph(n *core.ShellNews) string {
	switch {
	case n.Wait != "":
		return "?"
	case n.End.Kind.Failure():
		return "✕"
	case n.End.Kind == core.EndPassed:
		return "✓"
	}
	return "–"
}

func shellDiscWord(n *core.ShellNews) string {
	switch {
	case n.Wait != "":
		return "waiting"
	case n.End.Kind.Failure():
		return "failure"
	case n.End.Kind == core.EndPassed:
		return "passed"
	case n.End.Kind == core.EndUnknown:
		return "unknown"
	}
	return "plain"
}

func (u *UI) shellDisc(gtx layout.Context, n *core.ShellNews) layout.Dimensions {
	size := gtx.Dp(16)
	sz := image.Pt(size, size)
	fillEllipse(gtx, image.Rectangle{Max: sz}, shellEndColour(n))
	g := u.label(theme.FontUIBold, theme.TextSizeSmall, theme.TextOnAccent, shellEndGlyph(n))
	cgtx := gtx
	cgtx.Constraints = layout.Exact(sz)
	layout.Center.Layout(cgtx, g.Layout)
	return layout.Dimensions{Size: sz}
}

func (u *UI) shellNotice(gtx layout.Context, p core.Ping) layout.Dimensions {
	pb := u.pingButtons(p.ID)
	n := p.Shell
	id := string(p.ID)
	noteOpen := n.Wait == "" && u.shellNoteOpen(p.PaneID, n.End.Seq)
	acts := pb.open.Hovered() || noteOpen
	return pb.open.Layout(gtx, labelled("ping:"+id, func(gtx layout.Context) layout.Dimensions {
		return u.surface(gtx, 8, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 10, Bottom: 10, Left: 12, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				children := []layout.FlexChild{
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.shellHead(gtx, p, &pb.close) }),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 24, Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.shellSub(gtx, p) })
					}),
				}
				if n.Wait == "" && len(n.End.Rows) > 0 {
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 24, Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.shellRows(gtx, id, n.End) })
					}))
				}
				if n.Wait == "" && n.End.Why != "" {
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						why := n.End.Why
						if n.End.Kind == core.EndUnknown {
							why = upperFirst(why)
						}
						l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, why)
						l.MaxLines = 0
						return layout.Inset{Left: 24, Top: 6}.Layout(gtx, u.area("shell-why:"+id, l.Layout))
					}))
				}
				if noteOpen {
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 24, Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.shellNoteField(gtx, p.PaneID, n) })
					}))
				} else if acts {
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 24, Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.shellActs(gtx, p) })
					}))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			})
		})
	}))
}

func (u *UI) shellHead(gtx layout.Context, p core.Ping, close *widget.Clickable) layout.Dimensions {
	n := p.Shell
	id := string(p.ID)
	verdict, code := n.End.Verdict(), n.End.CodeWord()
	if n.Wait != "" {
		verdict, code = "may be waiting", ""
		if pane, ok := u.paneOf(p.PaneID); ok && pane.Waiting != nil {
			code = "quiet " + shortDuration(u.now.Sub(pane.Waiting.Since)+core.ShellQuiet)
		}
	}
	cmd := u.label(theme.FontMono, theme.TextSizeMono, theme.Text, p.Title)
	cmd.MaxLines = 1
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.shellDisc(gtx, n) }),
		hspace(8),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			m := op.Record(gtx.Ops)
			vd := u.area("shell-verdict:"+id+":"+verdict, u.label(theme.FontUIBold, theme.TextSize, theme.Text, verdict).Layout)(gtx)
			vcall := m.Stop()
			gap := gtx.Dp(5)
			cgtx := gtx
			cgtx.Constraints.Min.X = 0
			cgtx.Constraints.Max.X = max(gtx.Constraints.Max.X-vd.Size.X-gap, gtx.Dp(40))
			m = op.Record(gtx.Ops)
			cd := u.area("shell-cmd:"+id, cmd.Layout)(cgtx)
			ccall := m.Stop()
			base := max(cd.Baseline, vd.Baseline)
			h := max(cd.Size.Y, vd.Size.Y)
			st := op.Offset(image.Pt(0, (h-cd.Size.Y)/2)).Push(gtx.Ops)
			ccall.Add(gtx.Ops)
			st.Pop()
			st = op.Offset(image.Pt(cd.Size.X+gap, (h-vd.Size.Y)/2)).Push(gtx.Ops)
			vcall.Add(gtx.Ops)
			st.Pop()
			return layout.Dimensions{Size: image.Pt(max(cd.Size.X+gap+vd.Size.X, gtx.Constraints.Max.X), h), Baseline: base}
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if code == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: 6}.Layout(gtx, u.area("shell-code:"+id, u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, code).Layout))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.textButton(gtx, close, "ping-close:"+id, "×")
		}),
	)
}

func (u *UI) paneOf(id core.ID) (core.Pane, bool) {
	_, _, p, ok := u.state.Pane(id)
	return p, ok
}

func (u *UI) shellSub(gtx layout.Context, p core.Ping) layout.Dimensions {
	n := p.Shell
	if n.Wait != "" {
		line := u.label(theme.FontMono, theme.TextSizeSmall, theme.Text, n.Wait)
		line.MaxLines = 2
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, n.Where()+" · its last line:").Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 2}.Layout(gtx, u.area("shell-wait:"+string(p.ID), line.Layout))
			}),
		)
	}
	sub := n.Where() + " · ran " + shortDuration(n.End.Ran())
	l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, sub)
	l.MaxLines = 1
	return u.area("shell-sub:"+string(p.ID), l.Layout)(gtx)
}

const (
	shellPingWidth unit.Dp = 440
	shellNoteWidth unit.Dp = 560
)

func (u *UI) pingWidthOf(p core.Ping) unit.Dp {
	switch {
	case p.Kind != core.PingShell:
		return pingWidth
	case p.Shell != nil && p.Shell.Wait == "" && u.shellNoteOpen(p.PaneID, p.Shell.End.Seq):
		return shellNoteWidth
	}
	return shellPingWidth
}

func (u *UI) shellRows(gtx layout.Context, id string, e core.CommandEnd) layout.Dimensions {
	r := gtx.Dp(6)
	m := op.Record(gtx.Ops)
	dims := layout.Inset{Top: 5, Bottom: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, len(e.Rows))
		for i, row := range e.Rows {
			picked := slices.Contains(e.Picked, i)
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.shellRow(gtx, id, i, row, picked)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
	call := m.Stop()
	sz := image.Pt(gtx.Constraints.Max.X, dims.Size.Y)
	fillRoundRect(gtx, sz, theme.Bg, r)
	u.strokes.rrect(gtx, image.Rectangle{Max: sz}, r, 1, theme.Border)
	call.Add(gtx.Ops)
	return layout.Dimensions{Size: sz}
}

func (u *UI) shellRow(gtx layout.Context, id string, i int, row string, picked bool) layout.Dimensions {
	l := u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, row)
	l.MaxLines = 1
	label := "shell-row:" + id + ":" + strconv.Itoa(i)
	if picked {
		l.Color, l.MaxLines = theme.Text, 2
		label += ":picked"
	}
	m := op.Record(gtx.Ops)
	dims := layout.Inset{Left: 10, Right: 8}.Layout(gtx, u.area(label, l.Layout))
	call := m.Stop()
	if picked {
		sz := image.Pt(gtx.Constraints.Max.X, dims.Size.Y)
		fillRects(gtx, []image.Rectangle{{Max: sz}}, theme.WarnTint)
		fillRects(gtx, []image.Rectangle{{Max: image.Pt(gtx.Dp(2), sz.Y)}}, theme.Batch)
	}
	call.Add(gtx.Ops)
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, dims.Size.Y)}
}

func (u *UI) shellActs(gtx layout.Context, p core.Ping) layout.Dimensions {
	b := u.shellButtonsOf(p.ID)
	id := string(p.ID)
	var row []layout.FlexChild
	gap := func() { row = append(row, hspace(6)) }
	if p.Shell.Wait == "" && p.Shell.End.Kind.Failure() {
		label, _ := u.shellSendLabel(p.PaneID)
		row = append(row, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.smallButton(gtx, &b.sendTo, "shell-send:"+id, label, true)
		}))
		gap()
		again := "Run Again"
		if pane, ok := u.paneOf(p.PaneID); ok && pane.Kind == core.PaneRun {
			again = "Run"
		}
		row = append(row, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.smallButtonKind(gtx, &b.again, "shell-again:"+id, again, buttonTintWork)
		}))
		gap()
	}
	row = append(row, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.smallButtonKind(gtx, &b.openTab, "shell-open:"+id, "Open Its Tab", buttonTintOpen)
	}))
	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, row...)
}

func (u *UI) shellNoteField(gtx layout.Context, pane core.ID, news *core.ShellNews) layout.Dimensions {
	n := u.shellNoteOf(pane)
	u.shellNoteKeys(gtx, pane, news)
	if n.send.Clicked(gtx) {
		u.shellNoteGo(pane, news)
	}
	if n.cancel.Clicked(gtx) {
		n.open = false
		u.refocus = true
	}
	ags := u.shellAgents(pane)
	if n.who.Clicked(gtx) && len(ags) > 0 && !endedPress(gtx, &n.who) {
		n.to.openByKey(gtx, u, &n.ed)
	}
	if !n.open {
		return layout.Dimensions{}
	}
	if n.focus {
		n.focus = false
		gtx.Execute(key.FocusCmd{Tag: &n.ed})
	}
	who, start := "claude", true
	if ag, ok := u.state.Agent(n.agent); ok {
		who, start = ag.Name, false
	}
	_, wt, _, _ := u.state.Pane(pane)
	id := string(pane)
	head := "Note for " + who
	if start && len(ags) > 0 {
		head = "Note for a new claude"
	}
	if len(ags) > 0 {
		head += " ▾"
	}
	n.to.area.Activation = pointer.ButtonPrimary
	n.to.area.AbsolutePosition = true
	n.to.width = 320
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if len(ags) == 0 {
						return u.area("shell-note-who:"+id, u.label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, head).Layout)(gtx)
					}
					return n.to.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
						return u.linkSized(gtx, &n.who, "shell-note-who:"+id, head, theme.TextSizeNote)
					}, func() []menuItem { return u.shellAgentItems(gtx, pane, news) })
				}),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, " · "+wt.DisplayName()).Layout),
			)
		}),
		vspace(4),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.shellNoteEditor(gtx, n, id)
		}),
	}
	if !start && news != nil {
		line := core.ShellGrantLine(who, wt.DisplayName(), news.End.Line, news.End.End, news.End.Shell)
		children = append(children, vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, line)
			l.MaxLines = 0
			return u.area("shell-grant:"+id, l.Layout)(gtx)
		}))
	} else {
		children = append(children, vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Goes to a new claude in "+wt.DisplayName()+" as its first message")
			l.MaxLines = 0
			return u.area("shell-grant:"+id, l.Layout)(gtx)
		}))
	}
	label := "Send"
	if start {
		label = "Start claude"
	}
	children = append(children, vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.chordButtonSized(gtx, &n.send, "shell-note-send:"+id, label, "⌘↩", true, buttonSmall)
			}),
			hspace(6),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.chordButtonSized(gtx, &n.cancel, "shell-note-cancel:"+id, "Cancel", "esc", false, buttonSmall)
			}),
		)
	}))
	return u.area("shell-note:"+id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})(gtx)
}

func (u *UI) shellNoteEditor(gtx layout.Context, n *shellNote, id string) layout.Dimensions {
	u.textField(&n.ed, areaPane)
	border := theme.BorderLight
	if gtx.Source.Focused(&n.ed) {
		border = theme.Accent
	}
	gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(160))
	return u.boxPadded(gtx, border, theme.Bg, theme.PadSmall+2, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		gtx.Constraints.Min.Y = gtx.Dp(56)
		es := material.Editor(u.th.Theme, &n.ed, "")
		es.Font, es.TextSize, es.Color, es.SelectionColor = theme.FontMono, theme.TextSizeSmall, theme.Text, theme.TextSelection
		return u.area("field:shell-note:"+id, es.Layout)(gtx)
	})
}

func (u *UI) shellNoteKeys(gtx layout.Context, pane core.ID, news *core.ShellNews) {
	n := u.shellNoteOf(pane)
	filters := []event.Filter{
		key.Filter{Focus: &n.ed, Name: key.NameReturn, Required: key.ModShortcut},
		key.Filter{Focus: &n.ed, Name: key.NameEscape},
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		if e.Name == key.NameEscape {
			n.open = false
			u.refocus = true
			continue
		}
		u.shellNoteGo(pane, news)
	}
}

func shellMarkGlyph(m core.ShellTabMark) (glyph string, ink color.NRGBA, word string, ok bool) {
	switch m {
	case core.ShellMarkFailed:
		return "✕", theme.PRClosed, "failed", true
	case core.ShellMarkWaiting:
		return "?", theme.Batch, "waiting", true
	}
	return "", color.NRGBA{}, "", false
}

func (u *UI) shellMarkWidget(kind, id string, m core.ShellTabMark) layout.Widget {
	glyph, ink, word, ok := shellMarkGlyph(m)
	if !ok {
		return noWidget
	}
	return labelledBox(kind+":"+id+":"+word, u.label(theme.FontUIBold, theme.TextSizeNote, ink, glyph).Layout)
}

func (u *UI) tabShellMark(gtx layout.Context, tab core.Tab) layout.Dimensions {
	for i := range tab.Panes {
		if at, ok := tab.Panes[i].BusySince(); ok && gtx.Now.Sub(at) < core.ShellReportAfter {
			u.wakeAt(at.Add(core.ShellReportAfter))
		}
	}
	m := tab.ShellMark(gtx.Now)
	if m == core.ShellMarkBusy || m == core.ShellMarkNone {
		return layout.Dimensions{}
	}
	return layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.shellMarkWidget("tab-shell", string(tab.ID), m))
}

func shellFailure(tab core.Tab) (core.Pane, bool) {
	for _, p := range tab.Panes {
		if (p.Kind == core.PaneShell || p.Kind == core.PaneRun) && p.Ended != nil && p.Ended.Kind.Failure() && p.Ended.Told {
			return p, true
		}
	}
	return core.Pane{}, false
}

func shellWord(p *core.Pane) (string, color.NRGBA, bool) {
	if p == nil {
		return "", color.NRGBA{}, false
	}
	if p.Waiting != nil {
		return "may be waiting", theme.Batch, true
	}
	e := p.Ended
	if e == nil || e.Stale || p.Cmd != nil || !p.Running.None() {
		return "", color.NRGBA{}, false
	}
	switch {
	case e.Kind.Failure() && e.Unread:
		return e.Word(), theme.PRClosed, true
	case e.Kind == core.EndPassed:
		return e.Word(), theme.PROpen, true
	case e.Kind == core.EndPlain:
		return e.Word(), theme.TextDim, true
	case e.Kind == core.EndUnknown:
		return e.Word(), theme.TextFaint, true
	}
	return "", color.NRGBA{}, false
}

func shellLine(p *core.Pane) (string, bool) {
	if p == nil {
		return "", false
	}
	if p.Waiting != nil {
		return p.Waiting.Line, true
	}
	e := p.Ended
	if e == nil || e.Stale || p.Cmd != nil || !p.Running.None() {
		return "", false
	}
	if len(e.Picked) > 0 && e.Picked[0] < len(e.Rows) {
		return strings.TrimSpace(e.Rows[e.Picked[0]]), true
	}
	for i := len(e.Rows) - 1; i >= 0; i-- {
		if t := strings.TrimSpace(e.Rows[i]); t != "" {
			return t, true
		}
	}
	return "", false
}

func (u *UI) shellGrantsOf(pane core.ID) []core.ShellGrant {
	ag, ok := u.state.AgentForPane(pane)
	if !ok {
		return nil
	}
	return u.state.GrantsOf(ag.ID)
}

func shellGrantKey(g core.ShellGrant) string {
	return "shell:" + string(g.PaneID) + ":" + strconv.Itoa(g.Seq)
}

func (u *UI) shellGrantWords(g core.ShellGrant) (title, sub string) {
	who := "the agent"
	if ag, ok := u.state.Agent(g.AgentID); ok && ag.Name != "" {
		who = ag.Name
	}
	shell, place := "shell", ""
	if _, wt, p, ok := u.state.Pane(g.PaneID); ok {
		place = " in " + wt.DisplayName()
		if p.Ended != nil && p.Ended.Shell != "" {
			shell = p.Ended.Shell
		} else if p.Kind == core.PaneRun {
			shell = "Run"
		}
	}
	title = who + " · reads the output of " + g.Line + " (" + g.End.Local().Format("15:04") + ")" + place
	sub = "read-only, until you close the " + shell + " tab · can't type into the shell or read other commands"
	return title, sub
}

func (u *UI) shellGrantRow(c *infoPanel, g core.ShellGrant) layout.FlexChild {
	k := shellGrantKey(g)
	b := c.revoke[k]
	if b == nil {
		b = &widget.Clickable{}
		c.revoke[k] = b
	}
	title, sub := u.shellGrantWords(g)
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 3, Bottom: 3}.Layout(gtx, u.area("info-allowed:"+k, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := u.label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, title)
							l.MaxLines = 2
							return l.Layout(gtx)
						}),
						layout.Rigid(u.noteColour(sub, theme.TextDim)),
					)
				}),
				hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.smallButton(gtx, b, "btn:info-revoke:"+k, "Revoke", false)
				}),
			)
		}))
	})
}
