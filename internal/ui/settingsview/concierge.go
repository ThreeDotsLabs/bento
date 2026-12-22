package settingsview

import (
	"fmt"
	"image"
	"image/color"
	"path/filepath"
	"strings"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/text"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/agent"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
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
	CardWhole              bool
	hints                  widget.Clickable
	newChat                widget.Clickable
	more                   widget.Clickable
	moreMenu               menus.Menu
	strip                  widget.Clickable
	hintsOpen, hintsFolded bool
	closeHints             widget.Clickable
	hintsList              widget.List
	tiles                  []widget.Clickable
	dry                    op.Ops
	cardFolded             core.ID
	permissions            widget.Clickable
	retry                  widget.Clickable
	openSettings           widget.Clickable
	pickAgent              widget.Clickable
	signIn, otherAccount   widget.Clickable
	asking                 bool
	keep, withdraw         widget.Clickable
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
	icon    func(ic kit.IconSet) *widget.Icon
	title   string
	line    string
	example string
	keys    string
	setUp   bool
}

func HintLine(g hintGroup) string { return g.line }

func (u *SettingsView) ConciergeAsksWords() string {
	const asks = "The Concierge will ask for confirmation before changing anything"
	allowed := !u.State().Settings.Concierge.AskFirst()
	for _, k := range askKinds {
		allowed = allowed || u.State().ChangeAnswer(core.CallerConcierge, core.StepFacts{Kind: k.kind}).RunsAtOnce()
	}
	if allowed {
		return asks + ", except what you allowed in Settings › Concierge."
	}
	return asks + "."
}

var ConciergeHints = []hintGroup{
	{icon: func(ic kit.IconSet) *widget.Icon { return ic.Spaces }, title: "Set up bento", line: "Tell it about your project; approve what it sets up.",
		example: core.SetUpMessage, setUp: true},
	{icon: func(ic kit.IconSet) *widget.Icon { return ic.Pr }, title: "Start from an issue or PR", line: "Paste a link; it picks where and writes the instruction.",
		keys: "a link in the chat"},
	{icon: func(ic kit.IconSet) *widget.Icon { return ic.Branch }, title: "Split work into worktrees", line: "Paste a list; a worktree and an agent for each.",
		example: "Split these into worktrees in … : "},
	{icon: func(ic kit.IconSet) *widget.Icon { return ic.Settings }, title: "Change settings",
		line:    "Settings, spaces and MCP permissions; never Settings › Concierge.",
		example: "Make the terminal font 14"},
	{icon: func(ic kit.IconSet) *widget.Icon { return ic.Pr }, title: "Pull requests", line: "Read threads and checks, reply, create one.",
		example: "Which of my PRs have unanswered comments?"},
	{icon: func(ic kit.IconSet) *widget.Icon { return ic.Close }, title: "Tidy up", line: "Close tabs, rename, remove merged worktrees.",
		example: "Close idle agent tabs"},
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
		u.conciergeOpened(func(c *reportpb.Usage) { c.Concierge.OpenedFrom.ToolWindow++ })
		u.ShowConcierge()
	case u.FocusArea() != uiview.AreaConcierge:
		u.ShowConcierge()
	default:
		u.HideToolWindow(uiview.TwConcierge)
	}
}

func (u *SettingsView) AskConcierge(text string) {
	u.conciergeOpened(func(c *reportpb.Usage) { c.Concierge.OpenedFrom.AskConcierge++ })
	u.ShowConcierge()
	if text != "" {
		u.Sink().Push(core.ConciergeType{Text: text})
	}
}

func (u *SettingsView) ConciergeBody(gtx layout.Context) layout.Dimensions {
	v := &u.Concierge
	st := u.ConciergeSrc.Concierge()
	if v.hints.Clicked(gtx) || v.strip.Clicked(gtx) {
		if u.hintsShown() {
			u.closeHints()
		} else {
			v.hintsOpen = true
		}
	}
	if v.closeHints.Clicked(gtx) {
		u.closeHints()
		u.RefocusConcierge()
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
	if v.pickAgent.Clicked(gtx) {
		u.OpenSettingsAt(uiview.PageAccounts)
	}
	if v.openSettings.Clicked(gtx) || v.permissions.Clicked(gtx) {
		u.OpenSettingsAt(uiview.PageConcierge)
	}
	if v.signIn.Clicked(gtx) {
		if st := u.ConciergeSrc.Concierge(); st.SignInAccountID != "" {
			cmd := core.Command(core.SignInAgain{AccountID: core.ID(st.SignInAccountID), From: core.SignInFromConcierge})
			if acc, ok := u.State().Account(core.ID(st.SignInAccountID)); ok {
				cmd = SignInCommand(acc, core.SignInFromConcierge)
			}
			u.Sink().Push(cmd)
		}
	}
	if v.otherAccount.Clicked(gtx) {
		u.OpenSettingsAt(uiview.PageAccounts)
		u.openAddAccount()
	}
	for len(v.tiles) < len(ConciergeHints) {
		v.tiles = append(v.tiles, widget.Clickable{})
	}
	for i, g := range ConciergeHints {
		if v.tiles[i].Clicked(gtx) && g.keys == "" {
			if g.setUp {
				u.SetUpWithConcierge()
			} else {
				u.AskConcierge(g.example)
			}
			v.hintsOpen, v.hintsFolded = false, true
		}
	}
	if card, ok := u.BarCard(core.CallerConcierge); ok && card.ID != v.cardFolded {
		v.cardFolded = card.ID
		v.hintsOpen, v.hintsFolded = false, true
	}
	if u.OverviewOpen() && u.State().InFront() == core.CallerConcierge {
		return u.ToolWindow(gtx, "Concierge", uiview.AreaConcierge, u.conciergeToolbar, func(gtx layout.Context) layout.Dimensions {
			return kit.LabelledBox("concierge:card-in-front", func(gtx layout.Context) layout.Dimensions {
				return u.EmptyHint(gtx, "The Concierge's card is in front, over the board.")
			})(gtx)
		})
	}
	children := []layout.FlexChild{layout.Rigid(kit.Hline(theme.Border))}
	switch {
	case u.Look().Hints:
	case st.State == concierge.NoSignIn:
	case u.hintsShown():
		children = append(children, layout.Rigid(u.conciergeHints), layout.Rigid(kit.Hline(theme.Border)))
	default:
		children = append(children, layout.Rigid(u.hintsStrip), layout.Rigid(kit.Hline(theme.Border)))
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
	if card, ok := u.BarCard(core.CallerConcierge); ok && u.CardShown(card, gtx.Now) && !u.State().CardPreparing(card) {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !v.CardWhole {
				gtx.Constraints.Max.Y = gtx.Constraints.Max.Y * 6 / 10
			}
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
	if out := u.State().Concierge.Outbox; u.conciergeOutboxWaits() {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.conciergeOutboxText(gtx, out)
		}))
	}
	children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
		return u.conciergeChat(gtx, st)
	}))
	if st.Provider != "" && !u.Look().Account && st.State != concierge.NoSignIn {
		text := st.Provider
		if st.Account != "" {
			text += " · " + st.Account
		}
		metrics := ""
		if st.Model != "" {
			metrics = uiview.AgentMetricsWords(core.Agent{Model: st.Model, Effort: st.Effort, ContextUsed: st.ContextUsed, Cost: st.Cost, CostKnown: st.CostKnown, APIDuration: st.APIDuration})
		}
		line := func(gtx layout.Context) layout.Dimensions {
			if metrics == "" || !u.HasModelMark(st.Model) {
				all := text
				if metrics != "" {
					all += " · " + metrics
				}
				return u.NoteColour(all, theme.TextDim)(gtx)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				layout.Rigid(u.NoteColour(text+" · ", theme.TextDim)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 2.5, Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.ModelMark(gtx, st.Model, theme.IconStatus, theme.TextDim)
					})
				}),
				layout.Flexed(1, u.NoteColour(metrics, theme.TextDim)),
			)
		}
		children = append(children, layout.Rigid(kit.Hline(theme.Border)), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(8).Layout(gtx, u.Area("concierge:account-model", line))
		}))
	}
	title := "New chat"
	if t := u.conciergeTitle(); t != "" {
		title = t
	}
	if u.State().Concierge.SettingUp() {
		title = "Setting up Bento"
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
	if u.conciergeOutboxWaits() {
		urg[uiview.SlotOutbox] = uiview.SlotWaits
	}
	for _, v := range urg {
		if v > 0 {
			n++
		}
	}
	return urg, n
}

const conciergeTyping = 3 * time.Second

func (u *SettingsView) conciergeOutboxWaits() bool {
	c := u.State().Concierge
	if len(c.Outbox) == 0 {
		return false
	}
	if c.Working || c.Unsent || u.ConciergeSrc.Concierge().State != concierge.Running {
		return true
	}
	shows := c.Outbox[0].Created.Add(conciergeTyping)
	if u.Now().Before(shows) {
		u.WakeAt(shows)
		return false
	}
	return true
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
	items = append(items, menus.MenuItem{Id: "concierge-review-proposal", Label: "Review Proposal in Settings…", Hint: u.Hint(keymap.ReviewProposal), Of: keymap.ReviewProposal,
		Disabled: !waits, Action: u.ReviewWaitingProposal})
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.IconButton(gtx, &v.hints, "btn:concierge-hints", u.Icons().Info, u.hintsShown(), 24)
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

func (u *SettingsView) hintsSeen() bool {
	return u.State().Concierge.HintsSeen || u.State().Concierge.Prompted
}

func (u *SettingsView) hintsShown() bool {
	v := &u.Concierge
	return v.hintsOpen || (!u.hintsSeen() && !v.hintsFolded)
}

func (u *SettingsView) closeHints() {
	v := &u.Concierge
	v.hintsOpen, v.hintsFolded = false, true
	if !u.hintsSeen() {
		u.Sink().Push(core.CloseConciergeHints{})
	}
}

const (
	hintsTwoColumns = 380
	hintsChatRoom   = 160
)

func (u *SettingsView) conciergeHints(gtx layout.Context) layout.Dimensions {
	v := &u.Concierge
	gtx.Constraints.Max.Y = max(gtx.Constraints.Max.Y-gtx.Dp(hintsChatRoom), gtx.Dp(96))
	gtx.Constraints.Min.Y = 0
	v.hintsList.Axis = layout.Vertical
	return u.MaterialList(gtx, &v.hintsList, 1, func(gtx layout.Context, _ int) layout.Dimensions {
		if u.ConciergeFillsPane() {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(uiview.ConciergeCardWide))
		}
		return layout.Inset{Left: 14, Right: 14, Top: 10, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, "What can the Concierge do?").Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.IconButton(gtx, &v.closeHints, "btn:concierge-hints-close", u.Icons().Close, false, 22)
						}),
					)
				}),
				kit.Vspace(10),
				layout.Rigid(u.hintTiles),
				kit.Vspace(10),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
						layout.Flexed(1, u.Area("concierge:asks", func(gtx layout.Context) layout.Dimensions {
							l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, u.ConciergeAsksWords())
							l.MaxLines = 3
							return l.Layout(gtx)
						})),
						kit.Hspace(8),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Link(gtx, &v.permissions, "concierge:permissions", "Permissions")
						}),
					)
				}),
			)
		})
	})
}

func (u *SettingsView) hintTiles(gtx layout.Context) layout.Dimensions {
	cols := 1
	if gtx.Constraints.Max.X >= gtx.Dp(hintsTwoColumns) {
		cols = 2
	}
	gap := gtx.Dp(8)
	w := (gtx.Constraints.Max.X - gap*(cols-1)) / cols
	n := len(ConciergeHints)
	var rows []layout.FlexChild
	for r := 0; r < n; r += cols {
		r := r
		if r > 0 {
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Dimensions{Size: image.Pt(0, gap)}
			}))
		}
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			h := 0
			for i := r; i < min(r+cols, n); i++ {
				h = max(h, u.tileHeight(gtx, i, w))
			}
			var cells []layout.FlexChild
			for i := r; i < min(r+cols, n); i++ {
				i := i
				if i > r {
					cells = append(cells, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Dimensions{Size: image.Pt(gap, 0)}
					}))
				}
				cells = append(cells, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints = layout.Exact(image.Pt(w, h))
					return u.hintTile(gtx, i)
				}))
			}
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, cells...)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (u *SettingsView) tileHeight(gtx layout.Context, i, w int) int {
	v := &u.Concierge
	v.dry.Reset()
	gtx.Ops = &v.dry
	gtx.Constraints = layout.Constraints{Max: image.Pt(w, gtx.Constraints.Max.Y)}
	return u.tileContent(gtx, i, "").Size.Y
}

func (u *SettingsView) hintTile(gtx layout.Context, i int) layout.Dimensions {
	v := &u.Concierge
	g := ConciergeHints[i]
	id := fmt.Sprintf("concierge:tile:%d", i)
	why := ""
	if g.setUp {
		why = u.SetUpWhy()
	}
	frame := func(gtx layout.Context, fill, edge color.NRGBA) layout.Dimensions {
		size := gtx.Constraints.Min
		kit.PlainFace(gtx, size, fill == theme.Hover, fill == theme.Pressed)
		u.tileContent(gtx, i, why)
		return layout.Dimensions{Size: size}
	}
	switch {
	case g.keys != "":
		return u.Area(id, func(gtx layout.Context) layout.Dimensions { return frame(gtx, theme.Bg, theme.Border) })(gtx)
	case why != "":
		return u.Tipped(gtx, "tooltip:"+id, why, u.Area(id+":disabled", func(gtx layout.Context) layout.Dimensions {
			return frame(gtx, theme.Bg, theme.Border)
		}))
	}
	c := &v.tiles[i]
	return u.Ringed(gtx, c, gtx.Dp(6), func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
			held, over := u.Held(c, id), c.Hovered()
			edge := theme.Border
			if held || over {
				edge = theme.BorderLight
			}
			return frame(gtx, kit.StateFill(theme.Bg, theme.Hover, theme.Pressed, held, over), edge)
		}))
	})
}

func (u *SettingsView) tileContent(gtx layout.Context, i int, why string) layout.Dimensions {
	g := ConciergeHints[i]
	gtx.Constraints.Min = image.Point{}
	foot := func(gtx layout.Context) layout.Dimensions {
		switch {
		case g.keys != "":
			return u.Area(fmt.Sprintf("concierge:keys:%d", i), u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, u.Hint(keymap.TerminalPaste)+" "+g.keys).Layout)(gtx)
		case why != "":
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextFaint, `"`+g.example+`"`).Layout),
				kit.Vspace(2),
				layout.Rigid(u.Area("concierge:set-up-why", u.NoteColour(why, uiview.SbAmber()))),
			)
		}
		l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, `"`+strings.TrimSpace(g.example)+`"`)
		l.MaxLines = 2
		return l.Layout(gtx)
	}
	ink := theme.Text
	if why != "" {
		ink = theme.TextDim
	}
	return layout.UniformInset(10).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						sz := gtx.Dp(22)
						gtx.Constraints = layout.Exact(image.Pt(sz, sz))
						kit.FillRoundRect(gtx, image.Pt(sz, sz), theme.SurfaceRaised, gtx.Dp(5))
						return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return kit.SmallIconColour(gtx, g.icon(u.Icons()), 14, theme.Accent)
						})
					}),
					kit.Hspace(8),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUIBold, theme.TextSizeTitle, ink, g.title)
						l.MaxLines = 2
						return l.Layout(gtx)
					}),
				)
			}),
			kit.Vspace(4),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSize, theme.TextDim, g.line)
				l.MaxLines = 4
				return l.Layout(gtx)
			}),
			kit.Vspace(6),
			layout.Rigid(foot),
		)
	})
}

func (u *SettingsView) ExampleChip(gtx layout.Context, c *widget.Clickable, id, text string) layout.Dimensions {
	return u.Ringed(gtx, c, kit.RingPill, func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					kit.ChipFace(gtx, gtx.Constraints.Min, false, c.Hovered(), u.Held(c, id))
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
	case concierge.NoAgent:
		title, line := NoAgentWords(u.State())
		return state(title, line, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &v.pickAgent, "btn:concierge-pick-agent", "Settings › Accounts…", true)
		}))
	case concierge.NotFound:
		title, line := NotFoundWords(st)
		return state(title, line, settingsBtn, kit.Hspace(8), retryBtn)
	case concierge.TooOld:
		return state(TooOldTitle(st), TooOldLine(st), settingsBtn, kit.Hspace(8), retryBtn)
	case concierge.Failed:
		return state("The Concierge could not start", st.Detail, settingsBtn, kit.Hspace(8), retryBtn)
	}
	t := u.Shells()(core.CallerConcierge)
	if t == nil {
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(520))
			return u.UnderLoad(gtx, "concierge:start-wait", kit.Load{What: "bento is starting the Concierge's claude", Op: "concierge/start"}, layout.Inset{Left: theme.PadSmall, Right: theme.PadSmall},
				func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 12, Right: 12}.Layout(gtx, u.Area("concierge:state", u.Label(theme.FontUI, theme.TextSize, theme.TextDim, "Starting the Concierge…").Layout))
				})
		})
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
	through = "Sign in through bento: your sign-in never goes into a sandbox, and you switch accounts in one click."
	switch providerBrand(st.Provider) {
	case "Claude":
		through = "claude signs in in your browser and keeps the sign-in in this Mac's Keychain."
	case "OpenCode":
		through = "Sign In… runs opencode auth login: pick a provider, then sign in or paste its key. Or use an Anthropic or OpenAI key from Settings › Accounts."
	}
	return "Sign in to " + providerBrand(st.Provider) + " to use the Concierge", why, through
}

func providerBrand(provider string) string {
	switch provider {
	case "Codex", "OpenCode":
		return provider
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

func NotFoundWords(st concierge.Status) (title, line string) {
	return "The Concierge needs " + orText(st.Provider, "its agent"), orText(st.Program, "its program") + " was not found: " + st.Detail
}

func TooOldTitle(st concierge.Status) string {
	return orText(st.Version, "This "+orText(st.Provider, "agent")) + " is too old"
}

func TooOldLine(st concierge.Status) string {
	if st.Provider == core.AgentOpencode.Display() {
		return "The Concierge runs OpenCode " + agent.OpencodeMinVersion + " or later, started as opencode itself (not a script), so bento holds what it may do."
	}
	return "The Concierge needs --tools to start with read-only tools, and will not start without them."
}

func NoAgentWords(s *core.State) (title, line string) {
	var installed []string
	for _, f := range s.AgentsFound {
		if f.Installed() {
			installed = append(installed, s.AgentWordName(f.Word))
		}
	}
	switch len(installed) {
	case 0:
		return "Install an agent", "bento runs Claude Code, Codex or OpenCode and found none on this Mac. Install one, then pick it in Settings › Accounts."
	case 1:
		return "Pick the agent you use", "This Mac has " + installed[0] + ". The Concierge runs the one you pick."
	}
	return "Pick the agent you use", "This Mac has " + strings.Join(installed[:len(installed)-1], ", ") + " and " + installed[len(installed)-1] + ". The Concierge runs the one you pick."
}
