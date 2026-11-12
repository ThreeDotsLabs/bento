package ui

import (
	"fmt"
	"image"
	"image/color"
	"path/filepath"
	"strings"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type ConciergeSource interface {
	Concierge() concierge.Status
	ConciergeLine(st core.ConciergeSettings) string
}

func (u *UI) SetConciergeSource(s ConciergeSource) { u.conciergeSrc = s }

func (u *UI) ConciergeOpen() bool { return u.docks.shown(twConcierge) }

type conciergeView struct {
	hints          widget.Clickable
	newChat        widget.Clickable
	more           widget.Clickable
	moreMenu       menu
	strip          widget.Clickable
	hintsOpen      bool
	examples       []widget.Clickable
	permissions    widget.Clickable
	retry          widget.Clickable
	openSettings   widget.Clickable
	asking         bool
	keep, withdraw widget.Clickable
}

const newChatWithdraws = "the user started a new chat"

func (u *UI) cardWaits() bool {
	card, ok := u.state.CardOf(core.CallerConcierge)
	return ok && (card.Open() || card.State == core.CardRevising)
}

func (u *UI) newChat() {
	if u.cardWaits() {
		u.concierge.asking = true
		return
	}
	u.concierge.asking = false
	u.sink.Push(core.RestartConcierge{Fresh: true})
	u.term.refocus = core.CallerConcierge
}

func (u *UI) newChatAsk(gtx layout.Context) layout.Dimensions {
	v := &u.concierge
	return layout.Inset{Left: 8, Right: 8, Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.boxPadded(gtx, theme.Batch, theme.SurfaceRaised, theme.Pad, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUIMedium, theme.TextSize, theme.Text, "A card waits: withdraw it and start a new chat?")
					l.MaxLines = 2
					return u.area("concierge:new-chat-ask", l.Layout)(gtx)
				}),
				vspace(4),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "The Concierge is told the card was withdrawn; nothing on it runs.")
					l.MaxLines = 2
					return l.Layout(gtx)
				}),
				vspace(theme.PadSmall+2),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, layout.Spacer{}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.button(gtx, &v.withdraw, "concierge:new-chat-withdraw", "Withdraw and Start New Chat", false)
						}),
						hspace(8),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.button(gtx, &v.keep, "concierge:new-chat-keep", "Keep Chatting", true)
						}),
					)
				}),
			)
		})
	})
}

type hintGroup struct {
	icon              func(u *UI) *widget.Icon
	title             string
	line              string
	examples          []string
	keys              string
	lineConfigure     string
	examplesConfigure []string
}

func (u *UI) hintLine(g hintGroup) string {
	if g.lineConfigure != "" && u.beta(core.BetaConfigure) {
		return g.lineConfigure
	}
	return g.line
}

func (u *UI) hintExamples(g hintGroup) []string {
	if g.examplesConfigure != nil && u.beta(core.BetaConfigure) {
		return g.examplesConfigure
	}
	return g.examples
}

func (u *UI) conciergeAsksWords(short bool) string {
	if u.beta(core.BetaConfigure) && !u.state.Settings.Concierge.AskFirst {
		if short {
			return "asks first, except what loosens nothing"
		}
		return "The Concierge asks before it changes anything, except a setting that loosens nothing: that it changes at once, with Undo."
	}
	if short {
		return "asks before it changes anything"
	}
	return "The Concierge asks before it changes anything."
}

var conciergeHints = []hintGroup{
	{icon: func(u *UI) *widget.Icon { return u.icons.pr }, title: "Start from an issue or pull request", line: "Paste its link; the Concierge picks where and writes the instruction.",
		keys: "⌘V a link"},
	{icon: func(u *UI) *widget.Icon { return u.icons.branch }, title: "Split work into worktrees", line: "Paste a list; the Concierge proposes a worktree and an agent for each item.",
		examples: []string{"Split these into worktrees in … : ", "Same, but start the agents in plan mode"}},
	{icon: func(u *UI) *widget.Icon { return u.icons.settings }, title: "Change settings",
		line:              "Fonts, notifications, review and usage; a space's settings files, on a card. Never Settings › Concierge.",
		examples:          []string{"Make the terminal font 14", "No sound when an agent finishes"},
		lineConfigure:     "Any Settings row, new spaces, MCP permissions and a team change's commit. Never Settings › Concierge, Beta or a secret's value.",
		examplesConfigure: []string{"Make the terminal font 14", "Add … as a space"}},
	{icon: func(u *UI) *widget.Icon { return u.icons.pr }, title: "Pull requests", line: "Read threads and checks, reply, create a PR.",
		examples: []string{"Which of my PRs have unanswered comments?", "Create a PR for this branch"}},
	{icon: func(u *UI) *widget.Icon { return u.icons.close }, title: "Tidy up", line: "Close tabs, rename, remove merged worktrees.",
		examples: []string{"Close idle agent tabs", "Remove worktrees whose PR is merged"}},
}

func (u *UI) showConcierge() {
	if u.conciergeSrc == nil || !u.beta(core.BetaConcierge) {
		return
	}
	u.showToolWindow(twConcierge)
	u.focusArea = areaConcierge
	u.lastToolWindow = twConcierge
	u.term.refocus = core.CallerConcierge
}

func (u *UI) toggleConcierge() {
	switch {
	case !u.docks.shown(twConcierge):
		u.showConcierge()
	case u.focusArea != areaConcierge:
		u.showConcierge()
	default:
		u.hideToolWindow(twConcierge)
	}
}

func (u *UI) askConcierge(text string) {
	u.showConcierge()
	if text != "" {
		u.sink.Push(core.ConciergeType{Text: text})
	}
}

func (u *UI) conciergeBody(gtx layout.Context) layout.Dimensions {
	v := &u.concierge
	st := u.conciergeSrc.Concierge()
	if v.hints.Clicked(gtx) || v.strip.Clicked(gtx) {
		v.hintsOpen = !v.hintsOpen
	}
	if v.newChat.Clicked(gtx) {
		u.newChat()
	}
	if v.keep.Clicked(gtx) {
		v.asking = false
		u.term.refocus = core.CallerConcierge
	}
	if v.withdraw.Clicked(gtx) && v.asking {
		v.asking = false
		u.sink.Push(core.WithdrawCard{Caller: core.CallerConcierge, Why: newChatWithdraws, At: gtx.Now})
		u.sink.Push(core.RestartConcierge{Fresh: true})
		u.term.refocus = core.CallerConcierge
	}
	if v.asking && !u.cardWaits() {
		v.asking = false
	}
	if v.retry.Clicked(gtx) {
		u.sink.Push(core.RestartConcierge{})
		u.term.refocus = core.CallerConcierge
	}
	if v.openSettings.Clicked(gtx) || v.permissions.Clicked(gtx) {
		u.openSettingsAt(pageConcierge)
	}
	for len(v.examples) < len(conciergeHints)*2 {
		v.examples = append(v.examples, widget.Clickable{})
	}
	for i := range conciergeHints {
		for j, ex := range u.hintExamples(conciergeHints[i]) {
			if v.examples[i*2+j].Clicked(gtx) {
				u.askConcierge(ex)
				v.hintsOpen = false
			}
		}
	}
	if u.overviewOpen() && u.state.InFront() == core.CallerConcierge {
		return u.toolWindow(gtx, "Concierge", areaConcierge, u.conciergeToolbar, func(gtx layout.Context) layout.Dimensions {
			return labelledBox("concierge:card-in-front", func(gtx layout.Context) layout.Dimensions {
				return u.emptyHint(gtx, "The Concierge's card is in front, over the board.")
			})(gtx)
		})
	}
	prompted := u.state.Concierge.Prompted
	children := []layout.FlexChild{layout.Rigid(hline(theme.Border))}
	switch {
	case u.look.Hints:
	case !prompted || v.hintsOpen:
		children = append(children, layout.Rigid(u.conciergeHints), layout.Rigid(hline(theme.Border)))
	default:
		children = append(children, layout.Rigid(u.hintsStrip), layout.Rigid(hline(theme.Border)))
	}
	if st.ManagedMCP {
		children = append(children, layout.Rigid(u.conciergeManagedMCP), layout.Rigid(hline(theme.Border)))
	}
	if v.asking {
		children = append(children, layout.Rigid(u.newChatAsk))
	}
	if run, ok := u.state.RunningCardOf(core.CallerConcierge); ok && run.Running() {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 8, Right: 8, Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.applyingLine(gtx, run)
			})
		}))
	}
	if card, ok := u.barCard(core.CallerConcierge); ok && u.cardShown(card, gtx.Now) {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.Y = gtx.Constraints.Max.Y * 6 / 10
			return layout.UniformInset(8).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.approvalCard(gtx, card, false)
			})
		}))
	}
	u.promptSee(core.CallerConcierge, promptColumn)
	if urg, n := u.conciergeAsks(); n > 0 {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.layoutSlot(gtx, conciergePane, core.Agent{Name: "the Concierge", Outbox: u.state.Concierge.Outbox}, urg, n)
		}))
	}
	if out := u.state.Concierge.Outbox; len(out) > 0 {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.conciergeOutboxText(gtx, out)
		}))
	}
	if st.Provider != "" && !u.look.Account {
		text := st.Provider
		if st.Account != "" {
			text += " · " + st.Account
		}
		if st.Model != "" {
			text += " · " + agentMetricsWords(core.Agent{Model: st.Model, ContextUsed: st.ContextUsed, Cost: st.Cost, CostKnown: st.CostKnown, APIDuration: st.APIDuration})
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(8).Layout(gtx, u.area("concierge:account-model", u.noteColour(text, theme.TextDim)))
		}))
	}
	children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
		return u.conciergeChat(gtx, st)
	}))
	title := "New chat"
	if t := u.conciergeTitle(); t != "" {
		title = t
	}
	sub := u.area("concierge:title", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "· "+title).Layout)
	return u.toolWindowSub(gtx, "Concierge", sub, areaConcierge, u.conciergeToolbar, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *UI) conciergeAsks() (urg [slotKinds]int8, n int) {
	if u.promptCount(core.CallerConcierge) > 0 {
		urg[slotPrompt] = slotBlocks
	}
	if _, ok := u.mcpAskAnsweredOf(core.CallerConcierge); ok {
		urg[slotMCPAsk] = slotNote
	}
	if _, ok := u.signInOf(core.CallerConcierge); ok {
		urg[slotSignIn] = slotBlocks
	}
	if len(u.state.Concierge.Outbox) > 0 {
		urg[slotOutbox] = slotWaits
	}
	for _, v := range urg {
		if v > 0 {
			n++
		}
	}
	return urg, n
}

func (u *UI) conciergeOutboxBar() slotView {
	working := theme.StatusColor(core.Working)
	text := "Goes to the Concierge when its turn ends"
	switch {
	case u.conciergeSrc.Concierge().State != concierge.Running:
		text = "Goes to the Concierge when it starts"
	case u.state.Concierge.Unsent:
		text = "Held while you type in its input · Send Now types it into your line"
	}
	return slotView{
		strip: "concierge-outbox", accent: working, icon: u.icons.history, iconInk: working,
		textID: "concierge-outbox-bar", text: text, ink: theme.Text,
		actions: []stripAction{{id: "concierge-outbox-send-now", label: "Send Now", do: func() { u.sink.Push(core.SendConciergeOutboxNow{}) }}},
	}
}

func (u *UI) conciergeOutboxText(gtx layout.Context, out []core.OutboxItem) layout.Dimensions {
	var rows []layout.FlexChild
	for _, it := range out {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, strings.TrimSpace(it.Text))
				l.MaxLines = 8
				return u.area("concierge-outbox:"+string(it.ID), l.Layout)(gtx)
			})
		}))
	}
	return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

func (u *UI) conciergeToolbar(gtx layout.Context) layout.Dimensions {
	v := &u.concierge
	v.moreMenu.area.Activation = pointer.ButtonPrimary
	v.moreMenu.area.AbsolutePosition = true
	v.more.Clicked(gtx)
	items := []menuItem{
		{id: "concierge-new-chat", label: "New Chat", action: u.newChat},
		{id: "concierge-restart", label: "Restart Concierge", action: func() {
			u.sink.Push(core.RestartConcierge{})
			u.term.refocus = core.CallerConcierge
		}},
		separator(),
		{id: "concierge-settings", label: "Settings › Concierge…", action: func() { u.openSettingsAt(pageConcierge) }},
	}
	if u.beta(core.BetaConfigure) {
		_, waits := u.waitingProposal()
		items = append(items, menuItem{id: "concierge-review-proposal", label: "Review Proposal in Settings…", hint: u.hint(keymap.ReviewProposal),
			disabled: !waits, action: u.reviewWaitingProposal})
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.iconButton(gtx, &v.hints, "btn:concierge-hints", u.icons.info, v.hintsOpen || !u.state.Concierge.Prompted, 24)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.iconButton(gtx, &v.newChat, "btn:concierge-new-chat", u.icons.add, false, 24)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.moreMenu.layout(u, gtx, func(gtx layout.Context) layout.Dimensions {
				return u.iconButton(gtx, &v.more, "btn:concierge-more", u.icons.more, false, 24)
			}, items)
		}),
	)
}

func (u *UI) conciergeTitle() string {
	if t := u.shells(core.CallerConcierge); t != nil {
		return t.Snapshot().Title
	}
	return ""
}

func (u *UI) conciergeManagedMCP(gtx layout.Context) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad, Top: theme.PadSmall + 2, Bottom: theme.PadSmall + 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return smallIconColour(gtx, u.icons.info, theme.IconInline, theme.TextDim)
			}),
			hspace(theme.PadSmall),
			layout.Flexed(1, u.area("concierge:managed-mcp", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, managedMCPWords).Layout)),
		)
	})
}

func (u *UI) hintsStrip(gtx layout.Context) layout.Dimensions {
	return u.concierge.strip.Layout(gtx, labelled("concierge:hints-strip", func(gtx layout.Context) layout.Dimensions {
		return hbar(gtx, 26, color.NRGBA{}, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return smallIcon(gtx, u.icons.collapsed, theme.IconChevron)
					}),
					hspace(theme.PadSmall),
					layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "What can the Concierge do?").Layout),
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return smallIconColour(gtx, u.icons.lock, 11, theme.TextFaint)
					}),
					hspace(4),
					layout.Rigid(u.area("concierge:asks-short", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, u.conciergeAsksWords(true)).Layout)),
				)
			})
		})
	}))
}

func (u *UI) conciergeHints(gtx layout.Context) layout.Dimensions {
	v := &u.concierge
	var rows []layout.FlexChild
	rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.label(theme.FontUIBold, theme.TextSize, theme.Text, "What can the Concierge do?").Layout),
			layout.Flexed(1, layout.Spacer{}.Layout),
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Click an example to type it").Layout),
		)
	}), vspace(6))
	for i, g := range conciergeHints {
		i, g := i, g
		rows = append(rows, layout.Rigid(hline(theme.Border)), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						sz := gtx.Dp(24)
						gtx.Constraints = layout.Exact(image.Pt(sz, sz))
						fillRoundRect(gtx, image.Pt(sz, sz), theme.SurfaceRaised, gtx.Dp(5))
						return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return smallIconColour(gtx, g.icon(u), 14, theme.Accent)
						})
					}),
					hspace(10),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						var ex []layout.FlexChild
						if g.keys != "" {
							ex = append(ex, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Right: 6, Bottom: 4}.Layout(gtx, u.area(fmt.Sprintf("concierge:keys:%d", i), u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, g.keys).Layout))
							}))
						}
						for j, text := range u.hintExamples(g) {
							j, text := j, text
							ex = append(ex, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Right: 6, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									return u.exampleChip(gtx, &v.examples[i*2+j], fmt.Sprintf("concierge:example:%d:%d", i, j), text)
								})
							}))
						}
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(u.label(theme.FontUIBold, theme.TextSize, theme.Text, g.title).Layout),
							vspace(2),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, u.hintLine(g))
								l.MaxLines = 3
								return l.Layout(gtx)
							}),
							vspace(4),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Vertical, Alignment: layout.Start}.Layout(gtx, ex...)
							}),
						)
					}),
				)
			})
		}))
	}
	rows = append(rows, layout.Rigid(hline(theme.Border)), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return smallIconColour(gtx, u.icons.lock, 12, theme.TextDim)
				}),
				hspace(4),
				layout.Flexed(1, u.area("concierge:asks", func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, u.conciergeAsksWords(false))
					l.MaxLines = 3
					return l.Layout(gtx)
				})),
				hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.link(gtx, &v.permissions, "concierge:permissions", "Permissions")
				}),
			)
		})
	}))
	return layout.Inset{Left: 14, Right: 14, Top: 10, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

func (u *UI) exampleChip(gtx layout.Context, c *widget.Clickable, id, text string) layout.Dimensions {
	return u.ringed(gtx, c, ringPill, func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, labelled(id, func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					bg := stateFill(color.NRGBA{}, theme.Hover, theme.Pressed, u.held(c, id), c.Hovered())
					r := gtx.Constraints.Min.Y / 2
					rr := clip.RRect{Rect: image.Rectangle{Max: gtx.Constraints.Min}, SE: r, SW: r, NE: r, NW: r}
					if bg.A > 0 {
						fillRoundRect(gtx, gtx.Constraints.Min, bg, r)
					}
					u.strokes.rrect(gtx, rr.Rect, r, 1, theme.BorderLight)
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 9, Right: 9, Top: 3, Bottom: 3}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, text).Layout)
				},
			)
		}))
	})
}

func (u *UI) conciergeChat(gtx layout.Context, st concierge.Status) layout.Dimensions {
	v := &u.concierge
	fill(gtx, theme.Bg)
	state := func(title, line string, buttons ...layout.FlexChild) layout.Dimensions {
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(340))
			children := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.warningTriangle(gtx, gtx.Dp(16)) }),
				vspace(8),
				layout.Rigid(u.area("concierge:state", u.label(theme.FontUIBold, theme.TextSize, theme.Text, title).Layout)),
				vspace(4),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, line).Layout),
				vspace(10),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, buttons...)
				}),
			}
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx, children...)
		})
	}
	settingsBtn := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.button(gtx, &v.openSettings, "btn:concierge-settings", "Settings › Concierge…", false)
	})
	retryBtn := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.button(gtx, &v.retry, "btn:concierge-retry", "Retry", true)
	})
	switch st.State {
	case concierge.NotFound:
		return state("The Concierge needs Claude Code", "claude was not found: "+st.Detail, settingsBtn, hspace(8), retryBtn)
	case concierge.TooOld:
		return state(orText(st.Version, "This Claude Code")+" is too old", "The Concierge needs --tools to start with read-only tools, and will not start without them.", settingsBtn, hspace(8), retryBtn)
	case concierge.Failed:
		return state("The Concierge could not start", st.Detail, settingsBtn, hspace(8), retryBtn)
	}
	t := u.shells(core.CallerConcierge)
	if t == nil {
		return layout.Center.Layout(gtx, u.area("concierge:state", u.label(theme.FontUI, theme.TextSize, theme.TextDim, "Starting the Concierge…").Layout))
	}
	return u.term.layout(u, gtx, core.Pane{ID: core.CallerConcierge, Kind: core.PaneConcierge}, t)
}

func orText(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

func conciergeInstructions(dir string) string { return filepath.Join(dir, "concierge.md") }

func (u *UI) conciergeWaitingTip() string {
	if u.columnOf(twConcierge) != nil {
		return ""
	}
	card, ok := u.state.CardOf(core.CallerConcierge)
	if !ok || !card.Open() {
		return ""
	}
	return "Concierge: " + plural(len(card.Items), "change waits", "changes wait") + " for your approval"
}

func (u *UI) conciergeWaiting(gtx layout.Context) layout.Widget {
	if u.columnOf(twConcierge) != nil {
		return nil
	}
	card, ok := u.state.CardOf(core.CallerConcierge)
	if !ok || !card.Open() {
		return nil
	}
	n := len(card.Items)
	return labelledBox("concierge:waiting", func(gtx layout.Context) layout.Dimensions {
		bg := theme.Mix(theme.Batch, theme.BatchPeak, u.conciergePulse(gtx))
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				r := gtx.Constraints.Min.Y / 2
				fillRoundRect(gtx, gtx.Constraints.Min, bg, r)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 4, Right: 4}.Layout(gtx, u.label(theme.FontUIBold, theme.TextSizeSmall, theme.TextOnAccent, fmt.Sprint(n)).Layout)
			},
		)
	})
}

func hatIcon(gtx layout.Context, size int, c color.NRGBA) layout.Dimensions {
	px := func(f float64) int { return int(float64(size)*f + 0.5) }
	fill := func(x0, y0, x1, y1, r int) {
		fillRoundRectAt(gtx, image.Rect(x0, y0, x1, y1), c, r)
	}
	brimH := max(px(0.11), 2)
	band := max(px(0.07), 1)
	foot := max(px(0.08), 1)
	brimTop := size - brimH - px(0.05)
	crownL, crownR := px(0.25), px(0.75)
	fill(crownL, px(0.14), crownR, brimTop-band-foot, max(px(0.07), 1))
	fill(crownL, brimTop-foot, crownR, brimTop, 0)
	fill(px(0.02), brimTop, size-px(0.02), brimTop+brimH, max(px(0.05), 1))
	return layout.Dimensions{Size: image.Pt(size, size)}
}
