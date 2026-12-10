package shipview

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
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const prLineHeight = 30

func (f *PrForm) writtenBy() string {
	if f.filled["title"] || f.filled["body"] {
		return f.by
	}
	return ""
}

func (f *PrForm) edited() bool {
	w := &f.Writer
	same := func(a, b string) bool { return strings.TrimSpace(a) == strings.TrimSpace(b) }
	return !same(f.Title.Text(), w.gaveTitle) || !same(f.Body.Text(), w.gaveBody)
}

func (f *PrForm) commitsText() bool {
	return f.writtenBy() == "" && PrUntouched(f.Title.Text(), f.Info.Title, "") && PrUntouched(f.Body.Text(), f.Info.Body, "")
}

func (u *ShipView) prStale(f *PrForm, wt core.Worktree) int {
	w := &f.Writer
	dr := wt.PR.Draft
	if dr == nil || !w.written || dr.Commits <= 0 || u.Branches() == nil {
		return 0
	}
	bi, ok := u.Branches().BranchInfo(wt.ID)
	if !ok {
		return 0
	}
	return max(bi.Commits-dr.Commits, 0)
}

func (u *ShipView) prUseCommits(f *PrForm) {
	w := &f.Writer
	aside := core.PRDraft{Title: f.Title.Text(), Body: f.Body.Text(), By: f.writtenBy(), Attachments: w.Attachments}
	f.Title.SetText(f.Info.Title)
	f.Body.SetText(f.Info.Body)
	delete(f.filled, "title")
	delete(f.filled, "body")
	w.written, w.SetTitle, w.SetBody, w.gaveTitle, w.gaveBody = false, "", "", "", ""
	w.Attachments, w.KeptAt = nil, time.Time{}
	w.offer, w.aside, w.comparing = &aside, true, false
	f.Preview.Preview = false
}

func (u *ShipView) prUseOffer(f *PrForm) {
	w := &f.Writer
	if w.offer == nil {
		return
	}
	offer := *w.offer
	if offer.By != "" {
		u.usePRDraft(f, offer)
		return
	}
	f.Title.SetText(offer.Title)
	f.Body.SetText(offer.Body)
	w.offer, w.aside, w.comparing = nil, false, false
}

func (u *ShipView) prSourceLine(gtx layout.Context, f *PrForm, wt core.Worktree) layout.Dimensions {
	if f.Ship != nil {
		return u.prShipSourceLine(gtx, f, wt)
	}
	w := &f.Writer
	line := func(ink color.NRGBA, s string) layout.Widget {
		l := u.Label(theme.FontUI, theme.TextSizeNote, ink, s)
		l.MaxLines = 1
		return l.Layout
	}
	note := func(s string) layout.Widget { return line(theme.TextDim, s) }
	say := func(s string) layout.Widget { return line(theme.Text, s) }
	link := func(c *widget.Clickable, id, s string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.Link(gtx, c, id, s) })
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
			return u.prLine(gtx, theme.WarnTint, "create-pr:stale", u.prWritten(wt, by, kit.Plural(n, "commit", "commits")+" ago", theme.Text), u.prTextSource(f)...)
		}
		tail := ""
		if dr := wt.PR.Draft; dr != nil && w.written {
			tail = "· " + uiview.Ago(u.Now(), dr.At)
		}
		if f.edited() {
			tail = strings.TrimSpace(tail + " · edited by you")
		}
		return u.prLine(gtx, color.NRGBA{}, "create-pr:written", u.prWritten(wt, by, tail, theme.TextDim), u.prTextSource(f)...)
	}
	if !w.KeptAt.IsZero() {
		return u.prLine(gtx, color.NRGBA{}, "create-pr:kept", note("Your draft from "+w.KeptAt.Format("15:04")+", kept when the window closed."), u.prTextSource(f)...)
	}
	from := "From the branch's commits."
	if u.Branches() != nil {
		if bi, ok := u.Branches().BranchInfo(wt.ID); ok && bi.Commits > 0 {
			from = fmt.Sprintf("From the branch's %s.", kit.Plural(bi.Commits, "commit", "commits"))
		}
	}
	return u.prLine(gtx, color.NRGBA{}, "create-pr:from-commits", note(from), u.prTextSource(f)...)
}

func (u *ShipView) prLine(gtx layout.Context, fill color.NRGBA, id string, left layout.Widget, right ...layout.Widget) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(prLineHeight))
	gtx.Constraints = layout.Exact(size)
	in := layout.Inset{}
	if fill.A != 0 {
		kit.FillRoundRect(gtx, size, fill, kit.ControlCorner(gtx, size.Y))
		in = layout.Inset{Left: 10, Right: 10}
	}
	return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		return in.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{layout.Flexed(1, filled(u.Area(id, left)))}
			for _, r := range right {
				children = append(children, layout.Rigid(r))
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
		})
	})
}

func (u *ShipView) prWritten(wt core.Worktree, by, tail string, tailInk color.NRGBA) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		rec := op.Record(gtx.Ops)
		tgtx := gtx
		tgtx.Constraints.Min = image.Point{}
		td := u.Label(theme.FontUI, theme.TextSizeNote, tailInk, tail).Layout(tgtx)
		tailCall := rec.Stop()
		gap := gtx.Dp(theme.Pad - 2)
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, tailInk, "Written by").Layout),
			kit.Hspace(theme.Pad-2),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = max(gtx.Constraints.Max.X-td.Size.X-gap, 0)
				return u.Tipped(gtx, "tooltip:create-pr:by", by, func(gtx layout.Context) layout.Dimensions { return u.prWho(gtx, wt, by) })
			}),
			kit.Hspace(theme.Pad-2),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				tailCall.Add(gtx.Ops)
				return td
			}),
		)
	}
}

func (u *ShipView) prWho(gtx layout.Context, wt core.Worktree, name string) layout.Dimensions {
	var dot layout.Widget
	for _, ag := range u.State().Agents {
		if ag.WorktreeID == wt.ID && (ag.Name == name || u.AgentLabel(ag) == name) {
			st := u.State().AgentStatus(&ag)
			dot = func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: theme.PadSmall + 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.DotSized(gtx, st, false, theme.Dot)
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
			l := u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, name)
			l.MaxLines = 1
			return l.Layout(gtx)
		}),
	)
}

func (u *ShipView) prTextSource(f *PrForm) []layout.Widget {
	w := &f.Writer
	useCommits := func(gtx layout.Context) layout.Dimensions {
		if f.commitsText() {
			return layout.Dimensions{}
		}
		return u.Link(gtx, &w.useCommits, "create-pr:use-commits", "Use the Commits' Text")
	}
	return []layout.Widget{useCommits}
}
