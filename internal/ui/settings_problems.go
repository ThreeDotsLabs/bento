package ui

import (
	"fmt"
	"image"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type fieldProblem struct {
	page settingsPage
	id   string
	why  string
}

func sizeProblem(text string, lo, hi int) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	if n, err := strconv.ParseFloat(text, 64); err != nil || n < float64(lo) || n > float64(hi) {
		return fmt.Sprintf("A size is from %d to %d.", lo, hi)
	}
	return ""
}

func countProblem(text, what string) string {
	if n, err := strconv.Atoi(strings.TrimSpace(text)); err != nil || n < 1 {
		return "A number of " + what + ", 1 or more."
	}
	return ""
}

func pointsOf(text string) (int, bool) {
	n, err := strconv.Atoi(strings.ReplaceAll(strings.TrimSpace(text), "−", "-"))
	if err != nil {
		return 0, false
	}
	if n > 0 {
		n = -n
	}
	return n, n <= -1 && n >= core.MinReviewPoints
}

func (u *UI) settingsProblems() []fieldProblem {
	s := &u.settings
	var out []fieldProblem
	add := func(p settingsPage, id, why string) {
		if why != "" {
			out = append(out, fieldProblem{page: p, id: id, why: why})
		}
	}
	lo, hi := core.MinTerminalFontSize, core.MaxTerminalFontSize
	add(pageTerminal, "settings:font-size", sizeProblem(s.termSize.Text(), lo, hi))
	ed := &s.editor
	add(pageEditor, "settings:editor-font-size", sizeProblem(ed.size.Text(), lo, hi))
	if ed.mdAuto.Value {
		text := strings.ReplaceAll(strings.TrimSpace(ed.mdStep.Text()), "−", "-")
		if n, err := strconv.Atoi(text); text != "" && (err != nil || n < -core.MDSizeStepMax || n > core.MDSizeStepMax) {
			add(pageEditor, "settings:editor-md-size-step", fmt.Sprintf("From −%d to +%d pixels.", core.MDSizeStepMax, core.MDSizeStepMax))
		}
	} else if text := strings.TrimSpace(ed.mdSize.Text()); text != "" || ed.mdAutoWas == ed.mdAuto.Value {
		if n, err := strconv.Atoi(text); err != nil || n < core.MDSizeMin || n > core.MDSizeMax {
			add(pageEditor, "settings:editor-md-size", fmt.Sprintf("A size is from %d to %d pixels.", core.MDSizeMin, core.MDSizeMax))
		}
	}
	add(pageDiff, "settings:diff-font-size", sizeProblem(s.diffSize.Text(), lo, hi))
	if s.review.group == core.GroupAbove {
		add(pageReview, "settings:review-above", countProblem(s.review.above.Text(), "files"))
	}
	for _, rule := range review.Rules {
		if s.review.rules[rule].Effect != review.EffectLower {
			continue
		}
		if _, ok := pointsOf(s.review.points[rule].Text()); !ok {
			add(pageReview, "settings:review-points:"+string(rule), fmt.Sprintf("Points are from −1 to −%d.", -core.MinReviewPoints))
		}
	}
	if s.fresh.behind == core.BehindAbove {
		add(pageWorktrees, "settings:fresh-above", countProblem(s.fresh.above.Text(), "commits"))
	}
	if _, ok := s.usage.command(); !ok {
		add(pageUsage, "settings:usage-warn", "Warn must be below Alert, both from 1 to 100.")
	}
	return out
}

func (s *settingsState) noteProblems(list []fieldProblem) {
	s.bad, s.badPages = map[string]string{}, nil
	for _, p := range list {
		s.bad[p.id] = p.why
		if n := len(s.badPages); n == 0 || s.badPages[n-1] != p.page {
			s.badPages = append(s.badPages, p.page)
		}
	}
}

func (s *settingsState) invalid(p settingsPage) bool {
	for _, b := range s.badPages {
		if b == p {
			return true
		}
	}
	return false
}

func (s *settingsState) problemCount() string {
	switch n := len(s.badPages); n {
	case 0:
		return ""
	case 1:
		return pageName(s.badPages[0]) + " has a value to fix"
	default:
		return strconv.Itoa(n) + " pages have a value to fix"
	}
}

func (u *UI) invalidMark(gtx layout.Context, id string) layout.Dimensions {
	return labelledBox("settings-invalid:"+id, func(gtx layout.Context) layout.Dimensions {
		d := gtx.Dp(6)
		fillEllipse(gtx, image.Rectangle{Max: image.Pt(d, d)}, theme.Danger)
		return layout.Dimensions{Size: image.Pt(d, d)}
	})(gtx)
}

func (u *UI) pageMark(gtx layout.Context, p settingsPage, id string) layout.Dimensions {
	s := &u.settings
	switch {
	case s.invalid(p):
		return u.invalidMark(gtx, id)
	case s.changed[p]:
		return u.changedMark(gtx, id)
	}
	return layout.Dimensions{}
}

func (u *UI) problemLine(id string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		why := u.settings.bad[id]
		if why == "" {
			return layout.Dimensions{}
		}
		return layout.Inset{Top: 4}.Layout(gtx, u.area("settings-problem:"+id, u.noteColour(why, theme.Danger)))
	}
}

func (u *UI) checkedField(id, label string, ed *widget.Editor, placeholder string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if label == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Bottom: 4}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, label).Layout)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.inputBox(gtx, u.fieldBorder(gtx, id, ed), theme.Bg, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					es := u.editor(ed, placeholder)
					es.Font = theme.FontMono
					es.TextSize = theme.TextSize
					es.Color = theme.Text
					es.HintColor = theme.TextFaint
					es.SelectionColor = theme.TextSelection
					return u.area(id, es.Layout)(gtx)
				})
			}),
			layout.Rigid(u.problemLine(id)),
		)
	}
}

func (u *UI) textAreaField(id, label string, ed *widget.Editor, placeholder string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Bottom: 4}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, label).Layout)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				border := u.fieldBorder(gtx, id, ed)
				return layout.Background{}.Layout(gtx,
					func(gtx layout.Context) layout.Dimensions {
						r := image.Rectangle{Max: gtx.Constraints.Min}
						fillRoundRect(gtx, r.Max, theme.Bg, gtx.Dp(theme.Radius))
						u.strokes.rrect(gtx, r, gtx.Dp(theme.Radius), 1, border)
						return layout.Dimensions{Size: r.Max}
					},
					func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 8, Right: 8, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							es := u.editor(ed, placeholder)
							es.Font = theme.FontUI
							es.TextSize = theme.TextSize
							es.Color = theme.Text
							es.HintColor = theme.TextFaint
							es.SelectionColor = theme.TextSelection
							return u.area(id, es.Layout)(gtx)
						})
					},
				)
			}),
			layout.Rigid(u.problemLine(id)),
		)
	}
}

func (u *UI) fieldBorder(gtx layout.Context, id string, ed *widget.Editor) colour {
	switch {
	case u.settings.bad[id] != "":
		return theme.Danger
	case gtx.Source.Focused(ed):
		return theme.Accent
	}
	return theme.BorderLight
}
