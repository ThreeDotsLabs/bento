package ui

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

func (u *UI) rowRank(pane core.Pane, ag core.Agent, k uiview.SlotKind) int {
	r := u.rowRankOf(pane, ag, k)
	if r == 4 {
		if since, ok := u.Term.State(pane.ID).Slot.Since[k]; ok {
			left := resultFor - u.now.Sub(since)
			if left <= 0 {
				return 10
			}
			u.WakeAt(u.now.Add(left))
		}
	}
	return r
}

const resultFor = 10 * time.Second

func (u *UI) rowRankOf(pane core.Pane, ag core.Agent, k uiview.SlotKind) int {
	switch k {
	case uiview.SlotInterrupted:
		if ag.Resuming {
			return 2
		}
		return 1
	case uiview.SlotSignIn, uiview.SlotPrompt, uiview.SlotNetwork, uiview.SlotMemory, uiview.SlotCommand, uiview.SlotMCPNew:
		if k == uiview.SlotNetwork && len(pane.Sandbox.Blocked) > 0 {
			return 9
		}
		return 1
	case uiview.SlotApplying:
		return 2
	case uiview.SlotApproval:
		card, _ := u.BarCard(pane.ID)
		switch {
		case card.Running():
			return 2
		case card.Revising(), card.Open(), card.State == core.CardInterrupted:
			return 3
		}
		return 4
	case uiview.SlotContinue:
		if pane.ContinueNext != nil && pane.ContinueNext.Starting {
			return 2
		}
		return 3
	case uiview.SlotRestart:
		if pane.RestartNext != nil {
			return 3
		}
		return 6
	case uiview.SlotAccountMove:
		return 3
	case uiview.SlotRolling:
		return 6
	case uiview.SlotMCPAsk, uiview.SlotPR:
		return 4
	case uiview.SlotTurnBar:
		return 5
	case uiview.SlotOutbox:
		if u.AgentExited(ag) {
			return 3
		}
		return 5
	case uiview.SlotBatch:
		return 5
	case uiview.SlotManagedMCP:
		return 7
	case uiview.SlotSandbox:
		return 8
	case uiview.SlotHoldAsk:
		return 1
	case uiview.SlotHold:
		return u.HoldRank(ag)
	}
	return 9
}

func (u *UI) rowStarted(pane core.Pane, k uiview.SlotKind) time.Time {
	var card core.ApprovalCard
	switch k {
	case uiview.SlotApplying:
		card, _ = u.state.RunningCardOf(pane.ID)
	case uiview.SlotApproval:
		card, _ = u.BarCard(pane.ID)
	case uiview.SlotContinue:
		if pane.ContinueNext != nil {
			return pane.ContinueNext.Since
		}
		return time.Time{}
	default:
		return time.Time{}
	}
	if row, _, _, ok := card.Applying(); ok {
		if p, ok := u.state.RowNow(card, row); ok && !p.Started.IsZero() {
			return p.Started
		}
	}
	if !card.Decided.IsZero() {
		return card.Decided
	}
	return card.Created
}

func (u *UI) RowOrder(pane core.Pane, ag core.Agent, urg [uiview.SlotKinds]int8, out []uiview.SlotKind) []uiview.SlotKind {
	for k := uiview.SlotKind(0); k < uiview.SlotKinds; k++ {
		if urg[k] > 0 {
			out = append(out, k)
		}
	}
	slices.SortStableFunc(out, func(a, b uiview.SlotKind) int {
		ra, rb := u.rowRank(pane, ag, a), u.rowRank(pane, ag, b)
		if ra != rb {
			return ra - rb
		}
		if ra == 2 {
			return u.rowStarted(pane, b).Compare(u.rowStarted(pane, a))
		}
		if ra == 4 {
			s := &u.Term.State(pane.ID).Slot
			return s.Since[b].Compare(s.Since[a])
		}
		return 0
	})
	return out
}

func (u *UI) greyedAction(gtx layout.Context, a uiview.StripAction) layout.Dimensions {
	return u.Tipped(gtx, "tooltip:"+a.Id, a.Off, func(gtx layout.Context) layout.Dimensions {
		return u.GreyedStop(gtx, a.Id, u.Area(a.Id+":disabled", func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx, disabledFace(u), func(gtx layout.Context) layout.Dimensions {
				return kit.ButtonInset(kit.ButtonSmall).Layout(gtx, u.Label(theme.FontUIMedium, kit.ButtonText(kit.ButtonSmall), kit.GreyedInk(), a.Label).Layout)
			})
		}))
	})
}

func besideLine(a uiview.StripAction) string {
	if a.Beside != "" {
		return a.Off
	}
	return ""
}

func (u *UI) LayoutSlot(gtx layout.Context, pane core.Pane, ag core.Agent, urg [uiview.SlotKinds]int8, n int) layout.Dimensions {
	return u.LayoutSlotIn(gtx, pane, ag, urg, n, uiview.PromptHomeOf(pane.ID))
}

func (u *UI) LayoutSlotIn(gtx layout.Context, pane core.Pane, ag core.Agent, urg [uiview.SlotKinds]int8, _ int, home uiview.PromptHome) layout.Dimensions {
	s := &u.Term.State(pane.ID).Slot
	if !s.Ready {
		s.Ready = true
		s.MoreMenu.Area.Activation = pointer.ButtonPrimary
		s.MoreMenu.Area.AbsolutePosition = true
		s.MoreMenu.Width = 320
	}
	asks := u.PaneAsksOf(pane.ID, home)
	if len(asks.Items) > 0 {
		urg[uiview.SlotPrompt] = 0
		for _, it := range asks.Items {
			urg[it.Kind] = 0
		}
	}
	if s.Since == nil {
		s.Since = map[uiview.SlotKind]time.Time{}
	}
	for k := uiview.SlotKind(0); k < uiview.SlotKinds; k++ {
		switch _, seen := s.Since[k]; {
		case urg[k] > 0 && !seen:
			s.Since[k] = gtx.Now
		case urg[k] == 0 && seen:
			delete(s.Since, k)
		}
	}
	var buf [uiview.SlotKinds]uiview.SlotKind
	order := u.RowOrder(pane, ag, urg, buf[:0])
	front := uiview.SlotKinds
	var v uiview.SlotView
	named := order
	switch {
	case len(asks.Items) > 0 && (asks.Folded || u.AskInSheet(pane.ID, home)):
		v = u.AskRowView(gtx, pane, asks, home)
	case len(order) > 0:
		front, named = order[0], order[1:]
		v = u.SlotViewOf(gtx, pane, ag, s, front)
		if w := ag.WaitedWords(); w != "" && front == uiview.SlotSandbox {
			v.Note = uiview.JoinNonEmpty(" · ", v.Note, w)
		}
	default:
		v = u.RestingView(gtx, pane)
		if w := ag.WaitedWords(); w != "" {
			v.Note = uiview.JoinNonEmpty(" · ", v.Note, w)
		}
	}
	s.Front = front
	s.TurnBar = slices.Contains(order, uiview.SlotTurnBar)
	for i := range v.Actions {
		if u.StripButton(v.Strip, v.Actions[i].Id).Clicked(gtx) && v.Actions[i].Off == "" {
			v.Actions[i].Do()
		}
	}
	if s.Opened && !slices.Contains(named, s.Open) {
		s.Opened = false
	}
	for _, k := range named {
		if s.Names[k].Clicked(gtx) {
			s.Opened, s.Open = !(s.Opened && s.Open == k), k
			u.WakeAt(gtx.Now)
		}
	}
	if s.Details != "" {
		if c, ok := u.state.Card(s.Details); !ok || c.Caller != pane.ID {
			s.Details = ""
		}
	}
	line := gtx.Dp(windowview.SlotHeight)
	var words op.CallOp
	s.Over = 0
	if u.rowCutsWords(gtx, s, v, len(named)) {
		over := v
		v.Text, v.Note, v.Icon = "", "", nil
		notes := []string{over.Note}
		if home != uiview.PromptPane || u.rowRoom(gtx, s, v, len(named)) < 0 {
			v.Actions = slices.Clone(v.Actions)
			for i, a := range v.Actions {
				if a.Off != "" {
					notes, v.Actions[i].Beside = append(notes, a.Beside), ""
				}
			}
		}
		if home == uiview.PromptPane {
			words, s.Over = u.rowWords(gtx, over, notes)
		} else {
			v.Text, v.Note, v.Icon = over.Text, over.Note, over.Icon
		}
	}
	row := func(gtx layout.Context) layout.Dimensions {
		return u.Area("slot:"+string(pane.ID), func(gtx layout.Context) layout.Dimensions {
			size := image.Pt(gtx.Constraints.Max.X, line+s.Over)
			defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
			kit.FillRect(gtx, size, theme.Bg)
			if v.Accent != theme.BorderLight {
				kit.FillRectAt(gtx, image.Rect(0, 0, gtx.Dp(3), size.Y), v.Accent)
			}
			gtx.Constraints = layout.Exact(image.Pt(size.X, line))
			if s.Over > 0 {
				words.Add(gtx.Ops)
				defer op.Offset(image.Pt(0, s.Over)).Push(gtx.Ops).Pop()
			}
			layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Inset{Left: rowLead, Right: rowTail}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.rowContent(gtx, pane, ag, s, v, named, home == uiview.PromptPane)
				})
			})
			return layout.Dimensions{Size: size}
		})(gtx)
	}
	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if front != uiview.SlotTurnBar || home != uiview.PromptPane {
				return row(gtx)
			}
			return u.TabPart(gtx, turnBarPart(pane.ID), row)
		}),
		layout.Rigid(kit.Hline(theme.BorderLight)),
	)
	s.PanelFrame = u.frameN
	u.rowPanels(gtx, pane, ag, s, dims.Size.X)
	return dims
}

const (
	rowLead = theme.TabLead + 12.5
	rowTail = unit.Dp(16)
)

func (u *UI) rowWords(gtx layout.Context, v uiview.SlotView, notes []string) (op.CallOp, int) {
	m := op.Record(gtx.Ops)
	gtx.Constraints.Min = image.Point{}
	label := func(size unit.Sp, ink color.NRGBA, id, s string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if s == "" {
				return layout.Dimensions{}
			}
			l := u.Label(theme.FontUI, size, ink, s)
			l.MaxLines = 0
			return u.Area(id, l.Layout)(gtx)
		})
	}
	dims := layout.Inset{Top: 8, Bottom: 1, Left: rowLead, Right: rowTail}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 2, Right: 5.5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return kit.SmallIconColour(gtx, v.Icon, theme.IconInline, v.IconInk)
				})
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				lines := []layout.FlexChild{label(theme.TextSize, v.Ink, v.TextID, v.Text)}
				for i, note := range notes {
					id := v.TextID + ":note"
					if i > 0 {
						id += fmt.Sprint(":", i)
					}
					lines = append(lines, label(theme.TextSizeSmall, theme.TextDim, id, fullStop(note)))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
			}),
		)
	})
	return m.Stop(), dims.Size.Y
}

func fullStop(note string) string {
	if note == "" || strings.HasSuffix(note, ".") {
		return note
	}
	return note + "."
}

func (u *UI) rowRoom(gtx layout.Context, s *uiview.PaneSlot, v uiview.SlotView, named int) int {
	room := u.rowRoomBare(gtx, s, v, named)
	for _, a := range v.Actions {
		label := a.Label
		if a.Chord != "" {
			label += "  " + a.Chord
		}
		room -= gtx.Dp(theme.Pad) + u.rowButtonWidth(gtx, label)
		if a.Off != "" && a.Beside != "" {
			room -= gtx.Dp(theme.PadSmall) + u.TextWidth(gtx, theme.FontUI, theme.TextSizeSmall, a.Beside)
		}
	}
	return room
}

func (u *UI) rowRoomBare(gtx layout.Context, s *uiview.PaneSlot, v uiview.SlotView, named int) int {
	gap := gtx.Dp(theme.Pad)
	room := gtx.Constraints.Max.X - gtx.Dp(rowLead+rowTail) - s.Side - gap
	if v.Icon != nil {
		room -= gtx.Dp(theme.IconInline + 5.5)
	}
	if named > 0 {
		room -= gap + u.TextWidth(gtx, theme.FontUIBold, theme.TextSize, "⋯")
	}
	if v.Shut != nil {
		room -= gap + gtx.Dp(22)
	}
	return room
}

func (u *UI) rowButtonWidth(gtx layout.Context, label string) int {
	return u.TextWidth(gtx, theme.FontUIMedium, kit.ButtonText(kit.ButtonSmall), label) + 2*gtx.Dp(kit.ButtonInset(kit.ButtonSmall).Left)
}

func (u *UI) rowCutsWords(gtx layout.Context, s *uiview.PaneSlot, v uiview.SlotView, named int) bool {
	if !v.Wraps && v.Fixed == "" {
		return false
	}
	gap := gtx.Dp(theme.Pad)
	if !v.Wraps {
		room := u.rowRoomBare(gtx, s, v, named)
		for i, a := range v.Actions {
			if a.Primary || a.Keyed || len(v.Actions) == 1 {
				room -= gap + u.rowButtonWidth(gtx, kit.CmpOr(a.Short, a.Label))
			} else if i == 0 {
				room -= gap + gtx.Dp(barMenuSide)
			}
		}
		whole := u.TextWidth(gtx, theme.FontUI, theme.TextSize, v.Text)
		return min(whole, u.TextWidth(gtx, theme.FontUI, theme.TextSize, v.Fixed+"…")) > room
	}
	need := u.TextWidth(gtx, theme.FontUI, theme.TextSize, v.Text)
	if v.Note != "" {
		need += gap/2 + gap + max(u.TextWidth(gtx, theme.FontUI, theme.TextSizeSmall, v.Note), gtx.Dp(24)+1)
	}
	return need > u.rowRoom(gtx, s, v, named)
}

func (u *UI) rowContent(gtx layout.Context, pane core.Pane, ag core.Agent, s *uiview.PaneSlot, v uiview.SlotView, named []uiview.SlotKind, bar bool) layout.Dimensions {
	full := gtx.Constraints.Max.X
	var fwd op.CallOp
	var fwdSize image.Point
	if bar {
		fwd, fwdSize = u.forwardsItem(gtx, pane, full)
	}
	maxW := full
	if fwdSize.X > 0 {
		maxW -= fwdSize.X + gtx.Dp(theme.Pad)
	}
	if side := full - maxW; side != s.Side {
		s.Side = side
		u.WakeAt(gtx.Now)
	}
	type part struct {
		call op.CallOp
		size image.Point
	}
	record := func(max int, w layout.Widget) part {
		m := op.Record(gtx.Ops)
		g := gtx
		g.Constraints = layout.Constraints{Max: image.Pt(max, gtx.Constraints.Max.Y)}
		dims := w(g)
		return part{m.Stop(), dims.Size}
	}
	gap := gtx.Dp(theme.Pad)
	chorded := false
	actions := func(chords bool) []part {
		var out []part
		for i := range v.Actions {
			a := v.Actions[i]
			btn := u.For(u.StripButton(v.Strip, a.Id), a.Of)
			chorded = chorded || a.Chord != "" && a.Off == ""
			out = append(out, record(maxW, func(gtx layout.Context) layout.Dimensions {
				label := a.Label
				if a.Chord != "" && chords {
					label += "  " + a.Chord
				}
				if a.Off != "" {
					greyed := func(gtx layout.Context) layout.Dimensions { return u.greyedAction(gtx, a) }
					if a.Beside == "" {
						return greyed(gtx)
					}
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(greyed),
						kit.Hspace(theme.PadSmall),
						layout.Rigid(u.Area(a.Id+":why", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, a.Beside).Layout)),
					)
				}
				draw := func(gtx layout.Context) layout.Dimensions {
					if a.Busy {
						return u.busyFace(gtx, btn, a.Id, label, a.Primary, kit.ButtonSmall)
					}
					return u.SmallButton(gtx, btn, a.Id, label, a.Primary)
				}
				if a.Goes != "" {
					face := draw
					draw = func(gtx layout.Context) layout.Dimensions {
						dims := face(gtx)
						u.HeldKey(gtx, a.Id, a.Goes, dims.Size, kit.KeyOnTopRight)
						return dims
					}
				}
				if a.Tip == "" || a.Busy {
					return draw(gtx)
				}
				return u.Tipped(gtx, "tooltip:"+a.Id, a.Tip, draw)
			}))
		}
		return out
	}
	buttons := actions(true)
	var controls []part
	if v.After != "" {
		controls = append(controls, record(maxW, func(gtx layout.Context) layout.Dimensions {
			return u.Area(kit.CmpOr(v.AfterID, v.TextID+":after"), u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, v.After).Layout)(gtx)
		}))
	}
	if v.Menu != nil {
		controls = append(controls, record(maxW, func(gtx layout.Context) layout.Dimensions {
			return u.barMenuButton(gtx, s, v)
		}))
	}
	if v.Shut != nil {
		controls = append(controls, record(maxW, func(gtx layout.Context) layout.Dimensions {
			return u.IconButton(gtx, v.Shut, v.ShutID, u.icons.Close, false, 22)
		}))
	}
	if v.Unfold != nil {
		controls = append(controls, record(maxW, func(gtx layout.Context) layout.Dimensions {
			return u.QuietControl(gtx, v.Unfold, v.UnfoldID, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Unfold").Layout),
					kit.Hspace(2),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, u.icons.Down, 12, theme.TextDim)
					}),
				)
			})
		}))
	}
	buttons = append(buttons, controls...)
	names := make([]part, len(named))
	for i, k := range named {
		names[i] = record(maxW, func(gtx layout.Context) layout.Dimensions { return u.rowName(gtx, pane, ag, s, k) })
	}
	width := func(ps []part) int {
		w := 0
		for i, p := range ps {
			if i > 0 {
				w += gap
			}
			w += p.size.X
		}
		return w
	}
	icon := record(maxW, func(gtx layout.Context) layout.Dimensions {
		switch {
		case v.Loading:
			return layout.Inset{Right: theme.PadSmall + 2}.Layout(gtx, u.Loader(theme.TextDim, uiview.LoaderRegular))
		case v.Icon != nil:
			return layout.Inset{Right: 5.5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if v.IconTip != "" {
					return u.Tipped(gtx, "tooltip:"+v.TextID+":icon", v.IconTip, kit.LabelledBox(v.TextID+":icon", func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, v.Icon, theme.IconInline, v.IconInk)
					}))
				}
				return kit.SmallIconColour(gtx, v.Icon, theme.IconInline, v.IconInk)
			})
		}
		return layout.Dimensions{}
	})
	font := theme.FontUI
	if v.Bold {
		font = theme.FontUIBold
	}
	tag := part{}
	if v.Tag != "" {
		tag = record(maxW, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "· ").Layout),
				layout.Rigid(u.Area(kit.CmpOr(v.TagID, v.TextID+":tag"), u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, theme.TextDim, v.Tag).Layout)),
			)
		})
	}
	extra := 0
	if v.Press != nil {
		extra = gtx.Dp(4 + 4 + 2 + 14)
	}
	nameNat := u.TextWidth(gtx, font, theme.TextSize, v.Text) + extra
	first, _, _ := strings.Cut(v.Text, " ")
	nameMin := min(nameNat, max(u.TextWidth(gtx, font, theme.TextSize, first)+extra, gtx.Dp(64)))
	baseOf := func() int {
		w := icon.size.X + width(buttons) + gap
		if len(buttons) > 0 && (v.Text != "" || len(names) > 0) {
			w += gap
		}
		return w
	}
	base := baseOf()
	shown := len(names)
	var more part
	moreW := 0
	if len(names) > 0 {
		var probe widget.Clickable
		moreW = record(maxW, func(gtx layout.Context) layout.Dimensions {
			return u.QuietControl(gtx, &probe, "", u.Label(theme.FontUIBold, theme.TextSize, theme.TextDim, "⋯").Layout)
		}).size.X
	}
	s.KeyedFolded = false
	if v.FoldsActions {
		var folded []menus.MenuItem
		fold := func(i int) {
			a := v.Actions[i]
			folded = slices.Insert(folded, 0, menus.MenuItem{Id: strings.TrimPrefix(a.Id, v.Strip+":"), Label: a.Label, Of: a.Of, Hint: u.Km().Hint(a.Of), Disabled: a.Off != "", Line: besideLine(a), Action: a.Do})
			v.Actions, buttons = slices.Delete(slices.Clone(v.Actions), i, i+1), slices.Delete(buttons, i, i+1)
			if len(folded) == 1 {
				side := gtx.Dp(barMenuSide)
				buttons = slices.Insert(buttons, len(v.Actions), part{size: image.Pt(side, side)})
			}
			base = baseOf()
		}
		for len(v.Actions) > 1 && base+nameNat+min(len(names), 1)*(gap+moreW) > maxW {
			i := len(v.Actions) - 1
			if v.Actions[i].Primary || v.Actions[i].Keyed {
				i--
			}
			fold(i)
		}
		if len(v.Actions) == 1 && v.Actions[0].Short != "" && base+nameNat > maxW {
			v.Actions = slices.Clone(v.Actions)
			v.Actions[0].Label = v.Actions[0].Short
			buttons[0] = actions(true)[0]
			base = baseOf()
		}
		if s.KeyedFolded = len(v.Actions) == 1 && base+min(len(names), 1)*(gap+moreW) > maxW; s.KeyedFolded {
			fold(0)
		}
		if len(folded) > 0 {
			v.Menu = func() []menus.MenuItem { return folded }
			buttons[len(v.Actions)] = record(maxW, func(gtx layout.Context) layout.Dimensions { return u.barMenuButton(gtx, s, v) })
		}
	}
	if least := base + nameMin + min(len(names), 1)*(gap+moreW); chorded && least > maxW {
		buttons = append(actions(false), controls...)
		base = baseOf()
	}
	needed := nameNat + gap/2 + tag.size.X
	if v.Wraps && v.Note != "" {
		needed += gap + max(u.TextWidth(gtx, theme.FontUI, theme.TextSizeSmall, v.Note), gtx.Dp(24)+1)
	}
	fits := func() bool {
		w := base + width(names[:shown]) + needed
		if shown > 0 {
			w += gap
		}
		if shown < len(names) {
			w += gap + moreW
		}
		return w <= maxW
	}
	for shown > 0 && !fits() {
		shown--
	}
	if shown < len(names) {
		more = record(maxW, func(gtx layout.Context) layout.Dimensions { return u.rowMore(gtx, pane, ag, s, named[shown:]) })
	}
	right := append(slices.Clone(names[:shown]), more)
	if more.size == (image.Point{}) {
		right = right[:len(right)-1]
	}
	room := maxW - base - width(right)
	if len(right) > 0 {
		room -= gap
	}
	showTag, noteW := tag.size.X > 0, 0
	nameW := nameNat
	switch {
	case room >= nameNat+gap/2+tag.size.X+gap+gtx.Dp(24):
		noteW = room - nameNat - gap/2 - tag.size.X - gap
	case room >= nameNat+gap/2+tag.size.X:
	case room >= nameNat:
		showTag = false
	default:
		showTag, nameW = false, max(room, min(nameMin, room+gap), 0)
	}
	if !showTag {
		tag = part{}
	}
	text := record(max(nameW, 0), func(gtx layout.Context) layout.Dimensions {
		l := u.Label(font, theme.TextSize, v.Ink, v.Text)
		l.MaxLines = 1
		w := l.Layout
		if v.Press != nil {
			return u.rowPress(gtx, v, w)
		}
		return u.Area(v.TextID, w)(gtx)
	})
	var note part
	if v.Note != "" && noteW > gtx.Dp(24) {
		ink := v.NoteInk
		if ink.A == 0 {
			ink = theme.TextDim
		}
		note = record(noteW, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, ink, v.Note)
			l.MaxLines = 1
			return u.Area(v.TextID+":note", l.Layout)(gtx)
		})
	}
	s.Cut = ""
	switch {
	case v.Wraps && nameW < nameNat:
		s.Cut = v.Text
	case v.Wraps && v.Note != "" && (note.size.X == 0 || noteW < u.TextWidth(gtx, theme.FontUI, theme.TextSizeSmall, v.Note)):
		s.Cut = v.Note
	case v.Fixed != "" && v.Text != "" && nameW < min(nameNat, u.TextWidth(gtx, font, theme.TextSize, v.Fixed+"…")):
		s.Cut = v.Fixed
	}
	h := gtx.Constraints.Max.Y
	place := func(x int, p part) int {
		st := op.Offset(image.Pt(x, (h-p.size.Y)/2)).Push(gtx.Ops)
		p.call.Add(gtx.Ops)
		st.Pop()
		return x + p.size.X
	}
	whole := uiview.JoinNonEmpty(" · ", v.Text, v.Note, v.Tag)
	lead := func(gtx layout.Context) layout.Dimensions {
		x := place(0, icon)
		if v.Text != "" {
			x = place(x, text)
		}
		if note.size.X > 0 {
			x = place(x+gap, note)
		}
		if tag.size.X > 0 {
			x = place(x+gap/2, tag)
		}
		return layout.Dimensions{Size: image.Pt(x, h)}
	}
	x := u.TextTip(gtx, "slot-sentence:"+string(pane.ID), whole, lead).Size.X
	for _, b := range buttons {
		x = place(x+gap, b)
	}
	at := maxW - width(right)
	inset := gtx.Dp(theme.Pad + 4)
	for i, r := range right {
		k := uiview.SlotKinds
		if i < shown {
			k = named[i]
		}
		if s.Opened && (k == s.Open || i == shown && slices.Contains(named[shown:], s.Open)) {
			s.OpenAt = image.Rect(inset+at, 0, inset+at+r.size.X, h)
		}
		at = place(at, r) + gap
	}
	if fwdSize.X > 0 {
		place(full-fwdSize.X, part{fwd, fwdSize})
	}
	return layout.Dimensions{Size: image.Pt(full, h)}
}

func (u *UI) rowPress(gtx layout.Context, v uiview.SlotView, text layout.Widget) layout.Dimensions {
	chevron := u.icons.Collapsed
	if v.Opened {
		chevron = u.icons.Expanded
	}
	dims := v.Press.Layout(gtx, kit.LabelledBox(v.TextID, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				if held, over := u.Held(v.Press, v.TextID), v.Press.Hovered(); held || over {
					kit.FillRoundRect(gtx, gtx.Constraints.Min, kit.StateFill(theme.Hover, theme.Hover, theme.Pressed, held, over), gtx.Dp(theme.Radius))
				}
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 4, Bottom: 4, Left: 4, Right: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(text),
						kit.Hspace(2),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return kit.SmallIconColour(gtx, chevron, 14, theme.TextDim)
						}),
					)
				})
			},
		)
	}))
	u.RingAround(gtx, v.Press, dims.Size, gtx.Dp(theme.Radius))
	return dims
}

const barMenuSide = 22

func (u *UI) barMenuButton(gtx layout.Context, s *uiview.PaneSlot, v uiview.SlotView) layout.Dimensions {
	s.BarMenu.Area.Activation = pointer.ButtonPrimary
	s.BarMenu.Area.AbsolutePosition = true
	s.BarMenu.Width = 420
	return s.BarMenu.LayoutLazy(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
		return u.IconButton(gtx, &s.BarMore, v.MenuID, u.icons.Dropdown, s.BarMenu.Area.Active(), barMenuSide)
	}, v.Menu)
}

func (u *UI) slotName(pane core.Pane, ag core.Agent, s *uiview.PaneSlot, k uiview.SlotKind) (name string, dot bool) {
	switch k {
	case uiview.SlotOutbox:
		one, many := core.OutboxNoun(ag.Outbox)
		if pane.ID == core.CallerConcierge {
			one, many = core.OutboxNoun(u.state.Concierge.Outbox)
			return kit.Plural(len(u.state.Concierge.Outbox), one+" queued", many+" queued"), false
		}
		if v, ok := u.state.RefusedTurn(&ag); ok {
			return uiview.UpperFirst(v.Word()), true
		}
		if words := u.state.KeptWords(&ag); words != "" {
			return uiview.UpperFirst(words), true
		}
		rest := " " + u.OutboxSays(ag, u.Now()).Rest
		return kit.Plural(len(ag.Outbox), one+rest, many+rest), rest == " not typed"
	case uiview.SlotBatch:
		return kit.Plural(u.state.BatchCount(ag.WorktreeID), "comment", "comments"), false
	case uiview.SlotRestart:
		if pane.RestartNext == nil {
			return "Needs a restart", true
		}
		return "Restarts when its turn ends", false
	case uiview.SlotSandbox:
		if _, wt, _, ok := u.state.Pane(pane.ID); ok && wt.RemEnv != "" {
			if h, ok := u.state.RemEnv(wt.RemEnv); ok {
				return core.RemEnvAgentWords(h), false
			}
		}
		name, amber, _ := uiview.SandboxName(pane, &s.Run)
		first, _, _ := strings.Cut(name, " · ")
		return first, amber
	case uiview.SlotNetwork:
		return "Network", true
	case uiview.SlotManagedMCP:
		return "MCP managed by your organisation", false
	case uiview.SlotApplying, uiview.SlotApproval:
		var card core.ApprovalCard
		if k == uiview.SlotApplying {
			card, _ = u.state.RunningCardOf(pane.ID)
		} else {
			card, _ = u.BarCard(pane.ID)
		}
		if card.Running() {
			name, _, _ := u.RowSentenceOf(card)
			return name, false
		}
		return u.CardTitle(card), false
	case uiview.SlotMCPAsk:
		return "Answered in the terminal", false
	}
	return u.SlotTitle(pane, ag, s, k), false
}

func (u *UI) rowName(gtx layout.Context, pane core.Pane, ag core.Agent, s *uiview.PaneSlot, k uiview.SlotKind) layout.Dimensions {
	name, dot := u.slotName(pane, ag, s, k)
	id := "slot-name:" + k.Key() + ":" + string(pane.ID)
	c := &s.Names[k]
	dims := u.QuietControl(gtx, c, id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !dot {
					return layout.Dimensions{}
				}
				return layout.Inset{Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					sz := gtx.Dp(8)
					kit.FillRoundRect(gtx, image.Pt(sz, sz), uiview.SbAmber(), sz/2)
					return layout.Dimensions{Size: image.Pt(sz, sz)}
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(260))
				l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, name)
				l.MaxLines = 1
				return l.Layout(gtx)
			}),
			kit.Hspace(2),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, u.icons.Dropdown, 12, theme.TextDim)
			}),
		)
	})
	if k == uiview.SlotTurnBar {
		u.turnBarNameKey(gtx, pane.ID, id, dims.Size)
	}
	return dims
}

func (u *UI) rowMore(gtx layout.Context, pane core.Pane, ag core.Agent, s *uiview.PaneSlot, folded []uiview.SlotKind) layout.Dimensions {
	id := "slot-more:" + string(pane.ID)
	return s.MoreMenu.LayoutLazy(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
		dims := u.QuietControl(gtx, &s.More, id, u.Label(theme.FontUIBold, theme.TextSize, theme.TextDim, "⋯").Layout)
		if slices.Contains(folded, uiview.SlotTurnBar) {
			u.turnBarNameKey(gtx, pane.ID, id, dims.Size)
		}
		return dims
	}, func() []menus.MenuItem {
		items := make([]menus.MenuItem, 0, len(folded))
		for _, k := range folded {
			name, _ := u.slotName(pane, ag, s, k)
			items = append(items, menus.MenuItem{Id: "slot:" + k.Key(), Label: name, Action: func() {
				s.Opened, s.Open = true, k
				u.WakeAt(u.now)
			}})
		}
		return items
	})
}

func (u *UI) rowPanels(gtx layout.Context, pane core.Pane, ag core.Agent, s *uiview.PaneSlot, width int) {
	if s.DrawnFrame+1 < u.frameN {
		s.Opened, s.Details = false, ""
	}
	s.DrawnFrame = u.frameN
	top := gtx.Dp(windowview.SlotHeight) + 1
	top += s.Over
	if s.Opened {
		id := "slot-panel:" + string(pane.ID)
		if u.clickedOutside(gtx, id) {
			s.Opened = false
		} else {
			v := u.SlotViewOf(gtx, pane, ag, s, s.Open)
			for _, a := range windowview.AskButtons(&u.WindowView, v) {
				if u.StripButton(v.Strip, a.Id).Clicked(gtx) && !a.Busy && a.Off == "" {
					a.Do()
				}
			}
			w := min(gtx.Dp(420), width-2*gtx.Dp(uiview.AskSide))
			x := min(max(s.OpenAt.Max.X-w, gtx.Dp(uiview.AskSide)), width-w-gtx.Dp(uiview.AskSide))
			u.rowPanel(gtx, id, image.Pt(x, top+gtx.Dp(theme.PadSmall)), w, func(gtx layout.Context) layout.Dimensions {
				if s.Open != uiview.SlotTurnBar {
					return u.rowPanelBody(gtx, v)
				}
				return u.TabPart(gtx, turnBarPart(pane.ID), func(gtx layout.Context) layout.Dimensions {
					return u.rowPanelBody(gtx, v)
				})
			})
			if s.Open == uiview.SlotTurnBar {
				u.turnBarKeysCome(gtx, pane.ID, ag.ID)
			}
		}
	}
	if s.Details != "" {
		card, _ := u.state.Card(s.Details)
		if u.CardAsks(card, gtx.Now) {
			s.Details = ""
			return
		}
		id := "slot-details:" + string(pane.ID)
		if u.clickedOutside(gtx, id) {
			s.Details = ""
			return
		}
		w := min(gtx.Dp(uiview.AskMaxWidth), width-2*gtx.Dp(uiview.AskSide))
		cw := u.CardWidgets(card.ID)
		maxH := gtx.Dp(480)
		if s.PaneH > 0 {
			maxH = min(maxH, s.PaneH-top-2*gtx.Dp(theme.Pad)-2*gtx.Dp(theme.Pad+2))
		}
		u.rowPanel(gtx, id, image.Pt(gtx.Dp(uiview.AskSide), top+gtx.Dp(theme.PadSmall)), w, func(gtx layout.Context) layout.Dimensions {
			cw.Under = true
			defer func() { cw.Under = false }()
			gtx.Constraints.Max.Y = max(maxH, gtx.Dp(60))
			return u.ApprovalCard(gtx, card, false)
		})
	}
}

func (u *UI) rowPanel(gtx layout.Context, id string, at image.Point, width int, content layout.Widget) {
	if width <= 0 {
		return
	}
	g := gtx
	g.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, gtx.Dp(560))}
	m := op.Record(gtx.Ops)
	u.Surface(g, gtx.Dp(8), u.Area(id, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(theme.Pad+2).Layout(gtx, content)
	}))
	panel := m.Stop()
	deferred := op.Record(gtx.Ops)
	far := gtx.Dp(20000)
	scrim := op.Offset(image.Pt(-far, -far)).Push(gtx.Ops)
	u.Area(id+":scrim", func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(2*far, 2*far)}
	})(gtx)
	scrim.Pop()
	st := op.Offset(at).Push(gtx.Ops)
	panel.Add(gtx.Ops)
	st.Pop()
	kit.Defer(gtx, deferred.Stop())
}

func (u *UI) rowPanelBody(gtx layout.Context, v uiview.SlotView) layout.Dimensions {
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if v.Icon == nil {
						return layout.Dimensions{}
					}
					return layout.Inset{Top: 1, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, v.Icon, 15, v.IconInk)
					})
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					var w layout.Widget = func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUIBold, theme.TextSize, v.Ink, v.Text)
						l.MaxLines = 3
						return l.Layout(gtx)
					}
					if v.Press != nil {
						return u.rowPress(gtx, v, w)
					}
					return u.Area(v.TextID, w)(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if v.Shut == nil {
						return layout.Dimensions{}
					}
					return u.IconButton(gtx, v.Shut, v.ShutID, u.icons.Close, false, 20)
				}),
			)
		}),
	}
	if sub := uiview.JoinNonEmpty(" · ", v.Note, v.Tag); sub != "" {
		children = append(children, kit.Vspace(2), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, sub)
			l.MaxLines = 3
			return u.Area(v.TextID+":note", l.Layout)(gtx)
		}))
	}
	buttons := windowview.AskButtons(&u.WindowView, v)
	for _, a := range buttons {
		if a.Off != "" {
			children = append(children, kit.Vspace(2), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, fullStop(a.Off))
				l.MaxLines = 3
				return u.Area(a.Id+":why", l.Layout)(gtx)
			}))
		}
	}
	if len(buttons) > 0 {
		children = append(children, kit.Vspace(theme.Pad), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gap := gtx.Dp(theme.PadSmall + 2)
			need := -gap
			for _, a := range buttons {
				need += gap + u.TextWidth(gtx, theme.FontUIMedium, kit.ButtonText(kit.ButtonRegular), a.Label) + 2*gtx.Dp(kit.ButtonInset(kit.ButtonRegular).Left)
			}
			oneRow := need <= gtx.Constraints.Max.X
			items := make([]uiview.FlowItem, 0, len(buttons))
			for _, a := range buttons {
				btn := u.For(u.StripButton(v.Strip, a.Id), a.Of)
				items = append(items, uiview.FlowItem{End: oneRow, W: func(gtx layout.Context) layout.Dimensions {
					if a.Off != "" {
						return u.DisabledButton(gtx, a.Id, a.Label, a.Off)
					}
					draw := func(gtx layout.Context) layout.Dimensions {
						return u.BusyButton(gtx, btn, a.Id, a.Label, a.Primary, a.Busy)
					}
					if a.Tip == "" || a.Busy {
						return draw(gtx)
					}
					return u.Tipped(gtx, "tooltip:"+a.Id, a.Tip, draw)
				}})
			}
			return uiview.Flow(gtx, gap, gap, false, items)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) RowSentenceOf(card core.ApprovalCard) (name, detail, when string) {
	row, n, of, ok := card.Applying()
	if !ok {
		return u.CardTitle(card), "", ""
	}
	p, _ := u.state.RowNow(card, row)
	w := u.CardWidgets(card.ID)
	key := shipview.SentenceKey{Row: row.ID, Doing: p.Doing, Step: p.Step, Percent: p.Percent, Done: p.Done, Total: p.Total, N: n, Of: of, Title: row.Title}
	if w.Sentence.Key != key || w.Sentence.Name == "" {
		name, detail, _ := rowSentence(u.rowTitle(row), p, n, of, u.now, u.rowNames(row))
		w.Sentence = shipview.SentenceCache{Key: key, Name: name, Detail: detail}
	}
	if !p.Started.IsZero() {
		when = uiview.StepTime(max(u.now.Sub(p.Started), 0))
	}
	return w.Sentence.Name, w.Sentence.Detail, when
}

func (u *UI) rowNames(it core.ApprovalItem) []string {
	var out []string
	add := func(v string) {
		if v = strings.TrimSpace(v); v != "" && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	for _, k := range []string{"branch", "name", "remote", "repo", "repository"} {
		add(it.Param(k))
	}
	if wt, ok := u.WorktreeByID(core.ID(it.Param("worktree"))); ok {
		add(wt.DisplayName())
		add(wt.Branch)
	}
	if it.Step != nil {
		add(it.Step.Target.Branch)
		add(it.Step.Target.Remote)
	}
	return out
}

func rowSentence(title string, p core.RowProgress, n, of int, now time.Time, names []string) (name, detail, when string) {
	name = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(kit.CmpOr(p.Doing, title)), "…"))
	var parts []string
	if of > 1 {
		parts = append(parts, fmt.Sprintf("step %d of %d", n, of))
	}
	how := p.Step
	if p.Percent > 0 || p.Total > 0 {
		how = p.Words()
	}
	for _, v := range names {
		if strings.Contains(name, v) {
			how = unname(how, v)
		}
	}
	how = tidy(how)
	if how != "" && !strings.HasPrefix(strings.ToLower(name), strings.ToLower(how)) {
		parts = append(parts, kit.LowerFirst(how))
	}
	if !p.Started.IsZero() {
		when = uiview.StepTime(max(now.Sub(p.Started), 0))
	}
	return name, strings.Join(parts, " · "), when
}

func tidy(s string) string {
	parts := strings.Split(s, " · ")
	out := parts[:0]
	for _, p := range parts {
		f := strings.Fields(p)
		f = slices.DeleteFunc(f, func(w string) bool { return w == "->" || w == "→" })
		for len(f) > 0 && slices.Contains([]string{"at", "to", "in", "on", "of", "for"}, strings.ToLower(f[len(f)-1])) {
			f = f[:len(f)-1]
		}
		if p := strings.Trim(strings.Join(f, " "), " ·:,"); p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, " · ")
}

func unname(s, tok string) string {
	for {
		i := strings.Index(s, tok)
		if i < 0 {
			return strings.Join(strings.Fields(s), " ")
		}
		start, end := i, i+len(tok)
		if o := strings.LastIndex(s[:start], "("); o >= 0 && !strings.Contains(s[o:start], ")") {
			if c := strings.Index(s[end:], ")"); c >= 0 {
				start, end = o, end+c+1
			}
		}
		for start > 0 && strings.ContainsRune("'\" ", rune(s[start-1])) {
			start--
		}
		for end < len(s) && strings.ContainsRune("'\"", rune(s[end])) {
			end++
		}
		s = s[:start] + " " + s[end:]
	}
}

func (u *UI) RowPanelOpen() bool {
	for _, st := range u.Term.Tags {
		if (st.Slot.Opened || st.Slot.Details != "") && st.Slot.PanelFrame+1 >= u.frameN {
			return true
		}
	}
	return false
}

func (u *UI) closeRowPanels() bool {
	closed := false
	for _, st := range u.Term.Tags {
		if st.Slot.Opened || st.Slot.Details != "" {
			st.Slot.Opened, st.Slot.Details, closed = false, "", true
		}
	}
	return closed
}
