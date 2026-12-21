package codeview

import (
	"fmt"
	"image"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/editor/buffer"
	"github.com/ThreeDotsLabs/bento/internal/editor/highlight"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	waitShowAfter  = 300 * time.Millisecond
	waitSayWho     = 3 * time.Second
	waitStartUsual = 60 * time.Second
)

type askWait struct {
	what  string
	at    buffer.Pos
	asked time.Time
	now   bool
	usual string
}

type askFail struct {
	title, body string
	at          buffer.Pos
	version     uint64
	caret       buffer.Pos
	retry       func()
	again       widget.Clickable
	log         widget.Clickable
	close       widget.Clickable
}

func (v *EditorPane) waitOf(u *CodeView, st *EditorState) (askWait, bool) {
	switch {
	case st.nav != nil && !st.navMovedOn():
		n := st.nav
		what := st.NavText()
		if n.link != "" {
			what = "Opening the link…"
		}
		usual := n.kind.String()
		return askWait{what: what, at: n.at, asked: n.asked, now: n.byClick || (!n.again.IsZero() && u.Now().Sub(n.again) < time.Second), usual: usual}, true
	case st.docs != nil && st.docs.byKey && !st.docs.done:
		return askWait{what: "Getting documentation…", at: st.docs.word.Start, asked: st.docs.asked, usual: "hover"}, true
	case st.format != nil:
		return askWait{what: "Reformatting…", at: st.format.at, asked: st.format.asked, usual: "format"}, true
	}
	return askWait{}, false
}

func (u *CodeView) waitWords(st *EditorState, w askWait, now time.Time) (title, rest string, offerRestart bool) {
	s := u.LangStatus(st)
	name := serverName(s)
	if w := serverWhere(s); w != "" {
		name += " " + w
	}
	took := now.Sub(w.asked)
	switch s.State {
	case "starting", "locating", "installing":
		return "Waiting for " + name + " to start", clockOf(took), took >= waitStartUsual
	case "loading":
		rest := clockOf(took)
		if d := strings.TrimSpace(s.Detail); d != "" && len(d) < 60 {
			rest = d + " · " + rest
		}
		return name + " is loading the project", rest, false
	}
	if took < waitSayWho {
		return w.what, "", false
	}
	rest = name + " has not answered for " + clockOf(took)
	usual := core.StepWait{Since: w.asked, Typical: u.LangSrc.UsualAnswer(st.Wt, st.Path, w.usual)}
	if when := core.WaitWhen(usual, now); when != "" {
		rest += " · " + when
	}
	return w.what, rest + " · Esc stops", false
}

func clockOf(d time.Duration) string {
	sec := int(d / time.Second)
	return fmt.Sprintf("%d:%02d", sec/60, sec%60)
}

func (v *EditorPane) failAt(u *CodeView, st *EditorState, req navRequest, title, body string) {
	if st.Buf == nil {
		return
	}
	st.fail = &askFail{title: title, body: body, at: req.at, version: st.Buf.Version(), caret: st.Caret(),
		retry: func() { v.navigate(u, st, req.kind, req.at, req.inFile) }}
	if req.link != "" {
		link := req.link
		st.fail.retry = func() { v.openDocLink(u, st, core.Worktree{ID: st.Wt}, link) }
	}
}

func (v *EditorPane) failDocs(u *CodeView, st *EditorState, w buffer.Range, errMsg string) {
	if st.Buf == nil {
		return
	}
	st.fail = &askFail{title: "Could not get the documentation", body: errMsg, at: w.Start, version: st.Buf.Version(), caret: st.Caret(),
		retry: func() { v.askDocs(u, st, w, true) }}
}

func (st *EditorState) failGone() bool {
	f := st.fail
	return st.Buf == nil || st.Buf.Version() != f.version || st.Caret() != f.caret
}

func (v *EditorPane) waitKey(u *CodeView, st *EditorState) bool {
	switch {
	case st.nav != nil:
		st.dropNav()
	case st.docs != nil && st.docs.byKey && !st.docs.done:
		u.LangSrc.CancelAsk(st.docs.id)
		u.LangSrc.CancelAsk(st.docs.implID)
		st.closeDocs()
	case st.format != nil:
		if st.format.sent {
			u.LangSrc.CancelAsk(st.format.id)
		}
		st.format = nil
	case st.fail != nil:
		st.fail = nil
	default:
		return false
	}
	return true
}

func (v *EditorPane) drawWait(u *CodeView, gtx layout.Context, st *EditorState, size image.Point) {
	box, dims, at, ok := v.waitBox(u, gtx, st, image.Pt(max(size.X-st.GutterW-gtx.Dp(8), gtx.Dp(160)), size.Y))
	if !ok || at.Line >= st.Buf.LineCount() {
		return
	}
	word := v.pointAt(st, at)
	gap := gtx.Dp(2)
	y := word.Y + v.lineHeight(st, at.Line) + gap
	if y+dims.Size.Y > size.Y && word.Y-dims.Size.Y-gap >= 0 {
		y = word.Y - dims.Size.Y - gap
	}
	x := max(min(word.X, size.X-dims.Size.X-gtx.Dp(8)), 0)
	off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
	box.Add(gtx.Ops)
	off.Pop()
}

func (v *EditorPane) waitBox(u *CodeView, gtx layout.Context, st *EditorState, maxSize image.Point) (op.CallOp, layout.Dimensions, buffer.Pos, bool) {
	if st == nil || st.Buf == nil || u.LangSrc == nil {
		return op.CallOp{}, layout.Dimensions{}, buffer.Pos{}, false
	}
	if st.fail != nil && st.failGone() {
		st.fail = nil
	}
	w, out := v.waitOf(u, st)
	if out && !w.now && gtx.Now.Sub(w.asked) < waitShowAfter {
		u.WakeAt(w.asked.Add(waitShowAfter))
		out = false
	}
	if !out && st.fail == nil {
		return op.CallOp{}, layout.Dimensions{}, buffer.Pos{}, false
	}
	var at buffer.Pos
	var dims layout.Dimensions
	rec := op.Record(gtx.Ops)
	mgtx := gtx
	mgtx.Constraints = layout.Constraints{Max: maxSize}
	if out {
		at = w.at
		title, rest, restart := u.waitWords(st, w, gtx.Now)
		u.WakeAt(gtx.Now.Truncate(time.Second).Add(time.Second))
		dims = v.waitLine(u, mgtx, st, title, rest, restart)
	} else {
		at = st.fail.at
		dims = v.failLine(u, mgtx, st)
	}
	return rec.Stop(), dims, at, dims.Size != (image.Point{})
}

func (v *EditorPane) waitLine(u *CodeView, gtx layout.Context, st *EditorState, title, rest string, restart bool) layout.Dimensions {
	if restart {
		if st.waitRestart.Clicked(gtx) {
			u.LangSrc.RestartServer(st.Wt, st.Path)
		}
		if st.waitLog.Clicked(gtx) {
			u.Sink().Push(core.LangServerAction{Op: core.LangServerShowLog, WorktreeID: st.Wt, Path: st.Path})
		}
	}
	return u.Surface(gtx, 4, u.Area("editor:wait", func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 4, Bottom: 4, Left: 8, Right: 9}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			row := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Right: 6}.Layout(gtx, u.Loader(theme.TextDim, uiview.LoaderSmall))
				}),
				layout.Rigid(u.Area("editor:wait:title", u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, title).Layout)),
			}
			if rest != "" {
				row = append(row, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 6}.Layout(gtx, u.Area("editor:wait:body", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "· "+rest).Layout))
				}))
			}
			if restart {
				row = append(row,
					layout.Rigid(v.lineButton(u, &st.waitRestart, "editor:wait-restart", "Restart")),
					layout.Rigid(v.lineButton(u, &st.waitLog, "editor:wait-log", "Show Log")))
			}
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
		})
	}))
}

func (v *EditorPane) failLine(u *CodeView, gtx layout.Context, st *EditorState) layout.Dimensions {
	f := st.fail
	if f.again.Clicked(gtx) && f.retry != nil {
		retry := f.retry
		st.fail = nil
		retry()
		return layout.Dimensions{}
	}
	if f.log.Clicked(gtx) {
		u.Sink().Push(core.LangServerAction{Op: core.LangServerShowLog, WorktreeID: st.Wt, Path: st.Path})
	}
	if f.close.Clicked(gtx) {
		st.fail = nil
		return layout.Dimensions{}
	}
	return u.Surface(gtx, 4, u.Area("editor:wait-failed", func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 4, Bottom: 4, Left: 9, Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			row := []layout.FlexChild{
				layout.Rigid(u.Area("editor:wait:title", u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, f.title).Layout)),
			}
			if f.body != "" {
				row = append(row, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 6}.Layout(gtx, u.Area("editor:wait:body", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, f.body).Layout))
				}))
			}
			if f.retry != nil {
				row = append(row, layout.Rigid(v.lineButton(u, &f.again, "editor:wait-again", "Try Again")))
			}
			if u.LangStatus(st).Log != "" {
				row = append(row, layout.Rigid(v.lineButton(u, &f.log, "editor:wait-log", "Show Log")))
			}
			row = append(row, layout.Rigid(v.lineButton(u, &f.close, "editor:wait-close", "×")))
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, row...)
		})
	}))
}

func (v *EditorPane) lineButton(u *CodeView, c *widget.Clickable, id, label string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return c.Layout(gtx, u.Area(id, func(gtx layout.Context) layout.Dimensions {
				rec := op.Record(gtx.Ops)
				dims := layout.Inset{Left: 4, Right: 4, Top: 1, Bottom: 1}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeNote, theme.Accent, label).Layout)
				call := rec.Stop()
				switch {
				case c.Pressed():
					kit.FillRoundRect(gtx, dims.Size, theme.Pressed, kit.ButtonRadius(gtx))
				case c.Hovered():
					kit.FillRoundRect(gtx, dims.Size, theme.Hover, kit.ButtonRadius(gtx))
				}
				call.Add(gtx.Ops)
				return dims
			}))
		})
	}
}

func (v *EditorPane) WaitForTest(u *CodeView, st *EditorState, now time.Time) string {
	if w, ok := v.waitOf(u, st); ok {
		if !w.now && now.Sub(w.asked) < waitShowAfter {
			return ""
		}
		title, rest, _ := u.waitWords(st, w, now)
		if rest != "" {
			return title + " · " + rest
		}
		return title
	}
	if st.fail != nil && !st.failGone() {
		if st.fail.body != "" {
			return st.fail.title + " · " + st.fail.body
		}
		return st.fail.title
	}
	return ""
}

func (v *EditorPane) SemanticSpansForTest(u *CodeView, st *EditorState) [][]highlight.Span {
	return v.semanticSpans(u, st)
}
