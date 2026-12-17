package codeview

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const problemRest = 350 * time.Millisecond

type problemPointer struct {
	on    bool
	at    image.Point
	since time.Time
}

func (st *EditorState) pointerMoved(pt image.Point, now time.Time) {
	if st.probe.on && st.probe.at == pt {
		return
	}
	st.probe = problemPointer{on: true, at: pt, since: now}
}

func ProblemColour(s lang.Severity) color.NRGBA {
	switch s {
	case lang.Error:
		return theme.Danger
	case lang.Warning:
		return theme.Caution
	}
	return theme.Accent
}

func (v *EditorPane) readProblems(u *CodeView, st *EditorState) {
	var list []lang.Diagnostic
	if u.LangSrc != nil && st.Buf != nil && st.docOpen {
		list = u.LangSrc.Diagnostics(st.Wt, st.Path)
	}
	if len(list) == len(st.problemsOf) && (len(list) == 0 || &list[0] == &st.problemsOf[0]) {
		return
	}
	st.problemsOf, st.problems = list, nil
	for _, d := range list {
		if d.Severity > lang.Info || d.Line < 0 {
			continue
		}
		if st.problems == nil {
			st.problems = map[int][]lang.Diagnostic{}
		}
		st.problems[d.Line] = append(st.problems[d.Line], d)
	}
}

func problemCols(d lang.Diagnostic, text []rune) (from, to int) {
	from, to = min(d.Col, len(text)), min(d.EndCol, len(text))
	if d.EndLine > d.Line {
		to = len(text)
	}
	for from < to && (text[from] == ' ' || text[from] == '\t') {
		from++
	}
	if to <= from {
		to = from + 1
		if from >= len(text) && from > 0 {
			from, to = len(text)-1, len(text)
		}
	}
	return from, to
}

func drawWave(gtx layout.Context, r image.Rectangle, c color.NRGBA) {
	step, high := float32(max(gtx.Dp(2), 2)), float32(max(gtx.Dp(2), 2))
	thick := float32(max(gtx.Dp(1), 1))
	base := float32(r.Max.Y) - thick
	defer clip.Rect{Min: image.Pt(r.Min.X, r.Min.Y), Max: r.Max}.Push(gtx.Ops).Pop()
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(f32.Pt(float32(r.Min.X), base))
	up := true
	for x := float32(r.Min.X); x < float32(r.Max.X); {
		x += step
		y := base
		if up {
			y -= high
		}
		p.LineTo(f32.Pt(x, y))
		up = !up
	}
	paint.FillShape(gtx.Ops, c, clip.Stroke{Path: p.End(), Width: thick}.Op())
}

func (v *EditorPane) drawProblemMark(gtx layout.Context, list []lang.Diagnostic, line, x0, y int, beside bool) {
	d := gtx.Dp(7)
	x, cy := x0+(gtx.Dp(gutterIcon)-d)/2, y+(v.CellH-d)/2
	if beside {
		d = gtx.Dp(5)
		x, cy = x0+gtx.Dp(gutterIcon)-d, y+v.CellH-d-gtx.Dp(1)
	}
	r := image.Rect(x, cy, x+d, cy+d)
	kit.FillEllipse(gtx, r, ProblemColour(list[0].Severity))
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	kit.SemanticArea(gtx, fmt.Sprintf("editor:problem-mark:%d:%s", line+1, list[0].Severity))
}

func (v *EditorPane) problemsAt(st *EditorState, pt image.Point) []lang.Diagnostic {
	if len(st.problems) == 0 || v.CellH == 0 {
		return nil
	}
	line := v.lineAt(st, pt.Y+st.ScrollY)
	list := st.problems[line]
	if len(list) == 0 || pt.Y+st.ScrollY >= v.LineTop(st, line)+v.lineHeight(st, line) {
		return nil
	}
	if pt.X < st.GutterW {
		if pt.X < st.GutterW-v.marksWidth {
			return nil
		}
		return list
	}
	at := v.posAt(st, image.Pt(pt.X-v.CellW/2, pt.Y)).Col
	text := []rune(st.Buf.Line(line))
	var on []lang.Diagnostic
	for _, d := range list {
		if from, to := problemCols(d, text); at >= from && at < to {
			on = append(on, d)
		}
	}
	return on
}

const problemsSaid = 3

func (v *EditorPane) drawProblemWords(u *CodeView, gtx layout.Context, st *EditorState, size image.Point) {
	if !st.probe.on || st.plus.dragging || u.Modal() != "" {
		return
	}
	on := v.problemsAt(st, st.probe.at)
	if len(on) == 0 {
		return
	}
	if due := st.probe.since.Add(problemRest); gtx.Now.Before(due) {
		u.WakeAt(due)
		return
	}
	rec := op.Record(gtx.Ops)
	mgtx := gtx
	mgtx.Constraints = layout.Constraints{Max: image.Pt(min(gtx.Dp(560), size.X-gtx.Dp(16)), size.Y)}
	var rows []layout.FlexChild
	for i, d := range on[:min(len(on), problemsSaid)] {
		if i > 0 {
			rows = append(rows, kit.Vspace(6))
		}
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeNote, ProblemColour(d.Severity), d.Severity.String()).Layout),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, " · "+d.Source).Layout))
		}), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSize, theme.Text, d.Message)
			l.MaxLines = 8
			return l.Layout(gtx)
		}))
	}
	if more := len(on) - problemsSaid; more > 0 {
		rows = append(rows, kit.Vspace(6), layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, fmt.Sprintf("and %d more", more)).Layout))
	}
	dims := u.Surface(mgtx, 4, u.Area("editor:problem", func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 6, Bottom: 7, Left: 10, Right: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		})
	}))
	box := rec.Stop()
	line := v.lineAt(st, st.probe.at.Y+st.ScrollY)
	top := v.LineTop(st, line) - st.ScrollY
	gap := gtx.Dp(unit.Dp(4))
	y := top - dims.Size.Y - gap
	if y < 0 {
		y = top + v.lineHeight(st, line) + gap
	}
	x := max(min(max(st.probe.at.X, st.GutterW), size.X-dims.Size.X-gap), 0)
	off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	box.Add(gtx.Ops)
	off.Pop()
}

func ProblemsWord(s lang.Status) (string, lang.Severity) {
	switch {
	case s.Code.Errors > 0:
		return kit.Plural(s.Code.Errors, "error", "errors"), lang.Error
	case s.Code.Warnings > 0:
		return kit.Plural(s.Code.Warnings, "warning", "warnings"), lang.Warning
	}
	return "", 0
}

func (u *CodeView) ShowCodeProblems(st *EditorState) {
	if u.LangSrc == nil {
		return
	}
	s := u.LangStatus(st)
	list := u.LangSrc.WorktreeDiagnostics(st.Wt, st.Path)
	if len(list) == 0 {
		if s.Server == "" {
			u.editorSaid("No problems to show", "bento runs no language server for this file.")
			return
		}
		u.editorSaid("No problems in the code", s.Server+" says no error or warning in what it has checked.")
		return
	}
	name := ""
	if sp, ok := u.State().SpaceOfWorktree(st.Wt); ok {
		name = sp.Name
	}
	u.ShowProblems(strings.TrimSuffix("Problems · "+name, " · "), list)
}
