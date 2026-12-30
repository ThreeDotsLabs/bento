package uiview

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/isolation"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	isoBarW   unit.Dp = 7
	isoBarH   unit.Dp = 14
	isoBarGap unit.Dp = 2
)

type isoKind uint8

const (
	isoHeld isoKind = iota
	isoAside
	isoUntried
	isoLimit
	isoFail
	isoTrying
	isoToCome
	isoKinds
)

func isoCounted(v isolation.View) (n [isoKinds]int) {
	for i, c := range v.Run.Checks {
		switch {
		case v.Live && i == v.Now:
			n[isoTrying]++
		case !v.Shown[i]:
			n[isoToCome]++
		case c.Outcome.Bad():
			n[isoFail]++
		case c.Outcome == isolation.Limit:
			n[isoLimit]++
		case c.Outcome == isolation.Allowed:
			n[isoAside]++
		case c.Outcome == isolation.NotTried:
			n[isoUntried]++
		default:
			n[isoHeld]++
		}
	}
	return n
}

func isoCountWords(v isolation.View) string {
	n := isoCounted(v)
	var out []string
	say := func(k int, words string) {
		if k > 0 {
			out = append(out, itoa(k)+" "+words)
		}
	}
	say(n[isoHeld], "held")
	say(n[isoAside], "allowed")
	say(n[isoLimit], "it can't stop")
	say(n[isoFail], "failed")
	if v.Live {
		say(n[isoTrying]+n[isoToCome], "to go")
	} else {
		say(n[isoUntried]+n[isoTrying]+n[isoToCome], "not tried")
	}
	return strings.Join(out, ", ")
}

func isoKindColour(k isoKind) color.NRGBA {
	switch k {
	case isoHeld:
		return theme.StatusColor(core.Done)
	case isoLimit:
		return SbAmber()
	case isoFail:
		return theme.Danger
	case isoTrying:
		return theme.Accent
	case isoAside, isoUntried:
		return theme.TextFaint
	}
	return theme.BorderLight
}

func isoBar(gtx layout.Context, v isolation.View) layout.Dimensions {
	w, h, gap := gtx.Dp(isoBarW), gtx.Dp(isoBarH), gtx.Dp(isoBarGap)
	x := 0
	for k, n := range isoCounted(v) {
		for range n {
			kit.FillRoundRectAt(gtx, image.Rect(x, 0, x+w, h), isoKindColour(isoKind(k)), gtx.Dp(2))
			x += w + gap
		}
	}
	return layout.Dimensions{Size: image.Pt(max(x-gap, 0), h)}
}

func isoPage(u *kit.Kit, gtx layout.Context, st *IsolationRunState, p IsolationRunProps, v isolation.View) layout.Dimensions {
	var rows []layout.FlexChild
	add := func(gap unit.Dp, w layout.Widget) {
		if len(rows) > 0 {
			rows = append(rows, kit.Vspace(gap))
		}
		rows = append(rows, layout.Rigid(w))
	}
	waits := v.Live && (p.Run.Preparing != "" || p.Run.AtEnd)
	if p.Run.State != isolation.Failed || p.Run.Arrived() > 0 {
		add(0, func(gtx layout.Context) layout.Dimensions { return isoPageCounts(u, gtx, p, v, waits) })
	}
	if p.Run.State == isolation.Failed {
		add(14, func(gtx layout.Context) layout.Dimensions { return isoPageEnded(u, gtx, p, v) })
	}
	bad := v.Bad()
	for _, c := range bad {
		advice := p.Run.WhatToDo(c)
		if len(bad) > 1 {
			advice = ""
		}
		add(14, func(gtx layout.Context) layout.Dimensions { return isoPageBad(u, gtx, p, c, advice) })
	}
	if len(bad) > 1 {
		add(10, u.Area(p.ID+":advice", u.NoteColour(p.Run.WhatToDoAll(bad[0], len(bad)), theme.TextDim)))
	}
	if v.Limited() > 0 {
		add(14, func(gtx layout.Context) layout.Dimensions { return isoPageLimits(u, gtx, p, v) })
	}
	if len(p.Run.Checks) > 0 || p.Run.State == isolation.Failed || len(st.Beside) > 0 {
		add(14, func(gtx layout.Context) layout.Dimensions { return isoPageButtons(u, gtx, st, p, v) })
	}
	if isoLogShown(st, p) {
		add(10, func(gtx layout.Context) layout.Dimensions {
			return p.Output(gtx, p.ID+":log", isoOutput(p.Run), &st.Out)
		})
	}
	if st.Open && len(p.Run.Checks) > 0 {
		add(0, func(gtx layout.Context) layout.Dimensions { return isoList(u, gtx, p, v) })
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func isoPageCounts(u *kit.Kit, gtx layout.Context, p IsolationRunProps, v isolation.View, waits bool) layout.Dimensions {
	words := isoCountWords(v)
	if waits {
		words = ""
	}
	line := ""
	switch {
	case waits, p.Run.State == isolation.Stopped, words == "" && v.Live:
		line = v.Line(gtx.Now)
	case !v.Live && p.Run.State == isolation.Done:
		line = p.Run.Note
	}
	var rows []layout.FlexChild
	if len(p.Run.Checks) > 0 {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			parts := []layout.Widget{kit.LabelledBox(p.ID+":shield:"+isoToneName(v.Tone()), func(gtx layout.Context) layout.Dimensions { return isoBar(gtx, v) })}
			if words != "" {
				parts = append(parts, u.Area(p.ID+":counts", func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.Digits(theme.FontUI), theme.TextSize, theme.TextDim, words)
					l.MaxLines = 0
					return l.Layout(gtx)
				}))
			}
			return FlowRowMiddle(gtx, 12, 6, parts...)
		}))
	}
	if line != "" {
		if len(rows) > 0 {
			rows = append(rows, kit.Vspace(8))
		}
		rows = append(rows, layout.Rigid(u.Area(p.ID+":line", func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.Digits(theme.FontUI), theme.TextSize, theme.TextDim, line)
			l.MaxLines, l.LineHeightScale = 0, theme.Leading
			return l.Layout(gtx)
		})))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func isoSays(u *kit.Kit, gtx layout.Context, title, titleID, under, underID string, said layout.Widget) layout.Dimensions {
	rows := []layout.FlexChild{layout.Rigid(u.Area(titleID, func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUIBold, theme.TextSize, theme.Text, title)
		l.MaxLines, l.LineHeightScale = 0, theme.Leading
		return l.Layout(gtx)
	}))}
	if under != "" {
		rows = append(rows, kit.Vspace(1), layout.Rigid(u.Area(underID, u.NoteColour(under, theme.TextDim))))
	}
	if said != nil {
		rows = append(rows, kit.Vspace(10), layout.Rigid(said))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func isoPageBad(u *kit.Kit, gtx layout.Context, p IsolationRunProps, c isolation.Check, advice string) layout.Dimensions {
	title := strings.TrimSuffix(c.Means, ".")
	if title == "" {
		title = c.Try + " " + c.OutcomeWords()
	}
	id := p.ID + ":bad:" + c.ID
	var said layout.Widget
	if c.Place != "" {
		said = func(gtx layout.Context) layout.Dimensions {
			return u.TermBlock(gtx, kit.Term{ID: id + ":place", Lines: u.TermLabel(c.Place).Layout})
		}
	}
	return kit.LabelBox(gtx, id, func(gtx layout.Context) layout.Dimensions {
		return kit.LabelBox(gtx, id+":mark-bad", func(gtx layout.Context) layout.Dimensions {
			return isoSays(u, gtx, title, id+":title", advice, id+":text", said)
		})
	})
}

func isoPageEnded(u *kit.Kit, gtx layout.Context, p IsolationRunProps, v isolation.View) layout.Dimensions {
	r := p.Run
	_, line := r.ProgramSaid()
	var said layout.Widget
	if line != "" {
		said = func(gtx layout.Context) layout.Dimensions {
			by := r.By
			if r.Said == "" {
				by = ""
			}
			return kit.LabelBox(gtx, p.ID+":said", func(gtx layout.Context) layout.Dimensions {
				if by == "" {
					return u.NoteColour(line, theme.TextDim)(gtx)
				}
				l := u.SaidLine(line, 3)
				l.WrapPolicy = text.WrapWords
				return u.TermBlock(gtx, kit.Term{ID: p.ID + ":said-block", By: by, Lines: l.Layout})
			})
		}
	}
	title, id := r.Err, p.ID+":line"
	if title == "" {
		title, id = v.Title(), p.ID+":title"
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return isoSays(u, gtx, title, id, "", "", said)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			older := r.OlderServer()
			if older == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Top: 8}.Layout(gtx, u.Area(p.ID+":older", u.NoteColour(older, theme.TextDim)))
		}),
	)
}

func isoPageLimits(u *kit.Kit, gtx layout.Context, p IsolationRunProps, v isolation.View) layout.Dimensions {
	rows := []layout.FlexChild{layout.Rigid(u.Area(p.ID+":limits", u.Label(theme.FontUIBold, theme.TextSize, theme.Text, "The Mac sandbox can't stop").Layout)), kit.Vspace(4)}
	var first isolation.Check
	for _, c := range v.Listed() {
		if c.Outcome != isolation.Limit {
			continue
		}
		if first.ID == "" {
			first = c
		}
		id := p.ID + ":bad:" + c.ID
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return kit.LabelBox(gtx, id, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 3, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(kit.LabelledBox(id+":mark-limit", func(gtx layout.Context) layout.Dimensions {
							size := image.Pt(gtx.Dp(isoBarW), gtx.Dp(isoBarH))
							kit.FillRoundRectAt(gtx, image.Rectangle{Max: size}, isoKindColour(isoLimit), gtx.Dp(2))
							return layout.Dimensions{Size: size}
						})),
						kit.Hspace(10),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							l := u.Label(theme.FontUI, theme.TextSize, theme.Text, c.Try)
							l.MaxLines, l.LineHeightScale = 0, theme.Leading
							return l.Layout(gtx)
						}),
					)
				})
			})
		}))
	}
	rows = append(rows, kit.Vspace(4), layout.Rigid(u.Area(p.ID+":todo", u.NoteColour(p.Run.WhatToDo(first), theme.TextDim))))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func isoPageButtons(u *kit.Kit, gtx layout.Context, st *IsolationRunState, p IsolationRunProps, v isolation.View) layout.Dimensions {
	var out []layout.Widget
	button := func(b *widget.Clickable, id, words string, primary bool) {
		out = append(out, func(gtx layout.Context) layout.Dimensions { return u.Button(gtx, b, id, words, primary) })
	}
	r := p.Run
	if r.State == isolation.Failed && r.OlderServer() != "" && p.UpdateServer != nil {
		button(&st.UpdateServer, p.ID+":update-server", core.UpdateRemEnvLabel(r.On), true)
	}
	if v.Live && r.AtEnd && r.Preparing == "" && p.Update != nil {
		button(&st.Update, p.ID+":update", "Update "+r.On+"'s Server…", false)
	}
	if p.Settings != nil && IsolationOffersSettings(r, v) {
		button(&st.Settings, p.ID+":settings", "Change Sandbox…", len(v.Bad()) > 0)
	}
	if n := len(r.Checks); n > 0 && !(v.Live && (r.Preparing != "" || r.AtEnd)) {
		words := fmt.Sprintf("Show All %d", n)
		if st.Open {
			words = "Hide the Checks"
		}
		button(&st.More, p.ID+":more", words, false)
	}
	if r.State == isolation.Failed && r.Output != "" && p.Output != nil {
		words := "Show the Whole Log"
		if st.LogOpen {
			words = "Hide the Log"
		}
		button(&st.ShowLog, p.ID+":show-log", words, false)
	}
	out = append(out, st.Beside...)
	if p.Copy != nil && !v.Live && len(r.Checks)+len(r.Err) > 0 {
		button(&st.Copy, p.ID+":copy", "Copy Report", false)
	}
	return FlowRowMiddle(gtx, 8, 8, out...)
}

func IsolationOffersSettings(r isolation.Run, v isolation.View) bool {
	return r.Space != "" && (len(v.Bad()) > 0 || v.Limited() > 0)
}
