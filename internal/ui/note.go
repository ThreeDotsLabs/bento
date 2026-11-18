package ui

import (
	"fmt"
	"slices"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) ThreadTarget(wt core.Worktree, t core.Thread) uiview.ReviewTarget {
	if card, ok := u.state.ShipShown(wt.ID); ok && card.Open() {
		if ag := u.CallerOf(card); ag != "" {
			return uiview.ReviewTarget{Agent: ag}
		}
	}
	return u.TargetFor(wt, t.Path)
}

func (u *UI) NoteFor(wt core.Worktree, c *codeview.ComposerState) (uiview.ReviewTarget, bool) {
	t := uiview.ReviewTarget{Agent: c.Agent}
	if t.Agent == "" && strings.HasPrefix(c.Seg, "ship:") {
		if card, ok := u.state.ShipShown(wt.ID); ok {
			t.Agent = u.CallerOf(card)
		}
	}
	if t.Agent == "" {
		t = u.TargetFor(wt, c.Path)
	}
	if t.Agent == "" {
		return t, false
	}
	_, ok := u.state.WaitingCard(t.Agent, wt.ID)
	return t, ok
}

func (u *UI) AgentName(id core.ID) string {
	if ag, ok := u.state.Agent(id); ok && ag.Name != "" {
		return ag.Name
	}
	return "the agent"
}

func (u *UI) NoteTitle(wt core.Worktree, c *codeview.ComposerState, toCard bool) string {
	on := codeview.NoteOnWords(c.Ctx, c.Path, c.Start, c.End)
	if toCard {
		t, _ := u.NoteFor(wt, c)
		return "Note for " + u.AgentName(t.Agent) + " · " + on
	}
	if c.Ctx.Kind == core.ContextCard {
		return "Note on " + core.CardPlaceWords(c.Ctx)
	}
	return "Comment on " + on
}

func (u *UI) NoteOnStep(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem) {
	c, ok := u.PlaceComposer(codeview.ComposerState{Ctx: core.ThreadContext{Kind: core.ContextCard, Ref: it.RefOf()}, Quote: []string{it.Title}, Card: card.ID, Agent: u.CallerOf(card),
		CardOnly: !u.NotesToBatch(card)})
	if !ok {
		return
	}
	if c.CardOnly && it.Suggestion != "" {
		kit.SetEditorText(&c.Editor, it.Suggestion)
		c.Editing = true
	}
	gtx.Execute(key.FocusCmd{Tag: &c.Editor})
}

func (u *UI) NoteOnHoveredStep(wt core.Worktree, card core.ApprovalCard, view string) {
	if !card.Open() || core.IsShipCaller(card.Caller) {
		return
	}
	ref := u.ShipOf(card.ID).HoverStep
	if ref == "" && u.SendBackShows(card) {
		u.OpenSendBack(card)
		return
	}
	for _, it := range card.Items {
		if view != core.ShipViewChanges && (!it.Kind.Ships() || core.ShipStepView(it.Kind) != view) {
			continue
		}
		if ref == "" || it.RefOf() == ref {
			u.PlaceComposer(codeview.ComposerState{Ctx: core.ThreadContext{Kind: core.ContextCard, Ref: it.RefOf()}, Quote: []string{it.Title}, Card: card.ID, Agent: u.CallerOf(card)})
			return
		}
	}
}

func (u *UI) NoteOnCard(gtx layout.Context, card core.ApprovalCard) {
	if c, ok := u.cardNoteComposer(card); ok {
		gtx.Execute(key.FocusCmd{Tag: &c.Editor})
	}
}

func (u *UI) cardNoteComposer(card core.ApprovalCard) (*codeview.ComposerState, bool) {
	c, ok := u.PlaceComposer(codeview.ComposerState{Ctx: core.ThreadContext{Kind: core.ContextCard}, Quote: []string{u.CardTitle(card)}, Card: card.ID, Agent: u.CallerOf(card),
		CardOnly: !u.NotesToBatch(card)})
	if !ok {
		return nil, false
	}
	if c.CardOnly && card.Suggestion != "" {
		kit.SetEditorText(&c.Editor, card.Suggestion)
		c.Editing = true
	}
	return c, true
}

func (u *UI) SendCardNote(c *codeview.ComposerState, now bool) {
	card, ok := u.state.Card(c.Card)
	body := strings.TrimSpace(c.Editor.Text())
	if c.Suggesting {
		if w := strings.TrimSpace(c.Suggestion.Text()); w != "" {
			body = strings.TrimSpace(body + "\n\nSuggested wording:\n" + w)
		}
	}
	if !ok || !card.Open() || body == "" {
		return
	}
	if card.MCP {
		threads, _ := u.CardBatch(card)
		u.sink.Push(core.ReviseCard{CardID: card.ID, Note: body, Threads: threads, At: u.now})
		u.CloseComposer()
		return
	}
	item, had := core.ID(""), card.Suggestion
	if c.Ctx.Ref != "" {
		for _, it := range card.Items {
			if it.RefOf() == c.Ctx.Ref {
				item, had = it.ID, it.Suggestion
			}
		}
	}
	text := body
	if had != "" && !c.Editing {
		text = had + "\n\n" + body
	}
	u.sink.Push(core.SuggestChange{CardID: card.ID, ItemID: item, Text: text})
	if now {
		u.sink.Push(core.ReviseCard{CardID: card.ID, At: u.now})
	}
	u.CloseComposer()
}

func (u *UI) ComposerChord(gtx layout.Context, wt core.Worktree, send bool) bool {
	c := &u.review.Composer
	if !c.Open || !gtx.Source.Focused(&c.Editor) && !gtx.Source.Focused(&c.Suggestion) {
		return false
	}
	if c.CardOnly {
		u.SendCardNote(c, send)
		return true
	}
	if send && c.SendBack {
		u.SendBackNow(wt)
		return true
	}
	if send {
		target, _ := u.NoteFor(wt, c)
		u.SendComposer(wt, target, u.SendMode())
	} else {
		u.SendComposer(wt, uiview.ReviewTarget{}, core.AddToBatch)
	}
	return true
}

func (u *UI) ReviseIsNote(card core.ApprovalCard) bool {
	return card.Caller != core.CallerStart && !core.IsShipCaller(card.Caller) && !card.Ask
}

func (u *UI) NotesToBatch(card core.ApprovalCard) bool {
	return card.WorktreeID != "" && !card.MCP && u.CallerOf(card) != ""
}

func (u *UI) CardHasNotes(card core.ApprovalCard) bool {
	if !u.NotesToBatch(card) {
		return card.Suggestion != ""
	}
	return len(u.CardNotes(card.WorktreeID, "")) > 0
}

func (u *UI) CardNoteBox(gtx layout.Context, card core.ApprovalCard) layout.Dimensions {
	var rows []layout.FlexChild
	wt, inWorktree := u.WorktreeByID(card.WorktreeID)
	if u.NotesToBatch(card) && inWorktree {
		for _, t := range u.CardNotes(wt.ID, "") {
			t := t
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.LayoutThreadIn(gtx, wt, t, int(u.frameN), false)
			}))
		}
	} else {
		wt = core.Worktree{}
		if card.Suggestion != "" && !u.NoteHere(card, "card") {
			w := u.CardWidgets(card.ID)
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.keptNote(gtx, "card:"+string(card.Caller)+":card-note", "Your note on the card", card.Suggestion, &w.NoteEdit, &w.NoteDelete,
					func(gtx layout.Context) { u.NoteOnCard(gtx, card) },
					func() { u.sink.Push(core.SuggestChange{CardID: card.ID}) })
			}))
		}
	}
	if u.NoteHere(card, "card") {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.LayoutComposer(gtx, wt)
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
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, head+": "+text)
			l.MaxLines = 3
			return u.Area(id, l.Layout)(gtx)
		}),
		kit.Hspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.Link(gtx, edit, id+":edit", "Edit") }),
		kit.Hspace(8),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.Link(gtx, del, id+":delete", "Delete") }),
	)
}

func (u *UI) RowNoteBox(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem) layout.Dimensions {
	wt, ok := u.WorktreeByID(card.WorktreeID)
	if !u.NotesToBatch(card) || !ok {
		if !u.NoteHere(card, it.RefOf()) {
			return layout.Dimensions{}
		}
		return u.LayoutComposer(gtx, core.Worktree{})
	}
	var rows []layout.FlexChild
	for _, t := range u.CardNotes(wt.ID, it.RefOf()) {
		t := t
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.LayoutThreadIn(gtx, wt, t, int(u.frameN), false)
		}))
	}
	if u.NoteHere(card, it.RefOf()) {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.LayoutComposer(gtx, wt)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (u *UI) CallerOf(card core.ApprovalCard) core.ID {
	if ag, ok := u.state.AgentForPane(card.Caller); ok {
		return ag.ID
	}
	return ""
}

func (u *UI) NoteHere(card core.ApprovalCard, ref string) bool {
	c := &u.review.Composer
	if !c.Open || c.Ctx.Kind != core.ContextCard || c.Card != card.ID {
		return false
	}
	if ref == "card" {
		return c.Ctx.Ref == ""
	}
	return c.Ctx.Ref == ref
}

func (u *UI) KeepNote(wt core.Worktree, c *codeview.ComposerState) {
	if c.Pane != "" || c.CardOnly || wt.ID == "" {
		return
	}
	suggestion := ""
	if c.Suggesting {
		suggestion = c.Suggestion.Text()
	}
	text := c.Editor.Text()
	key := text + "\x00" + suggestion
	if key == c.Kept {
		return
	}
	first := c.Kept == ""
	c.Kept = key
	if first && strings.TrimSpace(text) == "" && strings.TrimSpace(suggestion) == "" {
		return
	}
	u.sink.Push(core.SetNoteDraft{WorktreeID: wt.ID, Draft: &core.NoteDraft{
		Context: c.Ctx, Path: c.Path, HunkID: c.HunkID, Start: c.Start, End: c.End, Side: c.Side,
		Quote: c.Quote, Before: c.Before, After: c.After, Place: c.Seg, Text: text, Suggestion: suggestion,
	}})
}

func (u *UI) ForgetNote(wt core.ID) {
	if w, ok := u.WorktreeByID(wt); ok && w.Review.Note != nil {
		u.sink.Push(core.SetNoteDraft{WorktreeID: wt})
	}
}

func (u *UI) RestoreNote(wt core.Worktree, view string, card core.ApprovalCard) bool {
	key := string(wt.ID) + "\x00" + view
	if u.review.Restored[key] {
		return false
	}
	if u.review.Restored == nil {
		u.review.Restored = map[string]bool{}
	}
	u.review.Restored[key] = true
	d := wt.Review.Note
	if d == nil || u.review.Composer.Open {
		return false
	}
	switch {
	case view == "ship" && (d.Context.Kind == core.ContextCard || strings.HasPrefix(d.Place, "ship:")):
	case view == "diff" && d.Place == "" && d.Context.Kind != core.ContextCard && d.Context.Kind != core.ContextFile:
	default:
		return false
	}
	next := codeview.ComposerState{Ctx: d.Context, Path: d.Path, HunkID: d.HunkID, Start: d.Start, End: d.End, Side: d.Side, Quote: d.Quote, Anchor: -1, Seg: d.Place}
	if view == "ship" && card.ID != "" {
		next.Agent = u.CallerOf(card)
		if d.Context.Kind == core.ContextCard {
			next.Card = card.ID
		}
	}
	c, ok := u.PlaceComposer(next)
	if !ok {
		return false
	}
	c.Before, c.After = d.Before, d.After
	kit.SetEditorText(&c.Editor, d.Text)
	if d.Suggestion != "" {
		c.Suggesting = true
		kit.SetEditorText(&c.Suggestion, d.Suggestion)
	}
	c.Kept = d.Text + "\x00" + d.Suggestion
	if view == "diff" && d.Path != u.diff.Path {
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

func (u *UI) RepointNote(next codeview.ComposerState) {
	m := u.review.Moving
	u.review.Moving = codeview.NoteMoving{}
	u.sink.Push(core.RepointThread{WorktreeID: m.Wt, ThreadID: m.Thread, Context: next.Ctx, Path: next.Path, HunkID: next.HunkID,
		Start: next.Start, End: next.End, Side: next.Side, Quote: next.Quote, Before: next.Before, After: next.After})
}

func (u *UI) movingLine(gtx layout.Context, wt core.Worktree, cancel *widget.Clickable) layout.Dimensions {
	m := u.review.Moving
	if m.Thread == "" || m.Wt != wt.ID {
		return layout.Dimensions{}
	}
	if cancel.Clicked(gtx) {
		u.review.Moving = codeview.NoteMoving{}
		return layout.Dimensions{}
	}
	return kit.Hbar(gtx, 30, theme.Selected, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, "Moving a note: point at its place, a line's +, selected lines or a step's Suggest a Change…")
					l.MaxLines = 1
					return u.Area("note:moving", l.Layout)(gtx)
				}),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Link(gtx, cancel, "note:moving-cancel", "Cancel")
				}),
			)
		})
	})
}

func (u *UI) CardNotes(wt core.ID, ref string) []core.Thread {
	var out []core.Thread
	for _, t := range u.batch(wt) {
		if t.OnCard() && t.Context.Ref == ref {
			out = append(out, t)
		}
	}
	return out
}

func (u *UI) StepNotes(gtx layout.Context, c *shipview.ShipCtx, it core.ApprovalItem, r *uiview.ApprovalRow, id string) layout.Dimensions {
	if !c.Card.Open() {
		return layout.Dimensions{}
	}
	var rows []layout.FlexChild
	if it.Suggestion != "" {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Your suggestion: "+it.Suggestion)
						l.MaxLines = 3
						return u.Area(id+":suggested", l.Layout)(gtx)
					}),
					kit.Hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.LinkSized(gtx, &r.Drop, id+":drop", "Delete", theme.TextSizeNote)
					}),
				)
			})
		}))
	}
	for _, t := range u.CardNotes(c.Wt.ID, it.RefOf()) {
		t := t
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.LayoutThreadIn(gtx, c.Wt, t, int(u.frameN), false)
		}))
	}
	if cs := &u.review.Composer; u.NoteHere(c.Card, it.RefOf()) && !(cs.Ctx.Field != "" && shipDrawsFieldNote(it, cs.Ctx.Field)) {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.LayoutComposer(gtx, c.Wt)
		}))
	}
	if len(rows) == 0 {
		return layout.Dimensions{}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (u *UI) ShipFieldNote(gtx layout.Context, c *shipview.ShipCtx, ref, field string) layout.Dimensions {
	if !u.ShipFieldNoteOpen(c, ref, field) {
		return layout.Dimensions{}
	}
	return u.LayoutComposer(gtx, c.Wt)
}

func (u *UI) ShipFieldNoteOpen(c *shipview.ShipCtx, ref, field string) bool {
	return c != nil && c.Card.Open() && u.NoteHere(c.Card, ref) && u.review.Composer.Ctx.Field == field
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
		parts = append(parts, kit.Plural(len(files), "file", "files"))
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

func (u *UI) ShipNotesBar(gtx layout.Context, c *shipview.ShipCtx) layout.Dimensions {
	b := &c.St.Notes
	moving := u.movingLine(gtx, c.Wt, &b.CancelMove)
	if !c.Card.Open() || c.Batch == 0 {
		return moving
	}
	batch := u.batch(c.Wt.ID)
	if b.Prev.Clicked(gtx) {
		u.shipStepNote(c, batch, -1)
	}
	if b.Next.Clicked(gtx) {
		u.shipStepNote(c, batch, 1)
	}
	if b.Discard.Clicked(gtx) {
		u.discardBatch(c.Wt)
	}
	detail := batchOnWords(batch)
	if n := c.Card.Suggestions(); n > 0 {
		if detail != "" {
			detail += " · "
		}
		detail += kit.Plural(n, "suggestion on a step", "suggestions on steps")
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return kit.Hbar(gtx, 34, theme.Selected, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 28, Right: 28}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return kit.SmallIconColour(gtx, u.icons.Comment, theme.IconInline, theme.Batch)
						}),
						kit.Hspace(theme.Pad),
						layout.Rigid(u.Area("ship:notes", u.Label(theme.FontUIBold, theme.TextSize, theme.Text, fmt.Sprintf("Notes for %s · %d", c.Callee, c.Batch)).Layout)),
						kit.Hspace(theme.Pad),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, detail)
							l.MaxLines = 1
							return u.Area("ship:notes:on", l.Layout)(gtx)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if len(batch) == 0 {
								return layout.Dimensions{}
							}
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.IconButton(gtx, &b.Prev, "ship:notes-prev", u.icons.Up, false, 22)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.IconButton(gtx, &b.Next, "ship:notes-next", u.icons.Down, false, 22)
								}),
								kit.Hspace(theme.Pad),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.Link(gtx, &b.Discard, "ship:notes-discard", "Discard")
								}),
							)
						}),
					)
				})
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return moving }),
		layout.Rigid(kit.Hline(theme.Border)),
	)
}

func (u *UI) shipStepNote(c *shipview.ShipCtx, batch []core.Thread, step int) {
	if len(batch) == 0 {
		return
	}
	b := &c.St.Notes
	cur := slices.IndexFunc(batch, func(t core.Thread) bool { return t.ID == b.Cursor })
	next := cur + step
	if cur < 0 {
		next = 0
		if step < 0 {
			next = len(batch) - 1
		}
	}
	next = (next%len(batch) + len(batch)) % len(batch)
	b.Cursor = batch[next].ID
	u.shipRevealNote(c, batch[next])
}

func (u *UI) shipRevealNote(c *shipview.ShipCtx, t core.Thread) {
	tab, ok := u.state.ActiveTab()
	if !ok || tab.ID != c.Tab || len(tab.Panes) == 0 {
		return
	}
	pane := tab.Active().ID
	if t.OnCard() {
		view := core.ShipViewChanges
		for _, it := range c.Card.Items {
			if it.RefOf() == t.Context.Ref {
				view = core.ShipStepView(it.Kind)
			}
		}
		u.SetShipView(c.St, pane, view)
		return
	}
	u.SetShipView(c.St, pane, core.ShipViewChanges)
	sc := u.ShipChangesOf(uiview.HomeShip)
	seg := ""
	for _, f := range sc.Ship.Order {
		if f.File.Path != t.Path {
			continue
		}
		branch := f.Src == shipview.SrcScope
		if seg == "" || branch == (t.Context.Kind == core.ContextBranch) {
			seg = f.Seg
		}
		if branch == (t.Context.Kind == core.ContextBranch) {
			break
		}
	}
	if seg != "" {
		sc.ShowLater(seg, t.ID)
		sc.PendingHand = true
	}
}
