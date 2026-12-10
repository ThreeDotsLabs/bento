package ui

import (
	"cmp"
	"image"
	"image/color"
	"math"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/op"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) SetActions(a uiview.Actions) { u.actions = a }

func (u *UI) RunActions() uiview.Actions { return u.actions }

func (u *UI) RunSite(cmd core.Command) string {
	var wt core.ID
	var link string
	switch c := cmd.(type) {
	case core.PRAction:
		wt = c.WorktreeID
	case core.CIAction:
		wt, link = c.WorktreeID, c.Repo
	case core.IssueAction:
		wt, link = c.WorktreeID, cmp.Or(c.Repo, c.Link)
	case core.IssueCreate:
		wt, link = c.WorktreeID, c.Repo
	case core.CreatePR:
		wt = c.WorktreeID
	}
	if wt != "" {
		return u.WordsOf(wt).Site
	}
	rest, ok := strings.CutPrefix(link, "https://")
	if host, _, _ := strings.Cut(rest, "/"); ok && host != "github.com" && u.pulls != nil {
		return u.pulls.GitLabView().Words.Site
	}
	return forge.GitHubWords.Site
}

func (u *UI) Busy(key string) bool {
	return u.actions != nil && u.actions.Busy(key)
}

func (u *UI) CommandBusy(c core.Command) bool {
	for _, k := range core.BusyKeys(c) {
		if u.Busy(k) {
			return true
		}
	}
	return false
}

func (u *UI) CommandSince(c core.Command) time.Time {
	var since time.Time
	if u.actions == nil {
		return since
	}
	for _, k := range core.BusyKeys(c) {
		if at := u.actions.BusySince(k); !at.IsZero() && (since.IsZero() || at.Before(since)) {
			since = at
		}
	}
	return since
}

func (u *UI) Refusal(gtx layout.Context, id string, r *uiview.ActionRun) layout.Dimensions {
	if !r.Refused || r.Active {
		return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
	}
	text := r.Site() + " did not take it."
	if r.Reason != "" {
		text = r.Site() + " did not take it: " + strings.TrimRight(r.Reason, ".") + "."
	}
	return u.Area(id+":refused", func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Danger, text)
		l.MaxLines = 3
		return l.Layout(gtx)
	})(gtx)
}

func (u *UI) BusyButton(gtx layout.Context, c *widget.Clickable, id, label string, primary, busy bool) layout.Dimensions {
	if !busy {
		return u.Button(gtx, c, id, label, primary)
	}
	return u.busyFace(gtx, c, id, label, primary, kit.ButtonRegular)
}

func (u *UI) SmallBusyButton(gtx layout.Context, c *widget.Clickable, id, label string) layout.Dimensions {
	return u.busyFace(gtx, c, id, label, false, kit.ButtonSmall)
}

func (u *UI) busyFace(gtx layout.Context, c *widget.Clickable, id, label string, primary bool, size kit.ButtonSize) layout.Dimensions {
	return c.Layout(gtx, kit.Labelled(id+":busy", func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				return kit.BusyButtonFace(gtx, primary)
			},
			func(gtx layout.Context) layout.Dimensions {
				colour := theme.TextDim
				if primary {
					colour = theme.TextOnAccent
				}
				in := kit.ButtonInset(size)
				spin := u.Spinner(colour)
				if size == kit.ButtonSmall {
					spin = u.spinnerSmall(colour)
				} else {
					in.Left -= theme.PadSmall
				}
				return in.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(spin),
						kit.Hspace(6),
						layout.Rigid(u.Label(theme.FontUIMedium, kit.ButtonText(size), colour, label).Layout),
					)
				})
			},
		)
	}))
}

func (u *UI) Spinner(c kit.Colour) layout.Widget {
	return kit.LabelledBox("spinner", u.Loader(c, uiview.LoaderRegular))
}

func (u *UI) spinnerSmall(c kit.Colour) layout.Widget {
	return kit.LabelledBox("spinner", u.Loader(c, uiview.LoaderSmall))
}

func (u *UI) ChecksIcon(gtx layout.Context, ic *widget.Icon, size unit.Dp, c color.NRGBA) layout.Dimensions {
	if ic == u.icons.CheckPending {
		return u.checksRunning(gtx, size, c)
	}
	return kit.SmallIconColour(gtx, ic, size, c)
}

func (u *UI) checksRunning(gtx layout.Context, size unit.Dp, c color.NRGBA) layout.Dimensions {
	const (
		turn  = 900 * time.Millisecond
		steps = int(turn * 60 / time.Second)
	)
	step := kit.Tick(gtx, turn/time.Duration(steps), steps)
	px := gtx.Dp(size)
	width := max(float32(px)*2/24, 1.5)
	r := float32(px)*10/24 - width/2
	track := c
	track.A /= 4
	u.Strokes.Arc(gtx, px, r, 0, 2*math.Pi, width, track)
	centre := f32.Pt(float32(px)/2, float32(px)/2)
	turned := op.Affine(f32.Affine2D{}.Rotate(centre, float32(step)*2*math.Pi/float32(steps))).Push(gtx.Ops)
	u.Strokes.Arc(gtx, px, r, 0, math.Pi/2, width, c)
	turned.Pop()
	return kit.LabelledBox("checks-running", func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(px, px)}
	})(gtx)
}

func (u *UI) RefreshButton(gtx layout.Context, c *widget.Clickable, id string, spinning bool) layout.Dimensions {
	if !spinning {
		return u.IconButton(gtx, c, id, u.icons.Refresh, false, 22)
	}
	return kit.LabelledBox(id+":spinning", func(gtx layout.Context) layout.Dimensions {
		px := gtx.Dp(22)
		const turn = 900 * time.Millisecond
		phase := float32(gtx.Now.UnixNano()%int64(turn)) / float32(turn)
		gtx.Execute(op.InvalidateCmd{})
		centre := f32.Pt(float32(px)/2, float32(px)/2)
		defer op.Affine(f32.Affine2D{}.Rotate(centre, phase*2*math.Pi)).Push(gtx.Ops).Pop()
		return u.IconButton(gtx, c, id, u.icons.Refresh, false, 22)
	})(gtx)
}

func (u *UI) BusyLink(gtx layout.Context, c *widget.Clickable, id, label string, busy bool) layout.Dimensions {
	if !busy {
		return u.Link(gtx, c, id, label)
	}
	return kit.Labelled(id+":busy", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(u.spinnerSmall(theme.Accent)),
			kit.Hspace(4),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, label).Layout),
		)
	})(gtx)
}
