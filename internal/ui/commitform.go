package ui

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
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type commitRunView struct {
	btns                          noticeButtons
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

func openHere(u *UI, ch gitdiff.Changes) gitdiff.Unfinished {
	if u.state.Settings.ChangesStaged {
		return ""
	}
	return ch.Open
}

func (v *commitView) blocked(u *UI, wt core.Worktree, ch gitdiff.Changes) string {
	switch {
	case openHere(u, ch) != "":
		return fmt.Sprintf("A %s is open here", ch.Open)
	case strings.TrimSpace(v.message.Text()) == "":
		return "Write a message first"
	case len(ch.Files) == 0:
		return "Nothing to commit"
	case u.state.Settings.ChangesStaged:
		if stagedFiles(ch) == 0 {
			return "Nothing is staged"
		}
	case tickedCount(wt, ch) == 0:
		return "Tick a file first"
	}
	return ""
}

func blockedHow(u *UI, ch gitdiff.Changes) string {
	open := openHere(u, ch)
	if open == "" {
		return ""
	}
	return fmt.Sprintf("The form cannot finish a %[1]s. In a terminal, git %[1]s --continue finishes it and git %[1]s --abort takes it back.", open)
}

func (v *commitView) request(u *UI, wt core.Worktree, ch gitdiff.Changes, push bool) {
	if wt.Changes.Committing() {
		return
	}
	u.saveAllEditors()
	if u.state.Settings.CommitFormHidden {
		u.sink.Push(core.SetCommitFormHidden{Hidden: false})
	}
	if why := v.blocked(u, wt, ch); why != "" {
		if strings.TrimSpace(v.message.Text()) == "" {
			v.focusMessage = true
		}
		return
	}
	v.pushMessage(u, wt)
	u.sink.Push(core.RequestCommit{WorktreeID: wt.ID, Push: push})
}

func (u *UI) commitFromForm(wt core.Worktree, push bool) {
	var ch gitdiff.Changes
	if u.changes != nil {
		ch, _ = u.changes.Changes(wt.ID)
	}
	u.commit.request(u, wt, ch, push)
}

func (v *commitView) runOutputShown(run *core.NoticeProgress) bool {
	if v.run.outputOpen != nil && v.run.started.Equal(run.Started) {
		return *v.run.outputOpen
	}
	return run.Opened
}

func (v *commitView) handleRun(u *UI, gtx layout.Context, wt core.Worktree) {
	run := wt.Changes.Run
	if run == nil {
		v.run.outputOpen = nil
		return
	}
	if v.run.output.Clicked(gtx) {
		shown := !v.runOutputShown(run)
		v.run.outputOpen, v.run.started = &shown, run.Started
	}
	if v.run.cancel.Clicked(gtx) && run.Running {
		u.sink.Push(core.CancelCommit{WorktreeID: wt.ID})
	}
	if v.run.open.Clicked(gtx) && !run.Running {
		u.sink.Push(core.OpenCommitOutput{WorktreeID: wt.ID})
	}
	if v.run.dismiss.Clicked(gtx) && !run.Running {
		u.sink.Push(core.DismissCommitRun{WorktreeID: wt.ID})
	}
}

func (v *commitView) runRows(u *UI, gtx layout.Context, wt core.Worktree) layout.Dimensions {
	run := wt.Changes.Run
	if run == nil {
		return layout.Dimensions{}
	}
	n := core.Notice{ID: commitRunID, Progress: run}
	rows := make([]layout.FlexChild, 0, len(run.Steps)+4)
	for _, s := range run.Steps {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.noticeStep(gtx, n, s, &v.run.btns)
		}))
	}
	if run.Output != "" && v.runOutputShown(run) {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.outputBox(gtx, "commit:output-text", run.Output, &v.run.btns.sel)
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
					label := "▸ Show output"
					if v.runOutputShown(run) {
						label = "▾ Hide output"
					}
					return u.link(gtx, &v.run.output, "commit:output", label)
				}),
				layout.Flexed(1, layout.Spacer{}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if run.Running {
						return u.link(gtx, &v.run.cancel, "commit:cancel", "Cancel")
					}
					return u.link(gtx, &v.run.dismiss, "commit:dismiss", "Dismiss")
				}),
			)
		})
	}))
	if !run.Running && run.Output != "" {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.link(gtx, &v.run.open, "commit:open-output", "Open Output in a Tab")
			})
		}))
	}
	return layout.Inset{Bottom: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

const buttonHintGap unit.Dp = 8

func (v *commitView) buttons(u *UI, gtx layout.Context, wt core.Worktree, ch gitdiff.Changes) layout.Dimensions {
	gtx.Constraints.Min.X = 0
	if wt.Changes.Committing() {
		label := "Committing"
		if wt.Changes.Amend {
			label = "Amending"
		}
		return u.busyButton(gtx, &v.commit, "btn:commit", label, false, true)
	}
	const commit, push = "Commit", "Commit and Push…"
	width := func(texts ...string) int {
		w := 0
		for _, t := range texts {
			w += u.textWidth(gtx, theme.FontUIMedium, theme.TextSize, t)
		}
		return w
	}
	avail := gtx.Constraints.Max.X
	plain := width(commit, push) + gtx.Dp(4*buttonPadX+theme.Pad)
	if why := v.blocked(u, wt, ch); why != "" {
		reason := func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, why)
			l.MaxLines = 1
			return labelledBox("commit:blocked", l.Layout)(gtx)
		}
		row := func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.disabledButton(gtx, "btn:commit", commit, upperFirst(why))
				}),
				hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.disabledButton(gtx, "btn:commit-push", push, upperFirst(why))
				}),
			)
		}
		said := func(gtx layout.Context) layout.Dimensions {
			if plain+gtx.Dp(theme.Pad)+u.textWidth(gtx, theme.FontUI, theme.TextSizeSmall, why) <= avail {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, layout.Rigid(row), hspace(theme.Pad), layout.Rigid(reason))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(row), vspace(theme.PadSmall), layout.Rigid(reason))
		}
		how := blockedHow(u, ch)
		if how == "" {
			return said(gtx)
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(said), vspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, how)
			l.MaxLines = 0
			return labelledBox("commit:blocked-how", l.Layout)(gtx)
		}))
	}
	hintC, hintP := u.hint(keymap.CommitNow), u.hint(keymap.CommitAndPush)
	if hintC == "" || hintP == "" || plain+width(hintC, hintP)+gtx.Dp(2*buttonHintGap) > avail {
		hintC, hintP = "", ""
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.actionTip(gtx, "btn:commit", "", keymap.CommitNow, tipAbove, func(gtx layout.Context) layout.Dimensions {
				return u.chordButton(gtx, &v.commit, "btn:commit", commit, hintC, true)
			})
		}),
		hspace(theme.Pad),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.actionTip(gtx, "btn:commit-push", "", keymap.CommitAndPush, tipAbove, func(gtx layout.Context) layout.Dimensions {
				return u.chordButton(gtx, &v.commitPush, "btn:commit-push", push, hintP, false)
			})
		}),
	)
}

func (u *UI) textWidth(gtx layout.Context, f font.Font, size unit.Sp, text string) int {
	gtx.Constraints = layout.Constraints{Max: image.Pt(1<<20, gtx.Constraints.Max.Y)}
	rec := op.Record(gtx.Ops)
	l := u.label(f, size, theme.Text, text)
	l.MaxLines = 1
	dims := l.Layout(gtx)
	rec.Stop()
	return dims.Size.X
}

func (u *UI) chordButton(gtx layout.Context, c *widget.Clickable, id, label, hint string, primary bool) layout.Dimensions {
	return u.chordButtonSized(gtx, c, id, label, hint, primary, buttonRegular)
}

func (u *UI) chordButtonSized(gtx layout.Context, c *widget.Clickable, id, label, hint string, primary bool, size buttonSize) layout.Dimensions {
	kind := buttonPlain
	if primary {
		kind = buttonPrimary
	}
	return u.chordButtonKind(gtx, c, id, label, hint, kind, size)
}

func (u *UI) chordButtonKind(gtx layout.Context, c *widget.Clickable, id, label, hint string, kind buttonKind, size buttonSize) layout.Dimensions {
	if hint == "" {
		return u.buttonWith(gtx, c, id, kind, size, u.buttonLabel(size, label))
	}
	return u.buttonWith(gtx, c, id, kind, size, u.chordContent(label, hint, kind, size))
}

func (u *UI) chordContent(label, hint string, kind buttonKind, size buttonSize) func(ink color.NRGBA) layout.Widget {
	text := buttonText(size)
	return func(ink color.NRGBA) layout.Widget {
		chord := theme.TextDim
		switch _, tint := buttonTone(kind); {
		case tint:
			chord = theme.Mix(ink, theme.Surface, 0.3)
		case kind != buttonPlain:
			chord = ink
		}
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.label(theme.FontUIMedium, text, ink, label).Layout),
				hspace(buttonHintGap),
				layout.Rigid(u.label(theme.FontUI, text, chord, hint).Layout),
			)
		}
	}
}
