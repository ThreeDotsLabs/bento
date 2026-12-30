package ui

import (
	"image/color"

	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) SetBranchSource(s uiview.BranchSource) { u.branches = s }

func (u *UI) BranchDiffActive(wt core.Worktree) bool {
	return wt.PR.Branch.InDiff && u.branches != nil
}

func (u *UI) TreeMark(wt core.Worktree, src uiview.FileSource, p, hash, content string) core.MarkState {
	if src.Branch && src.List == core.BranchAll {
		same := []string{uiview.BranchFileKey(p), uiview.AllFileKey(p), p}
		if (hash != "" || content != "") && wt.Review.MarkIn(same, hash, content) == core.Reviewed {
			return core.Reviewed
		}
		return wt.Review.Mark(u.BranchMarkKey(wt.ID, src.List, p), hash)
	}
	keys := []string{src.MarkKey(p)}
	if src.Carry {
		keys = append(keys, uiview.BranchFileKey(p), p)
	}
	if content != "" && wt.Review.MarkIn(keys, "", content) == core.Reviewed {
		return core.Reviewed
	}
	m := wt.Review.Mark(src.MarkKey(p), hash)
	if m == core.NotReviewed && src.Carry && hash != "" && wt.Review.Mark(uiview.BranchFileKey(p), hash) == core.Reviewed {
		return core.Reviewed
	}
	return m
}

func (u *UI) TreeContent(wt core.Worktree, src uiview.FileSource, p string) string {
	var ch gitdiff.Changes
	ok := false
	switch {
	case src.Commit != "" && u.commits != nil:
		var shown gitdiff.CommitShown
		shown, ok, _ = u.commits.ShownCommit(wt.ID, src.Commit)
		ch = shown.Changes
	case src.Branch && u.branches != nil:
		ch, ok = u.branches.BranchChanges(wt.ID, src.List)
	case !src.Branch && u.pulls != nil:
		ch, ok = u.pulls.PRChanges(wt.ID, src.Number)
	}
	if !ok {
		return ""
	}
	for _, f := range ch.Files {
		if f.Path == p {
			return src.ContentOf(ch, f, u.TreeHashes(wt, src)[p])
		}
	}
	return ""
}

func (u *UI) MergedPR(wt core.ID) (core.MergedPR, bool) {
	f, ok := u.FreshnessOf(wt)
	if !ok || !f.Known || f.Err != "" || f.IsBase || f.PR == nil || !f.PR.HeadMatches {
		return core.MergedPR{}, false
	}
	return *f.PR, true
}

func (u *UI) OpenMergedPR(wt core.Worktree, pr core.MergedPR) {
	u.sink.Push(core.OpenPR{WorktreeID: wt.ID, Number: pr.Number, Title: pr.Title, As: core.TabPR})
}

func (u *UI) WideButton(gtx layout.Context, c *widget.Clickable, id, label string, primary bool, why string) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	if why != "" {
		return u.disabledButtonWide(gtx, id, label, why)
	}
	kind := kit.ButtonPlain
	if primary {
		kind = kit.ButtonPrimary
	}
	return u.ButtonWith(gtx, c, id, kind, kit.ButtonRegular, func(ink color.NRGBA) layout.Widget {
		l := u.Label(theme.FontUIMedium, theme.TextSize, ink, label)
		l.Alignment = text.Middle
		return l.Layout
	})
}

func (u *UI) disabledButtonWide(gtx layout.Context, id, label, why string) layout.Dimensions {
	return u.Tipped(gtx, "tooltip:"+id, why, func(gtx layout.Context) layout.Dimensions {
		return u.GreyedStop(gtx, id, u.Area(id+":disabled", func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx, disabledFace(u), func(gtx layout.Context) layout.Dimensions {
				return kit.ButtonInset(kit.ButtonRegular).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUIMedium, theme.TextSize, kit.GreyedInk(), label)
					l.Alignment = text.Middle
					return l.Layout(gtx)
				})
			})
		}))
	})
}

func (u *UI) DisabledButton(gtx layout.Context, id, label, why string) layout.Dimensions {
	return u.disabledButtonSized(gtx, id, label, why, kit.ButtonRegular)
}

func (u *UI) SmallDisabledButton(gtx layout.Context, id, label, why string) layout.Dimensions {
	return u.disabledButtonSized(gtx, id, label, why, kit.ButtonSmall)
}

func (u *UI) DisabledChordButton(gtx layout.Context, id, label, hint, why string) layout.Dimensions {
	if hint == "" {
		return u.DisabledButton(gtx, id, label, why)
	}
	return u.Tipped(gtx, "tooltip:"+id, why, func(gtx layout.Context) layout.Dimensions {
		return u.GreyedStop(gtx, id, u.Area(id+":disabled", func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx, disabledFace(u), func(gtx layout.Context) layout.Dimensions {
				return kit.ButtonInset(kit.ButtonRegular).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(u.Label(theme.FontUIMedium, kit.ButtonText(kit.ButtonRegular), kit.GreyedInk(), label).Layout),
						kit.Hspace(uiview.ButtonHintGap),
						layout.Rigid(u.Label(theme.FontUI, kit.ButtonText(kit.ButtonRegular), kit.GreyedInk(), hint).Layout),
					)
				})
			})
		}))
	})
}

func (u *UI) disabledButtonSized(gtx layout.Context, id, label, why string, size kit.ButtonSize) layout.Dimensions {
	return u.Tipped(gtx, "tooltip:"+id, why, func(gtx layout.Context) layout.Dimensions {
		return u.GreyedStop(gtx, id, u.Area(id+":disabled", func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx, disabledFace(u), func(gtx layout.Context) layout.Dimensions {
				return kit.ButtonInset(size).Layout(gtx, u.Label(theme.FontUIMedium, kit.ButtonText(size), kit.GreyedInk(), label).Layout)
			})
		}))
	})
}
