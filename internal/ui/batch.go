package ui

import (
	"fmt"
	"image"
	"image/color"
	"path"
	"slices"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const hereSentFor = 10 * time.Second

func batchSignature(batch []core.Thread) string {
	var b strings.Builder
	for _, t := range batch {
		b.WriteString(string(t.ID))
		b.WriteByte(',')
	}
	return b.String()
}

func batchSummary(batch []core.Thread, ownPR int, w forge.Words) (files int, split string) {
	type key struct {
		pr   int
		path string
	}
	seen := map[key]bool{}
	var order []int
	counts := map[int]int{}
	for _, t := range batch {
		pr := otherPR(t, ownPR)
		k := key{pr, t.Path}
		if !seen[k] {
			seen[k] = true
			files++
		}
		if counts[pr] == 0 {
			order = append(order, pr)
		}
		counts[pr]++
	}
	if len(order) < 2 {
		return files, ""
	}
	var parts []string
	for _, pr := range order {
		place := "the worktree's files"
		if pr != 0 {
			place = w.Short + " " + w.Ref(pr)
		}
		parts = append(parts, fmt.Sprintf("%d on %s", counts[pr], place))
	}
	return files, strings.Join(parts, ", ")
}

func otherPR(t core.Thread, ownPR int) int {
	if t.Context.Kind != core.ContextPR || t.Shared(ownPR) {
		return 0
	}
	return t.Context.PR
}

func (u *UI) batch(wt core.ID) []core.Thread {
	if u.state.BatchCount(wt) == 0 {
		return nil
	}
	return u.state.BatchFor(wt, u.OwnPR(wt))
}

func (u *UI) ThreadCounts(wt core.ID, ctx core.ThreadContext, p string) (batch, other int) {
	for _, t := range u.ThreadsFor(wt, ctx, p) {
		if t.InBatch() {
			batch++
		} else {
			other++
		}
	}
	return batch, other
}

func (u *UI) CommentCount(gtx layout.Context, id string, n int, c kit.Colour) layout.Dimensions {
	if n == 0 {
		return layout.Dimensions{}
	}
	sentence := kit.Plural(n, "comment", "comments") + " on it"
	if c == theme.Batch {
		sentence = kit.Plural(n, "unsent note", "unsent notes") + " in the batch"
	}
	return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.IconCount(gtx, id, u.icons.Comment, n, c, sentence)
	})
}

func (u *UI) IconCount(gtx layout.Context, id string, ic *widget.Icon, n int, c kit.Colour, sentence string) layout.Dimensions {
	return u.TextTip(gtx, id, sentence, u.Area(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, ic, 12, c)
			}),
			kit.Hspace(2),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, c, uiview.Itoa(n)).Layout),
		)
	}))
}

func (u *UI) FileComments(gtx layout.Context, wt core.ID, ctx core.ThreadContext, p string) layout.Dimensions {
	batch, other := u.ThreadCounts(wt, ctx, p)
	if !u.RoomForBars() {
		other = 0
	}
	return u.commentCounts(gtx, "", p, batch, other)
}

func (u *UI) TreeFileComments(gtx layout.Context, wt core.ID, p string) layout.Dimensions {
	batch, other := u.ThreadCounts(wt, core.ThreadContext{Kind: core.ContextFile}, p)
	return u.commentCounts(gtx, "tree-", p, batch, other)
}

func (u *UI) commentCounts(gtx layout.Context, prefix, p string, batch, other int) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.CommentCount(gtx, prefix+"file-batch:"+p, batch, theme.Batch)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.CommentCount(gtx, prefix+"file-comments:"+p, other, theme.TextDim)
		}),
	)
}

func (u *UI) BatchButton(gtx layout.Context, wt core.Worktree) layout.Dimensions {
	b := &u.review.Batch
	if u.state.BatchCount(wt.ID) > 0 {
		return layout.Dimensions{}
	}
	if b.Button.Clicked(gtx) {
		u.popup = popupState{PopupList: uiview.PopupList{Kind: uiview.PopupBatchHelp}}
	}
	return u.ButtonWith(gtx, &b.Button, "diff:batch", kit.ButtonPlain, kit.ButtonSmall, func(ink color.NRGBA) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.SmallIconColour(gtx, u.icons.Comment, theme.IconInline, ink)
				}),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, ink, "Batch").Layout),
			)
		}
	})
}

func pxDp(gtx layout.Context, px int) unit.Dp {
	return unit.Dp(float32(px) / gtx.Metric.PxPerDp)
}

func (u *UI) layoutBatchHelp(gtx layout.Context) {
	p := &u.popup
	u.popupEscape(gtx)
	if p.Kind != uiview.PopupBatchHelp {
		return
	}
	top := pxDp(gtx, u.lastPress.Y+gtx.Dp(14))
	right := pxDp(gtx, max(u.WinSize.X-u.lastPress.X-gtx.Dp(60), 0))
	u.OverlayAt(gtx, layout.NE, layout.Inset{Top: top, Right: right}, 400, "popup:batch-help", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.Tag)
		step := func(n int, text string) layout.FlexChild {
			return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Dp(theme.IconInline + theme.Pad)
							return u.Label(theme.FontUI, theme.TextSize, theme.TextDim, fmt.Sprintf("%d.", n)).Layout(gtx)
						}),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							l := u.Label(theme.FontUI, theme.TextSize, theme.Text, text)
							l.MaxLines, l.LineHeightScale = 0, theme.Leading
							return l.Layout(gtx)
						}),
					)
				})
			})
		}
		return layout.UniformInset(kit.ListSide).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return kit.SmallIconColour(gtx, u.icons.Comment, theme.IconInline, theme.TextDim)
						}),
						kit.Hspace(theme.Pad),
						layout.Rigid(u.Label(theme.FontUIBold, theme.TextSize, theme.Text, "Batch comments for an agent").Layout),
					)
				}),
				kit.Vspace(theme.PadSmall),
				step(1, "Hover a line number and click +, or select lines and press "+u.Hint(keymap.CommentOnLines)+"."),
				step(2, keymap.Spell("Add to Batch (⌘↩). Repeat in any file of this worktree: uncommitted changes, the branch, a pull request.")),
				step(3, "Send Batch to Agent… sends them as one message with your optional instruction to any agent."),
				kit.Vspace(theme.Pad),
				layout.Rigid(kit.Hline(theme.BorderLight)),
				kit.Vspace(theme.PadSmall),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "No batched comments in this worktree.").Layout),
			)
		})
	})
}

func (u *UI) popupEscape(gtx layout.Context) {
	p := &u.popup
	if !p.Focused {
		p.Focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.Tag})
	}
	for {
		ev, ok := gtx.Event(key.FocusFilter{Target: &p.Tag}, key.Filter{Focus: &p.Tag, Name: key.NameEscape})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press && e.Name == key.NameEscape {
			u.Escape()
			return
		}
	}
}

func (u *UI) LayoutBatchBar(gtx layout.Context, wt core.Worktree) layout.Dimensions {
	batch := u.batch(wt.ID)
	if len(batch) == 0 {
		return layout.Dimensions{}
	}
	b := &u.review.Batch
	if b.Send.Clicked(gtx) {
		u.OpenBatchSheet(wt, u.TargetFor(wt, ""))
	}
	if b.Discard.Clicked(gtx) {
		u.discardBatch(wt)
	}
	if b.Prev.Clicked(gtx) {
		u.stepBatch(wt, -1)
	}
	if b.Next.Clicked(gtx) {
		u.stepBatch(wt, 1)
	}
	if b.BalloonOK.Clicked(gtx) {
		u.sink.Push(core.DismissHint{Hint: core.HintBatchBalloon})
	}
	files, split := batchSummary(batch, u.OwnPR(wt.ID), u.WordsOf(wt.ID))
	detail := "in " + kit.Plural(files, "file", "files")
	if split != "" {
		detail += " · " + split
	}
	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return kit.Hbar(gtx, 34, theme.Selected, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return kit.SmallIconColour(gtx, u.icons.Comment, theme.IconInline, theme.Batch)
						}),
						kit.Hspace(theme.Pad),
						layout.Rigid(u.Area("batch-bar", u.Label(theme.FontUIBold, theme.TextSize, theme.Text, "Batch · "+kit.Plural(len(batch), "comment", "comments")).Layout)),
						kit.Hspace(theme.Pad),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, detail)
							l.MaxLines = 1
							return l.Layout(gtx)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.IconButton(gtx, &b.Prev, "batch-prev", u.icons.Up, false, 22)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.IconButton(gtx, &b.Next, "batch-next", u.icons.Down, false, 22)
						}),
						kit.Hspace(theme.Pad),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Link(gtx, &b.Discard, "batch-discard", "Discard")
						}),
						kit.Hspace(theme.Pad),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Button(gtx, &b.Send, "btn:batch-send", "Send Batch to Agent…", true)
						}),
						kit.Hspace(theme.PadSmall),
						layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, u.Hint(keymap.SendBatch)).Layout),
					)
				})
			})
		}),
		layout.Rigid(kit.Hline(theme.Border)),
	)
	if !u.state.Settings.BatchBalloonDone && u.Modal() == "" && !u.AnyMenuOpen() {
		u.batchBalloon(gtx, dims.Size.Y)
	}
	return dims
}

func (u *UI) batchBalloon(gtx layout.Context, y int) {
	b := &u.review.Batch
	macro := op.Record(gtx.Ops)
	off := op.Offset(image.Pt(gtx.Dp(theme.Pad), y+gtx.Dp(6))).Push(gtx.Ops)
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(min(gtx.Dp(480), gtx.Constraints.Max.X-2*gtx.Dp(theme.Pad)), gtx.Dp(200))}
	u.Area("batch-balloon", func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				sz := gtx.Constraints.Min
				rad := min(gtx.Dp(theme.RadiusWindow), min(sz.X, sz.Y)/2)
				kit.FillRoundRect(gtx, sz, theme.Popup, rad)
				u.Strokes.Rrect(gtx, image.Rectangle{Max: sz}, rad, 1, kit.SurfaceEdge())
				return layout.Dimensions{Size: sz}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(theme.Pad+2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return kit.SmallIconColour(gtx, u.icons.CheckOK, theme.IconInline, theme.StatusColor(core.Done))
						}),
						kit.Hspace(theme.Pad),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							l := u.Label(theme.FontUI, theme.TextSize, theme.Text, "Added to the batch. Keep commenting anywhere in this worktree; Send Batch to Agent… sends them together.")
							l.MaxLines = 0
							return l.Layout(gtx)
						}),
						kit.Hspace(theme.Pad),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Link(gtx, &b.BalloonOK, "batch-balloon-got-it", "Got it")
						}),
					)
				})
			},
		)
	})(g)
	off.Pop()
	kit.Defer(gtx, macro.Stop())
}

func (u *UI) discardBatch(wt core.Worktree) {
	if u.state.BatchCount(wt.ID) == 0 {
		return
	}
	u.sink.Push(core.DiscardBatch{WorktreeID: wt.ID})
}

func (u *UI) stepBatch(wt core.Worktree, step int) {
	batch := u.batch(wt.ID)
	if len(batch) == 0 {
		return
	}
	b := &u.review.Batch
	cur := -1
	for i, t := range batch {
		if t.ID == b.Cursor {
			cur = i
		}
	}
	next := cur + step
	if cur < 0 {
		next = 0
		if step < 0 {
			next = len(batch) - 1
		}
	}
	next = (next%len(batch) + len(batch)) % len(batch)
	b.Cursor = batch[next].ID
	u.revealThread(wt, batch[next])
}

func (u *UI) revealThread(wt core.Worktree, t core.Thread) {
	u.focusArea = uiview.AreaPane
	if t.Shared(u.OwnPR(wt.ID)) {
		if cmd, ok := u.diffOnScreenWith(wt, t.Path); ok {
			u.sink.Push(cmd)
			u.diff.ScrollTo = t.ID
			return
		}
		if t.Side != core.SideOld {
			u.sink.Push(core.OpenFile{WorktreeID: wt.ID, Path: t.Path, Line: t.Start})
			return
		}
	}
	u.sink.Push(core.RevealThread{WorktreeID: wt.ID, ThreadID: t.ID})
	u.diff.ScrollTo = t.ID
}

func (u *UI) diffOnScreenWith(wt core.Worktree, p string) (core.Command, bool) {
	if tab, ok := u.state.ActiveTab(); !ok || tab.Kind() != core.PaneDiff {
		return nil, false
	}
	has := func(ch gitdiff.Changes, ok bool) bool {
		return ok && slices.ContainsFunc(ch.Files, func(f gitdiff.File) bool { return f.Path == p })
	}
	switch {
	case u.BranchDiffActive(wt):
		if has(u.branches.BranchChanges(wt.ID, u.BranchList(wt))) {
			return core.SelectBranchFile{WorktreeID: wt.ID, Path: p, Open: true}, true
		}
	case u.PrDiffActive(wt):
		if wt.PR.Number == u.OwnPR(wt.ID) && has(u.pulls.PRChanges(wt.ID, wt.PR.Number)) {
			return core.SelectPRFile{WorktreeID: wt.ID, Path: p, Open: true}, true
		}
	case u.changes != nil:
		if has(u.changes.Changes(wt.ID)) {
			return core.SelectChange{WorktreeID: wt.ID, Path: p, Open: true}, true
		}
	}
	return nil, false
}

type sendSheet struct {
	worktree    core.ID
	target      uiview.ReviewTarget
	now         bool
	unticked    map[core.ID]bool
	editing     core.ID
	editor      widget.Editor
	instruction string
	done        bool

	to, whenDone, whenNow, send, cancel widget.Clickable
	toMenu                              menus.Menu
	list                                widget.List
	rows                                map[core.ID]*sheetRow
}

type sheetRow struct {
	tick, edit, remove, save, cancel widget.Clickable
}

func (sh *sendSheet) row(id core.ID) *sheetRow {
	if sh.rows == nil {
		sh.rows = map[core.ID]*sheetRow{}
	}
	r, ok := sh.rows[id]
	if !ok {
		r = &sheetRow{}
		sh.rows[id] = r
	}
	return r
}

func (u *UI) OpenBatchSheet(wt core.Worktree, target uiview.ReviewTarget) {
	if u.state.BatchCount(wt.ID) == 0 {
		return
	}
	sh := &sendSheet{worktree: wt.ID, target: target, now: u.review.Now, unticked: map[core.ID]bool{}, instruction: wt.Review.BatchInstruction}
	sh.list.Axis = layout.Vertical
	u.popup = popupState{PopupList: uiview.PopupList{Kind: uiview.PopupBatch}, sheet: sh}
	u.popup.Query.SetText(wt.Review.BatchInstruction)
}

func (sh *sendSheet) selectedThreads(batch []core.Thread) []core.ID {
	var ids []core.ID
	for _, t := range batch {
		if !sh.unticked[t.ID] {
			ids = append(ids, t.ID)
		}
	}
	return ids
}

func (u *UI) keepInstruction(sh *sendSheet) {
	if text := u.popup.Query.Text(); text != sh.instruction {
		u.sink.Push(core.SetBatchInstruction{WorktreeID: sh.worktree, Text: text})
	}
}

func (u *UI) sendSheetNow(sh *sendSheet, batch []core.Thread) {
	ids := sh.selectedThreads(batch)
	if len(ids) == 0 {
		return
	}
	cmd := core.SendBatch{WorktreeID: sh.worktree, ThreadIDs: ids, Instruction: u.popup.Query.Text(), Now: sh.now, OwnPR: u.OwnPR(sh.worktree)}
	if sh.target.NewAgent {
		cmd.NewAgent = true
	} else {
		cmd.AgentID = sh.target.Agent
	}
	u.review.Now = sh.now
	u.sink.Push(cmd)
	u.PickTarget(sh.worktree, sh.target)
	sh.done = true
	u.ClosePopup()
}

func (u *UI) layoutBatchPopup(gtx layout.Context) {
	p := &u.popup
	sh := p.sheet
	wt, ok := u.WorktreeByID(sh.worktree)
	batch := u.batch(sh.worktree)
	if !ok || len(batch) == 0 {
		u.ClosePopup()
		return
	}
	if !p.Focused {
		p.Focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.Query})
	}
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &p.Query, Name: key.NameEscape}, key.Filter{Focus: &p.Query, Name: key.NameReturn, Required: keymap.Shortcut()})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			if e.Name == key.NameEscape {
				u.Escape()
				return
			}
			u.sendSheetNow(sh, batch)
			return
		}
	}
	if !sh.target.NewAgent {
		if ag, ok := u.state.Agent(sh.target.Agent); !ok || ag.WorktreeID != sh.worktree {
			sh.target = u.TargetFor(wt, "")
		}
	}
	sh.toMenu.Area.Activation = pointer.ButtonPrimary
	switch {
	case sh.cancel.Clicked(gtx):
		u.ClosePopup()
		return
	case sh.send.Clicked(gtx):
		u.sendSheetNow(sh, batch)
		return
	}
	if sh.whenDone.Clicked(gtx) {
		sh.now = false
	}
	if sh.whenNow.Clicked(gtx) {
		sh.now = true
	}
	saved, _ := uiview.SubmitChord(gtx, &sh.editor)
	for _, t := range batch {
		r := sh.row(t.ID)
		if r.tick.Clicked(gtx) {
			sh.unticked[t.ID] = !sh.unticked[t.ID]
		}
		if r.edit.Clicked(gtx) {
			sh.editing = t.ID
			kit.SetEditorText(&sh.editor, codeview.LastOwnComment(t))
			gtx.Execute(key.FocusCmd{Tag: &sh.editor})
		}
		if r.cancel.Clicked(gtx) {
			sh.editing = ""
		}
		if (r.save.Clicked(gtx) || saved && sh.editing == t.ID) && strings.TrimSpace(sh.editor.Text()) != "" {
			u.sink.Push(core.EditThread{WorktreeID: sh.worktree, ThreadID: t.ID, Body: sh.editor.Text()})
			sh.editing = ""
		}
		if r.remove.Clicked(gtx) {
			u.sink.Push(core.DeleteThread{WorktreeID: sh.worktree, ThreadID: t.ID})
		}
	}
	selected := sh.selectedThreads(batch)
	target := sh.target
	var ag core.Agent
	hasAgent := false
	if !target.NewAgent {
		ag, hasAgent = u.state.Agent(target.Agent)
	}
	send, keptLine := "Send "+kit.Plural(len(selected), "Comment", "Comments"), ""
	if hasAgent {
		if label, line, kept := u.keptThere(ag); kept {
			send, keptLine = label, line
		}
	}
	showWhen := hasAgent && keptLine == "" && (ag.Status == core.Working || ag.Held())
	pick := func(id core.ID, newAgent bool) { sh.target = uiview.ReviewTarget{Agent: id, NewAgent: newAgent} }
	maxList := gtx.Constraints.Max.Y * 2 / 5
	u.Overlay(gtx, layout.N, 80, 640, "popup:batch", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.Tag)
		formRow := func(label string, content layout.Widget) layout.FlexChild {
			return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 16, Right: 16, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Dp(84)
							return layout.Inset{Top: 5}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, label).Layout)
						}),
						kit.Hspace(12),
						layout.Flexed(1, content),
					)
				})
			})
		}
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.Hbar(gtx, 40, theme.Popup, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 16, Right: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, "Send Batch to Agent").Layout),
						)
					})
				})
			}),
			layout.Rigid(kit.Hline(theme.BorderLight)),
			kit.Vspace(6),
			formRow("To", func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return sh.toMenu.Layout(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
							return sh.to.Layout(gtx, kit.Labelled("sheet:to", func(gtx layout.Context) layout.Dimensions {
								return u.InputBox(gtx, theme.BorderLight, func(gtx layout.Context) layout.Dimensions {
									return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											if target.NewAgent {
												return kit.SmallIconColour(gtx, u.icons.Add, theme.IconInline, theme.Accent)
											}
											return u.DotSized(gtx, u.state.AgentStatus(&ag), false, theme.DotSmall)
										}),
										kit.Hspace(theme.Pad),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											if target.NewAgent {
												return u.Label(theme.FontUI, theme.TextSize, theme.Text, u.SendToNewAgentLabel(wt)).Layout(gtx)
											}
											return u.Label(theme.FontUI, theme.TextSize, theme.Text, uiview.Truncate(u.AgentLabel(ag), 40)).Layout(gtx)
										}),
										kit.Hspace(theme.Pad),
										layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
											if target.NewAgent {
												return layout.Dimensions{}
											}
											c := theme.TextDim
											if ag.Status == core.Working || ag.Held() {
												c = theme.StatusColor(core.Working)
											}
											l := u.Label(theme.FontUI, theme.TextSizeSmall, c, u.ActivityText(ag, gtx.Now))
											l.MaxLines = 1
											return l.Layout(gtx)
										}),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return uiview.SmallIcon(gtx, u.icons.Dropdown, theme.IconInline)
										}),
									)
								})
							}))
						}, append([]menus.MenuItem{{Id: "sheet-to-head", Label: "Agents in " + wt.DisplayName(), Disabled: true}}, u.AgentItems(gtx, wt, target, pick)...))
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !target.NewAgent && keptLine == "" {
							return layout.Dimensions{}
						}
						return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							if keptLine != "" {
								l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, keptLine)
								l.MaxLines = 0
								return u.Area("sheet:kept-note", l.Layout)(gtx)
							}
							product := u.activeAgentKind(gtx.Now).Display()
							l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Opens a "+product+" tab in this worktree. The message is typed when "+product+" has started.")
							l.MaxLines = 0
							return u.Area("sheet:new-agent-note", l.Layout)(gtx)
						})
					}),
				)
			}),
		}
		if showWhen {
			children = append(children, formRow("When", func(gtx layout.Context) layout.Dimensions {
				u.Choices(gtx, []*widget.Clickable{&sh.whenDone, &sh.whenNow}, kit.ChosenOf(!sh.now, sh.now), kit.ArrowChooses)
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.RadioButton(gtx, &sh.whenDone, "sheet:when-done", "When its turn ends", "", !sh.now)
					}),
					kit.Hspace(18),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.RadioButton(gtx, &sh.whenNow, "sheet:when-now", "Now", "the agent queues it", sh.now)
					}),
				)
			}))
		}
		children = append(children,
			formRow("Instruction", func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.Y = gtx.Dp(52)
						gtx.Constraints.Max.Y = gtx.Dp(120)
						return u.Box(gtx, theme.BorderLight, theme.Bg, func(gtx layout.Context) layout.Dimensions {
							es := u.Editor(&p.Query, "How to approach these…")
							es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSize, theme.Text, theme.TextFaint, theme.TextSelection
							return u.Area("field:batch-instruction", es.Layout)(gtx)
						})
					}),
					kit.Vspace(theme.PadSmall),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Optional. Goes first in the message.").Layout),
				)
			}),
			kit.Vspace(6),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.Y = max(maxList, gtx.Dp(120))
				return u.sheetComments(gtx, wt, sh, batch)
			}),
			layout.Rigid(kit.Hline(theme.BorderLight)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.Hbar(gtx, 48, theme.Popup, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 16, Right: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						summary := fmt.Sprintf("%d of %d comments, in one message.", len(selected), len(batch))
						if n := len(batch) - len(selected); n > 0 {
							summary += " The unticked stay in the batch."
						}
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, summary)
								l.MaxLines = 1
								return u.Area("sheet:summary", l.Layout)(gtx)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.Button(gtx, &sh.cancel, "btn:batch-cancel", "Cancel", false)
							}),
							kit.Hspace(theme.Pad),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if len(selected) == 0 {
									return u.DisabledButton(gtx, "btn:batch-send-sheet", send, "Tick a comment to send it")
								}
								return u.ButtonWith(gtx, &sh.send, "btn:batch-send-sheet", kit.ButtonPrimary, kit.ButtonRegular,
									asksheet.ChordLabel(u.MenusOf(), asksheet.Button{Label: send, Kind: kit.ButtonPrimary, Chord: keymap.Spell("⌘↩")}))
							}),
						)
					})
				})
			}),
		)
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *UI) sheetComments(gtx layout.Context, wt core.Worktree, sh *sendSheet, batch []core.Thread) layout.Dimensions {
	type item struct {
		head   string
		thread core.Thread
		number int
	}
	var items []item
	n := 0
	ownPR := u.OwnPR(wt.ID)
	group := func(t core.Thread) string {
		if pr := otherPR(t, ownPR); pr != 0 {
			w := u.WordsOf(wt.ID)
			return w.Short + " " + w.Ref(pr)
		}
		return t.Path
	}
	for i, t := range batch {
		if g := group(t); i == 0 || g != group(batch[i-1]) {
			count := 0
			for _, o := range batch[i:] {
				if group(o) != g {
					break
				}
				count++
			}
			items = append(items, item{head: g + " · " + kit.Plural(count, "comment", "comments")})
		}
		number := 0
		if !sh.unticked[t.ID] {
			n++
			number = n
		}
		items = append(items, item{thread: t, number: number})
	}
	return u.MaterialList(gtx, &sh.list, len(items), func(gtx layout.Context, i int) layout.Dimensions {
		it := items[i]
		if it.head != "" {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(kit.Hline(theme.Border)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.Hbar(gtx, 26, theme.Surface, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 16, Right: 16}.Layout(gtx, u.Area("sheet-group:"+it.head, u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.TextDim, it.head).Layout))
					})
				}),
				layout.Rigid(kit.Hline(theme.Border)),
			)
		}
		return u.sheetRow(gtx, sh, it.thread, it.number, otherPR(it.thread, ownPR) != 0)
	})
}

func (u *UI) sheetRow(gtx layout.Context, sh *sendSheet, t core.Thread, number int, withPath bool) layout.Dimensions {
	r := sh.row(t.ID)
	id := string(t.ID)
	on := !sh.unticked[t.ID]
	where := fmt.Sprintf("line %d", t.Start)
	if t.End > t.Start {
		where = fmt.Sprintf("lines %d–%d", t.Start, t.End)
	}
	if t.Side == core.SideOld {
		where = "removed " + where
	}
	path := ""
	if withPath {
		path, where = t.Path, " · "+where
	}
	place := kit.OneLine(u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, path), u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, where))
	body := codeview.LastOwnComment(t)
	if body == "" && len(t.Comments) > 0 {
		c := t.Comments[len(t.Comments)-1]
		body = c.Author + ": " + c.Body
	}
	body, _, _ = strings.Cut(body, "\n")
	textColour := theme.Text
	if !on {
		textColour = theme.TextFaint
	}
	return layout.Inset{Left: 16, Right: 16, Top: 7, Bottom: 7}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.TickBox(&r.tick, "sheet-tick:"+id, on, kit.NoWords("the prompt beside it edits on a press")).Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(22)
				if number == 0 {
					return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 1)}
				}
				return layout.Inset{Left: 6}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, fmt.Sprint(number)).Layout)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if sh.editing == t.ID {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(place),
						kit.Vspace(theme.PadSmall),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Max.Y = gtx.Dp(120)
							return u.Box(gtx, theme.Accent, theme.Bg, func(gtx layout.Context) layout.Dimensions {
								es := u.Editor(&sh.editor, "Comment")
								es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSize, theme.Text, theme.TextFaint, theme.TextSelection
								return u.Area("field:sheet-edit:"+id, es.Layout)(gtx)
							})
						}),
						kit.Vspace(theme.PadSmall),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
								layout.Flexed(1, layout.Spacer{}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.Button(gtx, &r.cancel, "btn:sheet-edit-cancel:"+id, "Cancel", false)
								}),
								kit.Hspace(theme.Pad),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.TipWith(gtx, "tip:sheet-edit-save:"+id, "Save", uiview.SubmitHint(), kit.TipAbove, func(gtx layout.Context) layout.Dimensions {
										return u.Button(gtx, &r.save, "btn:sheet-edit-save:"+id, "Save", true)
									})
								}),
							)
						}),
					)
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(place),
					kit.Vspace(2),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSize, textColour, body)
						l.MaxLines = 1
						return u.Area("sheet-comment:"+id, l.Layout)(gtx)
					}),
				)
			}),
			kit.Hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if sh.editing == t.ID || !t.InBatch() {
					return layout.Dimensions{}
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if codeview.LastOwnIndex(t) < 0 {
							return layout.Dimensions{}
						}
						return u.IconButton(gtx, &r.edit, "sheet-edit:"+id, u.icons.Edit, false, 20)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.IconButton(gtx, &r.remove, "sheet-delete:"+id, u.icons.Trash, false, 20)
					}),
				)
			}),
		)
	})
}

func (u *UI) RadioDot(gtx layout.Context, on bool) layout.Dimensions {
	return u.RadioFace(gtx, on, false)
}

func (u *UI) RingedDot(gtx layout.Context, c *widget.Clickable, on bool) layout.Dimensions {
	return u.Ringed(gtx, c, kit.RingPill, func(gtx layout.Context) layout.Dimensions { return u.RadioDot(gtx, on) })
}

func (u *UI) RadioButton(gtx layout.Context, c *widget.Clickable, id, label, note string, on bool) layout.Dimensions {
	return c.Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.RingedDot(gtx, c, on) }),
			kit.Hspace(kit.RingBesideGap),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.Text, label).Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if note == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, note).Layout)
			}),
		)
	}))
}

func (u *UI) hereOf(ag core.ID) *uiview.HereWidgets {
	b := &u.review.Batch
	w := b.Here[ag]
	if w == nil {
		if b.Here == nil {
			b.Here = map[core.ID]*uiview.HereWidgets{}
		}
		for id := range b.Here {
			if _, ok := u.state.Agent(id); !ok {
				delete(b.Here, id)
			}
		}
		w = &uiview.HereWidgets{}
		b.Here[ag] = w
	}
	return w
}

func (u *UI) SendHereShown(ag core.Agent) bool {
	if u.state.BatchCount(ag.WorktreeID) == 0 {
		return false
	}
	closed, ok := u.review.Batch.Dismissed[ag.ID]
	return !ok || closed != batchSignature(u.batch(ag.WorktreeID))
}

func (u *UI) OutboxBar(ag core.Agent, now time.Time) uiview.SlotView {
	v := u.outboxBar(ag, now)
	v.FoldsActions, v.MenuID = true, "outbox-bar:more"
	_, refused := u.State().RefusedTurn(&ag)
	kept := u.State().KeptWords(&ag) != ""
	held := u.State().TaskHeld(&ag)
	greyed := slices.ContainsFunc(v.Actions, func(a uiview.StripAction) bool { return a.Off != "" })
	if (ag.Ready || ag.InTurn()) && !ag.Exited && ag.Status != core.Interrupted && !refused && !kept && !held && !greyed {
		v.Fixed = v.Text
	} else {
		v.Wraps = true
	}
	return v
}

func (u *UI) outboxBar(ag core.Agent, now time.Time) uiview.SlotView {
	said := u.OutboxSays(ag, now)
	bar := uiview.SlotView{
		Strip: "outbox:" + string(ag.ID), Accent: theme.StatusColor(core.Working), Icon: u.icons.History,
		TextID: "outbox-bar", Text: said.Text, Note: said.Note, Ink: theme.Text,
	}
	amber := uiview.SbAmber()
	_, _, p, ok := u.State().Pane(ag.PaneID)
	_, away := u.State().PaneNotReached(p)
	v, refused := u.State().RefusedTurn(&ag)
	stopped := u.AgentExited(ag) || ag.Exited || u.startStopped(ag)
	if len(ag.Outbox) > 0 {
		bar.Actions = append(bar.Actions, uiview.StripAction{Id: "outbox-bar-show", Label: "Show", Do: u.OpenOutboxPopup})
	}
	switch {
	case ok && away:
		bar.Accent = theme.TextDim
	case refused:
		bar.Accent = theme.StatusColor(core.Blocked)
		u.refusedActions(&bar, ag, v, stopped)
	case stopped:
		bar.Accent = amber
		u.stoppedActions(&bar, ag, p, said)
	case !uiview.TakesPrompts(u.Pulls(), ag.PaneID):
		bar.Accent = amber
		if texts := outboxTexts(ag); len(texts) > 0 {
			bar.Actions = append(bar.Actions, uiview.StripAction{Id: "outbox-bar-copy", Label: "Copy", Do: func() {
				u.sink.Push(core.CopyText{Text: strings.Join(texts, "\n\n")})
			}})
		}
		bar.Actions = append(bar.Actions, u.sendNowButton(ag))
	default:
		if silent := ag.SilentFrom().Add(core.SilentAfter); !ag.Ready && !ag.StartedAt.IsZero() && now.Before(silent) {
			u.WakeAt(silent)
		}
		if u.State().SilentStart(&ag, now) {
			bar.Actions[0].Id, bar.Actions[0].Label = "outbox-bar-why", "Why ›"
			if !u.State().TaskHeld(&ag) {
				bar.Actions = append(bar.Actions, u.restartButton(ag))
			}
		}
		sendNow := u.sendNowButton(ag)
		if said.Kept > 0 {
			bar.Accent, sendNow.Primary = theme.StatusColor(core.Blocked), true
		}
		bar.Actions = append(bar.Actions, sendNow)
	}
	bar.IconInk = bar.Accent
	return bar
}

func (u *UI) restartButton(ag core.Agent) uiview.StripAction {
	return uiview.StripAction{Id: "outbox-bar-restart", Label: "Restart " + core.AgentKindOfName(ag.Name).Name(), Do: func() { u.sink.Push(core.RestartPane{PaneID: ag.PaneID}) }}
}

func (u *UI) againButton(ag core.Agent, p core.Pane) uiview.StripAction {
	return uiview.StripAction{Id: "outbox-bar-again", Label: core.AgainLabel(p), Primary: true, Off: u.state.ResumeOff(&ag), Do: func() { u.sink.Push(core.StartTaskAgain{PaneID: ag.PaneID}) }}
}

func outboxTexts(ag core.Agent) (texts []string) {
	for _, it := range ag.Outbox {
		if it.Text != "" {
			texts = append(texts, it.Text)
		}
	}
	return texts
}

func (u *UI) sendNowButton(ag core.Agent) uiview.StripAction {
	b := uiview.StripAction{Id: "outbox-bar-send-now", Label: "Send Now", Do: func() { u.sink.Push(core.SendOutboxNow{AgentID: ag.ID}) }}
	if why := u.SendNowWhy(ag, ""); why != "" {
		b.Off, b.Beside, b.Do = why, why, nil
	}
	return b
}

func (u *UI) ownSignIn(ag core.Agent, place core.SignInPlace) string {
	return core.AgentKindOfName(ag.Name).OwnSignInStep(u.State().SignInPlaceWords(place))
}

func (u *UI) refusedActions(bar *uiview.SlotView, ag core.Agent, v core.RefusedView, stopped bool) {
	switch _, _, p, _ := u.State().Pane(ag.PaneID); {
	case stopped && !u.startStopped(ag):
		again := u.againButton(ag, p)
		again.Primary = v.Removed || v.Moved
		bar.Actions = append(bar.Actions, again)
	case !stopped && len(ag.Outbox) > 0:
		sendNow := u.sendNowButton(ag)
		sendNow.Primary = v.Moved || v.Removed && !v.Restart
		bar.Actions = append(bar.Actions, sendNow)
	}
	switch {
	case v.Moved:
	case v.Removed:
		if v.Restart && !stopped {
			restart := u.restartButton(ag)
			restart.Primary = true
			bar.Actions = append(bar.Actions, restart)
		}
	case !v.Known:
		bar.Note = strings.TrimSpace(bar.Note + " " + u.ownSignIn(ag, v.Place))
	case v.SignIn:
		bar.Actions = append(bar.Actions, uiview.StripAction{Id: "outbox-bar-sign-in", Label: "Sign In…", Primary: true, Do: func() {
			u.sink.Push(settingsview.SignInCommand(v.Account, v.Place, core.SignInFromUnsaid))
		}})
	default:
		bar.Actions = append(bar.Actions, uiview.StripAction{Id: "outbox-bar-accounts", Label: "Open Accounts…", Primary: true, Do: func() { u.sink.Push(core.OpenAccountsSettings{}) }})
	}
}

func (u *UI) startStopped(ag core.Agent) bool {
	_, _, p, ok := u.State().Pane(ag.PaneID)
	return ok && uiview.NotTyped(p)
}

func (u *UI) stoppedActions(bar *uiview.SlotView, ag core.Agent, p core.Pane, said core.OutboxSaid) {
	switch {
	case u.startStopped(ag):
		return
	case said.Kept > 0 || ag.QuitFirst():
		bar.Actions = append(bar.Actions, u.againButton(ag, p))
		return
	}
	movable := 0
	for _, it := range ag.Outbox {
		if it.Movable() {
			movable++
		}
	}
	if movable == 0 {
		return
	}
	word := core.AgentKindOfName(ag.Name).Name()
	cmd := core.NewTab{WorktreeID: ag.WorktreeID, Kind: core.PaneAgent, FromOutbox: ag.ID}
	if own, _ := u.SpaceAgent(u.SpaceOfWorktree(ag.WorktreeID)); own != word {
		cmd.Agent = word
	}
	bar.Actions = append(bar.Actions, uiview.StripAction{Id: "outbox-bar-start", Label: startWithLabel(word, movable), Primary: true, Do: func() {
		u.sink.Push(cmd)
	}})
}

func startWithLabel(word string, n int) string {
	if n > 1 {
		return "Start " + word + " with Them"
	}
	return "Start " + word + " with It"
}

func (u *UI) keptThere(ag core.Agent) (label, line string, ok bool) {
	why := u.state.RefusedWhy(&ag)
	return "Put in Its Outbox", "kept until you send it · " + strings.TrimSuffix(why, "."), why != ""
}

func (u *UI) SendHereBar(gtx layout.Context, ag core.Agent) uiview.SlotView {
	w := u.hereOf(ag.ID)
	if w.Dismiss.Clicked(gtx) {
		u.closeSendHere(ag)
		u.WakeAt(gtx.Now)
	}
	now := gtx.Now
	batch := u.batch(ag.WorktreeID)
	wt, _ := u.WorktreeByID(ag.WorktreeID)
	name := uiview.Truncate(u.AgentLabel(ag), 30)
	label, detail, primary := "Send Here", "from your review of this worktree", true
	sent := fmt.Sprintf("Sent %s to %s", kit.Plural(len(batch), "comment", "comments"), name)
	keptLabel, keptLine, kept := u.keptThere(ag)
	switch {
	case kept:
		label, detail, primary = keptLabel, keptLine, false
		sent = fmt.Sprintf("Put %s in %s's outbox", kit.Plural(len(batch), "comment", "comments"), name)
	case !ag.Ready:
		label, detail, primary = "Send Here Once Started", core.AgentKindOfName(ag.Name).Display()+" is starting", false
	case ag.Held():
		label, detail, primary = "Send Here After the Prompt", name+" is waiting for your answer below", false
	case ag.Status == core.Working:
		label, detail, primary = "Send Here When Done", name+" is working", false
	case u.OutboxSays(ag, u.Now()).Waits > 0:
		label, detail, primary = "Send Here When Done", "after "+kit.Plural(u.OutboxSays(ag, u.Now()).Waits, "message that waits", "messages that wait"), false
	}
	v := uiview.SlotView{
		Strip: "here:" + string(ag.ID), Accent: theme.Batch, Icon: u.icons.Comment, IconInk: theme.Batch,
		TextID: "here-bar", Text: "Batch · " + kit.Plural(len(batch), "comment", "comments"), Ink: theme.Text, Bold: true,
		Note: detail, Shut: &w.Dismiss, ShutID: "here-dismiss",
	}
	if strings.TrimSpace(wt.Review.BatchInstruction) != "" {
		v.Tag, v.TagID = "with your instruction", "here-instruction"
	}
	v.Actions = []uiview.StripAction{
		{Id: "here-review", Label: "Send Batch to Agent…", Of: keymap.SendBatch, Do: func() { u.OpenBatchSheet(wt, uiview.ReviewTarget{Agent: ag.ID}) }},
		{Id: "btn:here-send", Label: label, Primary: primary, Do: func() {
			if len(batch) == 0 {
				return
			}
			u.sink.Push(core.SendBatch{WorktreeID: ag.WorktreeID, AgentID: ag.ID, OwnPR: u.OwnPR(ag.WorktreeID), Instruction: wt.Review.BatchInstruction})
			u.sink.Push(core.AddNotice{Notice: core.Notice{
				Title:     sent,
				Info:      true,
				Open:      core.RevealThread{WorktreeID: ag.WorktreeID, ThreadID: batch[0].ID},
				OpenLabel: "Show in Diff",
				Until:     now.Add(hereSentFor),
			}})
			u.PickTarget(ag.WorktreeID, uiview.ReviewTarget{Agent: ag.ID})
		}},
	}
	if !uiview.TakesPrompts(u.Pulls(), ag.PaneID) {
		why, send := core.TakesNoPromptWords(ag.Name), &v.Actions[1]
		v.Note, send.Label, send.Primary, send.Off, send.Beside, send.Do = "", "Send Here", false, why, why, nil
	}
	return v
}

func (u *UI) closeSendHere(ag core.Agent) {
	b := &u.review.Batch
	if b.Dismissed == nil {
		b.Dismissed = map[core.ID]string{}
	}
	b.Dismissed[ag.ID] = batchSignature(u.batch(ag.WorktreeID))
}

func (u *UI) BatchRow(gtx layout.Context, wt core.Worktree, c *widget.Clickable, id string) layout.Dimensions {
	n := u.state.BatchCount(wt.ID)
	if n == 0 {
		return layout.Dimensions{}
	}
	if c.Clicked(gtx) {
		u.OpenBatchSheet(wt, u.TargetFor(wt, ""))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(kit.Hline(theme.Border)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return kit.Hbar(gtx, 32, theme.Selected, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return kit.SmallIconColour(gtx, u.icons.Comment, theme.IconInline, theme.Batch)
						}),
						kit.Hspace(theme.Pad),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							text := "Batch · " + kit.Plural(n, "comment", "comments")
							if u.TextWidth(gtx, theme.FontUIBold, theme.TextSizeSmall, text) > gtx.Constraints.Max.X {
								text = kit.Plural(n, "comment", "comments")
							}
							l := u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.Text, text)
							l.MaxLines = 1
							dims := u.Area(id, l.Layout)(gtx)
							return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, dims.Size.Y), Baseline: dims.Baseline}
						}),
						kit.Hspace(theme.PadSmall),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.Link(gtx, c, id+"-send", "Send Batch to Agent…")
						}),
					)
				})
			})
		}),
	)
}

func (u *UI) BatchChip(gtx layout.Context, spaceName string, wt core.Worktree) layout.Dimensions {
	n := u.state.BatchCount(wt.ID)
	return u.CommentCount(gtx, fmt.Sprintf("worktree-batch:%s/%s", spaceName, wt.Branch), n, theme.Batch)
}

func (u *UI) batchTargetHere(wt core.Worktree) uiview.ReviewTarget {
	if tab, ok := u.state.ActiveTab(); ok && len(tab.Panes) > 0 {
		if ag, ok := u.state.AgentForPane(tab.Active().ID); ok && ag.WorktreeID == wt.ID {
			return uiview.ReviewTarget{Agent: ag.ID}
		}
	}
	return u.TargetFor(wt, "")
}

func (u *UI) firstBatchThread(wt core.Worktree) (core.Thread, bool) {
	batch := u.batch(wt.ID)
	if len(batch) == 0 {
		return core.Thread{}, false
	}
	return batch[0], true
}

var _ = path.Base
