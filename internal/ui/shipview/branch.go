package shipview

import (
	"fmt"
	"image"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	baseFieldWidth         = 240
	baseListWidth          = 300
	baseFieldMin   unit.Dp = 72
)

func (v *PullsView) updateBase(u *ShipView, gtx layout.Context, wt core.Worktree, info gitdiff.BranchInfo) {
	v.Base.Ed.SingleLine, v.Base.Ed.Submit = true, true
	v.Base.ListWidth = baseListWidth
	u.TextField(&v.Base.Ed, v.Area())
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

func (v *PullsView) branchHeader(u *ShipView, gtx layout.Context, wt core.Worktree, info gitdiff.BranchInfo) layout.Dimensions {
	state := "not pushed"
	switch {
	case info.Pushed:
		state = "pushed"
	case info.OnRemote:
		state = "pushed, behind"
	}
	summary := fmt.Sprintf("%s · %s", kit.Plural(info.Commits, "commit", "commits"), kit.Plural(info.Files, "file", "files"))
	if merged, ok := u.MergedPR(wt.ID); ok {
		summary = fmt.Sprintf("Merged via %s · %s", u.WordsOf(wt.ID).Ref(merged.Number), summary)
	}
	v.updateBase(u, gtx, wt, info)
	name := wt.Branch
	if name == "" || name == "HEAD" {
		name = uiview.ShortOID(info.Point.Head)
	}
	return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad, Top: theme.Pad, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.branchLine(u, gtx, name) }),
			kit.Vspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if info.Err != "" || info.IsBase {
					return layout.Dimensions{}
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, summary+" · "+state)
						l.MaxLines = 1
						return u.Area("branch:summary", l.Layout)(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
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
					}),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(u.Stats(info.Added, info.Deleted)),
				)
			}),
		)
	})
}

func (v *PullsView) branchLine(u *ShipView, gtx layout.Context, name string) layout.Dimensions {
	words := func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: theme.PadSmall, Right: theme.PadSmall}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "compared with").Layout)
	}
	base := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(baseFieldWidth))
		gtx.Constraints.Min.X = 0
		return u.ComboBar("branch-base", &v.Base, "Branch to compare with")(gtx)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return kit.SmallIconColour(gtx, u.Icons().Branch, theme.IconInline, theme.Accent)
		}),
		kit.Hspace(theme.PadSmall),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			m := op.Record(gtx.Ops)
			mg := gtx.Disabled()
			mg.Constraints = layout.Constraints{Max: image.Pt(gtx.Constraints.Max.X, gtx.Constraints.Max.Y)}
			wd := words(mg)
			m.Stop()
			keep := wd.Size.X + gtx.Dp(baseFieldMin)
			room := max(gtx.Constraints.Max.X-keep, gtx.Dp(baseFieldMin))
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Max.X = room
					return u.Area("branch:name", func(gtx layout.Context) layout.Dimensions {
						return u.MiddleCutLabel(gtx, theme.FontMonoBold, theme.TextSizeMono, theme.Text, name)
					})(gtx)
				}),
				layout.Rigid(words),
				layout.Flexed(1, base),
			)
		}),
	)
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
	return layout.Inset{Left: theme.Pad, Right: theme.Pad, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		room := gtx.Constraints.Max.X - gtx.Dp(theme.Pad+progressBarMin)
		toReview := v.total - v.folded
		reviewed := fmt.Sprintf("%d of %s reviewed", v.reviewed, kit.Plural(toReview, "file", "files"))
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
		)
	})
}

func (v *PullsView) branchPRLine(u *ShipView, gtx layout.Context, wt core.Worktree, pr forge.PR) layout.Dimensions {
	w := u.WordsOf(wt.ID)
	word := PrStateWord(pr)
	return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return kit.SmallIconColour(gtx, u.Icons().Pr, theme.IconInline, PrColour(pr))
			}),
			kit.Hspace(theme.PadSmall),
			layout.Rigid(u.Area("branch:pr:"+w.Ref(pr.Number), u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, w.Ref(pr.Number)).Layout)),
			kit.Hspace(theme.PadSmall),
			layout.Rigid(u.Area("branch:pr-state:"+word, func(gtx layout.Context) layout.Dimensions {
				return u.Pill(gtx, PrColour(pr), theme.TextOnAccent, strings.ToUpper(word[:1])+word[1:])
			})),
			layout.Flexed(1, layout.Spacer{}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Link(gtx, &v.openInHost, "branch:open-in-host", "Open in "+w.Site+" ›")
			}),
		)
	})
}
