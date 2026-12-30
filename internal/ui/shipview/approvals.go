package shipview

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/notify"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type CardWidgets struct {
	RunSteps                                    NoticeButtons
	AskReview                                   widget.Clickable
	StopWay                                     widget.Clickable
	Under                                       bool
	Order                                       []string
	Lit                                         string
	Press                                       string
	Sheet                                       asksheet.Sheet
	NoFoot                                      bool
	InCard                                      bool
	Look                                        bool
	LookTicks                                   bool
	LookKindW                                   int
	Col                                         asksheet.Column
	Shared                                      string
	SharedLead, SharedEdit                      core.ID
	SpaceKindW                                  int
	spaceCol                                    asksheet.Column
	Result                                      asksheet.ResultLine
	lookKinds                                   []asksheet.Row
	dots, more                                  []asksheet.Item
	Sentence                                    SentenceCache
	Approve, Reject, large, details, closeLarge widget.Clickable
	Revise, Send                                widget.Clickable
	SendBack                                    widget.Clickable
	NoteEdit, NoteDelete                        widget.Clickable
	Cont, Retry, Skip, Dismiss                  widget.Clickable
	Rows                                        map[core.ID]*uiview.ApprovalRow
	Open                                        bool
	Folding                                     bool
	Homes                                       [uiview.HomeKinds]uiview.CardHome
	Moments                                     uiview.MomentsOf
	CancelRow                                   widget.Clickable
	Proposal                                    proposalWidgets
	OpenTool                                    widget.Clickable
	HandOpen                                    widget.Clickable
	ReadChosen, ReadWhy                         string
}

func (u *ShipView) CardShown(card core.ApprovalCard, now time.Time) bool {
	if len(card.Items) == 0 {
		return false
	}
	if card.Open() || card.State == core.CardApplying || card.Until.IsZero() {
		return true
	}
	return now.Before(card.Until) || u.CardWidgets(card.ID).Open
}

func (u *ShipView) KindIcon(k core.ApprovalKind) *widget.Icon {
	switch k {
	case core.KindCreateWorktree, core.KindNewBranch:
		return u.Icons().Branch
	case core.KindSendPrompt:
		return u.Icons().Send
	case core.KindSetSetting, core.KindChangeSetting:
		return u.Icons().Settings
	case core.KindReviewRule:
		return u.Icons().Generated
	case core.KindSpaceFile:
		return u.Icons().Settings
	case core.KindRename, core.KindFormatFile:
		return u.Icons().Edit
	case core.KindCloseTab, core.KindKillAgent:
		return u.Icons().Close
	case core.KindReply, core.KindComment, core.KindReview:
		return u.Icons().Comment
	case core.KindMoveChanges, core.KindMoveAccount:
		return u.Icons().Moved
	case core.KindRestartAgent:
		return u.Icons().Restart
	case core.KindRemoveWorktree:
		return u.Icons().Trash
	case core.KindMergePR:
		return u.Icons().Pr
	case core.KindRequestReview, core.KindRunCI:
		return u.Icons().Refresh
	case core.KindUseSpace:
		return u.Icons().Folder
	case core.KindAddRemote:
		return u.Icons().Link
	}
	return u.Icons().Info
}

func (u *ShipView) CardCallee(card core.ApprovalCard) string {
	if card.Caller == core.CallerConcierge {
		return "the Concierge"
	}
	if ag, ok := u.State().AgentForPane(card.Caller); ok && ag.Name != "" {
		return ag.Name
	}
	if card.CallerName != "" {
		return card.CallerName
	}
	return "the agent"
}

func (u *ShipView) CardBatch(card core.ApprovalCard) (threads []core.ID, n int) {
	if card.WorktreeID != "" {
		for _, t := range u.State().Batch(card.WorktreeID) {
			threads = append(threads, t.ID)
		}
	}
	return threads, len(threads) + card.Suggestions()
}

func (u *ShipView) CardTitle(card core.ApprovalCard) string {
	name := card.CallerName
	if name == "" {
		name = "The Concierge"
	}
	n := len(card.Items)
	switch card.State {
	case core.CardApplying:
		_, n, of, ok := card.Applying()
		if ok && of == 1 {
			name, _, _ := u.RowSentenceOf(card)
			return name
		}
		return fmt.Sprintf("Applying step %d of %d", n, of)
	case core.CardInterrupted:
		last := ""
		for _, it := range card.Items {
			if it.Result == core.ResultDone {
				last = it.Title
			}
			if it.Kind == core.KindNewBranch && it.Result == core.ResultInterrupted {
				return "Interrupted during " + it.Title
			}
		}
		if last == "" {
			return "Interrupted by the quit before anything ran"
		}
		return "Interrupted after " + last
	case core.CardRevising:
		return "Sent back to " + u.CardCallee(card) + " · waiting for its next proposal"
	case core.CardDone:
		if u.ProposalDone(card) {
			return u.ProposalDoneWords(card, u.Now())
		}
		if n, of, ok := card.StoppedAt(); ok {
			return fmt.Sprintf("Stopped at step %d of %d", n, of)
		}
		return doneTitle(card)
	case core.CardRejected:
		if card.RejectUndoable(u.Now()) {
			return u.RejectedWords(card)
		}
		if card.HeldCall() {
			return "Not allowed: the call did not run"
		}
		return "Discarded " + uiview.Changes(n)
	case core.CardWithdrawn:
		if card.ByCaller {
			return u.WithdrawnWords(card)
		}
		if card.Note != "" {
			return "Withdrawn, " + card.Note + "; nothing was changed"
		}
		return name + " stopped; nothing was changed"
	}
	if card.Revising() {
		return u.RevisingTitle(card)
	}
	if card.InterruptedByUser && card.Caller == core.CallerConcierge {
		return core.ConciergeInterruptedTitle
	}
	if card.Ask {
		return u.AskRequestTitle(card, name)
	}
	if card.MCP && n == 1 {
		return name + " wants to call " + card.Items[0].Param(core.MCPParamTool) + " on " + core.MCPServerWords(card.Items[0].Param(core.MCPParamServer))
	}
	title, _ := u.State().CardSentence(card, u.cardWho(card), u.cardLogin(card))
	return title
}

func doneTitle(card core.ApprovalCard) string {
	done, failed, rejected := card.Counts()
	if len(card.Items) == 1 {
		if done == 1 {
			return "Done: " + card.Items[0].Title
		}
		return "Not done: " + card.Items[0].Title
	}
	var parts []string
	for _, p := range []struct {
		n    int
		word string
	}{{done, "done"}, {failed, "not done"}, {rejected, "rejected"}} {
		if p.n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", p.n, p.word))
		}
	}
	return uiview.Changes(len(card.Items)) + ": " + strings.Join(parts, ", ")
}

func (u *ShipView) ApprovalCard(gtx layout.Context, card core.ApprovalCard, large bool) layout.Dimensions {
	return u.ApprovalCardIn(gtx, card, large, false)
}

const cardPressPrimary = "primary"

func (u *ShipView) SheetChord(send bool) bool {
	card, ok := u.LargeCard()
	if !ok {
		return false
	}
	w := u.CardWidgets(card.ID)
	w.Press = cardPressPrimary
	if send {
		w.Press = "send"
	}
	u.WakeAt(u.Now())
	return true
}

func (u *ShipView) ApprovalCardIn(gtx layout.Context, card core.ApprovalCard, large, ask bool) layout.Dimensions {
	w := u.CardWidgets(card.ID)
	kind := uiview.HomeColumn
	switch {
	case ask:
		kind = uiview.HomeAsk
	case large && card.ID == u.ShipOverviewDrawing():
		kind = uiview.HomeOverview
	case large:
		kind = uiview.HomeSheet
	}
	h := w.Home(kind)
	card, newer := u.See(gtx, h, kind, card, kind == uiview.HomeColumn)
	behind := newer.ID != ""
	if card.ReadsFolders() && card.Open() && !behind {
		return u.folderReadCard(gtx, card, h)
	}
	now := gtx.Now
	threads, batch := u.CardBatch(card)
	deaf := ask && u.AskPressDeafFor(card.Caller, now)
	approve := func() {
		if deaf {
			return
		}
		if card.Open() && card.Blocked() == "" && !behind && !u.Guarded(h, now) {
			if u.ApproveCard(core.ApproveCard{CardID: card.ID, At: now}) && ask {
				u.ApprovedOnAsk(card.ID)
			}
		}
	}
	send := func() {
		if card.Open() && !behind && batch > 0 {
			u.Sink().Push(core.ReviseCard{CardID: card.ID, Threads: threads, At: now})
		}
	}
	primary := approve
	if batch > 0 {
		primary = send
	}
	press := w.Press
	w.Press = ""
	hand, handFoot := uiview.HandInFoot(card)
	switch {
	case press == cardPressPrimary && batch > 0:
		press = "send"
	case press == cardPressPrimary && handFoot:
		press = uiview.HandOpenName
	case press == cardPressPrimary:
		press = "approve"
	}
	if (w.HandOpen.Clicked(gtx) || press == uiview.HandOpenName) && !deaf && !behind && handFoot {
		u.OpenAskedWorktree(card, hand)
	}
	if w.Approve.Clicked(gtx) || press == "approve" {
		approve()
	}
	if (w.Send.Clicked(gtx) || press == "send") && !deaf {
		send()
	}
	if (w.Reject.Clicked(gtx) || press == "reject") && !deaf && !behind && (card.Open() || card.State == core.CardRevising || card.State == core.CardInterrupted) {
		u.Sink().Push(core.RejectCard{CardID: card.ID, At: now})
	}
	if (w.Revise.Clicked(gtx) || press == "revise") && !deaf && !behind && !card.Revising() && u.ReviseIsNote(card) {
		u.NoteOnCard(gtx, card)
	}
	if w.Cont.Clicked(gtx) && !deaf && card.State == core.CardInterrupted {
		u.Sink().Push(core.ContinueCard{CardID: card.ID, At: now})
	}
	if w.Retry.Clicked(gtx) && !deaf {
		if it, ok := uiview.FirstUndone(card); ok {
			u.Sink().Push(core.RetryCardFrom{CardID: card.ID, ItemID: it.ID, At: now})
		}
	}
	if w.Skip.Clicked(gtx) && !deaf {
		if f, ok := card.Failed(); ok {
			u.Sink().Push(core.SkipAndGoOn{CardID: card.ID, ItemID: f.Item.ID, At: now})
		}
	}
	if w.Dismiss.Clicked(gtx) && !deaf {
		w.Open = false
		u.Sink().Push(core.DismissCard{CardID: card.ID})
	}
	if w.large.Clicked(gtx) && !deaf {
		u.Sink().Push(core.SetCardLarge{CardID: card.ID, Large: true})
	}
	if w.closeLarge.Clicked(gtx) {
		w.Open = false
		u.Sink().Push(core.SetCardLarge{CardID: card.ID, Large: false})
	}
	if w.details.Clicked(gtx) {
		w.Open = !w.Open
	}
	if w.Proposal.Review.Clicked(gtx) && card.Open() && !behind {
		u.ReviewInSettings(card)
	}
	if w.OpenTool.Clicked(gtx) && !behind && u.ToolCardOpens(card) {
		u.OpenToolInSettings(card)
	}
	u.MomentClicks(gtx, card, &w.Moments)
	cmdReturn := func(tag *widget.Editor, do func()) {
		for {
			ev, ok := gtx.Event(key.Filter{Focus: tag, Name: key.NameReturn, Required: keymap.Shortcut()})
			if !ok {
				break
			}
			if e, ok := ev.(key.Event); ok && e.State == key.Press {
				do()
			}
		}
	}
	for _, r := range w.Rows {
		for _, ed := range r.Editors {
			cmdReturn(ed, primary)
		}
	}
	if _, ok := card.StartRow(); ok && card.Open() {
		return u.StartCard(gtx, card, !large, h, newer)
	}
	folded := !card.Open() && !card.Running() && card.State != core.CardInterrupted && card.State != core.CardDone && !w.Open && !w.Under ||
		u.ProposalDone(card) && !w.Open && !w.Under
	border := theme.Batch
	switch {
	case card.Running():
		border = theme.Accent
	case card.State == core.CardInterrupted:
		border = theme.Batch
	case !card.Open():
		border = theme.BorderLight
	}
	id := "card:" + string(card.Caller)
	if large {
		id = "sheet:" + string(card.Caller)
	}
	look := card.Open()
	if look {
		card.Items = u.State().RemovesFirst(card)
		w.Look, w.LookTicks = true, card.RowsTick()
		w.sharePrompt(card)
		w.lookKinds = w.lookKinds[:0]
		for _, it := range card.Items {
			w.lookKinds = append(w.lookKinds, asksheet.Row{Kind: w.kindWord(it)})
		}
		w.LookKindW = w.Col.Width(u.MenusOf(), gtx, w.lookKinds)
		w.lookKinds = w.lookKinds[:0]
		for _, it := range card.Items {
			if core.ProposesSpace(it) {
				for _, l := range SpaceSettings(it) {
					w.lookKinds = append(w.lookKinds, asksheet.Row{Kind: l.Label})
				}
			}
		}
		if len(w.lookKinds) > 0 {
			w.SpaceKindW = w.spaceCol.Width(u.MenusOf(), gtx, w.lookKinds)
		}
		defer func() { w.Look = false }()
	}
	if kind == uiview.HomeColumn && card.Open() && card.Large {
		if sheet, ok := u.LargeCard(); ok && sheet.ID == card.ID {
			return asksheet.ResultFrame(u.Kit, gtx, func(gtx layout.Context) layout.Dimensions {
				return u.inSheetLine(gtx, card, id, uiview.InSheetWords)
			})
		}
	}
	if kind == uiview.HomeColumn && card.Open() && u.FieldShows(card.ID) {
		return asksheet.ResultFrame(u.Kit, gtx, func(gtx layout.Context) layout.Dimensions {
			return u.inSheetLine(gtx, card, id, uiview.InFieldWords)
		})
	}
	if kind == uiview.HomeColumn && card.Open() {
		if shown, ok := u.ShownProposal(); ok && shown.ID == card.ID {
			return asksheet.ResultFrame(u.Kit, gtx, func(gtx layout.Context) layout.Dimensions {
				if newer.ID == "" {
					return u.inWindowLine(gtx, card, w, id)
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.inWindowLine(gtx, card, w, id) }),
					kit.Vspace(6),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.ProposalBar(gtx, id+":newer", id+":show-newer", newer, &h.Show, 0)
					}),
				)
			})
		}
	}
	if !ask && u.ProposalDone(card) && !w.Open && !w.Under {
		return asksheet.ResultFrame(u.Kit, gtx, func(gtx layout.Context) layout.Dimensions {
			return u.proposalDoneLine(gtx, card, w, id)
		})
	}
	if !ask && card.State == core.CardRejected && !w.Open && !w.Under {
		return asksheet.ResultFrame(u.Kit, gtx, func(gtx layout.Context) layout.Dimensions {
			return u.discardedLine(gtx, card, w, id)
		})
	}
	frame := u.CardFrame
	switch {
	case ask:
		frame = func(gtx layout.Context, content layout.Widget) layout.Dimensions { return content(gtx) }
	case look:
		frame = func(gtx layout.Context, content layout.Widget) layout.Dimensions {
			return asksheet.Frame(u.Kit, gtx, func(gtx layout.Context) layout.Dimensions {
				return u.CardSheet(gtx, card, newer, CardSheetOpts{ID: id, Home: kind}, content)
			})
		}
	}
	return frame(gtx, func(gtx layout.Context) layout.Dimensions {
		header := func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 8, Top: 7, Bottom: 7}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				icon, colour := u.Icons().Lock, border
				switch card.State {
				case core.CardDone:
					if _, _, stopped := card.StoppedAt(); stopped {
						icon, colour = u.Icons().Info, theme.TextDim
					} else if _, f, _ := card.Counts(); f > 0 {
						icon, colour = u.Icons().CheckFail, theme.Danger
					} else {
						icon, colour = u.Icons().CheckOK, theme.PROpen
					}
				case core.CardRejected, core.CardWithdrawn, core.CardRevising:
					icon, colour = u.Icons().Info, theme.TextDim
				case core.CardInterrupted:
					icon, colour = u.Icons().Info, theme.Batch
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						switch {
						case card.Revising():
							return u.Loader(theme.Batch, uiview.LoaderRegular)(gtx)
						case card.Running():
							return u.Loader(theme.Accent, uiview.LoaderRegular)(gtx)
						}
						return kit.SmallIconColour(gtx, icon, 15, colour)
					}),
					kit.Hspace(8),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUIBold, theme.TextSize, theme.Text, u.CardTitle(card))
						if folded {
							l.MaxLines = 3
						}
						return u.Area(id+":title", l.Layout)(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						var notes []string
						if card.Open() && card.Proposal > 1 {
							notes = append(notes, fmt.Sprintf("proposal %d", card.Proposal))
						}
						if u.State().CardPreparing(card) {
							notes = append(notes, preparingWords(card))
						}
						if card.Open() && card.Posts() && u.Pulls() != nil {
							var as []string
							for _, it := range card.Items {
								if a := u.itemAuth(it); a.Login != "" {
									if w := "as " + a.Login + " on " + u.hostOfItem(it).Words.Site; !slices.Contains(as, w) {
										as = append(as, w)
									}
								}
							}
							notes = append(notes, as...)
						}
						note := strings.Join(notes, " · ")
						if note == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: 6}.Layout(gtx, u.Area(id+":proposal", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, note).Layout))
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.UndoLink(gtx, card, &w.Moments, id)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.teamPushLink(gtx, card, w, id)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						switch {
						case folded:
							return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.Link(gtx, &w.details, id+":details", "Details")
							})
						case large && kind == uiview.HomeOverview:
						case large:
							return u.IconButton(gtx, &w.closeLarge, id+":close", u.Icons().Close, false, 22)
						case card.Open():
							return u.IconButton(gtx, &w.large, id+":large", u.Icons().ExpandAll, false, 22)
						}
						return layout.Dimensions{}
					}),
				)
			})
		}
		if folded {
			return header(gtx)
		}
		entries := h.Morph.Entries(card.Items)
		dropped := u.DroppedLines(card, &w.Moments, id, 35)
		moving := h.Morph.Active()
		if moving {
			h.Morph.Anchor(&h.List)
		}
		row := func(gtx layout.Context, c core.ApprovalCard, it core.ApprovalItem) layout.Dimensions {
			if look {
				if head := removesHead(c, it); head != "" {
					return u.HeadedRow(gtx, id, head, c.Items[0].ID != it.ID, func(gtx layout.Context) layout.Dimensions { return u.RowByKind(gtx, c, it, large) })
				}
				if len(c.Items) > 0 && c.Items[0].ID == it.ID {
					return u.RowByKind(gtx, c, it, large)
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return asksheet.Hair(gtx, w.LookTicks) }),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.RowByKind(gtx, c, it, large) }),
				)
			}
			if u.UnderSettingHead(c, it, large) {
				return u.RowByKind(gtx, c, it, large)
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(kit.Hline(theme.Border)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.RowByKind(gtx, c, it, large) }),
			)
		}
		body := func(gtx layout.Context) layout.Dimensions {
			if behind {
				gtx = gtx.Disabled()
			}
			dims := u.MaterialList(gtx, &h.List, len(entries)+len(dropped), func(gtx layout.Context, i int) layout.Dimensions {
				if i >= len(entries) {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(kit.Hline(theme.Border)),
						layout.Rigid(dropped[i-len(entries)]),
					)
				}
				e := entries[i]
				if !moving {
					return row(gtx, card, card.Items[e.I])
				}
				return h.Morph.Draw(u.MorphHost(), gtx, u.FrameN(), e.Id, func(gtx layout.Context) layout.Dimensions {
					if e.I < 0 {
						return row(gtx.Disabled(), h.Morph.From, h.Morph.LeavingItem(e.Id))
					}
					return row(gtx, card, card.Items[e.I])
				})
			})
			h.Morph.NoteFirst(&h.List)
			if moving {
				h.Morph.Finish(u.MorphHost(), gtx, u.FrameN())
			}
			return dims
		}
		if card.Posts() && card.Open() && !look {
			posts := u.cardPosts(gtx, card, large)
			body = func(gtx layout.Context) layout.Dimensions {
				if behind {
					gtx = gtx.Disabled()
				}
				return u.MaterialList(gtx, &h.List, 1, func(gtx layout.Context, _ int) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(kit.Hline(theme.Border)),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.UniformInset(12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.PostsBody(gtx, id, posts)
							})
						}),
					)
				})
			}
		}
		children := []layout.FlexChild{layout.Rigid(header)}
		if ask || look {
			children = children[:0]
		}
		if pins := u.proposalPins(card); !pins.Empty() && !look {
			children = append(children, layout.Rigid(kit.Hline(theme.Border)), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.pinnedPart(gtx, card, pins, w, &h.List, id)
			}))
		}
		if behind {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.ProposalBar(gtx, id+":newer", id+":show-newer", newer, &h.Show, 12)
			}), kit.Vspace(6))
		}
		children = append(children, u.CardMoments(card, &w.Moments, id, 35)...)
		if kind == uiview.HomeOverview && !look {
			children = append(children, layout.Flexed(1, body))
		} else {
			children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = 0
				dims := body(gtx)
				if ask {
					u.AddAskShrink(dims.Size.Y)
				}
				return dims
			}))
		}
		if card.Open() && !behind && u.ReviseIsNote(card) && (u.NoteHere(card, "card") || u.CardHasNotes(card)) {
			children = append(children, layout.Rigid(kit.Hline(theme.Border)), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.CardNoteBox(gtx, card)
			}))
		}
		if !w.NoFoot && !look && (card.Open() || card.Running() || card.State == core.CardInterrupted || card.State == core.CardRevising || card.State == core.CardDone && !folded) {
			children = append(children, layout.Rigid(kit.Hline(theme.Border)), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.CardFooter(gtx, card, w, batch, large, ask, newer)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (w *CardWidgets) sharePrompt(card core.ApprovalCard) {
	text, edit := core.SharedPrompt(card.Items, func(id core.ID) bool {
		r := w.Rows[id]
		return r != nil && r.Editing
	})
	w.Shared, w.SharedLead, w.SharedEdit = text, "", edit
	if text == "" {
		return
	}
	for _, it := range card.Items {
		if w.Shares(it) {
			w.SharedLead = it.ID
			return
		}
	}
}

func (w *CardWidgets) Shares(it core.ApprovalItem) bool {
	if w.Shared == "" || it.Kind != core.KindSendPrompt || it.Param("text") != w.Shared || core.IsPRSend(it) || len(core.PromptNotes(it)) > 0 {
		return false
	}
	if _, newer := it.Newer["text"]; newer {
		return false
	}
	r := w.Rows[it.ID]
	return r == nil || !r.Editing
}

func (w *CardWidgets) kindWord(it core.ApprovalItem) string {
	if w.Shares(it) {
		return SharedPromptKind
	}
	return core.ItemWord(it)
}

const SharedPromptKind = "Prompt"

func removesHead(c core.ApprovalCard, it core.ApprovalItem) string {
	n := len(c.Items)
	if n < 2 || !c.Items[0].Kind.Removes() || c.Items[n-1].Kind.Removes() {
		return ""
	}
	if c.Items[0].ID == it.ID {
		return "Removes or stops"
	}
	for i := 1; i < n; i++ {
		if !c.Items[i].Kind.Removes() {
			if c.Items[i].ID == it.ID {
				return "Changes"
			}
			return ""
		}
	}
	return ""
}

func (u *ShipView) HeadedRow(gtx layout.Context, id, head string, line bool, row layout.Widget) layout.Dimensions {
	children := make([]layout.FlexChild, 0, 3)
	if line {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return asksheet.Hair(gtx, false) }))
	}
	children = append(children,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 10, Left: asksheet.RowPadX(), Right: asksheet.RowPadX()}.Layout(gtx,
				u.Area(id+":head:"+head, u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.TextDim, head).Layout))
		}),
		layout.Rigid(row))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *ShipView) CardFrame(gtx layout.Context, content layout.Widget) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			kit.GroupFace(gtx, gtx.Constraints.Min)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.UniformInset(1).Layout(gtx, content)
		},
	)
}

type CardEndButton struct {
	Name, Label string
	Primary     bool
	Click       *widget.Clickable
}

func (u *ShipView) CardFooter(gtx layout.Context, card core.ApprovalCard, w *CardWidgets, batch int, large, ask bool, newer core.ApprovalCard) layout.Dimensions {
	id := "card:" + string(card.Caller)
	note := func(text string) layout.FlexChild {
		l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text)
		l.MaxLines = 3
		return layout.Flexed(1, u.Area(id+":footnote", l.Layout))
	}
	btn := func(c *widget.Clickable, name, label string, primary bool) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				dims := u.Button(gtx, c, id+":"+name, label, primary)
				if ask && w.Lit == name {
					u.KeyRing(gtx, c, dims)
				}
				return dims
			})
		})
	}
	var children []layout.FlexChild
	var above layout.Widget
	switch {
	case card.Running():
		row, p, cancel := u.CancelOf(card, gtx.Now)
		if !cancel {
			children = []layout.FlexChild{note("Applying, one row after another; a row that needs one that fails is not run.")}
			break
		}
		words := cancelWords(row, p, len(card.Items) == 1)
		if pc, waits := u.State().ContinueWaitsOn(card); waits {
			words = "If you cancel, nothing moves or starts. " + pc.Name + " stays as it is, and " + u.CardCallee(card) + " hears that you cancelled."
			if pc.Fork {
				words = "If you cancel, no fork starts, and " + u.CardCallee(card) + " hears that you cancelled."
			}
		}
		if !card.WroteWhileApplying.IsZero() {
			words = "Stop " + core.RowNoun(row) + "? " + words
		}
		children = []layout.FlexChild{note(words), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.CancelButton(gtx, card, &w.CancelRow, id+":cancel", p)
			})
		})}
	case card.State == core.CardInterrupted:
		words, answers := u.ShipCardEnd(card, gtx.Now, w)
		children = []layout.FlexChild{note(words)}
		for _, a := range answers {
			children = append(children, btn(a.Click, a.Name, a.Label, a.Primary))
		}
	case card.State == core.CardRevising:
		children = []layout.FlexChild{
			note("Waiting for " + u.CardCallee(card) + "'s revised proposal."),
			btn(&w.Reject, "reject", "Discard", false),
		}
	case card.State == core.CardDone:
		if _, failed := uiview.FirstUndone(card); !failed {
			if !card.Until.IsZero() {
				return layout.Dimensions{}
			}
			children = []layout.FlexChild{note(u.KeptWords(card)), btn(&w.Dismiss, "dismiss", "Dismiss", false)}
			break
		}
		words, answers := u.ShipCardEnd(card, gtx.Now, w)
		children = []layout.FlexChild{note(words)}
		for _, a := range answers {
			children = append(children, btn(a.Click, a.Name, a.Label, a.Primary))
		}
	}
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			if !ask {
				sz := gtx.Constraints.Min
				r := max(gtx.Dp(theme.RadiusGroup)-gtx.Dp(1), 0)
				r = min(r, sz.Y/2)
				defer clip.RRect{Rect: image.Rectangle{Max: sz}, SE: r, SW: r}.Push(gtx.Ops).Pop()
				kit.FillRect(gtx, sz, theme.SurfaceRaised)
				return layout.Dimensions{Size: sz}
			}
			kit.FillRect(gtx, gtx.Constraints.Min, theme.SurfaceRaised)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Left: 12, Right: 10, Top: 7, Bottom: 7}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				buttons := func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
				}
				if above == nil {
					return buttons(gtx)
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(above),
					kit.Vspace(6),
					layout.Rigid(buttons),
				)
			})
		},
	)
}

func BlockerWords(card core.ApprovalCard) string {
	why := card.Blocked()
	if why == "" {
		return ""
	}
	n := 0
	for _, it := range card.Items {
		if !it.Off && it.Problem != "" {
			n++
		}
	}
	if card.Stale != "" {
		n++
	}
	if n > 1 {
		return strconv.Itoa(n) + " things to fix · " + why
	}
	return why
}

func (u *ShipView) CheckboxSmall(id string, b *widget.Bool, label string) layout.Widget {
	return u.Area(id, func(gtx layout.Context) layout.Dimensions {
		cb := u.MaterialCheckBox(u.Th.Theme, b, label)
		cb.Color = theme.TextDim
		cb.IconColor = theme.Accent
		cb.TextSize = theme.TextSizeSmall
		cb.Size = 20
		cb.Font = theme.FontUI
		return cb.Layout(gtx)
	})
}

func (u *ShipView) RowOf(card core.ApprovalCard, it core.ApprovalItem, large bool) *uiview.ApprovalRow {
	w := u.CardWidgets(card.ID)
	r, ok := w.Rows[it.ID]
	if !ok {
		r = &uiview.ApprovalRow{Editors: map[string]*widget.Editor{}, Sent: map[string]string{}, Seen: map[string]string{},
			Compare: map[string]*widget.Clickable{}, Use: map[string]*widget.Clickable{}, Showing: map[string]bool{}}
		r.Open = it.Kind.LeavesApp() != "" || large || it.Kind == core.KindUseSpace && len(UseOptions(it)) > 1
		r.Resolve.Value = it.Param("resolve") == "true"
		r.Message.Folded = core.Continues(it)
		w.Rows[it.ID] = r
	}
	return r
}

func (u *ShipView) FieldOf(card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow, key string, multi bool) (ed *widget.Editor, editable bool) {
	ed, ok := r.Editors[key]
	if !ok {
		ed = &widget.Editor{SingleLine: !multi, Submit: !multi}
		ed.SetText(it.Param(key))
		r.Editors[key] = ed
		r.Seen[key] = it.Param(key)
	}
	if v := it.Param(key); v != r.Seen[key] {
		r.Seen[key] = v
		if ed.Text() != v && v != r.Sent[key] {
			ed.SetText(v)
			r.Sent[key] = v
		}
	}
	editable = card.Open() && slices.Contains(it.Editable, key)
	ed.ReadOnly = !editable
	text := ed.Text()
	if editable && text != it.Param(key) && text != r.Sent[key] {
		r.Sent[key] = text
		u.Sink().Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: key, Value: text})
		for _, also := range r.Also {
			u.Sink().Push(core.EditApprovalItem{CardID: card.ID, ItemID: also, Key: key, Value: text})
		}
	}
	u.NoteDrawn(card.ID, it.ID, key, text)
	for _, also := range r.Also {
		u.NoteDrawn(card.ID, also, key, text)
	}
	return ed, editable
}

func (u *ShipView) RowInput(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow) {
	if r.Retry.Clicked(gtx) && card.State == core.CardDone && !it.NoRetry {
		u.Sink().Push(core.RetryCardFrom{CardID: card.ID, ItemID: it.ID, At: gtx.Now})
	}
	if card.Open() {
		if r.Suggest.Clicked(gtx) && u.ReviseIsNote(card) {
			u.NoteOnStep(gtx, card, it)
		}
		if r.Drop.Clicked(gtx) {
			u.Sink().Push(core.SuggestChange{CardID: card.ID, ItemID: it.ID, Text: ""})
		}
		for key, c := range r.Compare {
			if c.Clicked(gtx) {
				r.Showing[key] = !r.Showing[key]
			}
		}
		for key, c := range r.Use {
			if c.Clicked(gtx) {
				u.Sink().Push(core.TakeNewer{CardID: card.ID, ItemID: it.ID, Key: key})
				r.Showing[key] = false
			}
		}
		if r.Tick.Clicked(gtx) {
			u.Sink().Push(core.ToggleApprovalItem{CardID: card.ID, ItemID: it.ID, Off: !it.Off})
		}
		if r.OpenTick.Clicked(gtx) {
			switch {
			case core.Continues(it) && slices.Contains(it.Editable, core.ParamOpen):
				u.FlipOpen(card, it)
			case it.Kind == core.KindMoveChanges && slices.Contains(it.Editable, core.MoveParamAgent):
				u.Sink().Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.MoveParamAgent, Value: fmt.Sprint(it.Param(core.MoveParamAgent) != "true")})
			}
		}
		for i, m := range []string{"default", "plan"} {
			if r.Mode[i].Clicked(gtx) {
				u.Sink().Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: "mode", Value: m})
			}
		}
		if r.Resolve.Update(gtx) && slices.Contains(it.Editable, "resolve") {
			u.Sink().Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: "resolve", Value: fmt.Sprint(r.Resolve.Value)})
		}
		for i, e := range core.ReviewEvents {
			if r.Event[i].Clicked(gtx) && slices.Contains(it.Editable, core.ReviewParamEvent) && it.Param(core.ReviewParamEvent) != e.Event {
				u.Sink().Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.ReviewParamEvent, Value: e.Event})
			}
		}
	}
}

func (u *ShipView) ApprovalRow(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, large bool) layout.Dimensions {
	r := u.RowOf(card, it, large)
	id := "card:" + string(card.Caller) + ":row:" + string(it.ID)
	u.RowInput(gtx, card, it, r)
	if r.Chevron.Clicked(gtx) {
		r.Open = !r.Open
	}
	if r.Settings.Clicked(gtx) {
		if sp, _, _, ok := u.State().Pane(card.Caller); ok {
			u.OpenPermissions(core.OpenPermissions{SpaceID: sp.ID, Server: it.Param(core.MCPParamServer), Tool: it.Param(core.MCPParamTool)})
		}
	}
	fields := uiview.RowFields(it)
	if it.Kind == core.KindCreateWorktree {
		fields = slices.DeleteFunc(slices.Clone(fields), func(f uiview.ParamField) bool {
			return f.Key == "base" && (it.Param("pull_request") != "" || core.Continues(it)) ||
				f.Key == core.ParamRead && it.Param(core.ParamRead) == "" && it.Param("issue") == "" && it.Param("pull_request") == ""
		})
	}
	if drawn := u.SectionFields(card, it); len(drawn) > 0 {
		fields = slices.DeleteFunc(slices.Clone(fields), func(f uiview.ParamField) bool { return slices.Contains(drawn, f.Key) })
	}
	held := it.Kind == core.KindMCPCall
	picker := it.Kind == core.KindUseSpace
	title, detail := it.Title, it.Detail
	if picker {
		title, detail = u.State().UseWords(it)
	}
	if it.Kind == core.KindCreateWorktree {
		title, detail = u.WorktreeHead(card, it)
	}
	if it.Kind == core.KindRename {
		title = u.State().ItemTitleNow(card, it)
	}
	switch {
	case it.Result == core.ResultFailed || it.Result == core.ResultNotRun:
		detail = it.Error
	case it.Result == core.ResultInterrupted:
		detail = "running when bento quit"
	case it.Note != "":
		detail = it.Note
	case card.Open() && it.Problem != "":
		detail = it.Problem
	case card.Open() && it.Off && core.ByHand(it):
		detail = it.OffWhy
	case card.Open() && it.OffReason() != "" && it.CannotShort != "":
		detail, _ = card.ReasonHere(it)
	case card.Open() && it.Off && it.OffWhy != "":
		detail = it.OffLine()
	}
	titleColour, iconInk := theme.Text, theme.TextDim
	switch {
	case it.Off || it.Result == core.ResultRejected:
		titleColour = theme.TextFaint
	case card.Revising():
		titleColour, iconInk = theme.TextDim, theme.TextFaint
	}
	ticks := card.Open() && it.Cannot == ""
	switch it.Result {
	case core.ResultRunning, core.ResultDone, core.ResultFailed, core.ResultNotRun, core.ResultInterrupted:
		ticks = false
	}
	status := func(gtx layout.Context) layout.Dimensions {
		size := unit.Dp(16)
		switch it.Result {
		case core.ResultRunning:
			return u.Loader(theme.Accent, kit.LoaderSize{Box: size, Text: theme.TextSize})(gtx)
		case core.ResultDone:
			return kit.SmallIconColour(gtx, u.Icons().CheckOK, size, theme.PROpen)
		case core.ResultFailed:
			return kit.SmallIconColour(gtx, u.Icons().CheckFail, size, theme.Danger)
		case core.ResultNotRun, core.ResultCancelled:
			return kit.SmallIconColour(gtx, u.Icons().Hide, size, theme.TextDim)
		case core.ResultInterrupted:
			return kit.SmallIconColour(gtx, u.Icons().Info, size, theme.Batch)
		case core.ResultRejected:
			if !card.Open() {
				return kit.SmallIconColour(gtx, u.Icons().Close, size, theme.TextFaint)
			}
		}
		if !card.Open() {
			return layout.Dimensions{Size: image.Pt(gtx.Dp(size), gtx.Dp(size))}
		}
		if it.Cannot != "" {
			return u.CheckboxGreyed(id+":tick", false, "")(gtx)
		}
		tick := u.TickBox(&r.Tick, id+":tick", !it.Off, kit.WordsElsewhere())
		tick.Room = size
		return tick.Layout(gtx)
	}
	head := func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 12, Right: 8, Top: 5, Bottom: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(status),
				kit.Hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.SmallIconColour(gtx, u.KindIcon(it.Kind), 15, iconInk)
				}),
				kit.Hspace(8),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							words := u.Area(id+":title", func(gtx layout.Context) layout.Dimensions {
								l := u.Label(theme.FontUIMedium, theme.TextSize, titleColour, title)
								l.MaxLines = 1
								return l.Layout(gtx)
							})
							if ticks {
								words = kit.TickPress(&r.Tick, words)
							}
							return words(gtx)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if detail == "" {
								return layout.Dimensions{}
							}
							c := theme.TextDim
							if titleColour == theme.TextFaint {
								c = theme.TextFaint
							}
							if it.Result == core.ResultFailed || it.Result == core.ResultNotRun || card.Open() && it.Problem != "" {
								c = theme.Danger
							}
							if it.Off && it.OffWhy != "" && it.Problem == "" {
								c = theme.TextDim
							}
							l := u.Label(theme.FontUI, theme.TextSizeSmall, c, detail)
							l.MaxLines = 1
							if it.OffReason() != "" {
								l.MaxLines = 4
							}
							return u.Area(id+":detail", l.Layout)(gtx)
						}),
					)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if s := u.leavesAppTo(it); s != "" {
						return u.CardTag(gtx, s, theme.Accent)
					}
					return layout.Dimensions{}
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					switch {
					case card.State == core.CardDone && it.Result == core.ResultFailed && !it.NoRetry:
						return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.SmallButton(gtx, &r.Retry, id+":retry", "Retry From Here", false)
						})
					case large && u.SuggestShown(card, it):
						return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.Link(gtx, &r.Suggest, id+":suggest", "Suggest a Change…")
						})
					}
					return layout.Dimensions{}
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if len(fields) == 0 && it.Kind != core.KindCreateWorktree && !held {
						return layout.Dimensions{}
					}
					ic := u.Icons().Collapsed
					if r.Open {
						ic = u.Icons().Expanded
					}
					return u.IconButton(gtx, &r.Chevron, id+":chevron", ic, false, 22)
				}),
			)
		})
	}
	suggestion := u.RowSuggestion(card, it, r, id, large, 58)
	if suggestion == nil && !large && u.SuggestShown(card, it) {
		suggestion = func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 58, Right: 12, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.LinkSized(gtx, &r.Suggest, id+":suggest", "Suggest a Change…", theme.TextSizeSmall)
			})
		}
	}
	var facts, message layout.Widget
	if it.Kind == core.KindCreateWorktree {
		facts = u.StartFacts(card, it, r, id)
	}
	if startsAgent(it) {
		message = func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 58, Right: 12, Bottom: 8}.Layout(gtx, u.Area(id+":sec:message", func(gtx layout.Context) layout.Dimensions {
				return u.FirstMessage(gtx, card, it, r, id, id+":prompt", "")
			}))
		}
	}
	var sections layout.Widget
	if secs := u.RowSections(card, it, r, id, large); secs != nil {
		sections = func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 58, Right: 12, Bottom: 8}.Layout(gtx, secs)
		}
	}
	body := []layout.Widget{facts, message, sections}
	if core.Continues(it) {
		body = []layout.Widget{sections, message, facts}
	}
	if !r.Open || len(fields) == 0 && !held {
		parts := []layout.FlexChild{layout.Rigid(head)}
		for _, w := range body {
			if w != nil {
				parts = append(parts, layout.Rigid(w))
			}
		}
		if suggestion != nil {
			parts = append(parts, layout.Rigid(suggestion))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, parts...)
	}
	var form []layout.FlexChild
	if held {
		form = u.McpForm(gtx, card, it, r, id, large)
	}
	for _, f := range fields {
		f := f
		if startsAgent(it) && f.Key == "prompt" {
			continue
		}
		ed, editable := u.FieldOf(card, it, r, f.Key, f.Multi)
		form = append(form, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if core.IsGitHubMarkdown(it.Kind, f.Key) {
					return u.GithubRowField(gtx, card, it, r, id+":"+f.Key, f, ed, editable)
				}
				return u.ParamRow(gtx, id+":"+f.Key, f, ed, editable, large)
			})
		}))
		if newer, ok := it.Newer[f.Key]; ok && card.Open() {
			form = append(form, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.CompareRow(gtx, card, r, id+":"+f.Key, f.Key, newer)
			}))
		}
		if it.Kind == core.KindCreateWorktree && (f.Key == "base" || f.Key == "branch" && it.Param("pull_request") != "") {
			form = append(form, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				on := 0
				if it.Param("mode") == "plan" {
					on = 1
				}
				return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Dp(58)
							return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Agent").Layout(gtx)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.SegmentedSmall(gtx, id+":mode", []*widget.Clickable{&r.Mode[0], &r.Mode[1]}, []string{"Default mode", "Plan mode"}, []string{"default", "plan"}, on)
						}),
						kit.Hspace(8),
						layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "uses the space's agent command").Layout),
					)
				})
			}))
		}
	}
	if held {
		promise := u.McpWhyAsks(card, it)
		form = append(form, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			text := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, promise)
			if !held {
				return layout.Inset{Top: 3}.Layout(gtx, text.Layout)
			}
			return layout.Inset{Top: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(text.Layout),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.LinkSized(gtx, &r.Settings, id+":mcp-settings", "Change in MCP and permissions", theme.TextSizeSmall)
					}),
				)
			})
		}))
	}
	if suggestion != nil {
		form = append(form, layout.Rigid(suggestion))
	}
	parts := []layout.FlexChild{layout.Rigid(head)}
	for _, w := range body {
		if w != nil {
			parts = append(parts, layout.Rigid(w))
		}
	}
	parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 58, Right: 12, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, form...)
		})
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, parts...)
}

func (u *ShipView) WorktreeHead(card core.ApprovalCard, it core.ApprovalItem) (title, detail string) {
	title = strings.SplitN(it.Title, " / ", 2)[0] + " / " + it.Param("branch")
	mode := "default mode"
	if it.Param("mode") == "plan" {
		mode = "plan mode"
	}
	from := "from " + it.Param("base")
	switch existing := it.Param(core.ParamExisting); {
	case it.Param("pull_request") != "":
		from = "from #" + it.Param("pull_request") + "'s head (" + it.Param("remote") + ")"
	case existing == "here":
		from = "on its existing branch"
	case existing != "":
		from = "on " + existing + "'s existing branch"
	case it.Param("base") == "":
		from = "from the default branch"
	case it.Param(core.ParamFromWords) != "":
		from = it.Param(core.ParamFromWords)
	}
	if place := core.RowPlace(it); place != "" {
		if it.Param("base") == "" && it.Param("pull_request") == "" && it.Param(core.ParamExisting) == "" && it.Param(core.ParamFromWords) == "" {
			from = "from origin's default branch"
		}
		from = "on " + place + ", " + from
	}
	if e := it.Param("effort"); e != "" {
		mode += " · effort " + e
	}
	if b := core.StartBudgetWords(it.Param("budget")); b != "" {
		mode += " · " + b
	}
	if t, ok := core.SandboxTypeByKey(it.Param("sandbox")); ok && it.Param("sandbox") != "" {
		if t == core.SandboxNone {
			mode += " · its tab with no sandbox"
		} else {
			mode += " · its tab in " + t.Name()
		}
	}
	if m := it.Param("model"); m != "" {
		mode = m + " · " + mode
	}
	detail = from + " · " + uiview.FirstMessageAgent(card, it) + " · " + mode
	if core.NoAgent(it) {
		detail = from + " · no agent: a shell tab"
	}
	if core.InWorktree(it) {
		title = core.InWorktreeHead(uiview.FirstMessageAgent(card, it), it.Param("branch"))
		if others := it.Param(core.ParamBeside); others != "" {
			title = core.BesideHead(uiview.FirstMessageAgent(card, it), it.Param("branch"), others)
		}
		detail = core.KeepsWords(len(core.KeptFiles(it))) + " · " + mode
	}
	if core.Continues(it) {
		title, detail = u.ContinueHead(card, it)
	}
	return title, detail
}

func (u *ShipView) CompareRow(gtx layout.Context, card core.ApprovalCard, r *uiview.ApprovalRow, id, key, newer string) layout.Dimensions {
	c, ok := r.Compare[key]
	if !ok {
		c, r.Use[key] = &widget.Clickable{}, &widget.Clickable{}
		r.Compare[key] = c
	}
	line := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, u.CardCallee(card)+" proposed something else · your text stays").Layout),
			kit.Hspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.Link(gtx, c, id+":compare", "Compare") }),
		)
	}
	if !r.Showing[key] {
		return layout.Inset{Top: 3, Left: 58}.Layout(gtx, line)
	}
	return layout.Inset{Top: 3, Left: 58}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(line),
			kit.Vspace(4),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Box(gtx, theme.BorderLight, theme.Surface, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.UniformInset(6).Layout(gtx, u.Area(id+":newer", u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, newer).Layout))
				})
			}),
			kit.Vspace(4),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.Link(gtx, r.Use[key], id+":use", "Use This") }),
		)
	})
}

func (u *ShipView) SuggestShown(card core.ApprovalCard, it core.ApprovalItem) bool {
	return card.Open() && it.Suggestion == "" && u.ReviseIsNote(card) && !u.NoteHere(card, it.RefOf())
}

func (u *ShipView) RowSuggestion(card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow, id string, large bool, left unit.Dp) layout.Widget {
	if !card.Open() {
		return nil
	}
	composer := u.ReviseIsNote(card) && u.NoteHere(card, it.RefOf())
	if u.NotesToBatch(card) && (composer || len(u.CardNotes(card.WorktreeID, it.RefOf())) > 0) || composer {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: left, Right: 12, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.RowNoteBox(gtx, card, it)
			})
		}
	}
	if it.Suggestion == "" {
		return nil
	}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: left, Right: 12, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Your suggestion: "+it.Suggestion)
					l.MaxLines = 2
					return u.Area(id+":suggested", l.Layout)(gtx)
				}),
				kit.Hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !u.ReviseIsNote(card) {
						return layout.Dimensions{}
					}
					return u.Link(gtx, &r.Suggest, id+":suggest", "Edit")
				}),
				kit.Hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.Link(gtx, &r.Drop, id+":drop", "Delete") }),
			)
		})
	}
}

func (u *ShipView) ParamRow(gtx layout.Context, id string, f uiview.ParamField, ed *widget.Editor, editable, large bool) layout.Dimensions {
	return u.paramRowSized(gtx, id, f, ed, editable, large, uiview.AreaConcierge)
}

func (u *ShipView) paramRowIn(gtx layout.Context, id string, f uiview.ParamField, ed *widget.Editor, editable bool, area uiview.FocusArea) layout.Dimensions {
	return u.paramRowSized(gtx, id, f, ed, editable, true, area)
}

func (u *ShipView) paramRowSized(gtx layout.Context, id string, f uiview.ParamField, ed *widget.Editor, editable, large bool, area uiview.FocusArea) layout.Dimensions {
	u.TextField(ed, area)
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Dp(58)
			return layout.Inset{Top: 5}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, f.Label).Layout)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			border := theme.BorderLight
			if gtx.Source.Focused(ed) {
				border = theme.Accent
			}
			fillC := theme.Bg
			if !editable {
				fillC = theme.Surface
			}
			if !f.Multi {
				return u.InputBox(gtx, border, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					es := material.Editor(u.Th.Theme, ed, "")
					es.Font, es.TextSize, es.Color, es.SelectionColor = theme.FontMono, theme.TextSizeNote, theme.Text, theme.TextSelection
					if f.Words {
						es.Font = theme.FontUI
					}
					return u.Area(id, es.Layout)(gtx)
				})
			}
			maxH := gtx.Dp(160)
			if large {
				maxH = gtx.Dp(360)
			}
			gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, maxH)
			return u.Box(gtx, border, fillC, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				gtx.Constraints.Min.Y = gtx.Dp(48)
				es := material.Editor(u.Th.Theme, ed, "")
				es.Font, es.TextSize, es.Color, es.SelectionColor = theme.FontUI, theme.TextSizeNote, theme.Text, theme.TextSelection
				return u.Area(id, es.Layout)(gtx)
			})
		}),
	)
}

func (u *ShipView) CardTag(gtx layout.Context, text string, c color.NRGBA) layout.Dimensions {
	return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				kit.TagFace(gtx, gtx.Constraints.Min, c)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 5, Right: 5, Top: 1, Bottom: 1}.Layout(gtx, u.Label(theme.FontUIMedium, theme.TextSizeSmall, c, text).Layout)
			},
		)
	})
}

func (u *ShipView) LargeCard() (core.ApprovalCard, bool) {
	cards := u.State().Approvals
	for i := range cards {
		c := &cards[i]
		if c.Caller == core.CallerStart {
			continue
		}
		shown := c.Large && c.Open() && !uiview.HeldAsk(c) && !u.folding(c.ID)
		if !shown && !c.Open() && c.Caller != core.CallerConcierge {
			w := u.Cards()[c.ID]
			shown = w != nil && w.Open
		}
		if shown && !c.IsShip() {
			return *c, true
		}
	}
	return core.ApprovalCard{}, false
}

func (u *ShipView) CloseSheet() bool {
	card, ok := u.LargeCard()
	if ok {
		w := u.CardWidgets(card.ID)
		w.Open, w.Folding = false, card.Large
		u.Sink().Push(core.SetCardLarge{CardID: card.ID, Large: false})
	}
	return ok
}

func (u *ShipView) folding(id core.ID) bool {
	w := u.Cards()[id]
	return w != nil && w.Folding
}

const sheetOutside = "sheet:approval:outside"

func (u *ShipView) FoldSheetOnPressOutside(gtx layout.Context) {
	for _, w := range u.Cards() {
		w.Folding = false
	}
	pressed := false
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: u.Tag(sheetOutside), Kinds: pointer.Press})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press {
			pressed = true
		}
	}
	if pressed {
		u.CloseSheet()
	}
}

func preparingWords(card core.ApprovalCard) string { return core.PreparingWords(card) }

func shipWantsWords(who string, card core.ApprovalCard, branch string) string {
	if card.CommitsOnly() {
		return who + " wants to commit in " + branch
	}
	return who + " wants to ship " + branch
}

func shipRunningWords(card core.ApprovalCard, branch string) string {
	if card.CommitsOnly() {
		return "Committing in " + branch
	}
	return "Shipping " + branch
}

func (u *ShipView) PreparingOf(ag *core.Agent) string {
	if c, ok := u.State().ProposalOf(ag.PaneID); ok && u.State().CardPreparing(c) {
		return preparingWords(c)
	}
	return ""
}

func (u *ShipView) preparing(ag *core.Agent) bool {
	c, ok := u.State().ProposalOf(ag.PaneID)
	return ok && u.State().CardPreparing(c)
}

func (u *ShipView) ApprovalBar(card core.ApprovalCard) uiview.SlotView {
	id := "card:" + string(card.Caller)
	v := uiview.SlotView{Strip: id, TextID: id + ":title", Ink: theme.Text}
	details := uiview.StripAction{Id: id + ":details", Label: "Details", Do: func() {
		s := u.ShipTermSlot(card.Caller)
		if s.Details == card.ID {
			s.Details = ""
		} else {
			s.Details, s.Opened = card.ID, false
		}
		u.WakeAt(u.Now())
	}}
	if wt := card.ShipFor(); wt != "" {
		details.Do = func() { u.Sink().Push(core.OpenShip{WorktreeID: wt}) }
		if card.Open() {
			return u.shipBar(card, v)
		}
	}
	switch {
	case card.Open():
		v.Accent, v.Icon, v.IconInk = theme.Batch, u.Icons().Lock, theme.Batch
		v.Text = uiview.Changes(len(card.Items)) + " to approve · " + card.Items[0].Title
		if more := len(card.Items) - 1; more > 0 {
			v.Text += fmt.Sprintf(" and %d more", more)
		}
		if card.Ask {
			v.Text = u.AskRequestTitle(card, kit.CmpOr(card.CallerName, u.CardCallee(card)))
		}
		if card.Posts() {
			v.Text, v.Bold, v.Note = kit.CmpOr(card.CallerName, "The Concierge")+" wants to post on "+u.cardSites(card), true, card.PostsSummary()
		}
		switch {
		case card.Revising():
			v.Loading, v.Text, v.Bold = true, u.RevisingTitle(card), false
			v.Note = kit.LowerFirst(uiview.StagedSoFar(card, u.Now()))
			u.WakeAt(uiview.RevisingWake(card, u.Now()))
		case uiview.WroteShows(card):
			v.Note = kit.LowerFirst(u.WroteWords(card, "card"))
		case card.Proposal > 1:
			v.Note = fmt.Sprintf("proposal %d", card.Proposal)
		}
		v.Actions = []uiview.StripAction{{Id: id + ":large", Label: "Review", Primary: true, Do: func() {
			u.Sink().Push(core.SetCardLarge{CardID: card.ID, Large: true})
		}}}
	case card.Running():
		u.CardDrawn(card.ID)
		v.Accent, v.Loading = theme.Accent, true
		v.Text, v.Note, v.Tag = u.RowSentenceOf(card)
		v.TagID = id + ":time"
		if waits, ok := u.ContinueWaitsSaid(card, u.Now(), false); ok {
			v.Text, v.Note = waits, ""
		}
		v.Actions = []uiview.StripAction{details}
		if row, p, ok := u.CancelOf(card, u.Now()); ok && !(p.EndsFirst && u.AskApprovedOn(card.ID)) {
			v.Actions = append(v.Actions, uiview.StripAction{Id: id + ":cancel", Label: "Cancel", Tip: cancelWords(row, p, len(card.Items) == 1), Busy: p.Cancelling, Off: uiview.Sentence(p.NoCancel), Do: func() {
				u.Sink().Push(p.Cancel)
			}})
		}
	case card.State == core.CardInterrupted:
		v.Accent, v.Icon, v.IconInk = theme.Batch, u.Icons().Info, theme.Batch
		v.Text = u.CardTitle(card)
		v.Actions = []uiview.StripAction{details, {Id: id + ":continue", Label: "Continue", Primary: true, Do: func() {
			u.Sink().Push(core.ContinueCard{CardID: card.ID, At: time.Now()})
		}}}
	case card.State == core.CardRejected && !card.HeldCall():
		v.Accent, v.Text = theme.BorderLight, "Discarded."
		v.Icon, v.IconInk = u.Icons().Hide, theme.TextDim
		v.Note = DiscardedWords(card, u.CardCallee(card))
		if card.RejectUndoable(u.Now()) {
			u.UndoWake(card, u.Now())
			v.Actions = []uiview.StripAction{{Id: id + ":undo", Label: "Undo", Chord: u.KeyHere(keymap.UndoClose), Do: func() {
				u.Sink().Push(core.UndoReject{CardID: card.ID, At: u.Now()})
			}}}
			v.After, v.AfterID = asksheet.UndoFor, id+":undo-for"
		}
	default:
		v.Accent, v.Text = theme.BorderLight, u.CardTitle(card)
		v.Actions = []uiview.StripAction{details}
		for _, it := range card.Items {
			if _, _, ok := u.ContinueOpenOf(it); ok {
				u.CardDrawn(card.ID)
				v.Note = it.Note
				v.Actions = append([]uiview.StripAction{{Id: id + ":open-it", Label: "Show Tab", Do: func() { u.OpenContinued(it) }}}, v.Actions...)
				break
			}
		}
		if card.RejectUndoable(u.Now()) {
			u.UndoWake(card, u.Now())
			v.Actions = []uiview.StripAction{{Id: id + ":undo", Label: "Undo", Do: func() {
				u.Sink().Push(core.UndoReject{CardID: card.ID, At: u.Now()})
			}}, details}
		}
		if label := u.RestartOthersLabel(card); label != "" && card.State == core.CardDone {
			v.Actions = append(v.Actions, uiview.StripAction{Id: id + ":restart-others", Label: label, Do: func() { u.OpenRestartOthers(card) }})
		}
		if it, ok := uiview.FirstUndone(card); ok && card.State == core.CardDone {
			v.Accent = theme.Danger
			v.Note = it.Title + ": " + it.Error
			if !it.NoRetry {
				v.Actions = append(v.Actions, uiview.StripAction{Id: id + ":retry", Label: "Retry From Here", Do: func() {
					u.Sink().Push(core.RetryCardFrom{CardID: card.ID, ItemID: it.ID, At: time.Now()})
				}})
			}
		}
	}
	return v
}

func (u *ShipView) LayoutApprovalSheet(gtx layout.Context) {
	if u.LayoutStartSheet(gtx) {
		return
	}
	card, ok := u.LargeCard()
	if !ok {
		return
	}
	win := gtx.Constraints.Max
	top := gtx.Dp(asksheet.SheetTop)
	width := min(gtx.Dp(760), win.X-gtx.Dp(40))
	height := max(min(gtx.Dp(620), win.Y-top-gtx.Dp(20)), gtx.Dp(160))
	macro := op.Record(gtx.Ops)
	stack := clip.Rect{Max: win}.Push(gtx.Ops)
	paint.FillShape(gtx.Ops, theme.Overlay, clip.Rect{Max: win}.Op())
	pass := pointer.PassOp{}.Push(gtx.Ops)
	scrim := clip.Rect{Max: win}.Push(gtx.Ops)
	event.Op(gtx.Ops, u.Tag(sheetOutside))
	semantic.LabelOp("sheet:approval:scrim").Add(gtx.Ops)
	scrim.Pop()
	pass.Pop()
	func() {
		defer op.Offset(image.Pt((win.X-width)/2, top)).Push(gtx.Ops).Pop()
		g := gtx
		g.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, height)}
		sheet := func(gtx layout.Context) layout.Dimensions { return u.ApprovalCard(gtx, card, true) }
		if !card.Open() {
			inner := sheet
			sheet = func(gtx layout.Context) layout.Dimensions { return u.Surface(gtx, 6, inner) }
		}
		u.TabScoped(g, "sheet:approval", u.Area("sheet:approval", sheet))
	}()
	stack.Pop()
	kit.Defer(gtx, macro.Stop())
}

func (u *ShipView) inSheetLine(gtx layout.Context, card core.ApprovalCard, id, where string) layout.Dimensions {
	title, caution := u.SheetTitle(card, false)
	words := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = 0
				l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, title)
				l.MaxLines = 1
				return u.Area(id+":title", l.Layout)(gtx)
			}),
			layout.Rigid(u.Area(id+":where", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, " · "+where).Layout)),
		)
	}
	return u.Area(id+":in-sheet", func(gtx layout.Context) layout.Dimensions {
		if !caution {
			return words(gtx)
		}
		return u.CautionBefore(gtx, id+":in-sheet", words)
	})(gtx)
}

func (u *ShipView) GoToCard(c core.ApprovalCard) {
	if c.Caller == core.CallerConcierge {
		u.ShowConcierge()
		return
	}
	if wt := c.ShipFor(); wt != "" {
		u.Sink().Push(core.OpenShip{WorktreeID: wt})
		return
	}
	if ag, ok := u.State().AgentForPane(c.Caller); ok {
		u.GoToAgent(ag.ID)
		if c.Open() && !uiview.HeldAsk(&c) {
			u.Sink().Push(core.SetCardLarge{CardID: c.ID, Large: true})
		}
	}
}

func (u *ShipView) OpenNotification(click string) {
	if stacks, ok := core.ParseNotificationsClick(click); ok {
		u.OpenHistoryOn(stacks)
		return
	}
	id, action := notify.CutAction(click)
	u.Sink().Push(u.seenByClick(id))
	if k, _, ok := core.ParsePRPingID(core.ID(id)); ok && (action == "send" || action == "start") {
		u.Sink().Push(core.DismissPing{ID: core.ID(id)})
		if _, here := u.prKeyWorktree(k); here || action == "start" {
			u.PrNoticeGo(k)
			return
		}
	}
	if action == core.HoldToastAction {
		u.Sink().Push(core.AnswerHoldFromToast{AgentID: core.ID(id)})
		u.GoToAgent(core.ID(id))
		return
	}
	if id == string(core.CallerConcierge) {
		u.ShowConcierge()
		return
	}
	if cardID, ok := strings.CutPrefix(id, "card:"); ok {
		if c, ok := u.State().Card(core.ID(cardID)); ok {
			u.GoToCard(c)
		}
		return
	}
	if pane, ok := strings.CutPrefix(id, "shell:"); ok {
		u.GoToPane(core.ID(pane))
		return
	}
	if id == "pr:away" || id == string(core.MuteEndedPingID) {
		u.OpenHistory()
		return
	}
	if strings.HasPrefix(id, "push:") {
		for _, e := range slices.Backward(u.State().History) {
			if e.Stack == core.ID(id) && e.URL != "" {
				u.OpenPage(e.URL)
				break
			}
		}
		return
	}
	if k, checks, ok := core.ParsePRPingID(core.ID(id)); ok {
		focus := ""
		if checks {
			focus = core.PRFocusChecks
		}
		for _, p := range u.State().Pings {
			if p.ID == core.ID(id) {
				focus = p.Focus
			}
		}
		u.OpenPRKey(k, "", focus)
		return
	}
	u.GoToAgent(core.ID(id))
}

func postsOn(card core.ApprovalCard) (number int, replies bool) {
	for _, it := range card.Items {
		n, _ := strconv.Atoi(it.Param("number"))
		switch {
		case number == 0:
			number = n
		case n != number:
			return 0, false
		}
		replies = replies || it.Kind == core.KindReply
	}
	return number, replies
}

func (u *ShipView) cardPosts(gtx layout.Context, card core.ApprovalCard, large bool) []Post {
	var wt core.ID
	if _, w, _, ok := u.State().Pane(card.Caller); ok {
		wt = w.ID
	}
	posts := make([]Post, 0, len(card.Items))
	for i, it := range card.Items {
		posts = append(posts, u.PostOf(gtx, card, it, wt, i == 0, large))
	}
	return posts
}

func (u *ShipView) PostOf(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, wt core.ID, first, large bool) Post {
	r := u.RowOf(card, it, large)
	u.RowInput(gtx, card, it, r)
	id := "card:" + string(card.Caller) + ":row:" + string(it.ID)
	ed, editable := u.FieldOf(card, it, r, "body", true)
	n, _ := strconv.Atoi(it.Param("number"))
	ctx := core.PostContextOf(it.Param)
	if ctx.Answers == "" && it.Param(core.CommentParamQuote) != "" {
		ctx.Answers, ctx.AnswersAuthor = it.Param(core.CommentParamQuote), it.Param(core.CommentParamQuoteAuthor)
	}
	p := Post{id: id, kind: it.Kind, number: n, thread: it.Param("thread"), replyTo: it.Param(core.CommentParamReplyTo),
		ctx: ctx, wt: wt, item: it, words: u.hostOfItem(it).Words, first: first, off: it.Off, ed: ed, editable: editable && !it.Off,
		place: uiview.NotePlace{Card: card.ID, Agent: u.CallerOf(card), Ref: it.RefOf(), Field: "body"}}
	if card.Open() {
		p.tick = &r.Tick
	}
	p.files, p.hasFiles = postRowFilesOf(card, it, "body", p.editable)
	p.repo = core.RepoRefName(it.Param(core.CommentParamRepo))
	if it.Kind == core.KindReply {
		p.resolve, p.resolveEditable = &r.Resolve, card.Open() && !it.Off && slices.Contains(it.Editable, "resolve")
	}
	if card.Open() && it.Suggestion == "" && !u.NoteHere(card, it.RefOf()) {
		p.suggest = func(gtx layout.Context) layout.Dimensions {
			return u.LinkSized(gtx, &r.Suggest, id+":suggest", "Suggest a Change…", theme.TextSizeSmall)
		}
	}
	if newer, ok := it.Newer["body"]; ok && card.Open() {
		p.under = append(p.under, func(gtx layout.Context) layout.Dimensions {
			return u.CompareRow(gtx, card, r, id+":body", "body", newer)
		})
	}
	if sug := u.RowSuggestion(card, it, r, id, large, 0); sug != nil {
		p.under = append(p.under, sug)
	}
	return p
}

func (u *ShipView) paneOfCaller(caller core.ID) (core.Pane, bool) {
	_, _, p, ok := u.State().Pane(caller)
	return p, ok
}

func (u *ShipView) discardedLine(gtx layout.Context, card core.ApprovalCard, w *CardWidgets, id string) layout.Dimensions {
	undo := card.RejectUndoable(gtx.Now)
	if undo {
		u.UndoWake(card, gtx.Now)
	}
	r := asksheet.Result{ID: id, Mark: asksheet.ResultNo, What: "Discarded.", Line: DiscardedWords(card, u.CardCallee(card)), Undo: undo}
	dims, press := w.Result.Layout(u.MenusOf(), gtx, &r)
	if press.Undo && card.RejectUndoable(gtx.Now) {
		u.Sink().Push(core.UndoReject{CardID: card.ID, At: gtx.Now})
	}
	return dims
}

func (u *ShipView) proposalDoneLine(gtx layout.Context, card core.ApprovalCard, w *CardWidgets, id string) layout.Dimensions {
	r, panes, _ := u.ProposalResult(card, id, gtx.Now)
	commit, committed := teamCommitDone(card)
	if committed {
		r.Next = append(r.Next, asksheet.Action{ID: "push", Label: "Push…"})
	}
	dims, press := w.Result.Layout(u.MenusOf(), gtx, &r)
	switch {
	case press.Undo && card.ProposalUndoable(gtx.Now):
		u.Sink().Push(core.UndoProposal{CardID: card.ID, At: gtx.Now})
	case press.Next == "restart" && len(panes) > 0:
		u.Restart(panes, core.PendingRestart{})
	case press.Next == "push" && committed:
		u.Sink().Push(core.RequestPush{WorktreeID: commit.Step.Worktree})
	}
	return dims
}

func DiscardedWords(card core.ApprovalCard, callee string) string {
	if strings.HasPrefix(callee, "the ") {
		callee = uiview.UpperFirst(callee)
	}
	if card.Ask && !card.AskTellsDiscard() {
		return callee + " is told nothing: nothing ran."
	}
	return callee + " hears no, and why if you say it."
}

func (u *ShipView) inWindowLine(gtx layout.Context, card core.ApprovalCard, w *CardWidgets, id string) layout.Dimensions {
	title, caution := u.SheetTitle(card, false)
	where := "In the proposal window"
	if hint := u.Hint(keymap.ReviewProposal); hint != "" {
		where += ", " + hint
	}
	return u.QuietControl(gtx, &w.Proposal.Review, id+":in-window", func(gtx layout.Context) layout.Dimensions {
		words := func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, title+" · "+where+"  ›")
			l.MaxLines = 2
			return u.Area(id+":title", l.Layout)(gtx)
		}
		if !caution {
			return words(gtx)
		}
		return u.CautionBefore(gtx, id+":in-window", words)
	})
}
