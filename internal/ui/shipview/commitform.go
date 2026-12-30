package shipview

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type commitRunView struct {
	Btns                          NoticeButtons
	output, cancel, open, dismiss widget.Clickable
	outputOpen                    *bool
	started                       time.Time
}

const commitRunID = "commit"

func tickedCount(wt core.Worktree, ch gitdiff.Changes) int {
	n := 0
	for _, f := range ch.Files {
		if review.Ticked(wt.Changes, f) {
			n++
		}
	}
	return n
}

func tickedNew(wt core.Worktree, ch gitdiff.Changes) int {
	n := 0
	for _, f := range ch.Files {
		if (f.Kind == gitdiff.Untracked || f.Kind == gitdiff.Added) && review.Ticked(wt.Changes, f) {
			n++
		}
	}
	return n
}

const (
	NothingToCommit   = "Nothing to commit"
	WriteMessageFirst = "Write a message first"
	CommitRunning     = "A commit is running in this worktree"
)

func openHere(u *ShipView, ch gitdiff.Changes) gitdiff.Unfinished {
	if u.State().Settings.ChangesStaged {
		return ""
	}
	return ch.Open
}

func (v *CommitView) blocked(u *ShipView, wt core.Worktree, ch gitdiff.Changes) string {
	_, why := u.CommitTakes(wt, ch, v.Message.Text())
	return why
}

func (u *ShipView) CommitTakes(wt core.Worktree, ch gitdiff.Changes, message string) (files int, why string) {
	if files = tickedCount(wt, ch); u.State().Settings.ChangesStaged && wt.Changes.Pinned == nil {
		files = stagedFiles(ch)
	}
	return files, commitBlocked(u, wt, ch, message)
}

func commitBlocked(u *ShipView, wt core.Worktree, ch gitdiff.Changes, message string) string {
	switch {
	case openHere(u, ch) != "":
		return fmt.Sprintf("A %s is open here", ch.Open)
	case len(ch.Files) == 0:
		return NothingToCommit
	case strings.TrimSpace(message) == "":
		return WriteMessageFirst
	case u.State().Settings.ChangesStaged:
		if stagedFiles(ch) == 0 {
			return "Nothing is staged"
		}
	case tickedCount(wt, ch) == 0:
		return "Tick a file first"
	}
	return ""
}

func (v *CommitView) pushState(u *ShipView, wt core.Worktree, ch gitdiff.Changes) (why, what string, running bool) {
	if _, run := u.State().RunningPush(wt.ID); run {
		return "A push is running", "", true
	}
	if open := openHere(u, ch); open != "" {
		return fmt.Sprintf("A %s is open here", open), "", false
	}
	if wt.Branch == "" {
		return "No branch to push", "", false
	}
	f, ok := u.FreshnessOf(wt.ID)
	if !ok || !f.Known {
		return "Reading the branch", "", false
	}
	n := f.Unpushed()
	if n == 0 {
		return "Every commit is pushed", "", false
	}
	return "", kit.Plural(n, "commit", "commits") + " not pushed", false
}

func blockedHow(u *ShipView, ch gitdiff.Changes) string {
	open := openHere(u, ch)
	if open == "" {
		return ""
	}
	return fmt.Sprintf("Finish the %[1]s in a terminal with git %[1]s --continue, or cancel with git %[1]s --abort.", open)
}

func (v *CommitView) request(u *ShipView, wt core.Worktree, ch gitdiff.Changes, push bool) {
	if wt.Changes.Committing() {
		return
	}
	u.SaveAllEditors()
	if u.State().Settings.CommitFormHidden {
		u.Sink().Push(core.SetCommitFormHidden{Hidden: false})
	}
	if why := v.blocked(u, wt, ch); why != "" {
		if why == WriteMessageFirst {
			v.FocusMessage = true
		}
		return
	}
	v.pushMessage(u, wt)
	u.Sink().Push(core.RequestCommit{WorktreeID: wt.ID, Push: push})
}

func (u *ShipView) CommitFormWhy(wt core.Worktree) string {
	if wt.Changes.Committing() {
		return CommitRunning
	}
	var ch gitdiff.Changes
	if u.Changes() != nil {
		read := false
		if ch, read = u.Changes().Changes(wt.ID); !read {
			return "bento hasn't read the changes of " + wt.DisplayName() + " yet"
		}
	}
	return u.Commit.blocked(u, wt, ch)
}

func (u *ShipView) CommitFromForm(wt core.Worktree, push bool) {
	var ch gitdiff.Changes
	if u.Changes() != nil {
		ch, _ = u.Changes().Changes(wt.ID)
	}
	u.Commit.request(u, wt, ch, push)
}

func (v *CommitView) runOutputShown(run *core.NoticeProgress) bool {
	if v.Run.outputOpen != nil && v.Run.started.Equal(run.Started) {
		return *v.Run.outputOpen
	}
	return run.Opened
}

func (v *CommitView) handleRun(u *ShipView, gtx layout.Context, wt core.Worktree) {
	run := wt.Changes.Run
	if run == nil {
		v.Run.outputOpen = nil
		return
	}
	if v.Run.output.Clicked(gtx) {
		shown := !v.runOutputShown(run)
		v.Run.outputOpen, v.Run.started = &shown, run.Started
	}
	if v.Run.cancel.Clicked(gtx) && run.Running {
		u.Sink().Push(core.CancelCommit{WorktreeID: wt.ID})
	}
	if v.Run.open.Clicked(gtx) && !run.Running {
		u.Sink().Push(core.OpenOutputTab{WorktreeID: wt.ID, Name: "git commit", Text: run.Output, Terminal: true})
	}
	if v.Run.dismiss.Clicked(gtx) && !run.Running {
		u.Sink().Push(core.DismissCommitRun{WorktreeID: wt.ID})
	}
}

func (v *CommitView) runRows(u *ShipView, gtx layout.Context, wt core.Worktree) layout.Dimensions {
	run := wt.Changes.Run
	if run == nil {
		return layout.Dimensions{}
	}
	n := core.Notice{ID: commitRunID, Progress: run}
	rows := make([]layout.FlexChild, 0, len(run.Steps)+4)
	for _, s := range run.Steps {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.NoticeStep(gtx, n, s, &v.Run.Btns)
		}))
	}
	if run.Output != "" && v.runOutputShown(run) {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.OutputBox(gtx, "commit:output-text", uiview.Output{Text: run.Output, Failed: !run.Running && run.Failed(), Ended: !run.Running}, &v.Run.Btns.Out)
			})
		}))
	}
	rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if run.Output == "" {
						return layout.Dimensions{}
					}
					label := "Show the Whole Log"
					if v.runOutputShown(run) {
						label = "Hide the Log"
					}
					return u.Link(gtx, &v.Run.output, "commit:output", label)
				}),
				layout.Flexed(1, layout.Spacer{}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if run.Running {
						return u.Link(gtx, &v.Run.cancel, "commit:cancel", "Cancel")
					}
					return u.Link(gtx, &v.Run.dismiss, "commit:dismiss", "Dismiss")
				}),
			)
		})
	}))
	if !run.Running && run.Output != "" {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.Link(gtx, &v.Run.open, "commit:open-output", "Open Output in a Tab")
			})
		}))
	}
	return layout.Inset{Bottom: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

func (v *CommitView) buttons(u *ShipView, gtx layout.Context, wt core.Worktree, ch gitdiff.Changes) layout.Dimensions {
	if f, ok := u.FreshnessOf(wt.ID); ok && f.StackNote != "" && !wt.Changes.Committing() {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, f.StackNote)
				l.MaxLines = 0
				return kit.LabelledBox("commit:stack-note", l.Layout)(gtx)
			}),
			kit.Vspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.buttonRow(u, gtx, wt, ch) }),
		)
	}
	return v.buttonRow(u, gtx, wt, ch)
}

func (v *CommitView) buttonRow(u *ShipView, gtx layout.Context, wt core.Worktree, ch gitdiff.Changes) layout.Dimensions {
	gtx.Constraints.Min.X = 0
	if wt.Changes.Committing() {
		label := "Committing"
		if wt.Changes.Amend {
			label = "Amending"
		}
		return u.BusyButton(gtx, u.For(&v.commit, keymap.CommitNow), "btn:commit", label, false, true)
	}
	const commit, push, pushOnly = "Commit", "Commit and Push…", "Push…"
	width := func(texts ...string) int {
		w := 0
		for _, t := range texts {
			w += u.TextWidth(gtx, theme.FontUIMedium, theme.TextSize, t)
		}
		return w
	}
	avail := gtx.Constraints.Max.X
	pair := width(commit, push) + gtx.Dp(4*kit.ButtonPadX+theme.Pad)
	three := pair + width(pushOnly) + gtx.Dp(2*kit.ButtonPadX+theme.Pad)
	plain := pair
	if three <= avail {
		plain = three
	}
	pushWhy, pushWhat, pushing := v.pushState(u, wt, ch)
	pushBtn := func(hint string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			if pushing {
				return u.BusyButton(gtx, u.For(&v.push, keymap.Push), "btn:push", "Pushing", false, true)
			}
			if pushWhy != "" {
				return u.DisabledButton(gtx, "btn:push", pushOnly, pushWhy)
			}
			return u.ActionTip(gtx, "btn:push", pushWhat, keymap.Push, kit.TipAbove, func(gtx layout.Context) layout.Dimensions {
				return u.ChordButton(gtx, u.For(&v.push, keymap.Push), "btn:push", pushOnly, hint, false)
			})
		}
	}
	withPush := func(pairRow layout.Widget, hint string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			if three <= avail {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(pairRow), kit.Hspace(theme.Pad), layout.Rigid(pushBtn(hint)))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(pairRow), kit.Vspace(theme.PadSmall), layout.Rigid(pushBtn(hint)))
		}
	}
	if why := v.blocked(u, wt, ch); why != "" {
		reason := func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, why)
			l.MaxLines = 1
			return kit.LabelledBox("commit:blocked", l.Layout)(gtx)
		}
		row := func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.DisabledButton(gtx, "btn:commit", commit, uiview.UpperFirst(why))
				}),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.DisabledButton(gtx, "btn:commit-push", push, uiview.UpperFirst(why))
				}),
			)
		}
		row = withPush(row, "")
		said := func(gtx layout.Context) layout.Dimensions {
			if plain+gtx.Dp(theme.Pad)+u.TextWidth(gtx, theme.FontUI, theme.TextSizeSmall, why) <= avail {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, layout.Rigid(row), kit.Hspace(theme.Pad), layout.Rigid(reason))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(row), kit.Vspace(theme.PadSmall), layout.Rigid(reason))
		}
		how := blockedHow(u, ch)
		if how == "" {
			return said(gtx)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(said), kit.Vspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, how)
			l.MaxLines = 0
			return kit.LabelledBox("commit:blocked-how", l.Layout)(gtx)
		}))
	}
	hintC, hintP, hintK := u.Hint(keymap.CommitNow), u.Hint(keymap.CommitAndPush), u.Hint(keymap.Push)
	if hintK == "" || three > avail || three+width(hintC, hintP, hintK)+gtx.Dp(3*uiview.ButtonHintGap) > avail {
		hintK = ""
	}
	if hintC == "" || hintP == "" || plain+width(hintC, hintP, hintK)+gtx.Dp(2*uiview.ButtonHintGap) > avail {
		hintC, hintP, hintK = "", "", ""
	}
	return withPush(func(gtx layout.Context) layout.Dimensions {
		return v.pairRow(u, gtx, hintC, hintP)
	}, hintK)(gtx)
}

func (v *CommitView) pairRow(u *ShipView, gtx layout.Context, hintC, hintP string) layout.Dimensions {
	const commit, push = "Commit", "Commit and Push…"
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.ActionTip(gtx, "btn:commit", "", keymap.CommitNow, kit.TipAbove, func(gtx layout.Context) layout.Dimensions {
				return u.ChordButton(gtx, u.For(&v.commit, keymap.CommitNow), "btn:commit", commit, hintC, true)
			})
		}),
		kit.Hspace(theme.Pad),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.ActionTip(gtx, "btn:commit-push", "", keymap.CommitAndPush, kit.TipAbove, func(gtx layout.Context) layout.Dimensions {
				return u.ChordButton(gtx, u.For(&v.commitPush, keymap.CommitAndPush), "btn:commit-push", push, hintP, false)
			})
		}),
	)
}

func (u *ShipView) TextWidth(gtx layout.Context, f font.Font, size unit.Sp, text string) int {
	gtx.Constraints = layout.Constraints{Max: image.Pt(1<<20, gtx.Constraints.Max.Y)}
	rec := op.Record(gtx.Ops)
	l := u.Label(f, size, theme.Text, text)
	l.MaxLines = 1
	dims := l.Layout(gtx)
	rec.Stop()
	return dims.Size.X
}

func (u *ShipView) ChordButton(gtx layout.Context, c *widget.Clickable, id, label, hint string, primary bool) layout.Dimensions {
	return u.ChordButtonSized(gtx, c, id, label, hint, primary, kit.ButtonRegular)
}

func (u *ShipView) ChordButtonSized(gtx layout.Context, c *widget.Clickable, id, label, hint string, primary bool, size kit.ButtonSize) layout.Dimensions {
	kind := kit.ButtonPlain
	if primary {
		kind = kit.ButtonPrimary
	}
	return u.chordButtonKind(gtx, c, id, label, hint, kind, size)
}

func (u *ShipView) chordButtonKind(gtx layout.Context, c *widget.Clickable, id, label, hint string, kind kit.ButtonKind, size kit.ButtonSize) layout.Dimensions {
	if hint == "" {
		return u.ButtonWith(gtx, c, id, kind, size, u.ButtonLabel(size, label))
	}
	return u.ButtonWith(gtx, c, id, kind, size, u.ChordContent(label, hint, kind, size))
}

func (u *ShipView) ChordContent(label, hint string, kind kit.ButtonKind, size kit.ButtonSize) func(ink color.NRGBA) layout.Widget {
	return u.wideChordContent(label, hint, kind, size, 0)
}

func (u *ShipView) wideChordContent(label, hint string, kind kit.ButtonKind, size kit.ButtonSize, spare int) func(ink color.NRGBA) layout.Widget {
	text := kit.ButtonText(size)
	return func(ink color.NRGBA) layout.Widget {
		chord := theme.TextDim
		switch _, tint := kit.ButtonTone(kind); {
		case tint:
			chord = theme.Mix(ink, theme.Surface, 0.3)
		case kind != kit.ButtonPlain:
			chord = ink
		}
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				spareRoom(spare/2),
				layout.Rigid(u.Label(theme.FontUIMedium, text, ink, label).Layout),
				spareRoom(spare-spare/2),
				kit.Hspace(uiview.ButtonHintGap),
				layout.Rigid(u.Label(theme.FontUI, text, chord, hint).Layout),
			)
		}
	}
}
