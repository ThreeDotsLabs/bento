package ui

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/restart"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const slotHeight unit.Dp = 34

type slotKind uint8

const (
	slotApproval slotKind = iota
	slotNetwork
	slotMemory
	slotCommand
	slotInterrupted
	slotOutbox
	slotBatch
	slotManagedMCP
	slotSandbox
	slotApplying
	slotPR
	slotSignIn
	slotPrompt
	slotMCPNew
	slotMCPAsk
	slotRestart
	slotContinue
	slotAccountMove
	slotSignInTab
	slotKinds
)

const (
	slotQuiet int8 = iota + 1
	slotNote
	slotWaits
	slotBlocks
)

func (k slotKind) key() string {
	switch k {
	case slotApproval:
		return "approval"
	case slotNetwork:
		return "network"
	case slotMemory:
		return "memory"
	case slotCommand:
		return "command"
	case slotInterrupted:
		return "interrupted"
	case slotOutbox:
		return "outbox"
	case slotBatch:
		return "batch"
	case slotManagedMCP:
		return "managed-mcp"
	case slotApplying:
		return "applying"
	case slotPR:
		return "pr"
	case slotSignIn:
		return "sign-in"
	case slotPrompt:
		return "prompt"
	case slotMCPNew:
		return "mcp-new"
	case slotMCPAsk:
		return "mcp-ask"
	case slotRestart:
		return "restart"
	case slotContinue:
		return "continue"
	case slotAccountMove:
		return "account-move"
	case slotSignInTab:
		return "sign-in-tab"
	}
	return "sandbox"
}

type paneSlot struct {
	front   slotKind
	fronted bool
	known   uint32
	more    widget.Clickable
	menu    menu
	barMore widget.Clickable
	barMenu menu
	ready   bool
	run     paneRun
}

func (s *paneSlot) pick(urg [slotKinds]int8) slotKind {
	best := slotKinds
	for k := slotKind(0); k < slotKinds; k++ {
		if urg[k] > 0 && (best == slotKinds || urg[k] > urg[best]) {
			best = k
		}
	}
	if !s.fronted {
		return best
	}
	if urg[s.front] == 0 {
		s.fronted = false
		return best
	}
	for k := slotKind(0); k < slotKinds; k++ {
		switch {
		case urg[k] == 0:
			s.known &^= 1 << k
		case urg[k] > urg[s.front] && s.known&(1<<k) == 0:
			s.fronted = false
			return best
		}
	}
	return s.front
}

func (s *paneSlot) bring(k slotKind, urg [slotKinds]int8) {
	s.front, s.fronted, s.known = k, true, 0
	for o := slotKind(0); o < slotKinds; o++ {
		if urg[o] > 0 {
			s.known |= 1 << o
		}
	}
}

func (u *UI) slotBars(now time.Time, pane core.Pane, ag core.Agent, hasAgent bool) (urg [slotKinds]int8, n int) {
	if hasAgent {
		if card, ok := u.barCard(pane.ID); ok && u.cardShown(card, now) {
			urg[slotApproval] = slotNote
			if _, retry := firstUndone(card); retry && card.State == core.CardDone {
				urg[slotApproval] = slotWaits
			}
			if card.Open() || card.Running() || card.State == core.CardInterrupted {
				urg[slotApproval] = slotBlocks
			}
			if !card.Open() && urg[slotApproval] > slotWaits && u.promptCount(pane.ID) > 0 {
				urg[slotApproval] = slotWaits
			}
		}
		if _, ok := u.state.RunningCardOf(pane.ID); ok {
			urg[slotApplying] = slotWaits
		}
		if ag.Status == core.Interrupted {
			urg[slotInterrupted] = slotWaits
		}
		if len(ag.Outbox) > 0 {
			urg[slotOutbox] = slotWaits
		}
		if u.sendHereShown(ag) {
			urg[slotBatch] = slotWaits
		}
		if pane.ManagedMCP {
			urg[slotManagedMCP] = slotQuiet
		}
		if pane.RestartNext != nil {
			urg[slotRestart] = slotNote
		} else if len(restart.Restartable(u.paneLacks(pane))) > 0 {
			urg[slotRestart] = slotNote
		}
		if continueBarShown(pane) {
			urg[slotContinue] = slotNote
			if pane.ContinueNext.Starting {
				urg[slotContinue] = slotBlocks
				urg[slotApproval] = min(urg[slotApproval], slotWaits)
			}
		}
		if pane.AccountNext != "" {
			urg[slotAccountMove] = slotNote
		}
		if p, ok := u.prAfterOf(ag.WorktreeID); ok {
			urg[slotPR] = slotNote
			if p.needs() && !p.answered {
				urg[slotPR] = slotWaits
			}
		}
		if _, ok := u.signInOf(pane.ID); ok {
			urg[slotSignIn] = slotBlocks
		}
		if u.promptCount(pane.ID) > 0 {
			urg[slotPrompt] = slotBlocks
		}
		if _, ok := u.mcpAskAnsweredOf(pane.ID); ok {
			urg[slotMCPAsk] = slotNote
		}
		if pane.MCP != nil {
			if len(u.mcpWaiting(pane)) > 0 {
				urg[slotMCPNew] = slotWaits
			}
		}
	}
	if pane.Kind == core.PaneSignIn {
		if _, ok := u.signInTabOf(pane.ID); ok {
			urg[slotSignInTab] = slotBlocks
		}
	}
	s := &u.term.state(pane.ID).slot
	s.run = u.paneRuns(pane)
	urg[slotSandbox], urg[slotNetwork] = sandboxBars(pane, &s.run)
	if len(pane.Blocks) > 0 {
		urg[slotNetwork] = max(urg[slotNetwork], blockUrgency(pane, core.BlockAddress))
		urg[slotMemory] = blockUrgency(pane, core.BlockMemory)
		urg[slotCommand] = blockUrgency(pane, core.BlockCommand)
	}
	for _, v := range urg {
		if v > 0 {
			n++
		}
	}
	return urg, n
}

type slotView struct {
	strip   string
	accent  color.NRGBA
	icon    *widget.Icon
	iconInk color.NRGBA
	loading bool
	textID  string
	text    string
	ink     color.NRGBA
	bold    bool
	press   *widget.Clickable
	opened  bool
	note    string
	noteInk color.NRGBA
	tag     string
	tagID   string
	actions []stripAction
	shut    *widget.Clickable
	shutID  string
	menu    func() []menuItem
	menuID  string
	keeps   bool
}

func (u *UI) slotViewOf(gtx layout.Context, pane core.Pane, ag core.Agent, s *paneSlot, k slotKind) slotView {
	switch k {
	case slotApproval:
		card, _ := u.barCard(pane.ID)
		return u.approvalBar(card)
	case slotNetwork:
		if len(pane.Sandbox.Blocked) == 0 {
			return u.addressBlockBar(gtx, pane, ag, ag.ID != "", &s.run)
		}
		return u.networkBar(pane, &s.run)
	case slotMemory:
		return u.memoryBlockBar(gtx, pane, ag, ag.ID != "", &s.run)
	case slotCommand:
		return u.commandBlockBar(gtx, pane, ag, ag.ID != "", &s.run)
	case slotInterrupted:
		return u.interruptedBar(ag, gtx.Now)
	case slotOutbox:
		if pane.ID == core.CallerConcierge {
			return u.conciergeOutboxBar()
		}
		return u.outboxBar(ag, gtx.Now)
	case slotBatch:
		return u.sendHereBar(gtx, ag)
	case slotManagedMCP:
		return u.managedMCPBar(pane)
	case slotApplying:
		card, _ := u.state.RunningCardOf(pane.ID)
		return u.approvalBar(card)
	case slotPR:
		p, _ := u.prAfterOf(ag.WorktreeID)
		return u.prAfterBar(pane, ag, p)
	case slotSignIn:
		return u.signInBar(pane, ag, "bar:")
	case slotPrompt:
		return u.promptBar(pane)
	case slotMCPNew:
		return u.mcpNewBar(pane, ag)
	case slotMCPAsk:
		return u.mcpAskBar(pane)
	case slotRestart:
		v, _ := u.paneRestartBar(pane, ag)
		return v
	case slotContinue:
		return u.continueBar(pane)
	case slotAccountMove:
		return u.accountMoveBar(pane)
	case slotSignInTab:
		return u.signInTabBar(pane)
	}
	return u.sandboxBar(gtx, pane, &s.run)
}

const managedMCPWords = "Your organisation manages MCP on this Mac: bento's tools aren't available here"

func (u *UI) managedMCPBar(pane core.Pane) slotView {
	id := "managed-mcp:" + string(pane.ID)
	return slotView{strip: id, accent: theme.BorderLight, icon: u.icons.info, iconInk: theme.TextDim, textID: id, text: managedMCPWords, ink: theme.Text}
}

func (u *UI) slotTitle(pane core.Pane, ag core.Agent, s *paneSlot, k slotKind) string {
	switch k {
	case slotApproval:
		card, _ := u.barCard(pane.ID)
		if card.Open() && card.IsShip() {
			return shipToWord(card) + " · " + card.Summary()
		}
		if card.Open() {
			return changes(len(card.Items)) + " to approve"
		}
		return u.cardTitle(card)
	case slotNetwork:
		if b, ok := pane.BlockOf(core.BlockAddress); ok && len(pane.Sandbox.Blocked) == 0 {
			return "Blocked: " + b.Detail
		}
		return "What the network turned away"
	case slotMemory:
		b, _ := pane.BlockOf(core.BlockMemory)
		return "Killed: out of memory at " + b.Detail
	case slotCommand:
		b, _ := pane.BlockOf(core.BlockCommand)
		return "Not found: " + b.Detail
	case slotInterrupted:
		return "Interrupted by the restart"
	case slotOutbox:
		one, many := core.OutboxNoun(ag.Outbox)
		return plural(len(ag.Outbox), one+" waits", many+" wait")
	case slotBatch:
		return "Batch · " + plural(u.state.BatchCount(ag.WorktreeID), "comment", "comments")
	case slotManagedMCP:
		return "MCP managed by your organisation"
	case slotApplying:
		card, _ := u.state.RunningCardOf(pane.ID)
		return u.cardTitle(card)
	case slotPR:
		p, _ := u.prAfterOf(ag.WorktreeID)
		return p.words()
	case slotSignIn:
		w, _ := u.signInOf(pane.ID)
		if u.signInViewOf(w.URL, w.Server, u.now).waits {
			return w.Server + " · waiting for the browser"
		}
		return w.Server + " needs a sign-in"
	case slotPrompt:
		if st, a, ok := u.promptFront(pane.ID, promptHomeOf(pane.ID)); ok {
			if group := u.readGroupOf(st, a); len(group) > 0 {
				return u.promptGroupTitle(group)
			}
			return u.promptTitle(a)
		}
	case slotMCPNew:
		if w := u.mcpWaiting(pane); len(w) > 0 {
			return w[0].Name + ": not used yet"
		}
	case slotMCPAsk:
		if x, ok := u.mcpAskAnsweredOf(pane.ID); ok {
			return x.Answered
		}
	case slotRestart:
		if lacks := restart.Restartable(u.paneLacks(pane)); len(lacks) > 0 {
			return "Lacks " + restart.Names(lacks)
		}
		return "Restarts when its turn ends"
	case slotContinue:
		return u.continueBar(pane).text
	case slotAccountMove:
		if next, ok := u.state.Account(pane.AccountNext); ok {
			return "Moves to " + next.Name + " when its turn ends"
		}
	case slotSignInTab:
		v, _ := u.signInTabOf(pane.ID)
		title, _ := signInTabWords(v, u.now)
		return title
	}
	name, _, _ := sandboxName(pane, &s.run)
	return name
}

func (u *UI) layoutSlot(gtx layout.Context, pane core.Pane, ag core.Agent, urg [slotKinds]int8, n int) layout.Dimensions {
	s := &u.term.state(pane.ID).slot
	if !s.ready {
		s.ready = true
		s.menu.area.Activation = pointer.ButtonPrimary
		s.menu.area.AbsolutePosition = true
	}
	front := s.pick(urg)
	v := u.slotViewOf(gtx, pane, ag, s, front)
	for i := range v.actions {
		if u.stripButton(v.strip, v.actions[i].id).Clicked(gtx) {
			v.actions[i].do()
		}
	}
	row := func(gtx layout.Context) layout.Dimensions {
		return u.area("slot:"+string(pane.ID), func(gtx layout.Context) layout.Dimensions {
			size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(slotHeight))
			defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
			fillRect(gtx, size, theme.SurfaceRaised)
			fillRectAt(gtx, image.Rect(0, 0, gtx.Dp(3), size.Y), v.accent)
			gtx.Constraints = layout.Exact(size)
			layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Inset{Left: theme.Pad + 4, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.slotContent(gtx, pane, ag, s, v, front, urg, n-1)
				})
			})
			return layout.Dimensions{Size: size}
		})(gtx)
	}
	card := func(gtx layout.Context) layout.Dimensions {
		switch front {
		case slotPrompt:
			return u.promptUnderBar(gtx, pane.ID)
		case slotPR:
			return u.prSendUnder(gtx, ag)
		case slotSignInTab:
			return u.signInGuide(gtx, pane)
		}
		return layout.Dimensions{}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(row),
		layout.Rigid(hline(theme.Border)),
		layout.Rigid(card),
	)
}

func (u *UI) slotContent(gtx layout.Context, pane core.Pane, ag core.Agent, s *paneSlot, v slotView, front slotKind, urg [slotKinds]int8, more int) layout.Dimensions {
	children := make([]layout.FlexChild, 0, 8+2*len(v.actions))
	lead := func(gtx layout.Context) layout.Dimensions {
		font := theme.FontUI
		if v.bold {
			font = theme.FontUIBold
		}
		text := func(gtx layout.Context) layout.Dimensions {
			l := u.label(font, theme.TextSize, v.ink, v.text)
			l.MaxLines = 1
			return l.Layout(gtx)
		}
		row := func(gtx layout.Context) layout.Dimensions {
			parts := make([]layout.FlexChild, 0, 6)
			switch {
			case v.loading:
				parts = append(parts, layout.Rigid(u.loader(theme.TextDim, loaderRegular)), hspace(theme.PadSmall+2))
			case v.icon != nil:
				parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return smallIconColour(gtx, v.icon, theme.IconInline, v.iconInk)
				}), hspace(theme.PadSmall+2))
			}
			if v.press == nil && v.textID != "" {
				text = u.area(v.textID, text)
			}
			if v.note == "" && v.tag == "" {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, append(parts, layout.Flexed(1, text))...)
			}
			parts = append(parts, layout.Rigid(text), hspace(theme.Pad), layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				ink := v.noteInk
				if ink == (color.NRGBA{}) {
					ink = theme.TextDim
				}
				l := u.label(theme.FontUI, theme.TextSizeSmall, ink, v.note)
				l.MaxLines = 1
				return l.Layout(gtx)
			}))
			if v.tag != "" {
				parts = append(parts, hspace(theme.Pad), layout.Rigid(u.area(v.tagID, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, v.tag).Layout)))
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, parts...)
		}
		if v.press == nil {
			return row(gtx)
		}
		chevron := u.icons.collapsed
		if v.opened {
			chevron = u.icons.expanded
		}
		return v.press.Layout(gtx, labelledBox(v.textID, func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					if held, over := u.held(v.press, v.textID), v.press.Hovered(); held || over {
						fillRoundRect(gtx, gtx.Constraints.Min, stateFill(theme.Hover, theme.Hover, theme.Pressed, held, over), gtx.Dp(theme.Radius))
					}
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 4, Bottom: 4, Left: 4, Right: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, row),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return smallIconColour(gtx, chevron, 14, theme.TextDim)
							}),
						)
					})
				},
			)
		}))
	}
	children = append(children, layout.Flexed(1, lead))
	for i := range v.actions {
		a := v.actions[i]
		btn := u.stripButton(v.strip, a.id)
		children = append(children, hspace(theme.Pad), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			label := a.label
			if a.chord != "" {
				label += "  " + a.chord
			}
			draw := func(gtx layout.Context) layout.Dimensions {
				return u.busyButton(gtx, btn, a.id, label, a.primary, a.busy)
			}
			if a.tip == "" || a.busy {
				return draw(gtx)
			}
			return u.tipped(gtx, "tooltip:"+a.id, a.tip, draw)
		}))
	}
	if v.menu != nil {
		s.barMenu.area.Activation = pointer.ButtonPrimary
		s.barMenu.area.AbsolutePosition = true
		s.barMenu.width = 420
		children = append(children, hspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return s.barMenu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
				return u.iconButton(gtx, &s.barMore, v.menuID, u.icons.dropdown, s.barMenu.area.Active(), 22)
			}, v.menu)
		}))
	}
	if v.shut != nil {
		children = append(children, hspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.iconButton(gtx, v.shut, v.shutID, u.icons.close, false, 22)
		}))
	}
	if more > 0 {
		children = append(children, hspace(theme.Pad), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return s.menu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
				var behind []string
				for k := slotKind(0); k < slotKinds; k++ {
					if urg[k] != 0 && k != front {
						behind = append(behind, u.slotTitle(pane, ag, s, k))
					}
				}
				sentence := plural(more, "more waits", "more wait") + " here: " + strings.Join(behind, "; ")
				return u.textTip(gtx, "slot-more:"+string(pane.ID), sentence, func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &s.more, "slot-more:"+string(pane.ID), fmt.Sprintf("+%d ▾", more), false)
				})
			}, func() []menuItem {
				items := make([]menuItem, 0, more)
				for k := slotKind(0); k < slotKinds; k++ {
					if urg[k] == 0 || k == front {
						continue
					}
					items = append(items, menuItem{id: "slot:" + k.key(), label: u.slotTitle(pane, ag, s, k), action: func() {
						s.bring(k, urg)
						u.wakeAt(gtx.Now)
					}})
				}
				return items
			})
		}))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}
