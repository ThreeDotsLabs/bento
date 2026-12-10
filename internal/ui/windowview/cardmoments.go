package windowview

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *WindowView) calleeStart(card core.ApprovalCard) string {
	s := u.CardCallee(card)
	if rest, ok := strings.CutPrefix(s, "the "); ok {
		return "The " + rest
	}
	return s
}

func (u *WindowView) calleeName(card core.ApprovalCard) string {
	if card.Caller == core.CallerConcierge {
		return "Concierge"
	}
	return strings.TrimPrefix(u.CardCallee(card), "the ")
}

func (u *WindowView) WroteWords(card core.ApprovalCard, what string) string {
	return "You wrote to " + u.CardCallee(card) + " · it may change this " + what
}

func (u *WindowView) RevisingTitle(card core.ApprovalCard) string {
	switch card.AfterUser {
	case core.AfterMessage:
		return u.calleeStart(card) + " is revising after your message…"
	case core.AfterRevise:
		return u.calleeStart(card) + " is revising after your note…"
	}
	return u.calleeStart(card) + " is revising its proposal…"
}

func changedParts(card core.ApprovalCard) []string {
	if card.IsShip() {
		return uiview.ShipChangedParts(card)
	}
	parts := make([]string, 0, len(card.Changed))
	for _, ch := range card.Changed {
		verb, title, _ := strings.Cut(ch, " ")
		if verb != "changed" {
			parts = append(parts, ch)
			continue
		}
		i := slices.IndexFunc(card.Items, func(it core.ApprovalItem) bool { return it.Title == title })
		if i < 0 {
			parts = append(parts, ch)
			continue
		}
		if fields := changedFields(card.Items[i]); len(fields) > 0 {
			ch += " (" + strings.Join(fields, ", ") + ")"
		}
		parts = append(parts, ch)
	}
	return parts
}

func changedFields(it core.ApprovalItem) []string {
	if len(it.Was) == 0 {
		return nil
	}
	now := proposedNow(it)
	var out []string
	for _, f := range uiview.RowFields(it) {
		if was, ok := it.Was[f.Key]; ok && was != now[f.Key] {
			out = append(out, strings.ToLower(f.Label))
		}
	}
	return out
}

func proposedNow(it core.ApprovalItem) map[string]string {
	out := make(map[string]string, len(it.Params))
	for k, v := range it.Params {
		out[k] = v
	}
	for k, v := range it.Proposed {
		out[k] = v
	}
	return out
}

func afterWords(card core.ApprovalCard) string {
	parts := changedParts(card)
	if len(parts) == 0 {
		return ""
	}
	prefix := "Since proposal " + strconv.Itoa(card.Proposal-1) + ": "
	switch card.AfterUser {
	case core.AfterMessage:
		prefix = "After your message: "
	case core.AfterRevise:
		prefix = "After your note: "
	}
	return prefix + strings.Join(parts, " · ")
}

func afterShows(card core.ApprovalCard) bool {
	return card.Open() && !card.Revising() && card.Proposal > 1 && len(card.Changed) > 0
}

func (u *WindowView) CallerSaidWords(card core.ApprovalCard) string {
	return u.calleeName(card) + ": “" + card.CallerSaid + "”"
}

func hasWas(card core.ApprovalCard) bool {
	return slices.ContainsFunc(card.Items, func(it core.ApprovalItem) bool { return len(it.Was) > 0 })
}

func (u *WindowView) droppedWords(card core.ApprovalCard, d core.DroppedRow) string {
	when := " in proposal " + strconv.Itoa(d.Proposal)
	switch card.AfterUser {
	case core.AfterMessage:
		when = " after your message"
	case core.AfterRevise:
		when = " after your note"
	}
	kept := "as you left it"
	switch {
	case d.Item.Edited():
		kept = "your text is kept"
	case d.Item.Suggestion != "":
		kept = "your suggestion is kept"
	}
	return "Dropped by " + u.CardCallee(card) + when + ": " + d.Item.Title + " · " + kept
}

func (u *WindowView) WithdrawnWords(card core.ApprovalCard) string {
	if card.Note == "" {
		return "Withdrawn by " + u.CardCallee(card) + " · nothing ran"
	}
	return "Withdrawn by " + u.CardCallee(card) + ": " + card.Note + " · nothing ran"
}

func (u *WindowView) RejectedWords(card core.ApprovalCard) string {
	told := " · nothing ran"
	switch {
	case card.Ask && !card.AskTellsDiscard():
		told = " · " + u.CardCallee(card) + " was told nothing"
	case card.Delivered:
		told = " · " + u.CardCallee(card) + " was told"
	}
	return "Discarded" + told + " · Undo for " + uiview.ForWords(core.RejectUndoFor)
}

func (u *WindowView) UndoWake(card core.ApprovalCard, now time.Time) {
	if end := card.Decided.Add(core.RejectUndoFor); now.Before(end) {
		u.WakeAt(end)
	}
}

func (u *WindowView) MomentClicks(gtx layout.Context, card core.ApprovalCard, m *uiview.MomentsOf) {
	if m.Compare.Clicked(gtx) {
		m.Comparing = !m.Comparing
	}
	if m.Undo.Clicked(gtx) {
		if card.RejectUndoable(gtx.Now) {
			u.Sink().Push(core.UndoReject{CardID: card.ID, At: gtx.Now})
		} else if card.ProposalUndoable(gtx.Now) {
			u.Sink().Push(core.UndoProposal{CardID: card.ID, At: gtx.Now})
		}
	}
	for id, c := range m.Restore {
		if c.Clicked(gtx) && card.Open() && !card.Revising() {
			u.Sink().Push(core.RestoreRow{CardID: card.ID, ItemID: id})
		}
	}
	if !hasWas(card) {
		m.Comparing = false
	}
}

func (u *WindowView) momentLine(gtx layout.Context, id, text string, ink kit.Colour, link *widget.Clickable, linkID, linkText string) layout.Dimensions {
	words := func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeSmall, ink, text)
		l.MaxLines = 2
		return u.Area(id, l.Layout)(gtx)
	}
	if link == nil {
		return words(gtx)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Flexed(1, words),
		kit.Hspace(theme.PadSmall),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.LinkSized(gtx, link, linkID, linkText, theme.TextSizeSmall)
		}),
	)
}

func (u *WindowView) CardMoments(card core.ApprovalCard, m *uiview.MomentsOf, id string, left unit.Dp) []layout.FlexChild {
	if !card.Open() {
		return nil
	}
	var lines []layout.FlexChild
	line := func(w layout.Widget) {
		lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: left, Right: 12, Top: momentTop, Bottom: 6}.Layout(gtx, w)
		}))
	}
	if card.Revising() {
		line(func(gtx layout.Context) layout.Dimensions {
			u.WakeAt(uiview.RevisingWake(card, gtx.Now))
			return u.momentLine(gtx, id+":staged", uiview.StagedSoFar(card, gtx.Now), theme.TextDim, nil, "", "")
		})
	} else {
		lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Arriving(gtx, LateKey{Kind: lateWrote, Id: card.ID}, func(gtx layout.Context) layout.Dimensions {
				if !uiview.WroteShows(card) {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: left, Right: 12, Top: momentTop, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.momentLine(gtx, id+":wrote", u.WroteWords(card, "card"), theme.TextDim, nil, "", "")
				})
			})
		}))
	}
	if afterShows(card) {
		line(func(gtx layout.Context) layout.Dimensions {
			var link *widget.Clickable
			label := "Compare"
			if hasWas(card) {
				link = &m.Compare
				if m.Comparing {
					label = "Hide the Comparison"
				}
			}
			return u.momentLine(gtx, id+":changed", afterWords(card), theme.TextDim, link, id+":compare", label)
		})
	}
	if m.Comparing && afterShows(card) {
		line(func(gtx layout.Context) layout.Dimensions { return u.cardCompare(gtx, card, id) })
	}
	return lines
}

func (u *WindowView) DroppedLines(card core.ApprovalCard, m *uiview.MomentsOf, id string, left unit.Dp) []layout.Widget {
	if !card.Open() || len(card.Dropped) == 0 {
		return nil
	}
	out := make([]layout.Widget, 0, len(card.Dropped))
	for _, d := range card.Dropped {
		d := d
		out = append(out, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: left, Right: 12, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				var link *widget.Clickable
				if !card.Revising() {
					link = m.RestoreOf(d.Item.ID)
				}
				return u.momentLine(gtx, id+":dropped:"+string(d.Item.ID), u.droppedWords(card, d), theme.TextDim, link, id+":restore:"+string(d.Item.ID), "Restore")
			})
		})
	}
	return out
}

func (u *WindowView) cardCompare(gtx layout.Context, card core.ApprovalCard, id string) layout.Dimensions {
	var rows []layout.FlexChild
	for _, it := range card.Items {
		if len(it.Was) == 0 {
			continue
		}
		now := proposedNow(it)
		for _, f := range uiview.RowFields(it) {
			was, ok := it.Was[f.Key]
			if !ok || was == now[f.Key] {
				continue
			}
			if was == "" {
				was = "(empty)"
			}
			head := it.Title + " · " + strings.ToLower(f.Label)
			cid := id + ":compare:" + string(it.ID) + ":" + f.Key
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, head).Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, was)
							l.MaxLines = 6
							return u.Area(cid, l.Layout)(gtx)
						}),
					)
				})
			}))
		}
	}
	if len(rows) == 0 {
		return u.Area(id+":compare-titles", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Only the titles changed.").Layout)(gtx)
	}
	return u.BoxPadded(gtx, theme.BorderLight, theme.Bg, theme.PadSmall, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

func (u *WindowView) UndoLink(gtx layout.Context, card core.ApprovalCard, m *uiview.MomentsOf, id string) layout.Dimensions {
	rejected := card.RejectUndoable(gtx.Now)
	applied := card.ProposalUndoable(gtx.Now)
	switch {
	case rejected:
		u.UndoWake(card, gtx.Now)
	case applied && u.ProposalDone(card):
		u.ProposalUndoWake(card, gtx.Now)
	default:
		return layout.Dimensions{}
	}
	return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.Link(gtx, &m.Undo, id+":undo", "Undo")
	})
}

const momentTop unit.Dp = 8
