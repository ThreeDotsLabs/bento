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
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type hereWidgets struct {
	dismiss widget.Clickable
}

type batchWidgets struct {
	send, discard, prev, next, balloonOK widget.Clickable
	button                               widget.Clickable
	cursor                               core.ID
	here                                 map[core.ID]*hereWidgets
	dismissed                            map[core.ID]string
	commitRow, pullsRow                  widget.Clickable
}

const hereSentFor = 10 * time.Second

func batchSignature(batch []core.Thread) string {
	var b strings.Builder
	for _, t := range batch {
		b.WriteString(string(t.ID))
		b.WriteByte(',')
	}
	return b.String()
}

func batchSummary(batch []core.Thread, ownPR int) (files int, split string) {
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
			place = fmt.Sprintf("PR #%d", pr)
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
	return u.state.BatchFor(wt, u.ownPR(wt))
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

func (u *UI) threadCounts(wt core.ID, ctx core.ThreadContext, p string) (batch, other int) {
	for _, t := range u.threadsFor(wt, ctx, p) {
		if t.InBatch() {
			batch++
		} else {
			other++
		}
	}
	return batch, other
}

func (u *UI) commentCount(gtx layout.Context, id string, n int, c colour) layout.Dimensions {
	if n == 0 {
		return layout.Dimensions{}
	}
	sentence := plural(n, "comment", "comments") + " on it"
	if c == theme.Batch {
		sentence = plural(n, "note waits", "notes wait") + " in the batch, not sent yet"
	}
	return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.iconCount(gtx, id, u.icons.comment, n, c, sentence)
	})
}

func (u *UI) iconCount(gtx layout.Context, id string, ic *widget.Icon, n int, c colour, sentence string) layout.Dimensions {
	return u.textTip(gtx, id, sentence, u.area(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return smallIconColour(gtx, ic, 12, c)
			}),
			hspace(2),
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, c, itoa(n)).Layout),
		)
	}))
}

func (u *UI) fileComments(gtx layout.Context, wt core.ID, ctx core.ThreadContext, p string) layout.Dimensions {
	batch, other := u.threadCounts(wt, ctx, p)
	if !u.roomForBars() {
		other = 0
	}
	return u.commentCounts(gtx, "", p, batch, other)
}

func (u *UI) treeFileComments(gtx layout.Context, wt core.ID, p string) layout.Dimensions {
	batch, other := u.threadCounts(wt, core.ThreadContext{Kind: core.ContextFile}, p)
	return u.commentCounts(gtx, "tree-", p, batch, other)
}

func (u *UI) commentCounts(gtx layout.Context, prefix, p string, batch, other int) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.commentCount(gtx, prefix+"file-batch:"+p, batch, theme.Batch)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.commentCount(gtx, prefix+"file-comments:"+p, other, theme.TextDim)
		}),
	)
}

func (u *UI) batchButton(gtx layout.Context, wt core.Worktree) layout.Dimensions {
	b := &u.review.batch
	if u.state.BatchCount(wt.ID) > 0 {
		return layout.Dimensions{}
	}
	if b.button.Clicked(gtx) {
		u.popup = popupState{kind: popupBatchHelp}
	}
	return u.buttonWith(gtx, &b.button, "diff:batch", buttonPlain, buttonSmall, func(ink color.NRGBA) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return smallIconColour(gtx, u.icons.comment, theme.IconInline, ink)
				}),
				hspace(theme.PadSmall),
				layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeSmall, ink, "Batch").Layout),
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
	if p.kind != popupBatchHelp {
		return
	}
	top := pxDp(gtx, u.lastPress.Y+gtx.Dp(14))
	right := pxDp(gtx, max(u.winSize.X-u.lastPress.X-gtx.Dp(60), 0))
	u.overlayAt(gtx, layout.NE, layout.Inset{Top: top, Right: right}, 400, "popup:batch-help", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.tag)
		step := func(n int, text string) layout.FlexChild {
			return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							size := gtx.Dp(18)
							fillRoundRect(gtx, image.Pt(size, size), theme.Accent, size/2)
							gtx.Constraints = layout.Exact(image.Pt(size, size))
							return layout.Center.Layout(gtx, u.label(theme.FontUIBold, theme.TextSizeSmall, theme.TextOnAccent, fmt.Sprint(n)).Layout)
						}),
						hspace(theme.Pad),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							l := u.label(theme.FontUI, theme.TextSize, theme.Text, text)
							l.MaxLines = 0
							return l.Layout(gtx)
						}),
					)
				})
			})
		}
		return layout.UniformInset(12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return smallIconColour(gtx, u.icons.comment, theme.IconInline, theme.Accent)
						}),
						hspace(theme.Pad),
						layout.Rigid(u.label(theme.FontUIBold, theme.TextSize, theme.Text, "Batch comments for an agent").Layout),
					)
				}),
				vspace(theme.PadSmall),
				step(1, "Hover a line number and click +, or select lines and press "+u.hint(keymap.CommentOnLines)+"."),
				step(2, "Add to Batch (⌘↩). Repeat in any file of this worktree: uncommitted changes, the branch, a pull request."),
				step(3, "Send Batch to Agent… sends them as one message, with your instruction on top, to an agent you pick then, or a new one."),
				vspace(theme.Pad),
				layout.Rigid(hline(theme.BorderLight)),
				vspace(theme.PadSmall),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "The batch of this worktree is empty.").Layout),
			)
		})
	})
}

func (u *UI) popupEscape(gtx layout.Context) {
	p := &u.popup
	if !p.focused {
		p.focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.tag})
	}
	for {
		ev, ok := gtx.Event(key.FocusFilter{Target: &p.tag}, key.Filter{Focus: &p.tag, Name: key.NameEscape})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press && e.Name == key.NameEscape {
			u.escape()
			return
		}
	}
}

func (u *UI) layoutBatchBar(gtx layout.Context, wt core.Worktree) layout.Dimensions {
	batch := u.batch(wt.ID)
	if len(batch) == 0 {
		return layout.Dimensions{}
	}
	b := &u.review.batch
	if b.send.Clicked(gtx) {
		u.openBatchSheet(wt, u.targetFor(wt, ""))
	}
	if b.discard.Clicked(gtx) {
		u.discardBatch(wt)
	}
	if b.prev.Clicked(gtx) {
		u.stepBatch(wt, -1)
	}
	if b.next.Clicked(gtx) {
		u.stepBatch(wt, 1)
	}
	if b.balloonOK.Clicked(gtx) {
		u.sink.Push(core.DismissHint{Hint: core.HintBatchBalloon})
	}
	files, split := batchSummary(batch, u.ownPR(wt.ID))
	detail := "in " + plural(files, "file", "files")
	if split != "" {
		detail += " · " + split
	}
	dims := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return hbar(gtx, 34, theme.Selected, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return smallIconColour(gtx, u.icons.comment, theme.IconInline, theme.Batch)
						}),
						hspace(theme.Pad),
						layout.Rigid(u.area("batch-bar", u.label(theme.FontUIBold, theme.TextSize, theme.Text, "Batch · "+plural(len(batch), "comment", "comments")).Layout)),
						hspace(theme.Pad),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, detail)
							l.MaxLines = 1
							return l.Layout(gtx)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.iconButton(gtx, &b.prev, "batch-prev", u.icons.up, false, 22)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.iconButton(gtx, &b.next, "batch-next", u.icons.down, false, 22)
						}),
						hspace(theme.Pad),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.link(gtx, &b.discard, "batch-discard", "Discard")
						}),
						hspace(theme.Pad),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.button(gtx, &b.send, "btn:batch-send", "Send Batch to Agent…", true)
						}),
						hspace(theme.PadSmall),
						layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, u.hint(keymap.SendBatch)).Layout),
					)
				})
			})
		}),
		layout.Rigid(hline(theme.Border)),
	)
	if !u.state.Settings.BatchBalloonDone && u.modal() == "" && !u.anyMenuOpen() {
		u.batchBalloon(gtx, dims.Size.Y)
	}
	return dims
}

func (u *UI) batchBalloon(gtx layout.Context, y int) {
	b := &u.review.batch
	macro := op.Record(gtx.Ops)
	off := op.Offset(image.Pt(gtx.Dp(theme.Pad), y+gtx.Dp(6))).Push(gtx.Ops)
	g := gtx
	g.Constraints = layout.Constraints{Max: image.Pt(min(gtx.Dp(480), gtx.Constraints.Max.X-2*gtx.Dp(theme.Pad)), gtx.Dp(200))}
	u.area("batch-balloon", func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				fillRoundRect(gtx, gtx.Constraints.Min, theme.SurfaceRaised, gtx.Dp(8))
				u.strokeRoundRect(gtx, gtx.Constraints.Min, theme.Accent, gtx.Dp(8))
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(theme.Pad+2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return smallIconColour(gtx, u.icons.checkOK, theme.IconInline, theme.StatusColor(core.Done))
						}),
						hspace(theme.Pad),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							l := u.label(theme.FontUI, theme.TextSize, theme.Text, "Added to the batch. Keep commenting anywhere in this worktree, then send everything together with Send Batch to Agent…")
							l.MaxLines = 0
							return l.Layout(gtx)
						}),
						hspace(theme.Pad),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.link(gtx, &b.balloonOK, "batch-balloon-got-it", "Got it")
						}),
					)
				})
			},
		)
	})(g)
	off.Pop()
	op.Defer(gtx.Ops, macro.Stop())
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
	b := &u.review.batch
	cur := -1
	for i, t := range batch {
		if t.ID == b.cursor {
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
	b.cursor = batch[next].ID
	u.revealThread(wt, batch[next])
}

func (u *UI) revealThread(wt core.Worktree, t core.Thread) {
	u.focusArea = areaPane
	if t.Shared(u.ownPR(wt.ID)) {
		if cmd, ok := u.diffOnScreenWith(wt, t.Path); ok {
			u.sink.Push(cmd)
			u.diff.scrollTo = t.ID
			return
		}
		if t.Side != core.SideOld {
			u.sink.Push(core.OpenFile{WorktreeID: wt.ID, Path: t.Path, Line: t.Start})
			return
		}
	}
	u.sink.Push(core.RevealThread{WorktreeID: wt.ID, ThreadID: t.ID})
	u.diff.scrollTo = t.ID
}

func (u *UI) diffOnScreenWith(wt core.Worktree, p string) (core.Command, bool) {
	if tab, ok := u.state.ActiveTab(); !ok || tab.Kind() != core.PaneDiff {
		return nil, false
	}
	has := func(ch gitdiff.Changes, ok bool) bool {
		return ok && slices.ContainsFunc(ch.Files, func(f gitdiff.File) bool { return f.Path == p })
	}
	switch {
	case u.branchDiffActive(wt):
		if has(u.branches.BranchChanges(wt.ID)) {
			return core.SelectBranchFile{WorktreeID: wt.ID, Path: p, Open: true}, true
		}
	case u.prDiffActive(wt):
		if wt.PR.Number == u.ownPR(wt.ID) && has(u.pulls.PRChanges(wt.ID, wt.PR.Number)) {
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
	target      reviewTarget
	now         bool
	unticked    map[core.ID]bool
	editing     core.ID
	editor      widget.Editor
	instruction string
	done        bool

	to, whenDone, whenNow, send, cancel widget.Clickable
	toMenu                              menu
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

func (u *UI) openBatchSheet(wt core.Worktree, target reviewTarget) {
	if u.state.BatchCount(wt.ID) == 0 {
		return
	}
	sh := &sendSheet{worktree: wt.ID, target: target, now: u.review.now, unticked: map[core.ID]bool{}, instruction: wt.Review.BatchInstruction}
	sh.list.Axis = layout.Vertical
	u.popup = popupState{kind: popupBatch, sheet: sh}
	u.popup.query.SetText(wt.Review.BatchInstruction)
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
	if text := u.popup.query.Text(); text != sh.instruction {
		u.sink.Push(core.SetBatchInstruction{WorktreeID: sh.worktree, Text: text})
	}
}

func (u *UI) sendSheetNow(sh *sendSheet, batch []core.Thread) {
	ids := sh.selectedThreads(batch)
	if len(ids) == 0 {
		return
	}
	cmd := core.SendBatch{WorktreeID: sh.worktree, ThreadIDs: ids, Instruction: u.popup.query.Text(), Now: sh.now, OwnPR: u.ownPR(sh.worktree)}
	if sh.target.newAgent {
		cmd.NewAgent = true
	} else {
		cmd.AgentID = sh.target.agent
	}
	u.pickTarget(sh.worktree, sh.target)
	u.review.now = sh.now
	u.sink.Push(cmd)
	sh.done = true
	u.closePopup()
}

func (u *UI) layoutBatchPopup(gtx layout.Context) {
	p := &u.popup
	sh := p.sheet
	wt, ok := u.worktreeByID(sh.worktree)
	batch := u.batch(sh.worktree)
	if !ok || len(batch) == 0 {
		u.closePopup()
		return
	}
	if !p.focused {
		p.focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.query})
	}
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &p.query, Name: key.NameEscape}, key.Filter{Focus: &p.query, Name: key.NameReturn, Required: key.ModCommand})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			if e.Name == key.NameEscape {
				u.escape()
				return
			}
			u.sendSheetNow(sh, batch)
			return
		}
	}
	if !sh.target.newAgent {
		if ag, ok := u.state.Agent(sh.target.agent); !ok || ag.WorktreeID != sh.worktree {
			sh.target = u.targetFor(wt, "")
		}
	}
	sh.toMenu.area.Activation = pointer.ButtonPrimary
	switch {
	case sh.cancel.Clicked(gtx):
		u.closePopup()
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
	saved, _ := submitChord(gtx, &sh.editor)
	for _, t := range batch {
		r := sh.row(t.ID)
		if r.tick.Clicked(gtx) {
			sh.unticked[t.ID] = !sh.unticked[t.ID]
		}
		if r.edit.Clicked(gtx) {
			sh.editing = t.ID
			setEditorText(&sh.editor, lastOwnComment(t))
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
	if !target.newAgent {
		ag, hasAgent = u.state.Agent(target.agent)
	}
	showWhen := hasAgent && (ag.Status == core.Working || ag.Held())
	pick := func(id core.ID, newAgent bool) { sh.target = reviewTarget{agent: id, newAgent: newAgent} }
	maxList := gtx.Constraints.Max.Y * 2 / 5
	u.overlay(gtx, layout.N, 80, 640, "popup:batch", func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.tag)
		formRow := func(label string, content layout.Widget) layout.FlexChild {
			return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 16, Right: 16, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Dp(84)
							return layout.Inset{Top: 5}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, label).Layout)
						}),
						hspace(12),
						layout.Flexed(1, content),
					)
				})
			})
		}
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return hbar(gtx, 40, theme.SurfaceRaised, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 16, Right: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, "Send Batch to Agent").Layout),
							layout.Flexed(1, layout.Spacer{}.Layout),
							layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Esc").Layout),
						)
					})
				})
			}),
			layout.Rigid(hline(theme.BorderLight)),
			vspace(6),
			formRow("To", func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return sh.toMenu.layout(u, gtx, func(gtx layout.Context) layout.Dimensions {
							return sh.to.Layout(gtx, labelled("sheet:to", func(gtx layout.Context) layout.Dimensions {
								return u.inputBox(gtx, theme.BorderLight, theme.Bg, func(gtx layout.Context) layout.Dimensions {
									return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											if target.newAgent {
												return smallIconColour(gtx, u.icons.add, theme.IconInline, theme.Accent)
											}
											return u.dotSized(gtx, u.state.AgentStatus(&ag), false, theme.DotSmall)
										}),
										hspace(theme.Pad),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											if target.newAgent {
												return u.label(theme.FontUI, theme.TextSize, theme.Text, u.sendToNewAgentLabel(wt)).Layout(gtx)
											}
											return u.label(theme.FontUI, theme.TextSize, theme.Text, truncate(u.agentLabel(ag), 40)).Layout(gtx)
										}),
										hspace(theme.Pad),
										layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
											if target.newAgent {
												return layout.Dimensions{}
											}
											c := theme.TextDim
											if ag.Status == core.Working || ag.Held() {
												c = theme.StatusColor(core.Working)
											}
											l := u.label(theme.FontUI, theme.TextSizeSmall, c, u.activityText(ag, gtx.Now))
											l.MaxLines = 1
											return l.Layout(gtx)
										}),
										layout.Rigid(func(gtx layout.Context) layout.Dimensions {
											return smallIcon(gtx, u.icons.dropdown, theme.IconInline)
										}),
									)
								})
							}))
						}, append([]menuItem{{id: "sheet-to-head", label: "Agents in " + wt.DisplayName(), disabled: true}}, u.agentItems(gtx, wt, target, pick)...))
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !target.newAgent {
							return layout.Dimensions{}
						}
						return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							product := u.activeAgentKind(gtx.Now).Display()
							l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Opens a "+product+" tab in this worktree. The message is typed when "+product+" has started.")
							l.MaxLines = 0
							return u.area("sheet:new-agent-note", l.Layout)(gtx)
						})
					}),
				)
			}),
		}
		if showWhen {
			children = append(children, formRow("When", func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.radioButton(gtx, &sh.whenDone, "sheet:when-done", "When its turn ends", "", !sh.now)
					}),
					hspace(18),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.radioButton(gtx, &sh.whenNow, "sheet:when-now", "Now", "the agent queues it", sh.now)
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
						return u.box(gtx, theme.BorderLight, theme.Bg, func(gtx layout.Context) layout.Dimensions {
							es := u.editor(&p.query, "How to approach these…")
							es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSize, theme.Text, theme.TextFaint, theme.TextSelection
							return u.area("field:batch-instruction", es.Layout)(gtx)
						})
					}),
					vspace(theme.PadSmall),
					layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Optional. Goes first in the message.").Layout),
				)
			}),
			vspace(6),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.Y = max(maxList, gtx.Dp(120))
				return u.sheetComments(gtx, wt, sh, batch)
			}),
			layout.Rigid(hline(theme.BorderLight)),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return hbar(gtx, 48, theme.SurfaceRaised, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 16, Right: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						summary := fmt.Sprintf("%d of %d selected · one message", len(selected), len(batch))
						if n := len(batch) - len(selected); n > 0 {
							summary += " · the unticked stay in the batch"
						}
						label := "Send " + plural(len(selected), "Comment", "Comments")
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, summary)
								l.MaxLines = 1
								return u.area("sheet:summary", l.Layout)(gtx)
							}),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.button(gtx, &sh.cancel, "btn:batch-cancel", "Cancel", false)
							}),
							hspace(theme.Pad),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.button(gtx, &sh.send, "btn:batch-send-sheet", label, len(selected) > 0)
							}),
							hspace(theme.PadSmall),
							layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "⌘↩").Layout),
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
	ownPR := u.ownPR(wt.ID)
	group := func(t core.Thread) string {
		if pr := otherPR(t, ownPR); pr != 0 {
			return fmt.Sprintf("PR #%d", pr)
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
			items = append(items, item{head: g + " · " + plural(count, "comment", "comments")})
		}
		number := 0
		if !sh.unticked[t.ID] {
			n++
			number = n
		}
		items = append(items, item{thread: t, number: number})
	}
	return u.materialList(gtx, &sh.list, len(items), func(gtx layout.Context, i int) layout.Dimensions {
		it := items[i]
		if it.head != "" {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(hline(theme.Border)),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return hbar(gtx, 26, theme.Surface, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 16, Right: 16}.Layout(gtx, u.area("sheet-group:"+it.head, u.label(theme.FontUIBold, theme.TextSizeSmall, theme.TextDim, it.head).Layout))
					})
				}),
				layout.Rigid(hline(theme.Border)),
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
	if withPath {
		where = t.Path + " · " + where
	}
	body := lastOwnComment(t)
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
				ic, c := u.icons.unchecked, theme.TextFaint
				if on {
					ic, c = u.icons.checked, theme.Accent
				}
				return r.tick.Layout(gtx, labelled("sheet-tick:"+id, func(gtx layout.Context) layout.Dimensions {
					return smallIconColour(gtx, ic, 16, c)
				}))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(22)
				if number == 0 {
					return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 1)}
				}
				return layout.Inset{Left: 6}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, fmt.Sprint(number)).Layout)
			}),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				if sh.editing == t.ID {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, where).Layout),
						vspace(theme.PadSmall),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Max.Y = gtx.Dp(120)
							return u.box(gtx, theme.Accent, theme.Bg, func(gtx layout.Context) layout.Dimensions {
								es := u.editor(&sh.editor, "Comment")
								es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSize, theme.Text, theme.TextFaint, theme.TextSelection
								return u.area("field:sheet-edit:"+id, es.Layout)(gtx)
							})
						}),
						vspace(theme.PadSmall),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
								layout.Flexed(1, layout.Spacer{}.Layout),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.button(gtx, &r.cancel, "btn:sheet-edit-cancel:"+id, "Cancel", false)
								}),
								hspace(theme.Pad),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return u.tipWith(gtx, "tip:sheet-edit-save:"+id, "Save", submitHint, tipAbove, func(gtx layout.Context) layout.Dimensions {
										return u.button(gtx, &r.save, "btn:sheet-edit-save:"+id, "Save", true)
									})
								}),
							)
						}),
					)
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, where).Layout),
					vspace(2),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSize, textColour, body)
						l.MaxLines = 1
						return u.area("sheet-comment:"+id, l.Layout)(gtx)
					}),
				)
			}),
			hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if sh.editing == t.ID || !t.InBatch() {
					return layout.Dimensions{}
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if lastOwnIndex(t) < 0 {
							return layout.Dimensions{}
						}
						return u.iconButton(gtx, &r.edit, "sheet-edit:"+id, u.icons.edit, false, 20)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.iconButton(gtx, &r.remove, "sheet-delete:"+id, u.icons.trash, false, 20)
					}),
				)
			}),
		)
	})
}

func (u *UI) radioDot(gtx layout.Context, on bool) layout.Dimensions {
	size := gtx.Dp(14)
	ring := theme.TextFaint
	if on {
		ring = theme.Accent
	}
	u.strokeRoundRect(gtx, image.Pt(size, size), ring, size/2)
	if on {
		inner := gtx.Dp(6)
		o := (size - inner) / 2
		st := op.Offset(image.Pt(o, o)).Push(gtx.Ops)
		fillRoundRect(gtx, image.Pt(inner, inner), theme.Accent, inner/2)
		st.Pop()
	}
	return layout.Dimensions{Size: image.Pt(size, size)}
}

func (u *UI) radioButton(gtx layout.Context, c *widget.Clickable, id, label, note string, on bool) layout.Dimensions {
	return c.Layout(gtx, labelled(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.radioDot(gtx, on) }),
			hspace(6),
			layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.Text, label).Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if note == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: theme.PadSmall}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, note).Layout)
			}),
		)
	}))
}

func (u *UI) hereOf(ag core.ID) *hereWidgets {
	b := &u.review.batch
	w := b.here[ag]
	if w == nil {
		if b.here == nil {
			b.here = map[core.ID]*hereWidgets{}
		}
		for id := range b.here {
			if _, ok := u.state.Agent(id); !ok {
				delete(b.here, id)
			}
		}
		w = &hereWidgets{}
		b.here[ag] = w
	}
	return w
}

func (u *UI) sendHereShown(ag core.Agent) bool {
	if u.state.BatchCount(ag.WorktreeID) == 0 {
		return false
	}
	closed, ok := u.review.batch.dismissed[ag.ID]
	return !ok || closed != batchSignature(u.batch(ag.WorktreeID))
}

func (u *UI) outboxBar(ag core.Agent, now time.Time) slotView {
	if silent := ag.StartedAt.Add(silentAfter); !ag.Ready && !ag.StartedAt.IsZero() && now.Before(silent) {
		u.wakeAt(silent)
	}
	working := theme.StatusColor(core.Working)
	return slotView{
		strip: "outbox:" + string(ag.ID), accent: working, icon: u.icons.history, iconInk: working,
		textID: "outbox-bar", text: u.outboxText(ag, now), ink: theme.Text,
		actions: []stripAction{
			{id: "outbox-bar-show", label: "Show", do: u.openOutboxPopup},
			{id: "outbox-bar-send-now", label: "Send Now", do: func() { u.sink.Push(core.SendOutboxNow{AgentID: ag.ID}) }},
		},
	}
}

func (u *UI) sendHereBar(gtx layout.Context, ag core.Agent) slotView {
	w := u.hereOf(ag.ID)
	if w.dismiss.Clicked(gtx) {
		u.closeSendHere(ag)
		u.wakeAt(gtx.Now)
	}
	now := gtx.Now
	batch := u.batch(ag.WorktreeID)
	wt, _ := u.worktreeByID(ag.WorktreeID)
	name := truncate(u.agentLabel(ag), 30)
	label, detail, primary := "Send Here", "from your review of this worktree", true
	switch {
	case !ag.Ready:
		label, detail, primary = "Send Here Once Started", core.AgentKindOfName(ag.Name).Display()+" is starting", false
	case ag.Held():
		label, detail, primary = "Send Here After the Prompt", name+" is waiting for your answer below", false
	case ag.Status == core.Working:
		label, detail, primary = "Send Here When Done", name+" is working", false
	case len(ag.Outbox) > 0:
		label, detail, primary = "Send Here When Done", "after "+plural(len(ag.Outbox), "message that waits", "messages that wait"), false
	}
	v := slotView{
		strip: "here:" + string(ag.ID), accent: theme.Batch, icon: u.icons.comment, iconInk: theme.Batch,
		textID: "here-bar", text: "Batch · " + plural(len(batch), "comment", "comments"), ink: theme.Text, bold: true,
		note: detail, shut: &w.dismiss, shutID: "here-dismiss",
	}
	if strings.TrimSpace(wt.Review.BatchInstruction) != "" {
		v.tag, v.tagID = "with your instruction", "here-instruction"
	}
	v.actions = []stripAction{
		{id: "here-review", label: "Send Batch to Agent…", do: func() { u.openBatchSheet(wt, reviewTarget{agent: ag.ID}) }},
		{id: "btn:here-send", label: label, primary: primary, do: func() {
			if len(batch) == 0 {
				return
			}
			u.sink.Push(core.SendBatch{WorktreeID: ag.WorktreeID, AgentID: ag.ID, OwnPR: u.ownPR(ag.WorktreeID), Instruction: wt.Review.BatchInstruction})
			u.pickTarget(ag.WorktreeID, reviewTarget{agent: ag.ID})
			u.sink.Push(core.AddNotice{Notice: core.Notice{
				Title:     fmt.Sprintf("Sent %s to %s", plural(len(batch), "comment", "comments"), name),
				Info:      true,
				Open:      core.RevealThread{WorktreeID: ag.WorktreeID, ThreadID: batch[0].ID},
				OpenLabel: "Show in Diff",
				Until:     now.Add(hereSentFor),
			}})
		}},
	}
	return v
}

func (u *UI) closeSendHere(ag core.Agent) {
	b := &u.review.batch
	if b.dismissed == nil {
		b.dismissed = map[core.ID]string{}
	}
	b.dismissed[ag.ID] = batchSignature(u.batch(ag.WorktreeID))
}

func (u *UI) batchRow(gtx layout.Context, wt core.Worktree, c *widget.Clickable, id string) layout.Dimensions {
	n := u.state.BatchCount(wt.ID)
	if n == 0 {
		return layout.Dimensions{}
	}
	if c.Clicked(gtx) {
		u.openBatchSheet(wt, u.targetFor(wt, ""))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(hline(theme.Border)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return hbar(gtx, 32, theme.Selected, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return smallIconColour(gtx, u.icons.comment, theme.IconInline, theme.Batch)
						}),
						hspace(theme.Pad),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							text := "Batch · " + plural(n, "comment", "comments")
							if u.textWidth(gtx, theme.FontUIBold, theme.TextSizeSmall, text) > gtx.Constraints.Max.X {
								text = plural(n, "comment", "comments")
							}
							l := u.label(theme.FontUIBold, theme.TextSizeSmall, theme.Text, text)
							l.MaxLines = 1
							dims := u.area(id, l.Layout)(gtx)
							return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, dims.Size.Y), Baseline: dims.Baseline}
						}),
						hspace(theme.PadSmall),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.link(gtx, c, id+"-send", "Send Batch to Agent…")
						}),
					)
				})
			})
		}),
	)
}

func (u *UI) batchChip(gtx layout.Context, spaceName string, wt core.Worktree) layout.Dimensions {
	n := u.state.BatchCount(wt.ID)
	return u.commentCount(gtx, fmt.Sprintf("worktree-batch:%s/%s", spaceName, wt.Branch), n, theme.Batch)
}

func (u *UI) batchTargetHere(wt core.Worktree) reviewTarget {
	if tab, ok := u.state.ActiveTab(); ok && len(tab.Panes) > 0 {
		if ag, ok := u.state.AgentForPane(tab.Active().ID); ok && ag.WorktreeID == wt.ID {
			return reviewTarget{agent: ag.ID}
		}
	}
	return u.targetFor(wt, "")
}

func (u *UI) firstBatchThread(wt core.Worktree) (core.Thread, bool) {
	batch := u.batch(wt.ID)
	if len(batch) == 0 {
		return core.Thread{}, false
	}
	return batch[0], true
}

var _ = path.Base
