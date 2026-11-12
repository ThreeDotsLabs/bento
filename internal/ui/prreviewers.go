package ui

import (
	"image"
	"slices"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const prCollaboratorsAll = 100

func (f *prForm) reviewerLogins() []string {
	out := slices.Clone(f.picked)
	for _, l := range splitLogins(f.reviewers.ed.Text()) {
		if !containsFold(out, l) {
			out = append(out, l)
		}
	}
	return out
}

func (f *prForm) setReviewers(logins []string) {
	f.picked = nil
	f.addReviewers(logins...)
	f.reviewers.setText("")
}

func (f *prForm) addReviewers(logins ...string) {
	for _, l := range logins {
		if l != "" && !containsFold(f.picked, l) {
			f.picked = append(f.picked, l)
		}
	}
}

func (f *prForm) dropReviewerToken(login string) {
	f.picked = slices.DeleteFunc(f.picked, func(l string) bool { return l == login })
	delete(f.dropReviewer, login)
}

func containsFold(list []string, login string) bool {
	return slices.ContainsFunc(list, func(l string) bool { return strings.EqualFold(l, login) })
}

func (f *prForm) collaboratorsLeft() []string {
	var out []string
	for _, r := range f.info.Reviewers {
		if !containsFold(f.picked, r) {
			out = append(out, r)
		}
	}
	return out
}

func (f *prForm) unknownReviewer() string {
	known := f.info.Reviewers
	if len(known) == 0 || len(known) >= prCollaboratorsAll {
		return ""
	}
	for _, l := range f.picked {
		if !containsFold(known, l) {
			return l
		}
	}
	return ""
}

func (u *UI) updatePRReviewers(gtx layout.Context, f *prForm) {
	c := &f.reviewers
	before := len(f.picked)
	if c.ed.Len() == 0 {
		for {
			ev, ok := gtx.Event(key.Filter{Focus: &c.ed, Name: key.NameDeleteBackward})
			if !ok {
				break
			}
			if e, ok := ev.(key.Event); ok && e.State == key.Press && len(f.picked) > 0 {
				f.dropReviewerToken(f.picked[len(f.picked)-1])
			}
		}
	}
	c.options = f.collaboratorsLeft()
	submit := c.update(gtx)
	switch text := c.ed.Text(); {
	case c.picked || submit:
		f.addReviewers(splitLogins(text)...)
		c.setText("")
		c.open = false
	case strings.ContainsAny(text, ", "):
		parts := splitLogins(text)
		rest := ""
		if n := len(parts); n > 0 && !strings.HasSuffix(text, ",") && !strings.HasSuffix(text, " ") {
			rest, parts = parts[n-1], parts[:n-1]
		}
		f.addReviewers(parts...)
		c.setText(rest)
		c.open = false
	}
	for login, x := range f.dropReviewer {
		if x.Clicked(gtx) {
			f.dropReviewerToken(login)
		}
	}
	if len(f.picked) != before {
		delete(f.filled, "reviewers")
	}
}

func (u *UI) prReviewers(gtx layout.Context, f *prForm) layout.Dimensions {
	return u.prSection(gtx, "Reviewers", func(gtx layout.Context) layout.Dimensions {
		suggestions := f.suggestions()
		chips := make([]layout.Widget, 0, len(suggestions))
		for _, r := range suggestions {
			c, ok := f.suggest[r]
			if !ok {
				continue
			}
			chips = append(chips, func(gtx layout.Context) layout.Dimensions {
				return u.chip(gtx, c, "create-pr:suggest:"+r, "+ "+r, false)
			})
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.prReviewerField(gtx, f) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				note, ink, id := "", theme.TextDim, ""
				switch unknown := f.unknownReviewer(); {
				case unknown != "":
					note, ink, id = unknown+" is not among this repository's collaborators.", theme.CheckPending, "create-pr:reviewer-unknown"
				case f.filled["reviewers"]:
					note, id = "picked by the writer", "create-pr:reviewers-by"
				default:
					return layout.Dimensions{}
				}
				l := u.label(theme.FontUI, theme.TextSizeSmall, ink, note)
				l.MaxLines = 0
				return layout.Inset{Top: theme.PadSmall + 1}.Layout(gtx, u.area(id, l.Layout))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if len(chips) == 0 {
					return layout.Dimensions{}
				}
				return layout.Inset{Top: theme.PadSmall + 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return flowRow(gtx, theme.PadSmall, theme.PadSmall, chips...)
				})
			}),
		)
	})
}

func (u *UI) prReviewerField(gtx layout.Context, f *prForm) layout.Dimensions {
	c := &f.reviewers
	if f.dropReviewer == nil {
		f.dropReviewer = map[string]*widget.Clickable{}
	}
	border := theme.BorderLight
	if gtx.Source.Focused(&c.ed) {
		border = theme.Accent
	}
	unknown := f.unknownReviewer()
	dims := layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			r := image.Rectangle{Max: gtx.Constraints.Min}
			fillRoundRectAt(gtx, r, theme.Bg, gtx.Dp(theme.Radius))
			u.strokes.rrect(gtx, r, gtx.Dp(theme.Radius), 1, border)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.PadSmall + 2, Right: theme.PadSmall + 2, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				maxW := gtx.Constraints.Max.X
				gap, rowH := gtx.Dp(theme.PadSmall), gtx.Dp(prTokenHeight)
				x, y := 0, 0
				cgtx := gtx
				cgtx.Constraints.Min = image.Point{}
				for _, login := range f.picked {
					x0, ok := f.dropReviewer[login]
					if !ok {
						x0 = &widget.Clickable{}
						f.dropReviewer[login] = x0
					}
					rec := op.Record(gtx.Ops)
					td := u.prToken(cgtx, login, x0, strings.EqualFold(login, unknown))
					call := rec.Stop()
					if x > 0 && x+td.Size.X > maxW {
						x, y = 0, y+rowH+gap
					}
					st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
					call.Add(gtx.Ops)
					st.Pop()
					x += td.Size.X + gap
				}
				if maxW-x < gtx.Dp(prReviewerTyping) {
					x, y = 0, y+rowH+gap
				}
				hint := ""
				if len(f.picked) == 0 {
					hint = "Add a reviewer"
				}
				egtx := gtx
				egtx.Constraints = layout.Exact(image.Pt(maxW-x, rowH))
				st := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
				layout.W.Layout(egtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
					es := u.editor(&c.ed, hint)
					es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSizeNote, theme.Text, theme.TextFaint, theme.TextSelection
					return u.area("field:pr-reviewers", es.Layout)(gtx)
				})
				st.Pop()
				return layout.Dimensions{Size: image.Pt(maxW, y+rowH)}
			})
		},
	)
	if c.open && len(c.shown) > 0 {
		u.comboList(gtx, "pr-reviewers", c, dims.Size)
	}
	return dims
}

const (
	prTokenHeight    = 20
	prReviewerTyping = 72
)

func (u *UI) prToken(gtx layout.Context, login string, x *widget.Clickable, warn bool) layout.Dimensions {
	h := gtx.Dp(prTokenHeight)
	gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = h, h
	fill, line := theme.Hover, theme.Border
	if warn {
		fill, line = theme.WarnTint, theme.Batch
	}
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			r := image.Rectangle{Max: gtx.Constraints.Min}
			fillRoundRectAt(gtx, r, fill, h/2)
			u.strokes.rrect(gtx, r, h/2, 1, line)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.Pad, Right: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(u.area("create-pr:reviewer:"+login, u.label(theme.FontUI, theme.TextSizeSmall, theme.Text, login).Layout)),
						hspace(2),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.iconButton(gtx, x, "create-pr:reviewer-remove:"+login, u.icons.close, false, 18)
						}),
					)
				})
			})
		},
	)
}
