package ui

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const prLineHeight = 30

func (f *prForm) writtenBy() string {
	if f.filled["title"] || f.filled["body"] {
		return f.by
	}
	return ""
}

func (f *prForm) edited() bool {
	w := &f.writer
	same := func(a, b string) bool { return strings.TrimSpace(a) == strings.TrimSpace(b) }
	return !same(f.title.Text(), w.gaveTitle) || !same(f.body.Text(), w.gaveBody)
}

func (f *prForm) commitsText() bool {
	return f.writtenBy() == "" && prUntouched(f.title.Text(), f.info.Title, "") && prUntouched(f.body.Text(), f.info.Body, "")
}

func (u *UI) prStale(f *prForm, wt core.Worktree) int {
	w := &f.writer
	dr := wt.PR.Draft
	if dr == nil || !w.written || dr.Commits <= 0 || u.branches == nil {
		return 0
	}
	bi, ok := u.branches.BranchInfo(wt.ID)
	if !ok {
		return 0
	}
	return max(bi.Commits-dr.Commits, 0)
}

func (u *UI) prUseCommits(f *prForm) {
	w := &f.writer
	aside := core.PRDraft{Title: f.title.Text(), Body: f.body.Text(), By: f.writtenBy(), Attachments: w.attachments}
	f.title.SetText(f.info.Title)
	f.body.SetText(f.info.Body)
	delete(f.filled, "title")
	delete(f.filled, "body")
	w.written, w.setTitle, w.setBody, w.gaveTitle, w.gaveBody = false, "", "", "", ""
	w.attachments, w.keptAt = nil, time.Time{}
	w.offer, w.aside, w.comparing = &aside, true, false
	f.preview.preview = false
}

func (u *UI) prUseOffer(f *prForm) {
	w := &f.writer
	if w.offer == nil {
		return
	}
	offer := *w.offer
	if offer.By != "" {
		u.usePRDraft(f, offer)
		return
	}
	f.title.SetText(offer.Title)
	f.body.SetText(offer.Body)
	w.offer, w.aside, w.comparing = nil, false, false
}

func (u *UI) prSourceLine(gtx layout.Context, f *prForm, wt core.Worktree) layout.Dimensions {
	if f.ship != nil {
		return u.prShipSourceLine(gtx, f, wt)
	}
	w := &f.writer
	line := func(ink color.NRGBA, s string) layout.Widget {
		l := u.label(theme.FontUI, theme.TextSizeNote, ink, s)
		l.MaxLines = 1
		return l.Layout
	}
	note := func(s string) layout.Widget { return line(theme.TextDim, s) }
	say := func(s string) layout.Widget { return line(theme.Text, s) }
	link := func(c *widget.Clickable, id, s string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.link(gtx, c, id, s) })
		}
	}
	if w.offer != nil {
		sentence := w.offer.By + " has a text ready. Yours is kept."
		switch {
		case w.aside && w.offer.By == "":
			sentence = "Your text is set aside."
		case w.aside:
			sentence = w.offer.By + "'s text is set aside."
		}
		show := "Compare"
		if w.comparing {
			show = "Hide"
		}
		return u.prLine(gtx, theme.Selected, "create-pr:offer", say(sentence),
			link(&w.useIt, "create-pr:offer-use", "Use It"),
			link(&w.compare, "create-pr:offer-compare", show),
			link(&w.dismiss, "create-pr:offer-dismiss", "Dismiss"))
	}
	if by := f.writtenBy(); by != "" {
		if n := u.prStale(f, wt); n > 0 {
			return u.prLine(gtx, theme.WarnTint, "create-pr:stale", u.prWritten(wt, by, plural(n, "commit", "commits")+" ago", theme.Text), u.prTextSource(f)...)
		}
		tail := ""
		if dr := wt.PR.Draft; dr != nil && w.written {
			tail = "· " + ago(u.now, dr.At)
		}
		if f.edited() {
			tail = strings.TrimSpace(tail + " · edited by you")
		}
		return u.prLine(gtx, color.NRGBA{}, "create-pr:written", u.prWritten(wt, by, tail, theme.TextDim), u.prTextSource(f)...)
	}
	if !w.keptAt.IsZero() {
		return u.prLine(gtx, color.NRGBA{}, "create-pr:kept", note("Your draft from "+w.keptAt.Format("15:04")+", kept when the window closed."), u.prTextSource(f)...)
	}
	from := "From the branch's commits."
	if u.branches != nil {
		if bi, ok := u.branches.BranchInfo(wt.ID); ok && bi.Commits > 0 {
			from = fmt.Sprintf("From the branch's %s.", plural(bi.Commits, "commit", "commits"))
		}
	}
	return u.prLine(gtx, color.NRGBA{}, "create-pr:from-commits", note(from), u.prTextSource(f)...)
}

func (u *UI) prLine(gtx layout.Context, fill color.NRGBA, id string, left layout.Widget, right ...layout.Widget) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(prLineHeight))
	gtx.Constraints = layout.Exact(size)
	in := layout.Inset{}
	if fill.A != 0 {
		fillRoundRect(gtx, size, fill, gtx.Dp(theme.Radius))
		in = layout.Inset{Left: 10, Right: 10}
	}
	return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		return in.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{layout.Flexed(1, filled(u.area(id, left)))}
			for _, r := range right {
				children = append(children, layout.Rigid(r))
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
		})
	})
}

func (u *UI) prWritten(wt core.Worktree, by, tail string, tailInk color.NRGBA) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		rec := op.Record(gtx.Ops)
		tgtx := gtx
		tgtx.Constraints.Min = image.Point{}
		td := u.label(theme.FontUI, theme.TextSizeNote, tailInk, tail).Layout(tgtx)
		tailCall := rec.Stop()
		gap := gtx.Dp(theme.Pad - 2)
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, tailInk, "Written by").Layout),
			hspace(theme.Pad-2),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = max(gtx.Constraints.Max.X-td.Size.X-gap, 0)
				return u.tipped(gtx, "tooltip:create-pr:by", by, func(gtx layout.Context) layout.Dimensions { return u.prWho(gtx, wt, by) })
			}),
			hspace(theme.Pad-2),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				tailCall.Add(gtx.Ops)
				return td
			}),
		)
	}
}

func (u *UI) prWho(gtx layout.Context, wt core.Worktree, name string) layout.Dimensions {
	var dot layout.Widget
	for _, ag := range u.state.Agents {
		if ag.WorktreeID == wt.ID && (ag.Name == name || u.agentLabel(ag) == name) {
			st := u.state.AgentStatus(&ag)
			dot = func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: theme.PadSmall + 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.dotSized(gtx, st, false, theme.Dot)
				})
			}
			break
		}
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if dot == nil {
				return layout.Dimensions{}
			}
			return dot(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, name)
			l.MaxLines = 1
			return l.Layout(gtx)
		}),
	)
}

func (u *UI) prTextSource(f *prForm) []layout.Widget {
	w := &f.writer
	useCommits := func(gtx layout.Context) layout.Dimensions {
		if f.commitsText() {
			return layout.Dimensions{}
		}
		return u.link(gtx, &w.useCommits, "create-pr:use-commits", "Use the Commits' Text")
	}
	return []layout.Widget{useCommits}
}
