package settingsview

import (
	"fmt"
	"image"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type FieldProblem struct {
	Page uiview.SettingsPage
	ID   string
	Why  string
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

func (u *SettingsView) settingsProblems() []FieldProblem {
	s := &u.Settings
	var out []FieldProblem
	add := func(p uiview.SettingsPage, id, why string) {
		if why != "" {
			out = append(out, FieldProblem{Page: p, ID: id, Why: why})
		}
	}
	lo, hi := core.MinTerminalFontSize, core.MaxTerminalFontSize
	add(uiview.PageTerminal, "settings:font-size", sizeProblem(s.termSize.Text(), lo, hi))
	ed := &s.Editor
	add(uiview.PageEditor, "settings:editor-font-size", sizeProblem(ed.Size.Text(), lo, hi))
	if ed.MdAuto.Value {
		text := strings.ReplaceAll(strings.TrimSpace(ed.MdStep.Text()), "−", "-")
		if n, err := strconv.Atoi(text); text != "" && (err != nil || n < -core.MDSizeStepMax || n > core.MDSizeStepMax) {
			add(uiview.PageEditor, "settings:editor-md-size-step", fmt.Sprintf("From −%d to +%d pixels.", core.MDSizeStepMax, core.MDSizeStepMax))
		}
	} else if text := strings.TrimSpace(ed.MdSize.Text()); text != "" || ed.MdAutoWas == ed.MdAuto.Value {
		if n, err := strconv.Atoi(text); err != nil || n < core.MDSizeMin || n > core.MDSizeMax {
			add(uiview.PageEditor, "settings:editor-md-size", fmt.Sprintf("A size is from %d to %d pixels.", core.MDSizeMin, core.MDSizeMax))
		}
	}
	add(uiview.PageDiff, "settings:diff-font-size", sizeProblem(s.diffSize.Text(), lo, hi))
	if s.review.group == core.GroupAbove {
		add(uiview.PageReview, "settings:review-above", countProblem(s.review.above.Text(), "files"))
	}
	for _, rule := range review.Rules {
		if s.review.rules[rule].Effect != review.EffectLower {
			continue
		}
		if _, ok := pointsOf(s.review.points[rule].Text()); !ok {
			add(uiview.PageReview, "settings:review-points:"+string(rule), fmt.Sprintf("Points are from −1 to −%d.", -core.MinReviewPoints))
		}
	}
	if s.fresh.behind == core.BehindAbove {
		add(uiview.PageWorktrees, "settings:fresh-above", countProblem(s.fresh.above.Text(), "commits"))
	}
	if _, ok := s.Usage.command(); !ok {
		add(uiview.PageUsage, "settings:usage-warn", "Warn must be below Alert, both from 1 to 100.")
	}
	out = append(out, s.Usage.Budgets.Problems()...)
	return out
}

func (s *SettingsState) noteProblems(list []FieldProblem) {
	s.bad, s.badPages = map[string]string{}, nil
	for _, p := range list {
		s.bad[p.ID] = p.Why
		if n := len(s.badPages); n == 0 || s.badPages[n-1] != p.Page {
			s.badPages = append(s.badPages, p.Page)
		}
	}
}

func (s *SettingsState) invalid(p uiview.SettingsPage) bool {
	for _, b := range s.badPages {
		if b == p {
			return true
		}
	}
	return false
}

func (s *SettingsState) problemCount() string {
	switch n := len(s.badPages); n {
	case 0:
		return ""
	case 1:
		return uiview.PageName(s.badPages[0]) + " has a value to fix"
	default:
		return strconv.Itoa(n) + " pages have a value to fix"
	}
}

func (u *SettingsView) invalidMark(gtx layout.Context, id string) layout.Dimensions {
	return kit.LabelledBox("settings-invalid:"+id, func(gtx layout.Context) layout.Dimensions {
		d := gtx.Dp(6)
		kit.FillEllipse(gtx, image.Rectangle{Max: image.Pt(d, d)}, theme.Danger)
		return layout.Dimensions{Size: image.Pt(d, d)}
	})(gtx)
}

func (u *SettingsView) pageMark(gtx layout.Context, p uiview.SettingsPage, id string) layout.Dimensions {
	s := &u.Settings
	switch {
	case s.invalid(p):
		return u.invalidMark(gtx, id)
	case s.changed[p]:
		return u.changedMark(gtx, id)
	}
	return layout.Dimensions{}
}

func (u *SettingsView) problemLine(id string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		why := u.Settings.bad[id]
		if why == "" {
			return layout.Dimensions{}
		}
		return layout.Inset{Top: 4}.Layout(gtx, u.Area("settings-problem:"+id, u.NoteColour(why, theme.Danger)))
	}
}

func (u *SettingsView) checkedField(id, label string, ed *widget.Editor, placeholder string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if label == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Bottom: 4}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, label).Layout)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.InputBox(gtx, u.fieldBorder(gtx, id, ed), theme.Bg, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					es := u.Editor(ed, placeholder)
					es.Font = theme.FontMono
					es.TextSize = theme.TextSize
					es.Color = theme.Text
					es.HintColor = theme.TextFaint
					es.SelectionColor = theme.TextSelection
					return u.Area(id, es.Layout)(gtx)
				})
			}),
			layout.Rigid(u.problemLine(id)),
		)
	}
}

func (u *SettingsView) textAreaField(id, label string, ed *widget.Editor, placeholder string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if label == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Bottom: 4}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, label).Layout)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				border := u.fieldBorder(gtx, id, ed)
				return layout.Background{}.Layout(gtx,
					func(gtx layout.Context) layout.Dimensions {
						r := image.Rectangle{Max: gtx.Constraints.Min}
						kit.FillRoundRect(gtx, r.Max, theme.Bg, gtx.Dp(theme.Radius))
						u.Strokes.Rrect(gtx, r, gtx.Dp(theme.Radius), 1, border)
						return layout.Dimensions{Size: r.Max}
					},
					func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 8, Right: 8, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							es := u.Editor(ed, placeholder)
							es.Font = theme.FontUI
							es.TextSize = theme.TextSize
							es.Color = theme.Text
							es.HintColor = theme.TextFaint
							es.SelectionColor = theme.TextSelection
							return u.Area(id, es.Layout)(gtx)
						})
					},
				)
			}),
			layout.Rigid(u.problemLine(id)),
		)
	}
}

func (u *SettingsView) fieldBorder(gtx layout.Context, id string, ed *widget.Editor) kit.Colour {
	switch {
	case u.Settings.bad[id] != "":
		return theme.Danger
	case gtx.Source.Focused(ed):
		return theme.Accent
	}
	return theme.BorderLight
}
