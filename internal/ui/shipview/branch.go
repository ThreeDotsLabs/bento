package shipview

import (
	"fmt"
	"image"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func mergedNote(pr core.MergedPR) string {
	s := "Merged"
	if !pr.MergedAt.IsZero() {
		s += " " + pr.MergedAt.Local().Format("2 Jan")
	}
	if pr.By != "" {
		s += " by " + pr.By
	}
	return s + ": nothing was committed after it."
}

const (
	baseFieldWidth   = 240
	baseListWidth    = 300
	baseOneLineWidth = 440
)

func (v *PullsView) updateBase(u *ShipView, gtx layout.Context, wt core.Worktree, info gitdiff.BranchInfo) {
	v.Base.Ed.SingleLine, v.Base.Ed.Submit = true, true
	v.Base.ListWidth = baseListWidth
	u.TextField(&v.Base.Ed, uiview.AreaPulls)
	if bases := u.Branches().BranchBases(wt.ID); !sameSlice(bases, v.baseFrom) || v.baseFor != info.Default+"\x00"+wt.Branch {
		v.Base.Options, v.baseFrom, v.baseFor = baseOptions(info.Default, wt.Branch, bases), bases, info.Default+"\x00"+wt.Branch
	}
	if !gtx.Enabled() {
		return
	}
	focused := gtx.Source.Focused(&v.Base.Ed)
	defer func() { v.baseHadFocus = focused }()
	submit := v.Base.Update(gtx)
	if focused && !v.baseHadFocus {
		v.Base.Ed.SetCaret(v.Base.Ed.Len(), 0)
	}
	if submit || v.Base.Picked {
		typed := strings.TrimSpace(v.Base.Ed.Text())
		base := typed
		if base == info.Default {
			base = ""
		}
		if typed != info.Base {
			u.Sink().Push(core.SetBranchBase{WorktreeID: wt.ID, Base: base})
		}
		gtx.Execute(key.FocusCmd{})
		focused = false
	}
	if !focused && v.Base.Ed.Text() != info.Base {
		v.Base.SetText(info.Base)
		v.Base.Ed.SetCaret(0, 0)
	}
}

func baseOptions(def, branch string, bases []string) []string {
	out := make([]string, 0, len(bases)+1)
	if def != "" && def != branch {
		out = append(out, def)
	}
	for _, b := range bases {
		if b != branch && b != def {
			out = append(out, b)
		}
	}
	return out
}

func sameSlice(a, b []string) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

func (v *PullsView) branchHeader(u *ShipView, gtx layout.Context, wt core.Worktree, info gitdiff.BranchInfo, review bool) layout.Dimensions {
	state := "not pushed"
	switch {
	case info.Pushed:
		state = "pushed"
	case info.OnRemote:
		state = "pushed, behind"
	}
	if review {
		state = "No pull request"
	}
	summary := fmt.Sprintf("%s · %s", kit.Plural(info.Commits, "commit", "commits"), kit.Plural(info.Files, "file", "files"))
	if merged, ok := u.MergedPR(wt.ID); ok {
		summary = fmt.Sprintf("Merged via #%d · %s", merged.Number, summary)
	} else if !review {
		summary = "No pull request yet · " + summary
	}
	v.updateBase(u, gtx, wt, info)
	return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad, Top: theme.Pad, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				base := func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(baseFieldWidth))
					return u.ComboBox("branch-base", &v.Base, "Branch to compare with")(gtx)
				}
				stacked := func(gtx layout.Context) layout.Dimensions {
					if u.Pulls() == nil {
						return layout.Dimensions{}
					}
					parent, _, _, ok := u.StackParent(wt.ID, info.Base)
					if !ok {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.OutlineTag(gtx, "branch:stacked-on", fmt.Sprintf("Stacked on #%d", parent.Number), theme.Accent)
					})
				}
				wide := gtx.Constraints.Max.X >= gtx.Dp(baseOneLineWidth)
				first := []layout.FlexChild{
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, u.Icons().Branch, theme.IconInline, theme.Accent)
					}),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !review {
							return layout.Dimensions{}
						}
						return layout.Inset{Right: theme.PadSmall}.Layout(gtx, u.Label(theme.FontUIBold, theme.TextSize, theme.Text, "Branch").Layout)
					}),
					layout.Rigid(u.Area("branch:name", u.Label(theme.FontMono, theme.TextSizeMono, theme.Text, wt.Branch).Layout)),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, "→").Layout),
				}
				if wide {
					first = append(first, kit.Hspace(theme.PadSmall), layout.Rigid(base), layout.Rigid(stacked))
				}
				first = append(first,
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if !review {
							return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, state).Layout(gtx)
						}
						return u.Link(gtx, &v.closeReview, "branch:close-review", "Close Review")
					}),
				)
				row := func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, first...)
				}
				if wide {
					return row(gtx)
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(row),
					kit.Vspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, layout.Rigid(base), layout.Rigid(stacked))
					}),
				)
			}),
			kit.Vspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if info.Err != "" {
					return layout.Dimensions{}
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, summary)
						l.MaxLines = 2
						return u.Area("branch:summary", l.Layout)(gtx)
					}),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(u.Stats(info.Added, info.Deleted)),
				)
			}),
		)
	})
}

func (v *PullsView) uncommittedNote(u *ShipView, gtx layout.Context, wt core.Worktree) layout.Dimensions {
	if u.Changes() == nil {
		return layout.Dimensions{}
	}
	ch, ok := u.Changes().Changes(wt.ID)
	if !ok || len(ch.Files) == 0 {
		return layout.Dimensions{}
	}
	if v.seeCommit.Clicked(gtx) {
		u.ShowToolWindow(uiview.TwCommit)
	}
	text := fmt.Sprintf("%s not included.", kit.Plural(len(ch.Files), "uncommitted file is", "uncommitted files are"))
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, u.Icons().Info, 13, theme.TextFaint)
			})
		}),
		kit.Hspace(theme.PadSmall),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text)
					l.MaxLines = 0
					return u.Area("branch:uncommitted", l.Layout)(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Link(gtx, &v.seeCommit, "branch:see-commit", "Show them in Commit")
				}),
			)
		}),
	)
}

const progressBarMin unit.Dp = 24

func (v *PullsView) progress(u *ShipView, gtx layout.Context) layout.Dimensions {
	if v.total == 0 {
		return layout.Dimensions{}
	}
	return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		hide := u.State().Settings.PRHide()
		v.hide.update(gtx, hide, u.setPRHide)
		kinds := chipsAll
		if v.identicalUp {
			kinds = chipsMain
		}
		room := gtx.Constraints.Max.X - v.hide.width(u, gtx, "pulls", hide, v.hideOf, kinds) - gtx.Dp(2*theme.Pad+progressBarMin)
		toReview := v.total - v.folded
		reviewed := fmt.Sprintf("%d of %d reviewed", v.reviewed, toReview)
		texts := []string{reviewed}
		if v.folded > 0 {
			texts = append([]string{fmt.Sprintf("%s · %d need no review", reviewed, v.folded)}, texts...)
		}
		left := toReview - v.reviewed
		if left > 0 {
			texts = append(texts, fmt.Sprintf("%d to review", left))
		} else {
			texts = append(texts, "all reviewed")
		}
		text := u.FitText(gtx, room, texts...)
		verb := "are marked"
		if v.reviewed == 1 {
			verb = "is marked"
		}
		sentence := fmt.Sprintf("%d of the %s to review %s ✓ Reviewed", v.reviewed, kit.Plural(toReview, "file", "files"), verb)
		if v.folded > 0 {
			sentence += "; " + kit.Plural(v.folded, "file needs", "files need") + " no review (generated, vendored, lock files and the like)"
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				w, h := gtx.Constraints.Max.X, gtx.Dp(4)
				if w < gtx.Dp(progressBarMin) {
					return layout.Dimensions{Size: image.Pt(w, h)}
				}
				kit.FillRoundRect(gtx, image.Pt(w, h), theme.Border, h/2)
				if v.folded > 0 {
					kit.FillRoundRect(gtx, image.Pt(w*(v.reviewed+v.folded)/v.total, h), theme.Mix(theme.Border, theme.StatusColor(core.Done), 0.45), h/2)
				}
				if v.reviewed > 0 {
					kit.FillRoundRect(gtx, image.Pt(w*v.reviewed/v.total, h), theme.StatusColor(core.Done), h/2)
				}
				return layout.Dimensions{Size: image.Pt(w, h)}
			}),
			kit.Hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.TextTip(gtx, "tree:progress", sentence+".", u.Area("tree:progress", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, text).Layout))
			}),
			kit.Hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return v.hide.layout(u, gtx, "pulls", hide, v.hideOf, u.setPRHide, kinds)
			}),
		)
	})
}

const signInToCreatePR = "bento isn't signed in to GitHub: sign in first"

func signInWhy(loggedIn bool) string {
	if loggedIn {
		return ""
	}
	return signInToCreatePR
}
