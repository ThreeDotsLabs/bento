package settingsview

import (
	"fmt"
	"image"
	"image/color"
	"path/filepath"
	"strings"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/text"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/concierge"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type ConciergeSource interface {
	Concierge() concierge.Status
	ConciergeLine(st core.ConciergeSettings) string
}

func (u *SettingsView) SetConciergeSource(s ConciergeSource) { u.ConciergeSrc = s }

type ConciergeView struct {
	hints                widget.Clickable
	newChat              widget.Clickable
	more                 widget.Clickable
	moreMenu             menus.Menu
	strip                widget.Clickable
	hintsOpen            bool
	examples             []widget.Clickable
	permissions          widget.Clickable
	retry                widget.Clickable
	openSettings         widget.Clickable
	signIn, otherAccount widget.Clickable
	asking               bool
	keep, withdraw       widget.Clickable
}

const newChatWithdraws = "the user started a new chat"

func (u *SettingsView) cardWaits() bool {
	card, ok := u.State().CardOf(core.CallerConcierge)
	return ok && (card.Open() || card.State == core.CardRevising)
}

func (u *SettingsView) newChat() {
	if u.cardWaits() {
		u.Concierge.asking = true
		return
	}
	u.Concierge.asking = false
	u.Sink().Push(core.RestartConcierge{Fresh: true})
	u.RefocusConcierge()
}

func (u *SettingsView) newChatAsk(gtx layout.Context) layout.Dimensions {
	v := &u.Concierge
	return layout.Inset{Left: 8, Right: 8, Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.BoxPadded(gtx, theme.Batch, theme.SurfaceRaised, theme.Pad, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, "A card waits: withdraw it and start a new chat?")
					l.MaxLines = 2
					return u.Area("concierge:new-chat-ask", l.Layout)(gtx)
				}),
				kit.Vspace(4),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "The Concierge is told the card was withdrawn; nothing on it runs.")
					l.MaxLines = 2
					return l.Layout(gtx)
				}),
				kit.Vspace(theme.PadSmall+2),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, layout.Spacer{}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Button(gtx, &v.withdraw, "concierge:new-chat-withdraw", "Withdraw and Start New Chat", false)
						}),
						kit.Hspace(8),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Button(gtx, &v.keep, "concierge:new-chat-keep", "Keep Chatting", true)
						}),
					)
				}),
			)
		})
	})
}

type hintGroup struct {
	icon     func(ic kit.IconSet) *widget.Icon
	title    string
	line     string
	examples []string
	keys     string
	setUp    bool
}

func HintLine(g hintGroup) string { return g.line }

func (u *SettingsView) ConciergeAsksWords(short bool) string {
	loosensNothing := !u.State().Settings.Concierge.AskFirst()
	var allowed []string
	for _, k := range askKinds {
		if u.State().Allowed(core.CallerConcierge, k.kind) {
			allowed = append(allowed, k.name)
		}
	}
	if short {
		var except []string
		if loosensNothing {
			except = append(except, "what loosens nothing")
		}
		if len(allowed) > 0 {
			except = append(except, "what you allowed")
		}
		if len(except) == 0 {
			return "asks before it changes anything"
		}
		return "asks first, except " + strings.Join(except, " and ")
	}
	var except []string
	if loosensNothing {
		except = append(except, "a setting that loosens nothing: that it changes at once, with Undo")
	}
	if len(allowed) > 0 {
		except = append(except, "what you allowed in Settings › Concierge ("+strings.Join(allowed, ", ")+"): that it does without a card, with Undo")
	}
	if len(except) == 0 {
		return "The Concierge asks before it changes anything."
	}
	return "The Concierge asks before it changes anything, except " + strings.Join(except, "; and ") + "."
}

var ConciergeHints = []hintGroup{
	{icon: func(ic kit.IconSet) *widget.Icon { return ic.Spaces }, title: "Set up bento", line: "It asks about your project and how you work, then shows everything for your approval.",
		examples: []string{core.SetUpMessage}, setUp: true},
	{icon: func(ic kit.IconSet) *widget.Icon { return ic.Pr }, title: "Start from an issue or pull request", line: "Paste its link; the Concierge picks where and writes the instruction.",
		keys: "⌘V a link"},
	{icon: func(ic kit.IconSet) *widget.Icon { return ic.Branch }, title: "Split work into worktrees", line: "Paste a list; the Concierge proposes a worktree and an agent for each item.",
		examples: []string{"Split these into worktrees in … : ", "Same, but start the agents in plan mode"}},
	{icon: func(ic kit.IconSet) *widget.Icon { return ic.Settings }, title: "Change settings",
		line:     "Any Settings row, new spaces, MCP permissions and a team change's commit. Never Settings › Concierge or a secret's value.",
		examples: []string{"Make the terminal font 14", "Add … as a space"}},
	{icon: func(ic kit.IconSet) *widget.Icon { return ic.Pr }, title: "Pull requests", line: "Read threads and checks, reply, create a PR.",
		examples: []string{"Which of my PRs have unanswered comments?", "Create a PR for this branch"}},
	{icon: func(ic kit.IconSet) *widget.Icon { return ic.Close }, title: "Tidy up", line: "Close tabs, rename, remove merged worktrees.",
		examples: []string{"Close idle agent tabs", "Remove worktrees whose PR is merged"}},
}

func (u *SettingsView) ShowConcierge() {
	if u.ConciergeSrc == nil {
		return
	}
	u.ShowToolWindow(uiview.TwConcierge)
	u.SetFocusArea(uiview.AreaConcierge)
	u.SetLastToolWindow(uiview.TwConcierge)
	u.RefocusConcierge()
}

func (u *SettingsView) ToggleConcierge() {
	switch {
	case !u.ConciergeOpen():
		u.ShowConcierge()
	case u.FocusArea() != uiview.AreaConcierge:
		u.ShowConcierge()
	default:
		u.HideToolWindow(uiview.TwConcierge)
	}
}

func (u *SettingsView) AskConcierge(text string) {
	u.ShowConcierge()
	if text != "" {
		u.Sink().Push(core.ConciergeType{Text: text})
	}
}

func (u *SettingsView) ConciergeBody(gtx layout.Context) layout.Dimensions {
	v := &u.Concierge
	st := u.ConciergeSrc.Concierge()
	if v.hints.Clicked(gtx) || v.strip.Clicked(gtx) {
		v.hintsOpen = !v.hintsOpen
	}
	if v.newChat.Clicked(gtx) {
		u.newChat()
	}
	if v.keep.Clicked(gtx) {
		v.asking = false
		u.RefocusConcierge()
	}
	if v.withdraw.Clicked(gtx) && v.asking {
		v.asking = false
		u.Sink().Push(core.WithdrawCard{Caller: core.CallerConcierge, Why: newChatWithdraws, At: gtx.Now})
		u.Sink().Push(core.RestartConcierge{Fresh: true})
		u.RefocusConcierge()
	}
	if v.asking && !u.cardWaits() {
		v.asking = false
	}
	if v.retry.Clicked(gtx) {
		u.Sink().Push(core.RestartConcierge{})
		u.RefocusConcierge()
	}
	if v.openSettings.Clicked(gtx) || v.permissions.Clicked(gtx) {
		u.OpenSettingsAt(uiview.PageConcierge)
	}
	if v.signIn.Clicked(gtx) {
		if st := u.ConciergeSrc.Concierge(); st.SignInAccountID != "" {
			u.Sink().Push(core.SignInAgain{AccountID: core.ID(st.SignInAccountID)})
		}
	}
	if v.otherAccount.Clicked(gtx) {
		u.OpenSettingsAt(uiview.PageAccounts)
		u.openAddAccount()
	}
	for len(v.examples) < len(ConciergeHints)*2 {
		v.examples = append(v.examples, widget.Clickable{})
	}
	for i := range ConciergeHints {
		for j, ex := range ConciergeHints[i].examples {
			if v.examples[i*2+j].Clicked(gtx) {
				if ConciergeHints[i].setUp {
					u.SetUpWithConcierge()
				} else {
					u.AskConcierge(ex)
				}
				v.hintsOpen = false
			}
		}
	}
	if u.OverviewOpen() && u.State().InFront() == core.CallerConcierge {
		return u.ToolWindow(gtx, "Concierge", uiview.AreaConcierge, u.conciergeToolbar, func(gtx layout.Context) layout.Dimensions {
			return kit.LabelledBox("concierge:card-in-front", func(gtx layout.Context) layout.Dimensions {
				return u.EmptyHint(gtx, "The Concierge's card is in front, over the board.")
			})(gtx)
		})
	}
	prompted := u.State().Concierge.Prompted
	children := []layout.FlexChild{layout.Rigid(kit.Hline(theme.Border))}
	switch {
	case u.Look().Hints:
	case st.State == concierge.NoSignIn:
	case !prompted || v.hintsOpen:
		children = append(children, layout.Rigid(u.conciergeHints), layout.Rigid(kit.Hline(theme.Border)))
	default:
		children = append(children, layout.Rigid(u.hintsStrip), layout.Rigid(u.asksLine), layout.Rigid(kit.Hline(theme.Border)))
	}
	if st.ManagedMCP {
		children = append(children, layout.Rigid(u.conciergeManagedMCP), layout.Rigid(kit.Hline(theme.Border)))
	}
	if v.asking {
		children = append(children, layout.Rigid(u.newChatAsk))
	}
	if run, ok := u.State().RunningCardOf(core.CallerConcierge); ok && run.Running() {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 8, Right: 8, Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.ApplyingLine(gtx, run)
			})
		}))
	}
	if card, ok := u.BarCard(core.CallerConcierge); ok && u.CardShown(card, gtx.Now) {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.Y = gtx.Constraints.Max.Y * 6 / 10
			if u.ConciergeFillsPane() {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(uiview.ConciergeCardWide))
			}
			return layout.UniformInset(8).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.ApprovalCard(gtx, card, false)
			})
		}))
	}
	u.PromptSee(core.CallerConcierge, uiview.PromptColumn)
	asked, folded := u.WalkConciergeAsks(gtx)
	if urg, n := u.conciergeAsks(); n > 0 {
		if asked > 0 && urg[uiview.SlotPrompt] > 0 {
			n--
		}
		if n > 0 || folded {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.LayoutSlot(gtx, uiview.ConciergePane, core.Agent{Name: "the Concierge", Outbox: u.State().Concierge.Outbox}, urg, n)
			}))
		}
	}
	if u.AskShown(core.CallerConcierge, uiview.PromptColumn) {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.Y = gtx.Constraints.Max.Y * 7 / 10
			return layout.UniformInset(8).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.AskInPlace(gtx, uiview.ConciergePane, uiview.PromptColumn)
			})
		}))
	}
	children = append(children, layout.Rigid(u.ConciergeAtOnce))
	if out := u.State().Concierge.Outbox; len(out) > 0 {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.conciergeOutboxText(gtx, out)
		}))
	}
	if st.Provider != "" && !u.Look().Account && st.State != concierge.NoSignIn {
		text := st.Provider
		if st.Account != "" {
			text += " · " + st.Account
		}
		if st.Model != "" {
			text += " · " + uiview.AgentMetricsWords(core.Agent{Model: st.Model, ContextUsed: st.ContextUsed, Cost: st.Cost, CostKnown: st.CostKnown, APIDuration: st.APIDuration})
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(8).Layout(gtx, u.Area("concierge:account-model", u.NoteColour(text, theme.TextDim)))
		}))
	}
	children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
		return u.conciergeChat(gtx, st)
	}))
	title := "New chat"
	if t := u.conciergeTitle(); t != "" {
		title = t
	}
	if u.State().Concierge.SettingUp() {
		title = "Setting up bento"
	}
	sub := u.Area("concierge:title", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "· "+title).Layout)
	return u.ToolWindowSub(gtx, "Concierge", sub, uiview.AreaConcierge, u.conciergeToolbar, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *SettingsView) conciergeAsks() (urg [uiview.SlotKinds]int8, n int) {
	if u.PromptCount(core.CallerConcierge) > 0 {
		urg[uiview.SlotPrompt] = uiview.SlotBlocks
	}
	if _, ok := u.McpAskAnsweredOf(core.CallerConcierge); ok {
		urg[uiview.SlotMCPAsk] = uiview.SlotNote
	}
	if _, ok := u.SignInOf(core.CallerConcierge); ok {
		urg[uiview.SlotSignIn] = uiview.SlotBlocks
	}
	if len(u.State().Concierge.Outbox) > 0 {
		urg[uiview.SlotOutbox] = uiview.SlotWaits
	}
	for _, v := range urg {
		if v > 0 {
			n++
		}
	}
	return urg, n
}

func (u *SettingsView) ConciergeOutboxBar() uiview.SlotView {
	working := theme.StatusColor(core.Working)
	text := "Goes to the Concierge when its turn ends"
	switch {
	case u.ConciergeSrc.Concierge().State != concierge.Running:
		text = "Goes to the Concierge when it starts"
	case u.State().Concierge.Unsent:
		text = "Held while you type in its input · Send Now types it into your line"
	}
	return uiview.SlotView{
		Strip: "concierge-outbox", Accent: working, Icon: u.Icons().History, IconInk: working,
		TextID: "concierge-outbox-bar", Text: text, Ink: theme.Text,
		Actions: []uiview.StripAction{{Id: "concierge-outbox-send-now", Label: "Send Now", Do: func() { u.Sink().Push(core.SendConciergeOutboxNow{}) }}},
	}
}

func (u *SettingsView) conciergeOutboxText(gtx layout.Context, out []core.OutboxItem) layout.Dimensions {
	var rows []layout.FlexChild
	for _, it := range out {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, strings.TrimSpace(it.Text))
				l.MaxLines = 8
				return u.Area("concierge-outbox:"+string(it.ID), l.Layout)(gtx)
			})
		}))
	}
	return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

func (u *SettingsView) conciergeToolbar(gtx layout.Context) layout.Dimensions {
	v := &u.Concierge
	v.moreMenu.Area.Activation = pointer.ButtonPrimary
	v.moreMenu.Area.AbsolutePosition = true
	v.more.Clicked(gtx)
	items := []menus.MenuItem{
		{Id: "concierge-new-chat", Label: "New Chat", Action: u.newChat},
		{Id: "concierge-restart", Label: "Restart Concierge", Action: func() {
			u.Sink().Push(core.RestartConcierge{})
			u.RefocusConcierge()
		}},
		menus.Separator(),
		{Id: "concierge-settings", Label: "Settings › Concierge…", Action: func() { u.OpenSettingsAt(uiview.PageConcierge) }},
	}
	_, waits := u.WaitingProposal()
	items = append(items, menus.MenuItem{Id: "concierge-review-proposal", Label: "Review Proposal in Settings…", Hint: u.Hint(keymap.ReviewProposal),
		Disabled: !waits, Action: u.ReviewWaitingProposal})
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.IconButton(gtx, &v.hints, "btn:concierge-hints", u.Icons().Info, v.hintsOpen || !u.State().Concierge.Prompted, 24)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.IconButton(gtx, &v.newChat, "btn:concierge-new-chat", u.Icons().Add, false, 24)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.moreMenu.Layout(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
				return u.IconButton(gtx, &v.more, "btn:concierge-more", u.Icons().More, false, 24)
			}, items)
		}),
	)
}

func (u *SettingsView) conciergeTitle() string {
	if t := u.Shells()(core.CallerConcierge); t != nil {
		return t.Snapshot().Title
	}
	return ""
}

func (u *SettingsView) conciergeManagedMCP(gtx layout.Context) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad, Top: theme.PadSmall + 2, Bottom: theme.PadSmall + 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, u.Icons().Info, theme.IconInline, theme.TextDim)
			}),
			kit.Hspace(theme.PadSmall),
			layout.Flexed(1, u.Area("concierge:managed-mcp", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, uiview.ManagedMCPWords).Layout)),
		)
	})
}

func (u *SettingsView) hintsStrip(gtx layout.Context) layout.Dimensions {
	return u.Concierge.strip.Layout(gtx, kit.Labelled("concierge:hints-strip", func(gtx layout.Context) layout.Dimensions {
		return kit.Hbar(gtx, 26, color.NRGBA{}, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return uiview.SmallIcon(gtx, u.Icons().Collapsed, theme.IconChevron)
					}),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, "What can the Concierge do?").Layout),
				)
			})
		})
	}))
}

func (u *SettingsView) asksLine(gtx layout.Context) layout.Dimensions {
	return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad, Bottom: 6}.Layout(gtx, u.Area("concierge:asks-short", func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, u.ConciergeAsksWords(true))
		l.MaxLines = 2
		return l.Layout(gtx)
	}))
}

func (u *SettingsView) conciergeHints(gtx layout.Context) layout.Dimensions {
	v := &u.Concierge
	var rows []layout.FlexChild
	rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.Label(theme.FontUIBold, theme.TextSize, theme.Text, "What can the Concierge do?").Layout),
			layout.Flexed(1, layout.Spacer{}.Layout),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Click an example to type it").Layout),
		)
	}), kit.Vspace(6))
	for i, g := range ConciergeHints {
		i, g := i, g
		rows = append(rows, layout.Rigid(kit.Hline(theme.Border)), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						sz := gtx.Dp(24)
						gtx.Constraints = layout.Exact(image.Pt(sz, sz))
						kit.FillRoundRect(gtx, image.Pt(sz, sz), theme.SurfaceRaised, gtx.Dp(5))
						return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return kit.SmallIconColour(gtx, g.icon(u.Icons()), 14, theme.Accent)
						})
					}),
					kit.Hspace(10),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						var ex []layout.FlexChild
						if g.keys != "" {
							ex = append(ex, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Right: 6, Bottom: 4}.Layout(gtx, u.Area(fmt.Sprintf("concierge:keys:%d", i), u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, g.keys).Layout))
							}))
						}
						why := ""
						if g.setUp {
							why = u.SetUpWhy()
						}
						for j, text := range g.examples {
							j, text := j, text
							ex = append(ex, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Inset{Right: 6, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
									id := fmt.Sprintf("concierge:example:%d:%d", i, j)
									if why != "" {
										return u.Tipped(gtx, "tooltip:"+id, why, u.Area(id+":disabled", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, text).Layout))
									}
									return u.ExampleChip(gtx, &v.examples[i*2+j], id, text)
								})
							}))
						}
						if why != "" {
							ex = append(ex, layout.Rigid(u.Area("concierge:set-up-why", u.NoteColour(why, uiview.SbAmber()))))
						}
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(u.Label(theme.FontUIBold, theme.TextSize, theme.Text, g.title).Layout),
							kit.Vspace(2),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, HintLine(g))
								l.MaxLines = 3
								return l.Layout(gtx)
							}),
							kit.Vspace(4),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return layout.Flex{Axis: layout.Vertical, Alignment: layout.Start}.Layout(gtx, ex...)
							}),
						)
					}),
				)
			})
		}))
	}
	rows = append(rows, layout.Rigid(kit.Hline(theme.Border)), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, u.Area("concierge:asks", func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, u.ConciergeAsksWords(false))
					l.MaxLines = 3
					return l.Layout(gtx)
				})),
				kit.Hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Link(gtx, &v.permissions, "concierge:permissions", "Permissions")
				}),
			)
		})
	}))
	return layout.Inset{Left: 14, Right: 14, Top: 10, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

func (u *SettingsView) ExampleChip(gtx layout.Context, c *widget.Clickable, id, text string) layout.Dimensions {
	return u.Ringed(gtx, c, kit.RingPill, func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					bg := kit.StateFill(color.NRGBA{}, theme.Hover, theme.Pressed, u.Held(c, id), c.Hovered())
					r := gtx.Constraints.Min.Y / 2
					rr := clip.RRect{Rect: image.Rectangle{Max: gtx.Constraints.Min}, SE: r, SW: r, NE: r, NW: r}
					if bg.A > 0 {
						kit.FillRoundRect(gtx, gtx.Constraints.Min, bg, r)
					}
					u.Strokes.Rrect(gtx, rr.Rect, r, 1, theme.BorderLight)
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 9, Right: 9, Top: 3, Bottom: 3}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, text).Layout)
				},
			)
		}))
	})
}

func (u *SettingsView) conciergeChat(gtx layout.Context, st concierge.Status) layout.Dimensions {
	v := &u.Concierge
	kit.Fill(gtx, theme.Bg)
	state := func(title, line string, buttons ...layout.FlexChild) layout.Dimensions {
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(340))
			children := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.WarningTriangle(gtx, gtx.Dp(16)) }),
				kit.Vspace(8),
				layout.Rigid(u.Area("concierge:state", u.Label(theme.FontUIBold, theme.TextSize, theme.Text, title).Layout)),
				kit.Vspace(4),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, line).Layout),
				kit.Vspace(10),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, buttons...)
				}),
			}
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx, children...)
		})
	}
	settingsBtn := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.Button(gtx, &v.openSettings, "btn:concierge-settings", "Settings › Concierge…", false)
	})
	retryBtn := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.Button(gtx, &v.retry, "btn:concierge-retry", "Retry", true)
	})
	switch st.State {
	case concierge.NoSignIn:
		return u.conciergeNoSignIn(gtx, st)
	case concierge.NotFound:
		return state("The Concierge needs Claude Code", "claude was not found: "+st.Detail, settingsBtn, kit.Hspace(8), retryBtn)
	case concierge.TooOld:
		return state(orText(st.Version, "This Claude Code")+" is too old", "The Concierge needs --tools to start with read-only tools, and will not start without them.", settingsBtn, kit.Hspace(8), retryBtn)
	case concierge.Failed:
		return state("The Concierge could not start", st.Detail, settingsBtn, kit.Hspace(8), retryBtn)
	}
	t := u.Shells()(core.CallerConcierge)
	if t == nil {
		return layout.Center.Layout(gtx, u.Area("concierge:state", u.Label(theme.FontUI, theme.TextSize, theme.TextDim, "Starting the Concierge…").Layout))
	}
	return u.DrawConciergeTerm(gtx, t)
}

func ConciergeNoSignInWords(st concierge.Status) (title, why, through string) {
	acc := orText(st.SignInAccount, "its account")
	who := "The Concierge uses "
	if st.NewAgentsToo {
		who = "The Concierge and new agents use "
	}
	why = who + acc + "."
	if st.Detail != "" {
		why = who + acc + ", and " + strings.TrimSuffix(st.Detail, ".") + "."
	}
	return "Sign in to " + providerBrand(st.Provider) + " to use the Concierge", why,
		"Sign in through bento: your sign-in never goes into a sandbox, and you switch accounts in one click."
}

func providerBrand(provider string) string {
	if provider == "Codex" {
		return "Codex"
	}
	return "Claude"
}

func (u *SettingsView) conciergeNoSignIn(gtx layout.Context, st concierge.Status) layout.Dimensions {
	v := &u.Concierge
	title, why, through := ConciergeNoSignInWords(st)
	line := func(id, s string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, s)
			l.MaxLines, l.Alignment, l.LineHeightScale = 0, text.Middle, 1.35
			return u.Area(id, l.Layout)(gtx)
		})
	}
	kit.Fill(gtx, theme.Bg)
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X-gtx.Dp(32), gtx.Dp(440))
		gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, title)
				l.Alignment = text.Middle
				return u.Area("concierge:state", l.Layout)(gtx)
			}),
			kit.Vspace(8),
			line("concierge:no-sign-in-why", why),
			kit.Vspace(4),
			line("concierge:no-sign-in-through", through),
			kit.Vspace(14),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Button(gtx, &v.otherAccount, "btn:concierge-other-account", "Use Another Account…", false)
					}),
					kit.Hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Button(gtx, &v.signIn, "btn:concierge-sign-in", "Sign In…", true)
					}),
				)
			}),
		)
	})
}

func orText(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

func conciergeInstructions(dir string) string { return filepath.Join(dir, "concierge.md") }

func (u *SettingsView) ConciergeWaitingTip() string {
	if u.ConciergeInColumn() {
		return ""
	}
	card, ok := u.State().CardOf(core.CallerConcierge)
	if !ok || !card.Open() {
		return ""
	}
	return "Concierge: " + kit.Plural(len(card.Items), "change waits", "changes wait") + " for your approval"
}

func (u *SettingsView) ConciergeWaiting(gtx layout.Context) layout.Widget {
	if u.ConciergeInColumn() {
		return nil
	}
	card, ok := u.State().CardOf(core.CallerConcierge)
	if !ok || !card.Open() {
		return nil
	}
	n := len(card.Items)
	return kit.LabelledBox("concierge:waiting", func(gtx layout.Context) layout.Dimensions {
		bg := theme.Mix(theme.Batch, theme.BatchPeak, u.ConciergePulse(gtx))
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				r := gtx.Constraints.Min.Y / 2
				kit.FillRoundRect(gtx, gtx.Constraints.Min, bg, r)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 4, Right: 4}.Layout(gtx, u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.TextOnAccent, fmt.Sprint(n)).Layout)
			},
		)
	})
}
