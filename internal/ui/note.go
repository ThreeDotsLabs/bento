package ui

import (
	"fmt"
	"slices"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type noteMoving struct{ wt, thread core.ID }

func (u *UI) threadTarget(wt core.Worktree, t core.Thread) reviewTarget {
	if card, ok := u.state.ShipShown(wt.ID); ok && card.Open() {
		if ag := u.callerOf(card); ag != "" {
			return reviewTarget{agent: ag}
		}
	}
	return u.targetFor(wt, t.Path)
}

func (u *UI) noteFor(wt core.Worktree, c *composerState) (reviewTarget, bool) {
	t := reviewTarget{agent: c.agent}
	if t.agent == "" && strings.HasPrefix(c.seg, "ship:") {
		if card, ok := u.state.ShipShown(wt.ID); ok {
			t.agent = u.callerOf(card)
		}
	}
	if t.agent == "" {
		t = u.targetFor(wt, c.path)
	}
	if t.agent == "" {
		return t, false
	}
	_, ok := u.state.WaitingCard(t.agent, wt.ID)
	return t, ok
}

func (u *UI) agentName(id core.ID) string {
	if ag, ok := u.state.Agent(id); ok && ag.Name != "" {
		return ag.Name
	}
	return "the agent"
}

func (u *UI) noteTitle(wt core.Worktree, c *composerState, toCard bool) string {
	on := noteOnWords(c.ctx, c.path, c.start, c.end)
	if toCard {
		t, _ := u.noteFor(wt, c)
		return "Note for " + u.agentName(t.agent) + " · " + on
	}
	if c.ctx.Kind == core.ContextCard {
		return "Note on " + core.CardPlaceWords(c.ctx)
	}
	return "Comment on " + on
}

func quotesText(ctx core.ThreadContext, quote []string) bool {
	return len(quote) > 0 && (ctx.Kind != core.ContextCard || ctx.Field != "")
}

func suggestionFrom(quote []string) string {
	return strings.ReplaceAll(strings.Join(quote, "\n"), "\t", "    ")
}

func noteOnWords(ctx core.ThreadContext, path string, start, end int) string {
	switch {
	case ctx.Kind == core.ContextCard:
		return core.CardPlaceWords(ctx)
	case end > start:
		return fmt.Sprintf("lines %d–%d", start, end)
	}
	return fmt.Sprintf("line %d", start)
}

func (u *UI) noteOnStep(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem) {
	c, ok := u.placeComposer(composerState{ctx: core.ThreadContext{Kind: core.ContextCard, Ref: it.RefOf()}, quote: []string{it.Title}, card: card.ID, agent: u.callerOf(card),
		cardOnly: !u.notesToBatch(card)})
	if !ok {
		return
	}
	if c.cardOnly && it.Suggestion != "" {
		setEditorText(&c.editor, it.Suggestion)
		c.editing = true
	}
	gtx.Execute(key.FocusCmd{Tag: &c.editor})
}

func (u *UI) noteOnHoveredStep(wt core.Worktree, card core.ApprovalCard, view string) {
	if !card.Open() || core.IsShipCaller(card.Caller) {
		return
	}
	ref := u.shipOf(card.ID).hoverStep
	if ref == "" && u.sendBackShows(card) {
		u.openSendBack(card)
		return
	}
	for _, it := range card.Items {
		if view != core.ShipViewChanges && (!it.Kind.Ships() || core.ShipStepView(it.Kind) != view) {
			continue
		}
		if ref == "" || it.RefOf() == ref {
			u.placeComposer(composerState{ctx: core.ThreadContext{Kind: core.ContextCard, Ref: it.RefOf()}, quote: []string{it.Title}, card: card.ID, agent: u.callerOf(card)})
			return
		}
	}
}

func (u *UI) noteOnCard(gtx layout.Context, card core.ApprovalCard) {
	c, ok := u.placeComposer(composerState{ctx: core.ThreadContext{Kind: core.ContextCard}, quote: []string{u.cardTitle(card)}, card: card.ID, agent: u.callerOf(card),
		cardOnly: !u.notesToBatch(card)})
	if !ok {
		return
	}
	if c.cardOnly && card.Suggestion != "" {
		setEditorText(&c.editor, card.Suggestion)
		c.editing = true
	}
	gtx.Execute(key.FocusCmd{Tag: &c.editor})
}

func (u *UI) sendCardNote(c *composerState, now bool) {
	card, ok := u.state.Card(c.card)
	body := strings.TrimSpace(c.editor.Text())
	if c.suggesting {
		if w := strings.TrimSpace(c.suggestion.Text()); w != "" {
			body = strings.TrimSpace(body + "\n\nSuggested wording:\n" + w)
		}
	}
	if !ok || !card.Open() || body == "" {
		return
	}
	if card.MCP {
		threads, _ := u.cardBatch(card)
		u.sink.Push(core.ReviseCard{CardID: card.ID, Note: body, Threads: threads, At: u.now})
		u.closeComposer()
		return
	}
	item, had := core.ID(""), card.Suggestion
	if c.ctx.Ref != "" {
		for _, it := range card.Items {
			if it.RefOf() == c.ctx.Ref {
				item, had = it.ID, it.Suggestion
			}
		}
	}
	text := body
	if had != "" && !c.editing {
		text = had + "\n\n" + body
	}
	u.sink.Push(core.SuggestChange{CardID: card.ID, ItemID: item, Text: text})
	if now {
		u.sink.Push(core.ReviseCard{CardID: card.ID, At: u.now})
	}
	u.closeComposer()
}

func (u *UI) composerChord(gtx layout.Context, wt core.Worktree, send bool) bool {
	c := &u.review.composer
	if !c.open || !gtx.Source.Focused(&c.editor) && !gtx.Source.Focused(&c.suggestion) {
		return false
	}
	if c.cardOnly {
		u.sendCardNote(c, send)
		return true
	}
	if send && c.sendBack {
		u.sendBackNow(wt)
		return true
	}
	if send {
		target, _ := u.noteFor(wt, c)
		u.sendComposer(wt, target, u.sendMode())
	} else {
		u.sendComposer(wt, reviewTarget{}, core.AddToBatch)
	}
	return true
}

func (u *UI) reviseIsNote(card core.ApprovalCard) bool {
	return card.Caller != core.CallerStart && !core.IsShipCaller(card.Caller)
}

func (u *UI) notesToBatch(card core.ApprovalCard) bool {
	return card.WorktreeID != "" && !card.MCP && u.callerOf(card) != ""
}

func (u *UI) cardHasNotes(card core.ApprovalCard) bool {
	if !u.notesToBatch(card) {
		return card.Suggestion != ""
	}
	return len(u.cardNotes(card.WorktreeID, "")) > 0
}

func (u *UI) cardNoteBox(gtx layout.Context, card core.ApprovalCard) layout.Dimensions {
	var rows []layout.FlexChild
	wt, inWorktree := u.worktreeByID(card.WorktreeID)
	if u.notesToBatch(card) && inWorktree {
		for _, t := range u.cardNotes(wt.ID, "") {
			t := t
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.layoutThreadIn(gtx, wt, t, int(u.frameN), false)
			}))
		}
	} else {
		wt = core.Worktree{}
		if card.Suggestion != "" && !u.noteHere(card, "card") {
			w := u.cardWidgets(card.ID)
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.keptNote(gtx, "card:"+string(card.Caller)+":card-note", "Your note on the card", card.Suggestion, &w.noteEdit, &w.noteDelete,
					func(gtx layout.Context) { u.noteOnCard(gtx, card) },
					func() { u.sink.Push(core.SuggestChange{CardID: card.ID}) })
			}))
		}
	}
	if u.noteHere(card, "card") {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.layoutComposer(gtx, wt)
		}))
	}
	if len(rows) == 0 {
		return layout.Dimensions{}
	}
	return layout.Inset{Left: 12, Right: 12, Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

func (u *UI) keptNote(gtx layout.Context, id, head, text string, edit, del *widget.Clickable, onEdit func(layout.Context), onDelete func()) layout.Dimensions {
	if edit.Clicked(gtx) {
		onEdit(gtx)
	}
	if del.Clicked(gtx) {
		onDelete()
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, head+": "+text)
			l.MaxLines = 3
			return u.area(id, l.Layout)(gtx)
		}),
		hspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.link(gtx, edit, id+":edit", "Edit") }),
		hspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.link(gtx, del, id+":delete", "Delete") }),
	)
}

func (u *UI) rowNoteBox(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem) layout.Dimensions {
	wt, ok := u.worktreeByID(card.WorktreeID)
	if !u.notesToBatch(card) || !ok {
		if !u.noteHere(card, it.RefOf()) {
			return layout.Dimensions{}
		}
		return u.layoutComposer(gtx, core.Worktree{})
	}
	var rows []layout.FlexChild
	for _, t := range u.cardNotes(wt.ID, it.RefOf()) {
		t := t
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.layoutThreadIn(gtx, wt, t, int(u.frameN), false)
		}))
	}
	if u.noteHere(card, it.RefOf()) {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.layoutComposer(gtx, wt)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (u *UI) callerOf(card core.ApprovalCard) core.ID {
	if ag, ok := u.state.AgentForPane(card.Caller); ok {
		return ag.ID
	}
	return ""
}

func (u *UI) noteHere(card core.ApprovalCard, ref string) bool {
	c := &u.review.composer
	if !c.open || c.ctx.Kind != core.ContextCard || c.card != card.ID {
		return false
	}
	if ref == "card" {
		return c.ctx.Ref == ""
	}
	return c.ctx.Ref == ref
}

func (u *UI) keepNote(wt core.Worktree, c *composerState) {
	if c.pane != "" || c.cardOnly || wt.ID == "" {
		return
	}
	suggestion := ""
	if c.suggesting {
		suggestion = c.suggestion.Text()
	}
	text := c.editor.Text()
	key := text + "\x00" + suggestion
	if key == c.kept {
		return
	}
	first := c.kept == ""
	c.kept = key
	if first && strings.TrimSpace(text) == "" && strings.TrimSpace(suggestion) == "" {
		return
	}
	u.sink.Push(core.SetNoteDraft{WorktreeID: wt.ID, Draft: &core.NoteDraft{
		Context: c.ctx, Path: c.path, HunkID: c.hunkID, Start: c.start, End: c.end, Side: c.side,
		Quote: c.quote, Before: c.before, After: c.after, Place: c.seg, Text: text, Suggestion: suggestion,
	}})
}

func (u *UI) forgetNote(wt core.ID) {
	if w, ok := u.worktreeByID(wt); ok && w.Review.Note != nil {
		u.sink.Push(core.SetNoteDraft{WorktreeID: wt})
	}
}

func (u *UI) restoreNote(wt core.Worktree, view string, card core.ApprovalCard) bool {
	key := string(wt.ID) + "\x00" + view
	if u.review.restored[key] {
		return false
	}
	if u.review.restored == nil {
		u.review.restored = map[string]bool{}
	}
	u.review.restored[key] = true
	d := wt.Review.Note
	if d == nil || u.review.composer.open {
		return false
	}
	switch {
	case view == "ship" && (d.Context.Kind == core.ContextCard || strings.HasPrefix(d.Place, "ship:")):
	case view == "diff" && d.Place == "" && d.Context.Kind != core.ContextCard && d.Context.Kind != core.ContextFile:
	default:
		return false
	}
	next := composerState{ctx: d.Context, path: d.Path, hunkID: d.HunkID, start: d.Start, end: d.End, side: d.Side, quote: d.Quote, anchor: -1, seg: d.Place}
	if view == "ship" && card.ID != "" {
		next.agent = u.callerOf(card)
		if d.Context.Kind == core.ContextCard {
			next.card = card.ID
		}
	}
	c, ok := u.placeComposer(next)
	if !ok {
		return false
	}
	c.before, c.after = d.Before, d.After
	setEditorText(&c.editor, d.Text)
	if d.Suggestion != "" {
		c.suggesting = true
		setEditorText(&c.suggestion, d.Suggestion)
	}
	c.kept = d.Text + "\x00" + d.Suggestion
	if view == "diff" && d.Path != u.diff.path {
		switch d.Context.Kind {
		case core.ContextPR:
			u.sink.Push(core.SelectPRFile{WorktreeID: wt.ID, Path: d.Path, Open: true})
		case core.ContextBranch:
			u.sink.Push(core.SelectBranchFile{WorktreeID: wt.ID, Path: d.Path, Open: true})
		default:
			u.sink.Push(core.SelectChange{WorktreeID: wt.ID, Path: d.Path, Open: true})
		}
	}
	return true
}

func (u *UI) repointNote(next composerState) {
	m := u.review.moving
	u.review.moving = noteMoving{}
	u.sink.Push(core.RepointThread{WorktreeID: m.wt, ThreadID: m.thread, Context: next.ctx, Path: next.path, HunkID: next.hunkID,
		Start: next.start, End: next.end, Side: next.side, Quote: next.quote, Before: next.before, After: next.after})
}

func (u *UI) movingLine(gtx layout.Context, wt core.Worktree, cancel *widget.Clickable) layout.Dimensions {
	m := u.review.moving
	if m.thread == "" || m.wt != wt.ID {
		return layout.Dimensions{}
	}
	if cancel.Clicked(gtx) {
		u.review.moving = noteMoving{}
		return layout.Dimensions{}
	}
	return hbar(gtx, 30, theme.Selected, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, "Moving a note: point at its place, a line's +, selected lines or a step's Suggest a Change…")
					l.MaxLines = 1
					return u.area("note:moving", l.Layout)(gtx)
				}),
				hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.link(gtx, cancel, "note:moving-cancel", "Cancel")
				}),
			)
		})
	})
}

func (u *UI) cardNotes(wt core.ID, ref string) []core.Thread {
	var out []core.Thread
	for _, t := range u.batch(wt) {
		if t.OnCard() && t.Context.Ref == ref {
			out = append(out, t)
		}
	}
	return out
}

func (u *UI) stepNotes(gtx layout.Context, c *shipCtx, it core.ApprovalItem, r *approvalRow, id string) layout.Dimensions {
	if !c.card.Open() {
		return layout.Dimensions{}
	}
	var rows []layout.FlexChild
	if it.Suggestion != "" {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Your suggestion: "+it.Suggestion)
						l.MaxLines = 3
						return u.area(id+":suggested", l.Layout)(gtx)
					}),
					hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.linkSized(gtx, &r.drop, id+":drop", "Delete", theme.TextSizeNote)
					}),
				)
			})
		}))
	}
	for _, t := range u.cardNotes(c.wt.ID, it.RefOf()) {
		t := t
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.layoutThreadIn(gtx, c.wt, t, int(u.frameN), false)
		}))
	}
	if cs := &u.review.composer; u.noteHere(c.card, it.RefOf()) && !(cs.ctx.Field != "" && shipDrawsFieldNote(it, cs.ctx.Field)) {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.layoutComposer(gtx, c.wt)
		}))
	}
	if len(rows) == 0 {
		return layout.Dimensions{}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (u *UI) shipFieldNote(gtx layout.Context, c *shipCtx, ref, field string) layout.Dimensions {
	if !u.shipFieldNoteOpen(c, ref, field) {
		return layout.Dimensions{}
	}
	return u.layoutComposer(gtx, c.wt)
}

func (u *UI) shipFieldNoteOpen(c *shipCtx, ref, field string) bool {
	return c != nil && c.card.Open() && u.noteHere(c.card, ref) && u.review.composer.ctx.Field == field
}

func shipDrawsFieldNote(it core.ApprovalItem, field string) bool {
	switch it.Kind {
	case core.KindOpenPR:
		return field == "body"
	case core.KindShipReply:
		_, ok := it.Params[field]
		return ok && strings.HasPrefix(field, "reply.") && strings.HasSuffix(field, ".body")
	}
	return false
}

func batchOnWords(batch []core.Thread) string {
	files := map[string]bool{}
	var steps []string
	for _, t := range batch {
		if t.OnCard() {
			w := core.CardPlaceWords(core.ThreadContext{Ref: t.Context.Ref})
			if !slices.Contains(steps, w) {
				steps = append(steps, w)
			}
			continue
		}
		files[t.Path] = true
	}
	var parts []string
	if len(files) > 0 {
		parts = append(parts, plural(len(files), "file", "files"))
	}
	parts = append(parts, steps...)
	if len(parts) == 0 {
		return ""
	}
	if len(parts) == 1 {
		return "on " + parts[0]
	}
	return "on " + strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
}

type shipNotesWidgets struct {
	prev, next, discard, cancelMove widget.Clickable
	cursor                          core.ID
}

func (u *UI) shipNotesBar(gtx layout.Context, c *shipCtx) layout.Dimensions {
	b := &c.st.notes
	moving := u.movingLine(gtx, c.wt, &b.cancelMove)
	if !c.card.Open() || c.batch == 0 {
		return moving
	}
	batch := u.batch(c.wt.ID)
	if b.prev.Clicked(gtx) {
		u.shipStepNote(c, batch, -1)
	}
	if b.next.Clicked(gtx) {
		u.shipStepNote(c, batch, 1)
	}
	if b.discard.Clicked(gtx) {
		u.discardBatch(c.wt)
	}
	detail := batchOnWords(batch)
	if n := c.card.Suggestions(); n > 0 {
		if detail != "" {
			detail += " · "
		}
		detail += plural(n, "suggestion on a step", "suggestions on steps")
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return hbar(gtx, 34, theme.Selected, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 28, Right: 28}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return smallIconColour(gtx, u.icons.comment, theme.IconInline, theme.Batch)
						}),
						hspace(theme.Pad),
						layout.Rigid(u.area("ship:notes", u.label(theme.FontUIBold, theme.TextSize, theme.Text, fmt.Sprintf("Notes for %s · %d", c.callee, c.batch)).Layout)),
						hspace(theme.Pad),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, detail)
							l.MaxLines = 1
							return u.area("ship:notes:on", l.Layout)(gtx)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if len(batch) == 0 {
								return layout.Dimensions{}
							}
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.iconButton(gtx, &b.prev, "ship:notes-prev", u.icons.up, false, 22)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.iconButton(gtx, &b.next, "ship:notes-next", u.icons.down, false, 22)
								}),
								hspace(theme.Pad),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.link(gtx, &b.discard, "ship:notes-discard", "Discard")
								}),
							)
						}),
					)
				})
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return moving }),
		layout.Rigid(hline(theme.Border)),
	)
}

func (u *UI) shipStepNote(c *shipCtx, batch []core.Thread, step int) {
	if len(batch) == 0 {
		return
	}
	b := &c.st.notes
	cur := slices.IndexFunc(batch, func(t core.Thread) bool { return t.ID == b.cursor })
	next := cur + step
	if cur < 0 {
		next = 0
		if step < 0 {
			next = len(batch) - 1
		}
	}
	next = (next%len(batch) + len(batch)) % len(batch)
	b.cursor = batch[next].ID
	u.shipRevealNote(c, batch[next])
}

func (u *UI) shipRevealNote(c *shipCtx, t core.Thread) {
	tab, ok := u.state.ActiveTab()
	if !ok || tab.ID != c.tab || len(tab.Panes) == 0 {
		return
	}
	pane := tab.Active().ID
	if t.OnCard() {
		view := core.ShipViewChanges
		for _, it := range c.card.Items {
			if it.RefOf() == t.Context.Ref {
				view = core.ShipStepView(it.Kind)
			}
		}
		u.setShipView(c.st, pane, view)
		return
	}
	u.setShipView(c.st, pane, core.ShipViewChanges)
	sc := u.shipChangesOf(homeShip)
	seg := ""
	for _, f := range sc.ship.order {
		if f.file.Path != t.Path {
			continue
		}
		branch := f.src == srcScope
		if seg == "" || branch == (t.Context.Kind == core.ContextBranch) {
			seg = f.seg
		}
		if branch == (t.Context.Kind == core.ContextBranch) {
			break
		}
	}
	if seg != "" {
		sc.showLater(seg, t.ID)
		sc.pendingHand = true
	}
}
