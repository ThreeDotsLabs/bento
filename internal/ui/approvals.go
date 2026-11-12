package ui

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type cardWidgets struct {
	approve, reject, large, details, closeLarge widget.Clickable
	revise, send                                widget.Clickable
	sendBack                                    widget.Clickable
	noteEdit, noteDelete                        widget.Clickable
	cont, retry, skip, dismiss                  widget.Clickable
	rows                                        map[core.ID]*approvalRow
	open                                        bool
	approveMore                                 widget.Clickable
	approveMenu                                 menu
	homes                                       [homeKinds]cardHome
	moments                                     momentsOf
	cancelRow                                   widget.Clickable
	proposal                                    proposalWidgets
	openTool                                    widget.Clickable
}

type approvalRow struct {
	tick              widget.Clickable
	line              widget.Clickable
	planOpen          bool
	chevron           widget.Clickable
	open              bool
	editors           map[string]*widget.Editor
	sent              map[string]string
	seen              map[string]string
	mode              [2]widget.Clickable
	resolve           widget.Bool
	event             [3]widget.Clickable
	suggest, drop     widget.Clickable
	compare           map[string]*widget.Clickable
	use               map[string]*widget.Clickable
	showing           map[string]bool
	previews          map[string]*writePreview
	retry             widget.Clickable
	bools             map[string]*widget.Bool
	settings          widget.Clickable
	secIDs            map[[2]string]string
	secFor            string
	picks             []widget.Clickable
	signIn, howGitHub widget.Clickable
	facts             factsFold
	message           firstMessageState
	output            widget.Clickable
	outputOpen        *bool
	outputSel         widget.Selectable
	trust             widget.Clickable
	engine, again     widget.Clickable
	setting           settingRowWidgets
	team              teamCommitWidgets
	openTick, openIt  widget.Clickable
	restartCaller     widget.Clickable
}

func (u *UI) cardWidgets(id core.ID) *cardWidgets {
	if u.cards == nil {
		u.cards = map[core.ID]*cardWidgets{}
	}
	w, ok := u.cards[id]
	if !ok {
		w = &cardWidgets{rows: map[core.ID]*approvalRow{}}
		u.cards[id] = w
	}
	return w
}

func (u *UI) cardShown(card core.ApprovalCard, now time.Time) bool {
	if len(card.Items) == 0 {
		return false
	}
	if card.Open() || card.State == core.CardApplying || card.Until.IsZero() {
		return true
	}
	return now.Before(card.Until) || u.cardWidgets(card.ID).open
}

func (u *UI) kindIcon(k core.ApprovalKind) *widget.Icon {
	switch k {
	case core.KindCreateWorktree:
		return u.icons.branch
	case core.KindSendPrompt:
		return u.icons.send
	case core.KindSetSetting, core.KindChangeSetting:
		return u.icons.settings
	case core.KindReviewRule:
		return u.icons.generated
	case core.KindSpaceFile:
		return u.icons.settings
	case core.KindRename:
		return u.icons.edit
	case core.KindCloseTab, core.KindKillAgent:
		return u.icons.close
	case core.KindReply, core.KindComment, core.KindReview:
		return u.icons.comment
	case core.KindMoveChanges, core.KindMoveAccount:
		return u.icons.moved
	case core.KindRestartAgent:
		return u.icons.restart
	case core.KindRemoveWorktree:
		return u.icons.trash
	case core.KindMergePR:
		return u.icons.pr
	case core.KindRequestReview:
		return u.icons.refresh
	case core.KindUseSpace:
		return u.icons.folder
	case core.KindAddRemote:
		return u.icons.link
	}
	return u.icons.info
}

type paramField struct {
	key, label string
	multi      bool
}

func paramFields(k core.ApprovalKind) []paramField {
	switch k {
	case core.KindCreateWorktree:
		return []paramField{{"branch", "Branch", false}, {"base", "Base", false}, {"prompt", "Prompt", true}, {core.ParamRead, "Reads", false}}
	case core.KindAddRemote:
		return []paramField{{"name", "Name", false}}
	case core.KindSendPrompt:
		return []paramField{{"text", "Prompt", true}}
	case core.KindSetSetting, core.KindChangeSetting:
		return []paramField{{"value", "Value", false}}
	case core.KindMoveChanges:
		return []paramField{{"branch", "Branch", false}}
	case core.KindRename:
		return []paramField{{"name", "Name", false}}
	case core.KindRequestReview:
		return []paramField{{core.ParamReviewers, "Reviewers", false}}
	}
	return nil
}

func rowFields(it core.ApprovalItem) []paramField { return paramFields(it.Kind) }

func reviewWhere(it core.ApprovalItem, i int) string {
	at := it.Param(core.ReviewCommentKey(i, "line"))
	if s := it.Param(core.ReviewCommentKey(i, "start_line")); s != "" {
		at = s + "-" + at
	}
	where := it.Param(core.ReviewCommentKey(i, "path")) + ":" + at
	if it.Param(core.ReviewCommentKey(i, "side")) == "LEFT" {
		where += " (old)"
	}
	return where
}

func changes(n int) string {
	if n == 1 {
		return "1 change"
	}
	return fmt.Sprintf("%d changes", n)
}

func (u *UI) cardCallee(card core.ApprovalCard) string {
	if card.Caller == core.CallerConcierge {
		return "the Concierge"
	}
	if ag, ok := u.state.AgentForPane(card.Caller); ok && ag.Name != "" {
		return ag.Name
	}
	if card.CallerName != "" {
		return card.CallerName
	}
	return "the agent"
}

func sendLabelOf(n int, callee string) string {
	if n == 0 {
		return "Send to " + callee
	}
	if n == 1 {
		return "Send 1 Note to " + callee
	}
	return fmt.Sprintf("Send %d Notes to %s", n, callee)
}

func (u *UI) cardBatch(card core.ApprovalCard) (threads []core.ID, n int) {
	if card.WorktreeID != "" {
		for _, t := range u.state.Batch(card.WorktreeID) {
			threads = append(threads, t.ID)
		}
	}
	return threads, len(threads) + card.Suggestions()
}

func firstUndone(card core.ApprovalCard) (core.ApprovalItem, bool) {
	for _, it := range card.Items {
		switch it.Result {
		case core.ResultFailed, core.ResultNotRun, core.ResultInterrupted, core.ResultCancelled:
			return it, true
		}
	}
	return core.ApprovalItem{}, false
}

func (u *UI) cardTitle(card core.ApprovalCard) string {
	name := card.CallerName
	if name == "" {
		name = "The Concierge"
	}
	n := len(card.Items)
	switch card.State {
	case core.CardApplying:
		_, n, of, _ := card.Applying()
		return fmt.Sprintf("Applying step %d of %d", n, of)
	case core.CardInterrupted:
		last := ""
		for _, it := range card.Items {
			if it.Result == core.ResultDone {
				last = it.Title
			}
		}
		if last == "" {
			return "Interrupted by the quit before anything ran"
		}
		return "Interrupted after " + last
	case core.CardRevising:
		return "Sent back to " + u.cardCallee(card) + " · waiting for its next proposal"
	case core.CardDone:
		if u.proposalDone(card) {
			return u.proposalDoneWords(card, u.now)
		}
		if n, of, ok := card.StoppedAt(); ok {
			return fmt.Sprintf("Stopped at step %d of %d", n, of)
		}
		d, f, r := card.Counts()
		parts := []string{fmt.Sprintf("%d done", d)}
		if f > 0 {
			parts = append(parts, fmt.Sprintf("%d did not happen", f))
		}
		if r > 0 {
			parts = append(parts, fmt.Sprintf("%d rejected", r))
		}
		return fmt.Sprintf("%s: %s", changes(n), strings.Join(parts, ", "))
	case core.CardRejected:
		if card.RejectUndoable(u.now) {
			return u.rejectedWords(card)
		}
		if card.HeldCall() {
			return "Not allowed: the call did not run"
		}
		return "Discarded " + changes(n)
	case core.CardWithdrawn:
		if card.ByCaller {
			return u.withdrawnWords(card)
		}
		if card.Note != "" {
			return "Withdrawn, " + card.Note + "; nothing was changed"
		}
		return name + " stopped; nothing was changed"
	}
	if card.Revising() {
		return u.revisingTitle(card)
	}
	if card.InterruptedByUser && card.Caller == core.CallerConcierge {
		return core.ConciergeInterruptedTitle
	}
	if card.Posts() {
		if num, replies := postsOn(card); num > 0 && replies {
			return name + " wants to answer the review of #" + strconv.Itoa(num)
		}
		return name + " wants to post on GitHub"
	}
	if card.MCP && n == 1 {
		return name + " wants to call " + card.Items[0].Param(core.MCPParamServer) + " · " + card.Items[0].Param(core.MCPParamTool)
	}
	if u.configureCard(card) {
		if title, ok := configureTitle(card, name); ok {
			return title
		}
	}
	if u.configureCard(card) {
		for _, it := range card.Items {
			if it.ByUser {
				n--
			}
		}
		head := ""
		switch {
		case n == 1:
			head = name + " wants to make a change"
		case n > 1:
			head = fmt.Sprintf("%s wants to make %d changes", name, n)
		}
		return addedTitle(card, name, head)
	}
	if n == 1 {
		return name + " wants to make a change"
	}
	return fmt.Sprintf("%s wants to make %d changes", name, n)
}

func (u *UI) approvalCard(gtx layout.Context, card core.ApprovalCard, large bool) layout.Dimensions {
	w := u.cardWidgets(card.ID)
	kind := homeColumn
	switch {
	case large && card.ID == u.overview.drawing:
		kind = homeOverview
	case large:
		kind = homeSheet
	}
	h := w.home(kind)
	card, newer := u.see(gtx, h, kind, card, kind == homeColumn)
	behind := newer.ID != ""
	now := gtx.Now
	threads, batch := u.cardBatch(card)
	approve := func() {
		if card.Open() && card.Blocked() == "" && !behind && !u.guarded(h, now) {
			u.sink.Push(core.ApproveCard{CardID: card.ID, At: now})
		}
	}
	send := func() {
		if card.Open() && !behind && batch > 0 {
			u.sink.Push(core.ReviseCard{CardID: card.ID, Threads: threads, At: now})
		}
	}
	primary := approve
	if batch > 0 {
		primary = send
	}
	if w.approve.Clicked(gtx) {
		approve()
	}
	if w.send.Clicked(gtx) {
		send()
	}
	if w.reject.Clicked(gtx) && !behind && (card.Open() || card.State == core.CardRevising) {
		u.sink.Push(core.RejectCard{CardID: card.ID, At: now})
	}
	if w.revise.Clicked(gtx) && !behind && !card.Revising() && u.reviseIsNote(card) {
		u.noteOnCard(gtx, card)
	}
	if w.cont.Clicked(gtx) && card.State == core.CardInterrupted {
		u.sink.Push(core.ContinueCard{CardID: card.ID, At: now})
	}
	if w.retry.Clicked(gtx) {
		if it, ok := firstUndone(card); ok {
			u.sink.Push(core.RetryCardFrom{CardID: card.ID, ItemID: it.ID, At: now})
		}
	}
	if w.skip.Clicked(gtx) {
		if f, ok := card.Failed(); ok {
			u.sink.Push(core.SkipAndGoOn{CardID: card.ID, ItemID: f.Item.ID, At: now})
		}
	}
	if w.dismiss.Clicked(gtx) {
		w.open = false
		u.sink.Push(core.DismissCard{CardID: card.ID})
	}
	if w.large.Clicked(gtx) {
		u.sink.Push(core.SetCardLarge{CardID: card.ID, Large: true})
	}
	if w.closeLarge.Clicked(gtx) {
		w.open = false
		u.sink.Push(core.SetCardLarge{CardID: card.ID, Large: false})
	}
	if w.details.Clicked(gtx) {
		w.open = !w.open
	}
	if w.proposal.review.Clicked(gtx) && card.Open() && !behind {
		u.reviewInSettings(card)
	}
	if w.openTool.Clicked(gtx) && !behind && u.toolCardOpens(card) {
		u.openToolInSettings(card)
	}
	u.momentClicks(gtx, card, &w.moments)
	cmdReturn := func(tag *widget.Editor, do func()) {
		for {
			ev, ok := gtx.Event(key.Filter{Focus: tag, Name: key.NameReturn, Required: key.ModShortcut})
			if !ok {
				break
			}
			if e, ok := ev.(key.Event); ok && e.State == key.Press {
				do()
			}
		}
	}
	for _, r := range w.rows {
		for _, ed := range r.editors {
			cmdReturn(ed, primary)
		}
	}
	if _, ok := card.StartRow(); ok && card.Open() {
		return u.startCard(gtx, card, !large, h, newer)
	}
	folded := !card.Open() && !card.Running() && card.State != core.CardInterrupted && card.State != core.CardDone && !w.open ||
		u.proposalDone(card) && !w.open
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
	return u.cardFrame(gtx, border, func(gtx layout.Context) layout.Dimensions {
		header := func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 8, Top: 7, Bottom: 7}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				icon, colour := u.icons.lock, border
				switch card.State {
				case core.CardDone:
					if _, _, stopped := card.StoppedAt(); stopped {
						icon, colour = u.icons.info, theme.TextDim
					} else if _, f, _ := card.Counts(); f > 0 {
						icon, colour = u.icons.checkFail, theme.Danger
					} else {
						icon, colour = u.icons.checkOK, theme.PROpen
					}
				case core.CardRejected, core.CardWithdrawn, core.CardRevising:
					icon, colour = u.icons.info, theme.TextDim
				case core.CardInterrupted:
					icon, colour = u.icons.info, theme.Batch
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						switch {
						case card.Revising():
							return u.loader(theme.Batch, loaderRegular)(gtx)
						case card.Running():
							return u.loader(theme.Accent, loaderRegular)(gtx)
						}
						return smallIconColour(gtx, icon, 15, colour)
					}),
					hspace(8),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUIBold, theme.TextSize, theme.Text, u.cardTitle(card))
						if folded {
							l.MaxLines = 3
						}
						return u.area(id+":title", l.Layout)(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						var notes []string
						if card.Open() && card.Proposal > 1 {
							notes = append(notes, fmt.Sprintf("proposal %d", card.Proposal))
						}
						if u.state.CardPreparing(card) {
							notes = append(notes, preparingWords(card))
						}
						if card.Open() && card.Posts() && u.pulls != nil {
							if login := u.pulls.GitHubAuth().Login; login != "" {
								notes = append(notes, "as "+login+" on GitHub")
							}
						}
						note := strings.Join(notes, " · ")
						if note == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: 6}.Layout(gtx, u.area(id+":proposal", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, note).Layout))
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.undoLink(gtx, card, &w.moments, id)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.teamPushLink(gtx, card, w, id)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						switch {
						case folded:
							return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.link(gtx, &w.details, id+":details", "Details")
							})
						case large && kind == homeOverview:
						case large:
							return u.iconButton(gtx, &w.closeLarge, id+":close", u.icons.close, false, 22)
						case card.Open():
							return u.iconButton(gtx, &w.large, id+":large", u.icons.expandAll, false, 22)
						}
						return layout.Dimensions{}
					}),
				)
			})
		}
		if folded {
			return header(gtx)
		}
		entries := h.morph.entries(card.Items)
		dropped := u.droppedLines(card, &w.moments, id, 35)
		moving := h.morph.active()
		if moving {
			h.morph.anchor(&h.list)
		}
		row := func(gtx layout.Context, c core.ApprovalCard, it core.ApprovalItem) layout.Dimensions {
			if u.underSettingHead(c, it, large) {
				return u.rowByKind(gtx, c, it, large)
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(hline(theme.Border)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.rowByKind(gtx, c, it, large) }),
			)
		}
		body := func(gtx layout.Context) layout.Dimensions {
			if behind {
				gtx = gtx.Disabled()
			}
			dims := u.materialList(gtx, &h.list, len(entries)+len(dropped), func(gtx layout.Context, i int) layout.Dimensions {
				if i >= len(entries) {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(hline(theme.Border)),
						layout.Rigid(dropped[i-len(entries)]),
					)
				}
				e := entries[i]
				if !moving {
					return row(gtx, card, card.Items[e.i])
				}
				return h.morph.draw(u, gtx, u.frameN, e.id, func(gtx layout.Context) layout.Dimensions {
					if e.i < 0 {
						return row(gtx.Disabled(), h.morph.from, h.morph.leavingItem(e.id))
					}
					return row(gtx, card, card.Items[e.i])
				})
			})
			h.morph.noteFirst(&h.list)
			if moving {
				h.morph.finish(u, gtx, u.frameN)
			}
			return dims
		}
		if card.Posts() && card.Open() {
			posts := u.cardPosts(gtx, card, large)
			body = func(gtx layout.Context) layout.Dimensions {
				if behind {
					gtx = gtx.Disabled()
				}
				return u.materialList(gtx, &h.list, 1, func(gtx layout.Context, _ int) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(hline(theme.Border)),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.UniformInset(12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.postsBody(gtx, id, posts)
							})
						}),
					)
				})
			}
		}
		children := []layout.FlexChild{layout.Rigid(header)}
		if pins := u.proposalPins(card); !pins.Empty() {
			children = append(children, layout.Rigid(hline(theme.Border)), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.pinnedPart(gtx, card, pins, w, &h.list, id)
			}))
		}
		if behind {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.proposalBar(gtx, id+":newer", id+":show-newer", newer, &h.show, 12)
			}), vspace(6))
		}
		children = append(children, u.cardMoments(card, &w.moments, id, 35)...)
		if kind == homeOverview {
			children = append(children, layout.Flexed(1, body))
		} else {
			children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.Y = 0
				return body(gtx)
			}))
		}
		if card.Open() && !behind && u.reviseIsNote(card) && (u.noteHere(card, "card") || u.cardHasNotes(card)) {
			children = append(children, layout.Rigid(hline(theme.Border)), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.cardNoteBox(gtx, card)
			}))
		}
		if card.Open() || card.Running() || card.State == core.CardInterrupted || card.State == core.CardRevising || card.State == core.CardDone && !folded {
			children = append(children, layout.Rigid(hline(theme.Border)), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.cardFooter(gtx, card, w, batch, large, newer)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *UI) cardFrame(gtx layout.Context, border color.NRGBA, content layout.Widget) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			rr := clip.RRect{Rect: image.Rectangle{Max: gtx.Constraints.Min}, SE: gtx.Dp(6), SW: gtx.Dp(6), NE: gtx.Dp(6), NW: gtx.Dp(6)}
			fillRoundRect(gtx, gtx.Constraints.Min, theme.Surface, gtx.Dp(6))
			u.strokes.rrect(gtx, rr.Rect, gtx.Dp(6), float32(gtx.Dp(1)), border)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.UniformInset(1).Layout(gtx, content)
		},
	)
}

func (u *UI) cardFooter(gtx layout.Context, card core.ApprovalCard, w *cardWidgets, batch int, large bool, newer core.ApprovalCard) layout.Dimensions {
	id := "card:" + string(card.Caller)
	behind := newer.ID != ""
	note := func(text string) layout.FlexChild {
		l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text)
		l.MaxLines = 3
		return layout.Flexed(1, u.area(id+":footnote", l.Layout))
	}
	btn := func(c *widget.Clickable, name, label string, primary bool) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.button(gtx, c, id+":"+name, label, primary)
			})
		})
	}
	chord := layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		m := op.Record(gtx.Ops)
		whole := gtx
		whole.Constraints.Max.X = 1 << 20
		dims := layout.Inset{Left: 6}.Layout(whole, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "⌘↩").Layout)
		call := m.Stop()
		if dims.Size.X > gtx.Constraints.Max.X {
			return layout.Dimensions{}
		}
		call.Add(gtx.Ops)
		return dims
	})
	var children []layout.FlexChild
	var above layout.Widget
	switch {
	case card.Running():
		row, p, cancel := u.cancelOf(card, gtx.Now)
		if !cancel {
			children = []layout.FlexChild{note("Applying, one row after another; a row that needs one that fails is not run.")}
			break
		}
		words := cancelWords(row, p)
		if pc, waits := u.state.ContinueWaitsOn(card); waits {
			words = "Cancel: nothing moves and nothing starts; " + pc.Name + " stays as it is, and " + u.cardCallee(card) + " hears you cancelled."
		}
		if !card.WroteWhileApplying.IsZero() {
			words = "Stop " + core.RowNoun(row) + "? " + words
		}
		children = []layout.FlexChild{note(words), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.cancelButton(gtx, card, &w.cancelRow, id+":cancel", p)
			})
		})}
	case card.State == core.CardInterrupted:
		children = []layout.FlexChild{
			note("bento quit while this ran. Continue checks first what already happened, so nothing runs twice."),
			btn(&w.reject, "reject", "Stop Here", false),
			btn(&w.cont, "continue", "Continue", true),
		}
	case card.State == core.CardRevising:
		children = []layout.FlexChild{
			note("The card waits for " + u.cardCallee(card) + "'s next proposal and shows what changed."),
			btn(&w.reject, "reject", "Discard", false),
		}
	case card.State == core.CardDone:
		it, failed := firstUndone(card)
		if !failed {
			if !card.Until.IsZero() {
				return layout.Dimensions{}
			}
			children = []layout.FlexChild{note(u.keptWords(card)), btn(&w.dismiss, "dismiss", "Dismiss", false)}
			break
		}
		if stop, ok := u.stopOf(card, cardStepNumber(card)); ok {
			words := stop.words
			if stop.why != "" {
				words += ". " + stop.why
			}
			children = []layout.FlexChild{note(words), btn(&w.dismiss, "dismiss", "Dismiss", false)}
			if stop.skip {
				children = append(children, btn(&w.skip, "skip", stop.skipLabel, !stop.retry))
			}
			if stop.retry {
				children = append(children, btn(&w.retry, "retry", "Retry From Here", true))
			}
			break
		}
		words := upperFirst(core.RowNoun(it)) + " did not happen; the rows before it stay done."
		if stopped, _, _, ok := card.Stopped(); ok {
			words = "You cancelled " + core.RowNoun(stopped) + "; the rows after it did not run."
			if stopped.Result == core.ResultDone {
				words = "You cancelled after " + core.RowNoun(stopped) + "; the rows after it did not run."
			}
		}
		children = []layout.FlexChild{
			note(words),
			btn(&w.dismiss, "dismiss", "Dismiss", false),
			btn(&w.retry, "retry", "Retry From Here", true),
		}
	default:
		left := func(gtx layout.Context) layout.Dimensions {
			switch {
			case behind:
				return u.area(id+":waits", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, showFirst(newer)).Layout)(gtx)
			case card.Revising():
				return u.area(id+":waits", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, upperFirst(core.RevisingBlocked)).Layout)(gtx)
			}
			if why := blockerWords(card); why != "" && card.Ticked() > 0 {
				return u.area(id+":blocked", u.label(theme.FontUI, theme.TextSizeSmall, theme.Danger, why).Layout)(gtx)
			}
			switch {
			case card.Posts():
				return u.area(id+":promise", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, postsPromise).Layout)(gtx)
			case isPlan(card):
				return u.area(id+":nothing-runs", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Nothing runs until you approve").Layout)(gtx)
			case card.Caller != core.CallerConcierge:
				return u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Asked by the agent in that tab").Layout(gtx)
			case !slices.ContainsFunc(card.Items, func(it core.ApprovalItem) bool { return !it.Off && it.Kind.LeavesMac() }):
				return layout.Dimensions{}
			}
			return u.area(id+":leaves", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "What leaves the Mac always asks").Layout)(gtx)
		}
		children = []layout.FlexChild{layout.Flexed(1, left)}
		if !large && card.Caller == core.CallerConcierge {
			above, children = left, []layout.FlexChild{layout.Flexed(1, layout.Spacer{}.Layout)}
		}
		off := func(name, label string) layout.FlexChild {
			return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.disabledButton(gtx, id+":"+name, label, showFirst(newer))
				})
			})
		}
		noting := u.noteHere(card, "card")
		discard := btn(&w.reject, "reject", "Discard", false)
		switch {
		case behind:
			discard = off("reject", "Discard")
			if !card.Posts() {
				children = append(children, off("revise", "Revise…"))
			}
		case noting:
		case card.Posts() || card.Revising() || !u.reviseIsNote(card):
		default:
			children = append(children, btn(&w.revise, "revise", "Revise…", false))
		}
		others := []string{"Discard", "Revise…"}
		switch {
		case !u.configureCard(card) || noting:
		case above != nil || !u.fourButtonsFit(gtx, card, others):
			left := above
			if left == nil {
				left = func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} }
			}
			above = func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, left),
					hspace(8),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if behind {
							return u.area(id+":review-settings", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, "Review in Settings…").Layout)(gtx)
						}
						return u.link(gtx, &w.proposal.review, id+":review-settings", "Review in Settings…")
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						hint := u.hint(keymap.ReviewProposal)
						if hint == "" || behind {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: 6}.Layout(gtx, u.area(id+":review-chord", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, hint).Layout))
					}),
				)
			}
		case behind:
			others = append(others, "Review in Settings…")
			children = append(children, off("review-settings", "Review in Settings…"))
		default:
			others = append(others, "Review in Settings…")
			children = append(children, btn(&w.proposal.review, "review-settings", "Review in Settings…", false))
		}
		if u.toolCardOpens(card) && !noting {
			others = append(others, openToolLabel)
			if behind {
				children = append(children, off("open-in-settings", openToolLabel))
			} else {
				children = append(children, btn(&w.openTool, "open-in-settings", openToolLabel, false))
			}
		}
		ready := card.Blocked() == "" && !behind
		approveWhy := upperFirst(card.Blocked())
		if behind {
			approveWhy = showFirst(newer)
		}
		avail := gtx.Constraints.Max.X - gtx.Dp(12+10+3*4+6) - u.textWidth(gtx, theme.FontUI, theme.TextSizeSmall, "⌘↩")
		approveLabel, _ := u.shipFit(gtx, avail, others, card.ActionLabel(), card.ShortActionLabel(), "")
		if batch > 0 {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !ready {
					return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.disabledButton(gtx, id+":approve", "Approve As It Is", approveWhy)
					})
				}
				return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &w.approve, id+":approve", "Approve As It Is", false)
				})
			}))
			children = append(children, discard)
			if behind {
				children = append(children, off("send", sendLabelOf(batch, u.cardCallee(card))))
				break
			}
			children = append(children, btn(&w.send, "send", sendLabelOf(batch, u.cardCallee(card)), !noting), chord)
			break
		}
		children = append(children, discard, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !ready {
				return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.disabledButton(gtx, id+":approve", approveLabel, approveWhy)
				})
			}
			return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.button(gtx, &w.approve, id+":approve", approveLabel, !noting)
			})
		}), chord)
		if offer, ok := u.state.SessionAllowOffer(card); ok && ready {
			children = append(children, u.sessionAllowMenu(card, w, id, offer, gtx.Now))
		}
	}
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			fillRect(gtx, gtx.Constraints.Min, theme.SurfaceRaised)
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
					vspace(6),
					layout.Rigid(buttons),
				)
			})
		},
	)
}

func (u *UI) fourButtonsFit(gtx layout.Context, card core.ApprovalCard, others []string) bool {
	avail := gtx.Constraints.Max.X - gtx.Dp(12+10+3*4+6) - u.textWidth(gtx, theme.FontUI, theme.TextSizeSmall, "⌘↩")
	for _, s := range append(slices.Clone(others), "Review in Settings…", card.ShortActionLabel()) {
		avail -= u.textWidth(gtx, theme.FontUIMedium, theme.TextSize, s) + gtx.Dp(2*buttonPadX+theme.PadSmall)
	}
	return avail >= 0
}

func blockerWords(card core.ApprovalCard) string {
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

func (u *UI) checkboxSmall(id string, b *widget.Bool, label string) layout.Widget {
	return u.area(id, func(gtx layout.Context) layout.Dimensions {
		cb := material.CheckBox(u.th.Theme, b, label)
		cb.Color = theme.TextDim
		cb.IconColor = theme.Accent
		cb.TextSize = theme.TextSizeSmall
		cb.Size = 16
		cb.Font = theme.FontUI
		return cb.Layout(gtx)
	})
}

func (u *UI) rowOf(card core.ApprovalCard, it core.ApprovalItem, large bool) *approvalRow {
	w := u.cardWidgets(card.ID)
	r, ok := w.rows[it.ID]
	if !ok {
		r = &approvalRow{editors: map[string]*widget.Editor{}, sent: map[string]string{}, seen: map[string]string{},
			compare: map[string]*widget.Clickable{}, use: map[string]*widget.Clickable{}, showing: map[string]bool{}}
		r.open = it.Kind.LeavesApp() != "" || large || it.Kind == core.KindUseSpace && len(useOptions(it)) > 1
		r.resolve.Value = it.Param("resolve") == "true"
		r.message.folded = core.Continues(it)
		w.rows[it.ID] = r
	}
	return r
}

func (u *UI) fieldOf(card core.ApprovalCard, it core.ApprovalItem, r *approvalRow, key string, multi bool) (ed *widget.Editor, editable bool) {
	ed, ok := r.editors[key]
	if !ok {
		ed = &widget.Editor{SingleLine: !multi, Submit: false}
		ed.SetText(it.Param(key))
		r.editors[key] = ed
		r.seen[key] = it.Param(key)
	}
	if v := it.Param(key); v != r.seen[key] {
		r.seen[key] = v
		if ed.Text() != v {
			ed.SetText(v)
			r.sent[key] = v
		}
	}
	editable = card.Open() && slices.Contains(it.Editable, key)
	ed.ReadOnly = !editable
	text := ed.Text()
	if editable && text != it.Param(key) && text != r.sent[key] {
		r.sent[key] = text
		u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: key, Value: text})
	}
	u.noteDrawn(card.ID, it.ID, key, text)
	return ed, editable
}

func (u *UI) rowInput(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, r *approvalRow) {
	if r.retry.Clicked(gtx) && card.State == core.CardDone {
		u.sink.Push(core.RetryCardFrom{CardID: card.ID, ItemID: it.ID, At: gtx.Now})
	}
	if card.Open() {
		if r.suggest.Clicked(gtx) && u.reviseIsNote(card) {
			u.noteOnStep(gtx, card, it)
		}
		if r.drop.Clicked(gtx) {
			u.sink.Push(core.SuggestChange{CardID: card.ID, ItemID: it.ID, Text: ""})
		}
		for key, c := range r.compare {
			if c.Clicked(gtx) {
				r.showing[key] = !r.showing[key]
			}
		}
		for key, c := range r.use {
			if c.Clicked(gtx) {
				u.sink.Push(core.TakeNewer{CardID: card.ID, ItemID: it.ID, Key: key})
				r.showing[key] = false
			}
		}
		if r.tick.Clicked(gtx) {
			u.sink.Push(core.ToggleApprovalItem{CardID: card.ID, ItemID: it.ID, Off: !it.Off})
		}
		if r.openTick.Clicked(gtx) {
			switch {
			case core.Continues(it) && slices.Contains(it.Editable, core.ParamOpen):
				u.flipOpen(card, it)
			case it.Kind == core.KindMoveChanges && slices.Contains(it.Editable, core.MoveParamAgent):
				u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.MoveParamAgent, Value: fmt.Sprint(it.Param(core.MoveParamAgent) != "true")})
			}
		}
		for i, m := range []string{"default", "plan"} {
			if r.mode[i].Clicked(gtx) {
				u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: "mode", Value: m})
			}
		}
		if r.resolve.Update(gtx) && slices.Contains(it.Editable, "resolve") {
			u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: "resolve", Value: fmt.Sprint(r.resolve.Value)})
		}
		for i, e := range core.ReviewEvents {
			if r.event[i].Clicked(gtx) && slices.Contains(it.Editable, core.ReviewParamEvent) && it.Param(core.ReviewParamEvent) != e.Event {
				u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.ReviewParamEvent, Value: e.Event})
			}
		}
	}
}

func (u *UI) approvalRow(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, large bool) layout.Dimensions {
	r := u.rowOf(card, it, large)
	id := "card:" + string(card.Caller) + ":row:" + string(it.ID)
	u.rowInput(gtx, card, it, r)
	if r.chevron.Clicked(gtx) {
		r.open = !r.open
	}
	if r.settings.Clicked(gtx) {
		if sp, _, _, ok := u.state.Pane(card.Caller); ok {
			u.openPermissions(core.OpenPermissions{SpaceID: sp.ID, Server: it.Param(core.MCPParamServer), Tool: it.Param(core.MCPParamTool)})
		}
	}
	fields := rowFields(it)
	if it.Kind == core.KindCreateWorktree {
		fields = slices.DeleteFunc(slices.Clone(fields), func(f paramField) bool {
			return f.key == "base" && (it.Param("pull_request") != "" || core.Continues(it)) ||
				f.key == core.ParamRead && it.Param(core.ParamRead) == "" && it.Param("issue") == "" && it.Param("pull_request") == ""
		})
	}
	if drawn := u.sectionFields(card, it); len(drawn) > 0 {
		fields = slices.DeleteFunc(slices.Clone(fields), func(f paramField) bool { return slices.Contains(drawn, f.key) })
	}
	held := it.Kind == core.KindMCPCall
	picker := it.Kind == core.KindUseSpace
	title, detail := it.Title, it.Detail
	if picker {
		title, detail = u.state.UseWords(it)
	}
	if it.Kind == core.KindCreateWorktree {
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
		if e := it.Param("effort"); e != "" {
			mode += " · effort " + e
		}
		detail = from + " · " + firstMessageAgent(card, it) + " · " + mode
		if core.InWorktree(it) {
			title = core.InWorktreeHead(firstMessageAgent(card, it), it.Param("branch"))
			detail = core.KeepsWords(len(core.KeptFiles(it))) + " · " + mode
		}
		if core.Continues(it) {
			title, detail = u.continueHead(card, it)
		}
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
	case card.Open() && it.Off && it.OffWhy != "":
		detail = it.OffWhy + " · ticking this ticks it again"
	}
	titleColour, iconInk := theme.Text, theme.TextDim
	switch {
	case it.Off || it.Result == core.ResultRejected:
		titleColour = theme.TextFaint
	case card.Revising():
		titleColour, iconInk = theme.TextDim, theme.TextFaint
	}
	status := func(gtx layout.Context) layout.Dimensions {
		size := unit.Dp(16)
		switch it.Result {
		case core.ResultRunning:
			return smallIconColour(gtx, u.icons.checkPending, size, theme.Accent)
		case core.ResultDone:
			return smallIconColour(gtx, u.icons.checkOK, size, theme.PROpen)
		case core.ResultFailed, core.ResultNotRun:
			return smallIconColour(gtx, u.icons.checkFail, size, theme.Danger)
		case core.ResultInterrupted:
			return smallIconColour(gtx, u.icons.info, size, theme.Batch)
		case core.ResultRejected:
			if !card.Open() {
				return smallIconColour(gtx, u.icons.close, size, theme.TextFaint)
			}
		}
		if !card.Open() {
			return layout.Dimensions{Size: image.Pt(gtx.Dp(size), gtx.Dp(size))}
		}
		ic := u.icons.checked
		c := theme.Accent
		if it.Off {
			ic, c = u.icons.unchecked, theme.TextFaint
		}
		return r.tick.Layout(gtx, labelled(id+":tick", func(gtx layout.Context) layout.Dimensions {
			return smallIconColour(gtx, ic, size, c)
		}))
	}
	head := func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 12, Right: 8, Top: 5, Bottom: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(status),
				hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return smallIconColour(gtx, u.kindIcon(it.Kind), 15, iconInk)
				}),
				hspace(8),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(u.area(id+":title", func(gtx layout.Context) layout.Dimensions {
							l := u.label(theme.FontUIMedium, theme.TextSize, titleColour, title)
							l.MaxLines = 1
							return l.Layout(gtx)
						})),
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
							l := u.label(theme.FontUI, theme.TextSizeSmall, c, detail)
							l.MaxLines = 1
							return u.area(id+":detail", l.Layout)(gtx)
						}),
					)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if s := it.Kind.LeavesApp(); s != "" {
						return u.cardTag(gtx, s, theme.Accent)
					}
					return layout.Dimensions{}
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					switch {
					case card.State == core.CardDone && it.Result == core.ResultFailed && !it.NoRetry:
						return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.link(gtx, &r.retry, id+":retry", "Retry From Here")
						})
					case large && u.suggestShown(card, it):
						return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.link(gtx, &r.suggest, id+":suggest", "Suggest a Change…")
						})
					}
					return layout.Dimensions{}
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if len(fields) == 0 && it.Kind != core.KindCreateWorktree && !held {
						return layout.Dimensions{}
					}
					ic := u.icons.collapsed
					if r.open {
						ic = u.icons.expanded
					}
					return u.iconButton(gtx, &r.chevron, id+":chevron", ic, false, 22)
				}),
			)
		})
	}
	suggestion := u.rowSuggestion(card, it, r, id, large, 58)
	if suggestion == nil && !large && u.suggestShown(card, it) {
		suggestion = func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 58, Right: 12, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.linkSized(gtx, &r.suggest, id+":suggest", "Suggest a Change…", theme.TextSizeSmall)
			})
		}
	}
	var facts, message layout.Widget
	if it.Kind == core.KindCreateWorktree {
		facts = u.startFacts(card, it, r, id)
	}
	if startsAgent(it) {
		message = func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 58, Right: 12, Bottom: 8}.Layout(gtx, u.area(id+":sec:message", func(gtx layout.Context) layout.Dimensions {
				return u.firstMessage(gtx, card, it, r, id, id+":prompt", "")
			}))
		}
	}
	var sections layout.Widget
	if secs := u.rowSections(card, it, r, id, large); secs != nil {
		sections = func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 58, Right: 12, Bottom: 8}.Layout(gtx, secs)
		}
	}
	body := []layout.Widget{facts, message, sections}
	if core.Continues(it) {
		body = []layout.Widget{sections, message, facts}
	}
	if !r.open || len(fields) == 0 && !held {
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
		form = u.mcpForm(gtx, card, it, r, id, large)
	}
	for _, f := range fields {
		f := f
		if startsAgent(it) && f.key == "prompt" {
			continue
		}
		ed, editable := u.fieldOf(card, it, r, f.key, f.multi)
		form = append(form, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if core.IsGitHubMarkdown(it.Kind, f.key) {
					return u.githubRowField(gtx, card, it, r, id+":"+f.key, f, ed, editable)
				}
				return u.paramRow(gtx, id+":"+f.key, f, ed, editable, large)
			})
		}))
		if newer, ok := it.Newer[f.key]; ok && card.Open() {
			form = append(form, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.compareRow(gtx, card, r, id+":"+f.key, f.key, newer)
			}))
		}
		if it.Kind == core.KindCreateWorktree && (f.key == "base" || f.key == "branch" && it.Param("pull_request") != "") {
			form = append(form, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				on := 0
				if it.Param("mode") == "plan" {
					on = 1
				}
				return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Dp(58)
							return u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Agent").Layout(gtx)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.segmentedSmall(gtx, id+":mode", []*widget.Clickable{&r.mode[0], &r.mode[1]}, []string{"Default mode", "Plan mode"}, []string{"default", "plan"}, on)
						}),
						hspace(8),
						layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "uses the space's agent command").Layout),
					)
				})
			}))
		}
	}
	if held {
		promise := u.mcpWhyAsks(card, it)
		form = append(form, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			text := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, promise)
			if !held {
				return layout.Inset{Top: 3}.Layout(gtx, text.Layout)
			}
			return layout.Inset{Top: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(text.Layout),
					hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.linkSized(gtx, &r.settings, id+":mcp-settings", "Change in Tools and permissions", theme.TextSizeSmall)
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

func (u *UI) compareRow(gtx layout.Context, card core.ApprovalCard, r *approvalRow, id, key, newer string) layout.Dimensions {
	c, ok := r.compare[key]
	if !ok {
		c, r.use[key] = &widget.Clickable{}, &widget.Clickable{}
		r.compare[key] = c
	}
	line := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, u.cardCallee(card)+" proposed something else · your text stays").Layout),
			hspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.link(gtx, c, id+":compare", "Compare") }),
		)
	}
	if !r.showing[key] {
		return layout.Inset{Top: 3, Left: 58}.Layout(gtx, line)
	}
	return layout.Inset{Top: 3, Left: 58}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(line),
			vspace(4),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.box(gtx, theme.BorderLight, theme.Surface, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.UniformInset(6).Layout(gtx, u.area(id+":newer", u.label(theme.FontUI, theme.TextSizeNote, theme.Text, newer).Layout))
				})
			}),
			vspace(4),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.link(gtx, r.use[key], id+":use", "Use This") }),
		)
	})
}

func (u *UI) suggestShown(card core.ApprovalCard, it core.ApprovalItem) bool {
	return card.Open() && it.Suggestion == "" && u.reviseIsNote(card) && !u.noteHere(card, it.RefOf())
}

func (u *UI) rowSuggestion(card core.ApprovalCard, it core.ApprovalItem, r *approvalRow, id string, large bool, left unit.Dp) layout.Widget {
	if !card.Open() {
		return nil
	}
	composer := u.reviseIsNote(card) && u.noteHere(card, it.RefOf())
	if u.notesToBatch(card) && (composer || len(u.cardNotes(card.WorktreeID, it.RefOf())) > 0) || composer {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: left, Right: 12, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.rowNoteBox(gtx, card, it)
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
					l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Your suggestion: "+it.Suggestion)
					l.MaxLines = 2
					return u.area(id+":suggested", l.Layout)(gtx)
				}),
				hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !u.reviseIsNote(card) {
						return layout.Dimensions{}
					}
					return u.link(gtx, &r.suggest, id+":suggest", "Edit")
				}),
				hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.link(gtx, &r.drop, id+":drop", "Delete") }),
			)
		})
	}
}

func firstLineOf(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return line
}

func (u *UI) paramRow(gtx layout.Context, id string, f paramField, ed *widget.Editor, editable, large bool) layout.Dimensions {
	return u.paramRowSized(gtx, id, f, ed, editable, large, areaConcierge)
}

func (u *UI) paramRowIn(gtx layout.Context, id string, f paramField, ed *widget.Editor, editable bool, area focusArea) layout.Dimensions {
	return u.paramRowSized(gtx, id, f, ed, editable, true, area)
}

func (u *UI) paramRowSized(gtx layout.Context, id string, f paramField, ed *widget.Editor, editable, large bool, area focusArea) layout.Dimensions {
	u.textField(ed, area)
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Dp(58)
			return layout.Inset{Top: 5}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, f.label).Layout)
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
			if !f.multi {
				return u.inputBox(gtx, border, fillC, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					es := material.Editor(u.th.Theme, ed, "")
					es.Font, es.TextSize, es.Color, es.SelectionColor = theme.FontMono, theme.TextSizeNote, theme.Text, theme.TextSelection
					return u.area(id, es.Layout)(gtx)
				})
			}
			maxH := gtx.Dp(160)
			if large {
				maxH = gtx.Dp(360)
			}
			gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, maxH)
			return u.box(gtx, border, fillC, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				gtx.Constraints.Min.Y = gtx.Dp(48)
				es := material.Editor(u.th.Theme, ed, "")
				es.Font, es.TextSize, es.Color, es.SelectionColor = theme.FontUI, theme.TextSizeNote, theme.Text, theme.TextSelection
				return u.area(id, es.Layout)(gtx)
			})
		}),
	)
}

func (u *UI) cardTag(gtx layout.Context, text string, c color.NRGBA) layout.Dimensions {
	return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				rr := clip.RRect{Rect: image.Rectangle{Max: gtx.Constraints.Min}, SE: gtx.Dp(3), SW: gtx.Dp(3), NE: gtx.Dp(3), NW: gtx.Dp(3)}
				u.strokes.rrect(gtx, rr.Rect, gtx.Dp(3), 1, c)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 5, Right: 5, Top: 1, Bottom: 1}.Layout(gtx, u.label(theme.FontUIMedium, theme.TextSizeSmall, c, text).Layout)
			},
		)
	})
}

func (u *UI) largeCard() (core.ApprovalCard, bool) {
	for _, c := range u.state.Approvals {
		if c.IsShip() || c.Caller == core.CallerStart {
			continue
		}
		if c.Large && c.Open() && !heldAsk(&c) {
			return c, true
		}
		if w := u.cards[c.ID]; w != nil && w.open && !c.Open() && c.Caller != core.CallerConcierge {
			return c, true
		}
	}
	return core.ApprovalCard{}, false
}

func (u *UI) closeSheet() bool {
	card, ok := u.largeCard()
	if ok {
		u.cardWidgets(card.ID).open = false
		u.sink.Push(core.SetCardLarge{CardID: card.ID, Large: false})
	}
	return ok
}

func preparingWords(card core.ApprovalCard) string {
	if card.IsShip() {
		return "preparing " + shipToWord(card)
	}
	return "still preparing"
}

func shipToWord(card core.ApprovalCard) string {
	if card.CommitsOnly() {
		return "to commit"
	}
	return "to ship"
}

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

func (u *UI) preparingOf(ag *core.Agent) string {
	if c, ok := u.state.ProposalOf(ag.PaneID); ok && u.state.CardPreparing(c) {
		return preparingWords(c)
	}
	return ""
}

func (u *UI) preparing(ag *core.Agent) bool {
	c, ok := u.state.ProposalOf(ag.PaneID)
	return ok && u.state.CardPreparing(c)
}

func (u *UI) approvalBar(card core.ApprovalCard) slotView {
	w := u.cardWidgets(card.ID)
	id := "card:" + string(card.Caller)
	v := slotView{strip: id, textID: id + ":title", ink: theme.Text}
	details := stripAction{id: id + ":details", label: "Details", do: func() { w.open = true }}
	if wt := card.ShipFor(); wt != "" {
		details.do = func() { u.sink.Push(core.OpenShip{WorktreeID: wt}) }
		if card.Open() {
			return u.shipBar(card, v)
		}
	}
	switch {
	case card.Open():
		v.accent, v.icon, v.iconInk = theme.Batch, u.icons.lock, theme.Batch
		v.text = changes(len(card.Items)) + " to approve · " + card.Items[0].Title
		if more := len(card.Items) - 1; more > 0 {
			v.text += fmt.Sprintf(" and %d more", more)
		}
		if card.Posts() {
			v.text, v.bold, v.note = cmpOr(card.CallerName, "The Concierge")+" wants to post on GitHub", true, card.PostsSummary()
		}
		switch {
		case card.Revising():
			v.loading, v.text, v.bold = true, u.revisingTitle(card), false
			v.note = lowerFirst(stagedSoFar(card, u.now))
			u.wakeAt(revisingWake(card, u.now))
		case wroteShows(card):
			v.note = lowerFirst(u.wroteWords(card, "card"))
		case card.Proposal > 1 && u.state.CardPreparing(card):
			v.note = fmt.Sprintf("proposal %d · %s", card.Proposal, preparingWords(card))
		case card.Proposal > 1:
			v.note = fmt.Sprintf("proposal %d", card.Proposal)
		case u.state.CardPreparing(card):
			v.note = preparingWords(card)
		}
		v.actions = []stripAction{{id: id + ":large", label: "Review", primary: true, do: func() {
			u.sink.Push(core.SetCardLarge{CardID: card.ID, Large: true})
		}}}
	case card.Running():
		u.cardDrawn(card.ID)
		v.accent, v.loading = theme.Accent, true
		v.text = u.cardTitle(card)
		if row, _, _, ok := card.Applying(); ok {
			what := row.Title
			if p, ok := u.state.RowNow(card, row); ok {
				what = cmpOr(p.Doing, row.Title)
				v.note = liveWords(p)
				if !p.Started.IsZero() {
					v.note = strings.TrimPrefix(v.note+" · "+stepTime(max(u.now.Sub(p.Started), 0)), " · ")
				}
			}
			if waits, ok := u.continueWaits(card, u.now); ok {
				what, v.note = waits, ""
			}
			v.text += " · " + what
		}
		v.actions = []stripAction{details}
		if _, p, ok := u.cancelOf(card, u.now); ok {
			v.actions = append(v.actions, stripAction{id: id + ":cancel", label: "Cancel", tip: "Stops it; the rows after it don't run", busy: p.Cancelling, do: func() {
				u.sink.Push(p.Cancel)
			}})
		}
	case card.State == core.CardInterrupted:
		v.accent, v.icon, v.iconInk = theme.Batch, u.icons.info, theme.Batch
		v.text = u.cardTitle(card)
		v.actions = []stripAction{details, {id: id + ":continue", label: "Continue", primary: true, do: func() {
			u.sink.Push(core.ContinueCard{CardID: card.ID, At: time.Now()})
		}}}
	default:
		v.accent, v.text = theme.BorderLight, u.cardTitle(card)
		v.actions = []stripAction{details}
		for _, it := range card.Items {
			if _, _, ok := u.continueOpenOf(it); ok {
				u.cardDrawn(card.ID)
				v.note = it.Note
				v.actions = append([]stripAction{{id: id + ":open-it", label: "Open Its Tab", tip: "Shows the tab it went on in", do: func() { u.openContinued(it) }}}, v.actions...)
				break
			}
		}
		if card.RejectUndoable(u.now) {
			u.undoWake(card, u.now)
			v.actions = []stripAction{{id: id + ":undo", label: "Undo", do: func() {
				u.sink.Push(core.UndoReject{CardID: card.ID, At: u.now})
			}}, details}
		}
		if it, ok := firstUndone(card); ok && card.State == core.CardDone {
			v.accent = theme.Danger
			v.note = it.Title + ": " + it.Error
			if !it.NoRetry {
				v.actions = append(v.actions, stripAction{id: id + ":retry", label: "Retry From Here", do: func() {
					u.sink.Push(core.RetryCardFrom{CardID: card.ID, ItemID: it.ID, At: time.Now()})
				}})
			}
		}
	}
	return v
}

func (u *UI) layoutApprovalSheet(gtx layout.Context) {
	if u.layoutStartSheet(gtx) {
		return
	}
	card, ok := u.largeCard()
	if !ok {
		return
	}
	top := max(u.tabsBottom, u.bodyTop) + gtx.Dp(12)
	width := min(gtx.Dp(760), gtx.Constraints.Max.X-gtx.Dp(40))
	height := min(gtx.Dp(620), gtx.Constraints.Max.Y-top-gtx.Dp(40))
	px := func(n int) unit.Dp { return unit.Dp(float32(n) / gtx.Metric.PxPerDp) }
	u.overlayAt(gtx, layout.N, layout.Inset{Top: px(top)}, 760, "sheet:approval", func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, height)}
		return u.approvalCard(gtx, card, true)
	})
}

func (u *UI) goToCard(c core.ApprovalCard) {
	if c.Caller == core.CallerConcierge {
		u.showConcierge()
		return
	}
	if wt := c.ShipFor(); wt != "" {
		u.sink.Push(core.OpenShip{WorktreeID: wt})
		return
	}
	if ag, ok := u.state.AgentForPane(c.Caller); ok {
		u.goToAgent(ag.ID)
		if c.Open() && !heldAsk(&c) {
			u.sink.Push(core.SetCardLarge{CardID: c.ID, Large: true})
		}
	}
}

func (u *UI) OpenNotification(id string) {
	u.sink.Push(u.seenByClick(id))
	if id == string(core.CallerConcierge) {
		u.showConcierge()
		return
	}
	if cardID, ok := strings.CutPrefix(id, "card:"); ok {
		if c, ok := u.state.Card(core.ID(cardID)); ok {
			u.goToCard(c)
		}
		return
	}
	if pane, ok := strings.CutPrefix(id, "shell:"); ok {
		u.goToPane(core.ID(pane))
		return
	}
	if id == "pr:away" || id == string(core.MuteEndedPingID) {
		u.openHistory()
		return
	}
	if strings.HasPrefix(id, "push:") {
		for _, e := range slices.Backward(u.state.History) {
			if e.Stack == core.ID(id) && e.URL != "" {
				u.openPage(e.URL)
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
		for _, p := range u.state.Pings {
			if p.ID == core.ID(id) {
				focus = p.Focus
			}
		}
		u.openPRKey(k, "", focus)
		return
	}
	u.goToAgent(core.ID(id))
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

func (u *UI) cardPosts(gtx layout.Context, card core.ApprovalCard, large bool) []post {
	var wt core.ID
	if _, w, _, ok := u.state.Pane(card.Caller); ok {
		wt = w.ID
	}
	posts := make([]post, 0, len(card.Items))
	for i, it := range card.Items {
		posts = append(posts, u.postOf(gtx, card, it, wt, i == 0, large))
	}
	return posts
}

func (u *UI) postOf(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, wt core.ID, first, large bool) post {
	r := u.rowOf(card, it, large)
	u.rowInput(gtx, card, it, r)
	id := "card:" + string(card.Caller) + ":row:" + string(it.ID)
	ed, editable := u.fieldOf(card, it, r, "body", true)
	n, _ := strconv.Atoi(it.Param("number"))
	ctx := core.PostContextOf(it.Param)
	if ctx.Answers == "" && it.Param(core.CommentParamQuote) != "" {
		ctx.Answers, ctx.AnswersAuthor = it.Param(core.CommentParamQuote), it.Param(core.CommentParamQuoteAuthor)
	}
	p := post{id: id, kind: it.Kind, number: n, thread: it.Param("thread"), replyTo: it.Param(core.CommentParamReplyTo),
		ctx: ctx, wt: wt, first: first, off: it.Off, ed: ed, editable: editable && !it.Off,
		place: notePlace{card: card.ID, agent: u.callerOf(card), ref: it.RefOf(), field: "body"}}
	if card.Open() {
		p.tick = &r.tick
	}
	if it.Kind == core.KindReply {
		p.resolve, p.resolveEditable = &r.resolve, card.Open() && !it.Off && slices.Contains(it.Editable, "resolve")
	}
	if card.Open() && it.Suggestion == "" && !u.noteHere(card, it.RefOf()) {
		p.suggest = func(gtx layout.Context) layout.Dimensions {
			return u.linkSized(gtx, &r.suggest, id+":suggest", "Suggest a Change…", theme.TextSizeSmall)
		}
	}
	if newer, ok := it.Newer["body"]; ok && card.Open() {
		p.under = append(p.under, func(gtx layout.Context) layout.Dimensions {
			return u.compareRow(gtx, card, r, id+":body", "body", newer)
		})
	}
	if sug := u.rowSuggestion(card, it, r, id, large, 0); sug != nil {
		p.under = append(p.under, sug)
	}
	return p
}

func (u *UI) sessionAllowMenu(card core.ApprovalCard, w *cardWidgets, id string, offer core.SessionAllowOffer, now time.Time) layout.FlexChild {
	w.approveMenu.area.Activation = pointer.ButtonPrimary
	w.approveMenu.area.AbsolutePosition = true
	w.approveMenu.width, w.approveMenu.leftward = 460, true
	line := offer.Words.Line() + " " + upperFirst(offer.Words.Not) + "."
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return w.approveMenu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
				return u.tipped(gtx, id+":approve-menu-tip", offer.Label, func(gtx layout.Context) layout.Dimensions {
					return u.iconButton(gtx, &w.approveMore, id+":approve-menu", u.icons.dropdown, w.approveMenu.area.Active(), 24)
				})
			}, func() []menuItem {
				return []menuItem{{id: "concierge-allow-session", label: offer.Label, line: line, action: func() {
					if card.Open() && card.Blocked() == "" {
						u.sink.Push(core.ApproveCard{CardID: card.ID, AllowSession: true, At: now})
					}
				}}}
			})
		})
	})
}
