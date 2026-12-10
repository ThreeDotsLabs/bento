package windowview

import (
	"image"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type holdViews struct {
	asks  map[core.ID]*holdAskWidgets
	frame uint64
	cache map[core.ID]holdCached
}

type holdCached struct {
	ask core.HoldAsk
	ok  bool
}

type holdAskWidgets struct {
	answers        [4]widget.Clickable
	keep, keepMore widget.Clickable
	keepMenu       menus.Menu
	pointed        int
	line           holdLine
}

type holdLine struct {
	key string
	h   int
}

const holdKeepAt = 4

func (u *WindowView) holdOf(ag core.Agent) (core.HoldAsk, bool) {
	if ag.ID == "" || ag.Hold == nil && !ag.InTurn() && len(u.State().Allowances) == 0 {
		return core.HoldAsk{}, false
	}
	h := &u.holds
	if h.frame != u.FrameN() || h.cache == nil {
		h.frame = u.FrameN()
		clear(h.cache)
		if h.cache == nil {
			h.cache = map[core.ID]holdCached{}
		}
	}
	if c, ok := h.cache[ag.ID]; ok {
		return c.ask, c.ok
	}
	ask, ok := u.State().HoldAsk(ag.ID, u.Now())
	h.cache[ag.ID] = holdCached{ask: ask, ok: ok}
	return ask, ok
}

func (u *WindowView) holdBars(ag core.Agent) (bar, ask int8) {
	a, ok := u.holdOf(ag)
	if !ok {
		return 0, 0
	}
	switch a.Bar.Kind {
	case core.BarHeld, core.BarHeldRule, core.BarHeldPool, core.BarHeldBoth, core.BarPlanOut:
		bar = uiview.SlotBlocks
	case core.BarByYou, core.BarFree:
		bar = uiview.SlotWaits
	case core.BarCant:
		if _, _, budgeted := u.State().BudgetOf(ag.ID); !budgeted {
			return 0, 0
		}
		bar = uiview.SlotNote
	case core.BarAtBudget:
		bar = uiview.SlotNote
	default:
		bar = uiview.SlotQuiet
	}
	if a.Asks {
		ask = uiview.SlotBlocks
	}
	return bar, ask
}

func (u *WindowView) HoldRank(ag core.Agent) int {
	a, _ := u.holdOf(ag)
	switch a.Bar.Kind {
	case core.BarCant:
		return 3
	case core.BarWent:
		return 7
	}
	return 1
}

func (u *WindowView) holdBar(pane core.Pane, ag core.Agent) uiview.SlotView {
	a, _ := u.holdOf(ag)
	b := a.Bar
	id := "hold-bar:" + string(ag.ID)
	v := uiview.SlotView{Strip: id, TextID: id, Text: b.Title, Note: b.Note, Ink: theme.Text, Bold: true,
		Accent: theme.Danger, Icon: u.Icons().Held, IconInk: theme.Danger}
	switch b.Kind {
	case core.BarByYou:
		v.Accent, v.IconInk = uiview.SbAmber(), uiview.SbAmber()
	case core.BarAtBudget:
		v.Accent, v.IconInk, v.Bold = theme.BorderLight, theme.TextDim, false
	case core.BarFree:
		v.Accent, v.Icon, v.IconInk = theme.Accent, u.Icons().Info, theme.Accent
	case core.BarCant:
		v.Accent, v.Icon, v.IconInk, v.Bold = uiview.SbAmber(), u.Icons().Info, uiview.SbAmber(), false
	case core.BarWent:
		v.Accent, v.IconInk, v.Bold = theme.BorderLight, theme.TextDim, false
	}
	if btn := b.Button; btn != nil {
		act := uiview.StripAction{Id: id + ":" + HoldSlug(btn.Label), Label: btn.Label, Tip: btn.Line, Do: func() { u.holdAnswer(ag, *btn) }}
		if b.Kind == core.BarByYou || b.Kind == core.BarFree {
			act.Primary = true
			if !u.Term.State(pane.ID).KeepsRun() {
				act.Chord = u.BarChord()
			}
		}
		v.Actions = []uiview.StripAction{act}
	}
	return v
}

func HoldSlug(label string) string {
	return strings.ToLower(strings.Join(strings.Fields(strings.TrimRight(label, "…")), "-"))
}

func (u *WindowView) holdAnswer(ag core.Agent, a core.HoldAnswer) {
	if c, ok := a.Cmd.(core.CloseTab); ok {
		if _, tab, found := u.TabByID(c.ID); found {
			u.CloseTab(tab)
		}
		return
	}
	u.RunCommand(a.Cmd)
}

func (u *WindowView) holdAskView(pane core.Pane, ag core.Agent) uiview.SlotView {
	a, _ := u.holdOf(ag)
	id := "hold-ask:" + string(ag.ID)
	v := uiview.SlotView{Strip: id, TextID: id, Text: a.Head, Note: a.Sub, Ink: theme.Text, Bold: true,
		Accent: theme.Danger, Icon: u.Icons().Held, IconInk: theme.Danger}
	for i, ans := range a.Answers {
		act := uiview.StripAction{Id: id + ":" + HoldSlug(ans.Label), Label: ans.Label, Tip: ans.Line, Do: func() { u.holdAnswer(ag, ans) }}
		if i == 0 {
			act.Primary = true
			if !u.Term.State(pane.ID).KeepsRun() {
				act.Chord = u.BarChord()
			}
		}
		v.Actions = append(v.Actions, act)
	}
	if a.Keep.Cmd != nil {
		keep := a.Keep
		v.Actions = append(v.Actions, uiview.StripAction{Id: id + ":keep-holding", Label: keep.Label, Tip: keep.Line, Do: func() { u.holdAnswer(ag, keep) }})
	}
	return v
}

func (u *WindowView) holdAskWidgetsOf(agent core.ID) *holdAskWidgets {
	h := &u.holds
	if h.asks == nil {
		h.asks = map[core.ID]*holdAskWidgets{}
	}
	w := h.asks[agent]
	if w == nil {
		if len(h.asks) > 64 {
			clear(h.asks)
		}
		w = &holdAskWidgets{pointed: -1}
		w.keepMenu.Area.Activation = pointer.ButtonPrimary
		w.keepMenu.Area.AbsolutePosition = true
		w.keepMenu.Width = 420
		h.asks[agent] = w
	}
	return w
}

func (u *WindowView) holdAskCard(gtx layout.Context, pane core.Pane, ag core.Agent, w *PaneAsks, id string) layout.Dimensions {
	a, ok := u.holdOf(ag)
	if !ok || !a.Asks {
		return layout.Dimensions{}
	}
	hw := u.holdAskWidgetsOf(ag.ID)
	keep := a.Keep
	n := len(a.Answers)
	pressed, lit := u.askKeys(gtx, pane.ID, w, n+1, 0)
	deaf := w.PressDeaf(u, gtx.Now)
	answer := func(ans core.HoldAnswer, keeps bool) {
		u.holdAnswer(ag, ans)
		u.askAnswered(w, uiview.StripAction{Keeps: keeps})
	}
	pointed := -1
	for i := range min(n, len(hw.answers)) {
		if (hw.answers[i].Clicked(gtx) || pressed == i) && !deaf {
			answer(a.Answers[i], false)
		}
		if hw.answers[i].Hovered() {
			pointed = i
		}
	}
	if (hw.keep.Clicked(gtx) || pressed == n) && !deaf {
		answer(keep, false)
		w.Folded, w.byHand = true, true
		u.WakeAt(gtx.Now)
	}
	if hw.keep.Hovered() || hw.keepMore.Hovered() {
		pointed = holdKeepAt
	}
	switch {
	case pointed >= 0:
		hw.pointed = pointed
	case lit >= 0 && lit < n:
		hw.pointed = lit
	case lit == n:
		hw.pointed = holdKeepAt
	default:
		hw.pointed = -1
	}
	lineOf := func(i int) string {
		switch {
		case i == holdKeepAt:
			return keep.Line
		case i >= 0 && i < n:
			return a.Answers[i].Line
		case n > 0:
			return a.Answers[0].Line
		}
		return keep.Line
	}
	for i, ans := range a.Answers {
		u.NotePromptRow(id+":answer:"+strconv.Itoa(i), ans.Label, ans.Line, false)
	}
	u.NotePromptRow(id+":keep-holding", keep.Label, keep.Line, false)
	line := lineOf(hw.pointed)
	u.NotePromptRow(id+":line", "", line, false)

	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 1, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, u.Icons().Held, 15, theme.Danger)
					})
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUIBold, theme.TextSize, theme.Text, a.Head)
					l.MaxLines = 2
					return u.Area(id+":head", l.Layout)(gtx)
				}),
				layout.Rigid(u.askFoldControl(w, id)),
			)
		}),
		kit.Vspace(2),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: uiview.PromptIndent}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				sub := func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, a.Sub)
					l.MaxLines = 3
					return u.Area(id+":sub", l.Layout)(gtx)
				}
				if len(w.Items) < 2 {
					return sub(gtx)
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
					layout.Flexed(1, sub),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(320))
						return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.askWalk(gtx, pane.ID, w, id) })
					}),
				)
			})
		}),
	}
	if len(a.Rows) > 0 {
		children = append(children, kit.Vspace(theme.PadSmall+2), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: uiview.PromptIndent}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.holdRows(gtx, id, a.Rows)
			})
		}))
	}
	children = append(children, kit.Vspace(theme.Pad), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: uiview.PromptIndent}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.holdButtons(gtx, pane, ag, w, id, a, hw, lit)
		})
	}), kit.Vspace(theme.PadSmall+2), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: uiview.PromptIndent}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.holdLineOf(gtx, id, line, a, hw)
		})
	}), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.askKeysHint(gtx, pane.ID, id, lit >= 0)
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *WindowView) holdRows(gtx layout.Context, id string, rows []core.HoldRow) layout.Dimensions {
	col := 0
	for _, r := range rows {
		col = max(col, u.TextWidth(gtx, theme.FontUI, theme.TextSizeSmall, r.Label))
	}
	col += gtx.Dp(theme.Pad)
	children := make([]layout.FlexChild, 0, 2*len(rows))
	for i, r := range rows {
		if i > 0 {
			children = append(children, kit.Vspace(3))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = col
					return u.Area(id+":row:"+HoldSlug(r.Label)+":label", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, r.Label).Layout)(gtx)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, r.Text)
					l.MaxLines = 2
					return u.Area(id+":row:"+HoldSlug(r.Label), l.Layout)(gtx)
				}),
			)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

type holdLit struct {
	ask string
	at  int
}

func (u *WindowView) holdButtons(gtx layout.Context, pane core.Pane, ag core.Agent, w *PaneAsks, id string, a core.HoldAsk, hw *holdAskWidgets, lit int) layout.Dimensions {
	items := make([]uiview.FlowItem, 0, len(a.Answers)+1)
	ring := func(gtx layout.Context, i int, dims layout.Dimensions) {
		if i == lit {
			u.KeyRing(gtx, holdLit{id, i}, dims)
		}
	}
	for i, ans := range a.Answers {
		if i >= len(hw.answers) {
			break
		}
		bid := id + ":" + HoldSlug(ans.Label)
		label := ans.Label
		if i == 0 && !u.Term.State(pane.ID).KeepsRun() {
			label += "  " + u.BarChord()
		}
		items = append(items, uiview.FlowItem{W: func(gtx layout.Context) layout.Dimensions {
			dims := u.Button(gtx, &hw.answers[i], bid, label, i == 0)
			ring(gtx, i, dims)
			return dims
		}})
	}
	items = append(items, uiview.FlowItem{End: true, W: func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				dims := u.Button(gtx, &hw.keep, id+":keep-holding", a.Keep.Label, false)
				ring(gtx, len(a.Answers), dims)
				return dims
			}),
			kit.Hspace(2),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return hw.keepMenu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
					return u.Tipped(gtx, "tooltip:"+id+":keep-more", "More ways to keep it held", func(gtx layout.Context) layout.Dimensions {
						return u.IconButton(gtx, &hw.keepMore, id+":keep-more", u.Icons().Dropdown, hw.keepMenu.Area.Active(), 22)
					})
				}, func() []menus.MenuItem {
					return u.HoldKeepMenu(ag, a, func() {
						w.Folded, w.byHand = true, true
						u.WakeAt(gtx.Now)
					})
				})
			}),
		)
	}})
	gap := gtx.Dp(theme.PadSmall + 2)
	return uiview.Flow(gtx, gap, gap, gtx.Constraints.Max.X < gtx.Dp(uiview.PromptOneEach), items)
}

func (u *WindowView) HoldKeepMenu(ag core.Agent, a core.HoldAsk, fold func()) []menus.MenuItem {
	var out []menus.MenuItem
	for i, m := range a.KeepMenu {
		item := menus.MenuItem{Id: "hold-keep:" + HoldSlug(m.Label), Label: m.Label, Line: m.Line, Action: func() { u.holdAnswer(ag, m) }}
		switch m.Cmd.(type) {
		case core.CloseTab:
			item.Hint = u.Hint(keymap.CloseTab)
		case core.KeepHolding:
			item.Action = func() {
				u.holdAnswer(ag, m)
				fold()
			}
		}
		if i == len(a.KeepMenu)-1 && ag.InTurn() {
			out = append(out, menus.MenuItem{Id: "hold-keep:interrupt", Label: "Interrupt Its Turn", Hint: "Esc",
				Line:   "Ends its turn as Esc in its terminal does. It stays held and asks for nothing until its next request.",
				Action: func() { u.interruptAgent(ag) }})
		}
		out = append(out, item)
	}
	return out
}

func (u *WindowView) holdLineOf(gtx layout.Context, id, line string, a core.HoldAsk, hw *holdAskWidgets) layout.Dimensions {
	var key strings.Builder
	key.WriteString(strconv.Itoa(gtx.Constraints.Max.X))
	for _, ans := range a.Answers {
		key.WriteString(ans.Line)
	}
	key.WriteString(a.Keep.Line)
	if k := key.String(); hw.line.key != k {
		hw.line.key, hw.line.h = k, 0
		lines := []string{a.Keep.Line}
		for _, ans := range a.Answers {
			lines = append(lines, ans.Line)
		}
		for _, l := range lines {
			m := op.Record(gtx.Ops)
			g := gtx
			g.Constraints.Min = image.Point{}
			ll := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, l)
			ll.MaxLines = 3
			dims := ll.Layout(g)
			m.Stop()
			hw.line.h = max(hw.line.h, dims.Size.Y)
		}
	}
	gtx.Constraints.Min = image.Point{}
	l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, line)
	l.MaxLines = 3
	dims := u.Area(id+":line", l.Layout)(gtx)
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, max(dims.Size.Y, hw.line.h))}
}

func (u *WindowView) agentHoldLine(gtx layout.Context, ag *core.Agent, text string) layout.Dimensions {
	return layout.Inset{Left: theme.Pad + theme.Dot + theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, text)
		l.MaxLines = 1
		return kit.LabelledBox("agent-hold:"+string(ag.ID), l.Layout)(gtx)
	})
}

func (u *WindowView) HoldBarPrimary(pane core.Pane, ag core.Agent) bool {
	for _, a := range u.holdBar(pane, ag).Actions {
		if a.Chord != "" {
			a.Do()
			return true
		}
	}
	return false
}

func holdAt(ag core.Agent) time.Time {
	if ag.Hold == nil {
		return time.Time{}
	}
	return ag.Hold.Since
}
