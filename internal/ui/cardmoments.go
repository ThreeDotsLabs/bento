package ui

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const stillRevisingAfter = 10 * time.Second

func (u *UI) calleeStart(card core.ApprovalCard) string {
	s := u.cardCallee(card)
	if rest, ok := strings.CutPrefix(s, "the "); ok {
		return "The " + rest
	}
	return s
}

func (u *UI) calleeName(card core.ApprovalCard) string {
	if card.Caller == core.CallerConcierge {
		return "Concierge"
	}
	return strings.TrimPrefix(u.cardCallee(card), "the ")
}

func (u *UI) wroteWords(card core.ApprovalCard, what string) string {
	return "You wrote to " + u.cardCallee(card) + " · it may change this " + what
}

func wroteShows(card core.ApprovalCard) bool {
	return card.Open() && !card.UserWrote.IsZero() && !card.Revising()
}

func (u *UI) revisingTitle(card core.ApprovalCard) string {
	switch card.AfterUser {
	case core.AfterMessage:
		return u.calleeStart(card) + " is revising after your message…"
	case core.AfterRevise:
		return u.calleeStart(card) + " is revising after your note…"
	}
	return u.calleeStart(card) + " is revising its proposal…"
}

func stagedSoFar(card core.ApprovalCard, now time.Time) string {
	titles := make([]string, 0, len(card.Next))
	for _, it := range card.Next {
		titles = append(titles, it.Title)
	}
	s := "Staged so far: " + strings.Join(titles, ", ")
	if len(titles) == 0 {
		s = "Nothing staged yet"
	}
	if d := now.Sub(card.RevisingSince); d >= stillRevisingAfter {
		s += " · " + strconv.Itoa(int(d/time.Second)) + " s · Discard ends it"
	}
	return s
}

func revisingWake(card core.ApprovalCard, now time.Time) time.Time {
	d := now.Sub(card.RevisingSince)
	if d < stillRevisingAfter {
		return card.RevisingSince.Add(stillRevisingAfter)
	}
	return now.Add(time.Second - d%time.Second)
}

func changedParts(card core.ApprovalCard) []string {
	if card.IsShip() {
		return shipChangedParts(card)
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
	for _, f := range rowFields(it) {
		if was, ok := it.Was[f.key]; ok && was != now[f.key] {
			out = append(out, strings.ToLower(f.label))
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

func (u *UI) callerSaidWords(card core.ApprovalCard) string {
	return u.calleeName(card) + ": “" + card.CallerSaid + "”"
}

func hasWas(card core.ApprovalCard) bool {
	return slices.ContainsFunc(card.Items, func(it core.ApprovalItem) bool { return len(it.Was) > 0 })
}

func (u *UI) droppedWords(card core.ApprovalCard, d core.DroppedRow) string {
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
	return "Dropped by " + u.cardCallee(card) + when + ": " + d.Item.Title + " · " + kept
}

func (u *UI) withdrawnWords(card core.ApprovalCard) string {
	if card.Note == "" {
		return "Withdrawn by " + u.cardCallee(card) + " · nothing ran"
	}
	return "Withdrawn by " + u.cardCallee(card) + ": " + card.Note + " · nothing ran"
}

func (u *UI) rejectedWords(card core.ApprovalCard) string {
	told := " · nothing ran"
	if card.Delivered {
		told = " · " + u.cardCallee(card) + " was told"
	}
	return "Discarded" + told + " · Undo for " + forWords(core.RejectUndoFor)
}

func (u *UI) undoWake(card core.ApprovalCard, now time.Time) {
	if end := card.Decided.Add(core.RejectUndoFor); now.Before(end) {
		u.wakeAt(end)
	}
}

type momentsOf struct {
	compare   widget.Clickable
	comparing bool
	restore   map[core.ID]*widget.Clickable
	undo      widget.Clickable
}

func (m *momentsOf) restoreOf(id core.ID) *widget.Clickable {
	if m.restore == nil {
		m.restore = map[core.ID]*widget.Clickable{}
	}
	c, ok := m.restore[id]
	if !ok {
		c = &widget.Clickable{}
		m.restore[id] = c
	}
	return c
}

func (u *UI) momentClicks(gtx layout.Context, card core.ApprovalCard, m *momentsOf) {
	if m.compare.Clicked(gtx) {
		m.comparing = !m.comparing
	}
	if m.undo.Clicked(gtx) {
		if card.RejectUndoable(gtx.Now) {
			u.sink.Push(core.UndoReject{CardID: card.ID, At: gtx.Now})
		} else if card.ProposalUndoable(gtx.Now) {
			u.sink.Push(core.UndoProposal{CardID: card.ID, At: gtx.Now})
		}
	}
	for id, c := range m.restore {
		if c.Clicked(gtx) && card.Open() && !card.Revising() {
			u.sink.Push(core.RestoreRow{CardID: card.ID, ItemID: id})
		}
	}
	if !hasWas(card) {
		m.comparing = false
	}
}

func (u *UI) momentLine(gtx layout.Context, id, text string, ink colour, link *widget.Clickable, linkID, linkText string) layout.Dimensions {
	words := func(gtx layout.Context) layout.Dimensions {
		l := u.label(theme.FontUI, theme.TextSizeSmall, ink, text)
		l.MaxLines = 2
		return u.area(id, l.Layout)(gtx)
	}
	if link == nil {
		return words(gtx)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Flexed(1, words),
		hspace(theme.PadSmall),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.linkSized(gtx, link, linkID, linkText, theme.TextSizeSmall)
		}),
	)
}

func (u *UI) cardMoments(card core.ApprovalCard, m *momentsOf, id string, left unit.Dp) []layout.FlexChild {
	if !card.Open() {
		return nil
	}
	var lines []layout.FlexChild
	line := func(w layout.Widget) {
		lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: left, Right: 12, Bottom: 6}.Layout(gtx, w)
		}))
	}
	if card.Revising() {
		line(func(gtx layout.Context) layout.Dimensions {
			u.wakeAt(revisingWake(card, gtx.Now))
			return u.momentLine(gtx, id+":staged", stagedSoFar(card, gtx.Now), theme.TextDim, nil, "", "")
		})
	} else {
		lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.arriving(gtx, lateKey{kind: lateWrote, id: card.ID}, func(gtx layout.Context) layout.Dimensions {
				if !wroteShows(card) {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: left, Right: 12, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.momentLine(gtx, id+":wrote", u.wroteWords(card, "card"), theme.TextDim, nil, "", "")
				})
			})
		}))
	}
	if afterShows(card) {
		line(func(gtx layout.Context) layout.Dimensions {
			var link *widget.Clickable
			label := "Compare"
			if hasWas(card) {
				link = &m.compare
				if m.comparing {
					label = "Hide the Comparison"
				}
			}
			return u.momentLine(gtx, id+":changed", afterWords(card), theme.TextDim, link, id+":compare", label)
		})
	}
	if card.CallerSaid != "" && !card.Revising() {
		line(func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, u.callerSaidWords(card))
			l.MaxLines = 3
			return u.area(id+":caller-said", l.Layout)(gtx)
		})
	}
	if m.comparing && afterShows(card) {
		line(func(gtx layout.Context) layout.Dimensions { return u.cardCompare(gtx, card, id) })
	}
	return lines
}

func (u *UI) droppedLines(card core.ApprovalCard, m *momentsOf, id string, left unit.Dp) []layout.Widget {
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
					link = m.restoreOf(d.Item.ID)
				}
				return u.momentLine(gtx, id+":dropped:"+string(d.Item.ID), u.droppedWords(card, d), theme.TextDim, link, id+":restore:"+string(d.Item.ID), "Restore")
			})
		})
	}
	return out
}

func (u *UI) cardCompare(gtx layout.Context, card core.ApprovalCard, id string) layout.Dimensions {
	var rows []layout.FlexChild
	for _, it := range card.Items {
		if len(it.Was) == 0 {
			continue
		}
		now := proposedNow(it)
		for _, f := range rowFields(it) {
			was, ok := it.Was[f.key]
			if !ok || was == now[f.key] {
				continue
			}
			if was == "" {
				was = "(empty)"
			}
			head := it.Title + " · " + strings.ToLower(f.label)
			cid := id + ":compare:" + string(it.ID) + ":" + f.key
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, head).Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, was)
							l.MaxLines = 6
							return u.area(cid, l.Layout)(gtx)
						}),
					)
				})
			}))
		}
	}
	if len(rows) == 0 {
		return u.area(id+":compare-titles", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Only the titles changed.").Layout)(gtx)
	}
	return u.boxPadded(gtx, theme.BorderLight, theme.Bg, theme.PadSmall, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

func (u *UI) undoLink(gtx layout.Context, card core.ApprovalCard, m *momentsOf, id string) layout.Dimensions {
	rejected := card.RejectUndoable(gtx.Now)
	applied := card.ProposalUndoable(gtx.Now)
	switch {
	case rejected:
		u.undoWake(card, gtx.Now)
	case applied && u.proposalDone(card):
		u.proposalUndoWake(card, gtx.Now)
	default:
		return layout.Dimensions{}
	}
	return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.link(gtx, &m.undo, id+":undo", "Undo")
	})
}
