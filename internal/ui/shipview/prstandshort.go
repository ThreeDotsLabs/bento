package shipview

import (
	"image"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type placeLink struct {
	Click          *widget.Clickable
	ID, Label, Tip string
}

func (u *ShipView) placeLinks(gtx layout.Context, id string, links []placeLink, end layout.Widget) layout.Dimensions {
	row := make([]layout.FlexChild, 0, 2*len(links))
	for i, l := range links {
		if i > 0 {
			row = append(row, kit.Hspace(18))
		}
		row = append(row, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			at := id + ":" + l.ID
			link := func(gtx layout.Context) layout.Dimensions {
				return u.LinkWith(gtx, l.Click, at, l.Label, theme.TextSize, theme.TextDim, theme.Text, theme.Text)
			}
			if l.Tip == "" {
				return link(gtx)
			}
			return u.TextTip(gtx, at, l.Tip, link)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 7}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return placesLine(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, row...)
				}, end)
			})
		}),
		layout.Rigid(kit.Hline(theme.BorderLight)),
	)
}

func placesLine(gtx layout.Context, places, end layout.Widget) layout.Dimensions {
	width, h, gap := gtx.Constraints.Max.X, gtx.Dp(theme.ControlSheetH), gtx.Dp(theme.Pad)
	gtx.Constraints.Min = image.Point{}
	m := op.Record(gtx.Ops)
	pd := places(gtx)
	drawn := m.Stop()
	var ed layout.Dimensions
	var ending op.CallOp
	if end != nil {
		m = op.Record(gtx.Ops)
		ed = end(gtx)
		ending = m.Stop()
	}
	h = max(h, pd.Size.Y, ed.Size.Y)
	py, ey := (h-pd.Size.Y)/2, (h-ed.Size.Y)/2
	if ed.Size.X > 0 && pd.Size.X+gap+ed.Size.X > width {
		py, ey = 0, pd.Size.Y+gap
		h = ey + ed.Size.Y
	}
	at := op.Offset(image.Pt(0, py)).Push(gtx.Ops)
	drawn.Add(gtx.Ops)
	at.Pop()
	if end != nil {
		at = op.Offset(image.Pt(width-ed.Size.X, ey)).Push(gtx.Ops)
		ending.Add(gtx.Ops)
		at.Pop()
	}
	return layout.Dimensions{Size: image.Pt(width, h)}
}

type shortStanding struct {
	Kind        kit.NoticeKind
	Title, Text string
	Checks      bool
}

func shortStandingOf(now time.Time, d forge.Detail, w forge.Words) shortStanding {
	st := forge.StandingWith(d, w)
	when := func(at time.Time) string {
		if at.IsZero() {
			return ""
		}
		return ", " + uiview.Ago(now, at)
	}
	switch d.PR.State {
	case "MERGED":
		by, at := mergedBy(d)
		title := "Merged"
		if by != "" {
			title += " by " + by
		}
		return shortStanding{Kind: kit.NoticeDone, Title: title + when(at)}
	case "CLOSED":
		title := "Closed"
		by, at := eventBy(d, "ClosedEvent")
		if by != "" {
			title += " by " + by
		}
		return shortStanding{Kind: kit.NoticeDone, Title: title + when(at), Text: "Nothing of it was merged into " + d.PR.BaseRef + "."}
	}
	out := shortStanding{Kind: kit.NoticeWaits, Title: strings.ReplaceAll(st.Line, " · ", ", "), Checks: st.Tally.Failed+st.Tally.Running > 0}
	switch st.Tone {
	case forge.ToneBlocked:
		out.Kind = kit.NoticeBad
	case forge.ToneReady:
		out.Kind = kit.NoticeDone
	}
	if d.PR.Draft {
		out.Title, out.Text = "This is a draft", "It can't be merged until it is marked ready for review."
	}
	if st.Tally.Failed > 0 {
		var failed []string
		for _, c := range d.Checks {
			if forge.CheckOutcome(c) == "FAILURE" {
				failed = append(failed, c.Name)
			}
		}
		if n := len(failed); n > 3 {
			failed = append(failed[:3:3], kit.Plural(n-3, "more", "more"))
		}
		switch {
		case len(failed) == 0:
		case st.Tone == forge.ToneBlocked:
			out.Text = "Failed: " + strings.Join(failed, ", ") + "."
		default:
			out.Text = "Failed, though not required: " + strings.Join(failed, ", ") + "."
		}
	}
	return out
}

func mergedBy(d forge.Detail) (string, time.Time) {
	if by, at := eventBy(d, forge.EventMerged); !at.IsZero() {
		return by, at
	}
	return d.PR.MergedBy, d.PR.MergedAt
}

func eventBy(d forge.Detail, kind string) (string, time.Time) {
	for i := len(d.Events) - 1; i >= 0; i-- {
		if d.Events[i].Kind == kind {
			return d.Events[i].Actor, d.Events[i].At
		}
	}
	return "", time.Time{}
}

func (u *ShipView) standingShort(gtx layout.Context, id string, d forge.Detail, w forge.Words, checks *widget.Clickable) layout.Dimensions {
	s := shortStandingOf(gtx.Now, d, w)
	n := kit.Notice{ID: id, Kind: s.Kind, Title: s.Title, Text: s.Text}
	if d.PR.Open() {
		label := "Show Its Steps"
		if s.Checks {
			label = "Show Checks"
		}
		n.Actions = func(gtx layout.Context) layout.Dimensions { return u.Button(gtx, checks, id+":show", label, false) }
	}
	return u.NoticeView(gtx, n)
}
