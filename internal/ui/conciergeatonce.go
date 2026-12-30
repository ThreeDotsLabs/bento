package ui

import (
	"time"

	"gioui.org/layout"
	"gioui.org/op/paint"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
)

func (u *UI) atOnceLive(now time.Time) (core.Notice, bool) {
	for _, n := range u.state.Notices {
		if n.Kind == core.AtOnceNoticeKind && !n.Hidden && (n.Held || n.Until.IsZero() || now.Before(n.Until)) {
			return n, true
		}
	}
	return core.Notice{}, false
}

func (u *UI) atOnceInColumn(n core.Notice) bool {
	return n.Kind == core.AtOnceNoticeKind && u.atOnceDrawn != 0 && u.atOnceDrawn+1 >= u.frameN
}

func (u *UI) ConciergeAtOnce(gtx layout.Context) layout.Dimensions {
	n, live := u.atOnceLive(gtx.Now)
	rec := u.state.Concierge.AtOnce
	if !live && rec == nil {
		return layout.Dimensions{}
	}
	return layout.UniformInset(8).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if live {
			u.atOnceDrawn = u.frameN
			return u.atOnceLiveLine(gtx, n)
		}
		return u.atOnceRecordLine(gtx, *rec)
	})
}

func (u *UI) atOnceLiveLine(gtx layout.Context, n core.Notice) layout.Dimensions {
	b := u.noticeButtons(n.ID)
	p, _ := u.Progress(gtx, &b.Arr)
	fade := paint.PushOpacity(gtx.Ops, p)
	dims := u.overBalloon(gtx, b, func(gtx layout.Context) layout.Dimensions {
		return u.noticeLookDraw(gtx, n)
	})
	fade.Pop()
	if over := b.Over.Hovered(); over != b.Hovered && timed(n) {
		b.Hovered = over
		u.sink.Push(core.HoverNotice{ID: n.ID, Hover: over, At: gtx.Now})
	}
	return dims
}

func (u *UI) atOnceRecordLine(gtx layout.Context, rec core.AtOnceRecord) layout.Dimensions {
	what, line := rec.Words()
	r := asksheet.Result{ID: "concierge-at-once", What: what, Line: line,
		Dots: []asksheet.Item{{ID: "show-history", Label: "Show in History"}}}
	if rec.Undone {
		r.Mark = asksheet.ResultNo
	} else if label := u.restartsLabel([]core.ID{rec.Change}, ""); label != "" {
		r.Next = []asksheet.Action{{ID: "restart-agents", Label: label}}
	}
	var press asksheet.ResultPress
	dims := asksheet.ResultFrame(&u.Kit, gtx, func(gtx layout.Context) layout.Dimensions {
		d, p := u.Sheets.ResultOf(r.ID).Layout(u.MenusOf(), gtx, &r)
		press = p
		return d
	})
	if press.Dots == "show-history" {
		u.RunCommand(rec.History())
	}
	if press.Next == "restart-agents" {
		u.openRestarts([]core.ID{rec.Change}, "")
	}
	return dims
}
