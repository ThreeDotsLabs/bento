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

const (
	baseAutomatic = "automatic"
	baseLocalOnly = "local only"
	baseOrigin    = "origin/"
	baseSep       = " · "
)

func (v *PullsView) updateBase(u *ShipView, gtx layout.Context, wt core.Worktree, info gitdiff.BranchInfo) {
	v.Base.Ed.SingleLine, v.Base.Ed.Submit = true, true
	v.Base.ListWidth = baseListWidth
	u.TextField(&v.Base.Ed, v.Area())
	from := baseList{def: info.Default, branch: wt.Branch, local: info.HasLocal, origin: info.HasOrigin}
	if bases := u.Branches().BranchBases(wt.ID); !sameSlice(bases, v.baseFrom) || v.baseFor != from {
		v.Base.Options, v.baseFrom, v.baseFor = baseOptions(info, wt.Branch, bases), bases, from
	}
	if v.Base.Render == nil {
		v.Base.Render = func(gtx layout.Context, _ int, option string, _ bool) layout.Dimensions {
			return u.baseRow(gtx, option, v.baseSays.took)
		}
	}
	if of := (baseOf{base: info.Base, def: info.Default, ref: info.Point.Ref, local: info.Local, isBase: info.IsBase}); of != v.baseSays.of {
		v.baseSays = baseWords{of: of}
		v.baseSays.text, v.baseSays.tail, v.baseSays.value = baseField(info)
		if !info.Local && info.Point.Ref != "" && info.Base == info.Default {
			v.baseSays.took = "origin"
			if info.Point.IsLocal() {
				v.baseSays.took = "local"
			}
		}
	}
	text := v.baseSays.text
	v.Base.Tail, v.Base.Value = v.baseSays.tail, v.baseSays.value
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
		now := info.Base
		if now == info.Default {
			now = ""
		}
		if base, local := basePicked(info, typed); typed != text && (base != now || local != info.Local) {
			u.Sink().Push(core.SetBranchBase{WorktreeID: wt.ID, Base: base, Local: local})
		}
		gtx.Execute(key.FocusCmd{})
		focused = false
	}
	if !focused && v.Base.Ed.Text() != text {
		v.Base.SetText(text)
		v.Base.Ed.SetCaret(0, 0)
	}
}

type baseList struct {
	def, branch   string
	local, origin bool
}

type (
	baseOf struct {
		base, def, ref string
		local, isBase  bool
	}
	baseWords struct {
		of                      baseOf
		text, tail, value, took string
	}
)

func basePicked(info gitdiff.BranchInfo, typed string) (base string, local bool) {
	name, how, _ := strings.Cut(typed, baseSep)
	switch {
	case name != info.Default:
		return typed, false
	case how == baseLocalOnly:
		return "", true
	}
	return "", false
}

func baseField(info gitdiff.BranchInfo) (text, tail, value string) {
	switch {
	case info.Local:
		return info.Base, baseLocalOnly, info.Base + baseSep + baseLocalOnly
	case info.Base != info.Default:
		return info.Base, "", info.Base
	case info.IsBase && info.Point.Ref != "":
		return info.Point.Name(), "", info.Base + baseSep + baseAutomatic
	case info.IsBase || info.Point.Ref == "":
		return info.Base, "", info.Base + baseSep + baseAutomatic
	case info.Point.IsLocal():
		return info.Base, "local", info.Base + baseSep + baseAutomatic
	}
	return info.Base, "origin", info.Base + baseSep + baseAutomatic
}

func baseOptions(info gitdiff.BranchInfo, branch string, bases []string) []string {
	out := make([]string, 0, len(bases)+3)
	def := info.Default
	if def != "" {
		out = append(out, def+baseSep+baseAutomatic)
		if def != branch {
			if info.HasLocal {
				out = append(out, def+baseSep+baseLocalOnly)
			}
			if info.HasOrigin {
				out = append(out, baseOrigin+def)
			}
		}
	}
	for _, b := range bases {
		if b != branch && b != def && b != baseOrigin+def {
			out = append(out, b)
		}
	}
	return out
}

func (u *ShipView) baseRow(gtx layout.Context, option, took string) layout.Dimensions {
	name, how, _ := strings.Cut(option, baseSep)
	return layout.Inset{Left: 8, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(u.Label(theme.FontMono, theme.TextSize, theme.Text, name).Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if how == "" {
					return layout.Dimensions{}
				}
				return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, baseSep+how).Layout(gtx)
			}),
			layout.Flexed(1, layout.Spacer{}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if how != baseAutomatic || took == "" {
					return layout.Dimensions{}
				}
				return u.Area("base-took:"+took, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, took).Layout)(gtx)
			}),
		)
	})
}

func sameSlice(a, b []string) bool {
	return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0])
}

func (v *PullsView) branchHeader(u *ShipView, gtx layout.Context, wt core.Worktree, info gitdiff.BranchInfo, list core.BranchList) layout.Dimensions {
	merged := ""
	if pr, ok := u.MergedPR(wt.ID); ok {
		merged = fmt.Sprintf("Merged via %s · ", u.WordsOf(wt.ID).Ref(pr.Number))
	}
	texts, tally := headSummary(info, list, merged)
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
				if info.Err != "" || len(texts) == 0 {
					return layout.Dimensions{}
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, u.FitText(gtx, gtx.Constraints.Max.X, texts...))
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
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if tally == nil {
							return layout.Dimensions{}
						}
						return u.Stats(tally.Added, tally.Deleted)(gtx)
					}),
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
		v.Base.HintWords = true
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
