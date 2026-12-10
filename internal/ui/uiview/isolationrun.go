package uiview

import (
	"image"
	"image/color"
	"math"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/isolation"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	isoTickDraw   = 220 * time.Millisecond
	isoLineFade   = 120 * time.Millisecond
	isoShieldDraw = 300 * time.Millisecond

	isoShield  unit.Dp = 44
	isoGlyph   unit.Dp = 16
	isoPad     unit.Dp = 20
	isoTileGap unit.Dp = 8
	isoTileMin unit.Dp = 176
)

type IsolationRunState struct {
	More         widget.Clickable
	Open         bool
	Settings     widget.Clickable
	Copy         widget.Clickable
	Update       widget.Clickable
	ShowLog      widget.Clickable
	LogOpen      bool
	Out          OutputState
	UpdateServer widget.Clickable
}

type IsolationRunProps struct {
	ID           string
	Run          isolation.Run
	ReduceMotion bool
	Card         bool
	Settings     func()
	Copy         func(report string)
	Update       func()
	Output       func(gtx layout.Context, label string, o Output, st *OutputState) layout.Dimensions
	UpdateServer func()
}

var (
	isoIconGit      = kit.MustIcon(icons.DeviceStorage)
	isoIconFiles    = kit.MustIcon(icons.FileFolder)
	isoIconNetwork  = kit.MustIcon(icons.SocialPublic)
	isoIconPrograms = kit.MustIcon(icons.NavigationApps)
	isoIconMachine  = kit.MustIcon(icons.ActionDNS)
	isoIconOther    = kit.MustIcon(icons.ActionList)
)

func isoGroupIcon(group string) *widget.Icon {
	switch group {
	case isolation.GroupGit:
		return isoIconGit
	case isolation.GroupFiles:
		return isoIconFiles
	case isolation.GroupNetwork:
		return isoIconNetwork
	case isolation.GroupPrograms:
		return isoIconPrograms
	case isolation.GroupMachine:
		return isoIconMachine
	}
	return isoIconOther
}

func IsolationToneColour(t isolation.Tone) color.NRGBA {
	switch t {
	case isolation.ToneHeld:
		return theme.StatusColor(core.Done)
	case isolation.ToneBad:
		return theme.Danger
	case isolation.ToneLimit:
		return SbAmber()
	case isolation.ToneQuiet:
		return theme.TextFaint
	}
	return theme.Accent
}

func IsolationRun(u *kit.Kit, gtx layout.Context, st *IsolationRunState, p IsolationRunProps) layout.Dimensions {
	now := gtx.Now
	v := p.Run.ViewAt(now)
	if st.More.Clicked(gtx) {
		st.Open = !st.Open
	}
	if st.Settings.Clicked(gtx) && p.Settings != nil {
		p.Settings()
	}
	if st.Copy.Clicked(gtx) && p.Copy != nil {
		p.Copy(oswords.Say(isolation.Report(v, now)))
	}
	if st.Update.Clicked(gtx) && p.Update != nil {
		p.Update()
	}
	if st.UpdateServer.Clicked(gtx) && p.UpdateServer != nil {
		p.UpdateServer()
	}
	if st.ShowLog.Clicked(gtx) {
		st.LogOpen = !st.LogOpen
	}
	moving := v.Live
	for i := range v.Shown {
		moving = moving || (v.Shown[i] && v.Since[i] < isoShieldDraw+isoTickDraw)
	}
	if moving && !p.ReduceMotion {
		gtx.Execute(op.InvalidateCmd{})
	} else if v.Live {
		kit.Tick(gtx, 100*time.Millisecond, 1)
	}

	bad := v.Listed()
	quiet := len(p.Run.Checks) == 0 || (v.Live && (p.Run.Preparing != "" || p.Run.AtEnd))
	body := func(gtx layout.Context) layout.Dimensions {
		rows := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions { return isoHead(u, gtx, st, p, v) })}
		if isoLogShown(st, p) {
			rows = append(rows, kit.Vspace(10), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: isoShield + 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return p.Output(gtx, p.ID+":log", isoOutput(p.Run), &st.Out)
				})
			}))
		}
		if !quiet {
			rows = append(rows, kit.Vspace(isoPad), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return isoTiles(u, gtx, p, v) }))
			for _, c := range bad {
				rows = append(rows, kit.Vspace(isoTileGap), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return isoBad(u, gtx, st, p, c) }))
			}
			rows = append(rows, kit.Vspace(14), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				text := "Show All " + isoChecks(len(p.Run.Checks))
				if st.Open {
					text = "Hide the Checks"
				}
				return layout.Inset{Left: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.LinkSized(gtx, &st.More, p.ID+":more", text, theme.TextSize)
				})
			}))
			if st.Open {
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return isoList(u, gtx, p, v) }))
			}
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	}
	if !p.Card {
		return kit.LabelBox(gtx, p.ID, body)
	}
	return kit.LabelBox(gtx, p.ID, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			kit.GroupFace(gtx, gtx.Constraints.Min)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		}, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.UniformInset(isoPad).Layout(gtx, body)
		})
	})
}

func isoChecks(n int) string {
	if n == 1 {
		return "1 Check"
	}
	return itoa(n) + " Checks"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [12]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func isoHead(u *kit.Kit, gtx layout.Context, st *IsolationRunState, p IsolationRunProps, v isolation.View) layout.Dimensions {
	tone := v.Tone()
	ink := theme.Text
	switch tone {
	case isolation.ToneBad:
		ink = theme.Danger
	case isolation.ToneLimit:
		ink = SbAmber()
	}
	line := v.Line(gtx.Now)
	lineInk := theme.TextDim
	if v.Live && v.Now >= 0 && !p.ReduceMotion {
		since := isoLineFade
		for i := range v.Shown {
			if v.Shown[i] && v.Since[i] < since {
				since = v.Since[i]
			}
		}
		lineInk = theme.Mix(theme.Surface, theme.TextDim, IsolationLineInk(since, false))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(kit.LabelledBox(p.ID+":shield:"+isoToneName(tone), func(gtx layout.Context) layout.Dimensions {
			return isoShieldMark(u, gtx, p, v, tone)
		})),
		kit.Hspace(16),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			rows := []layout.FlexChild{
				layout.Rigid(u.Area(p.ID+":title", func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUIBold, theme.TextSizeTitle, ink, v.Title())
					l.MaxLines, l.LineHeightScale = 0, 1.25
					return l.Layout(gtx)
				})),
				kit.Vspace(2),
				layout.Rigid(u.Area(p.ID+":line", func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSize, lineInk, line)
					l.MaxLines, l.LineHeightScale = 0, 1.35
					return l.Layout(gtx)
				})),
			}
			if p.Run.State == isolation.Failed {
				rows = append(rows, isoFailed(u, gtx, st, p)...)
			}
			if v.Live && p.Run.AtEnd && p.Run.Preparing == "" && p.Update != nil {
				rows = append(rows, kit.Vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.LinkSized(gtx, &st.Update, p.ID+":update", "Update "+p.Run.On+"'s Server…", theme.TextSize)
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		}),
	)
}

func isoFailed(u *kit.Kit, gtx layout.Context, st *IsolationRunState, p IsolationRunProps) []layout.FlexChild {
	r := p.Run
	var rows []layout.FlexChild
	if label, line := r.ProgramSaid(); line != "" {
		rows = append(rows, kit.Vspace(4), layout.Rigid(u.Area(p.ID+":said", func(gtx layout.Context) layout.Dimensions {
			code := func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontMono, theme.TextSizeMono, theme.Text, line)
				l.MaxLines, l.Truncator, l.WrapPolicy, l.LineHeightScale = 3, "…", text.WrapWords, 1.35
				return l.Layout(gtx)
			}
			if label == "" {
				l := u.Label(theme.FontUI, theme.TextSize, theme.Text, line)
				l.MaxLines, l.LineHeightScale = 0, 1.35
				return l.Layout(gtx)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.Text, label).Layout),
				kit.Hspace(6),
				layout.Flexed(1, code),
			)
		})))
	}
	older := r.OlderServer()
	if older != "" {
		rows = append(rows, kit.Vspace(8), layout.Rigid(u.Area(p.ID+":older", func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSize, theme.Text, older)
			l.MaxLines, l.LineHeightScale = 0, 1.35
			return l.Layout(gtx)
		})))
	}
	var links []layout.Widget
	if older != "" && p.UpdateServer != nil {
		links = append(links, func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &st.UpdateServer, p.ID+":update-server", core.UpdateRemEnvLabel(r.On), true)
		})
	}
	if r.Output != "" && p.Output != nil {
		words := "Show the Whole Log"
		if st.LogOpen {
			words = "Hide the Log"
		}
		links = append(links, func(gtx layout.Context) layout.Dimensions {
			return u.LinkSized(gtx, &st.ShowLog, p.ID+":show-log", words, theme.TextSize)
		})
	}
	if p.Copy != nil {
		links = append(links, func(gtx layout.Context) layout.Dimensions {
			return u.LinkSized(gtx, &st.Copy, p.ID+":copy", "Copy Report", theme.TextSize)
		})
	}
	if len(links) > 0 {
		rows = append(rows, kit.Vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return FlowRowMiddle(gtx, 16, 6, links...)
		}))
	}
	return rows
}

func isoLogShown(st *IsolationRunState, p IsolationRunProps) bool {
	return st.LogOpen && p.Run.State == isolation.Failed && p.Run.Output != "" && p.Output != nil
}

func isoOutput(r isolation.Run) Output {
	return Output{Text: r.Output, Failed: true, Ended: true, Well: true,
		Open: &core.OpenOutputTab{Name: "Verify Sandbox Isolation of " + r.Where(), Text: r.Output}}
}

func isoToneName(t isolation.Tone) string {
	switch t {
	case isolation.ToneHeld:
		return "held"
	case isolation.ToneBad:
		return "bad"
	case isolation.ToneQuiet:
		return "quiet"
	case isolation.ToneLimit:
		return "limit"
	}
	return "running"
}

func isoShieldMark(u *kit.Kit, gtx layout.Context, p IsolationRunProps, v isolation.View, tone isolation.Tone) layout.Dimensions {
	px := gtx.Dp(isoShield)
	s := float32(px) / 44
	col := IsolationToneColour(tone)
	pt := func(x, y float32) f32.Point { return f32.Pt(x*s, y*s) }
	shield := func() clip.PathSpec {
		var b clip.Path
		b.Begin(gtx.Ops)
		b.MoveTo(pt(22, 5.5))
		b.LineTo(pt(35, 10.4))
		b.LineTo(pt(35, 20.3))
		b.CubeTo(pt(35, 28.9), pt(29.6, 35.3), pt(22, 38))
		b.CubeTo(pt(14.4, 35.3), pt(9, 28.9), pt(9, 20.3))
		b.LineTo(pt(9, 10.4))
		b.Close()
		return b.End()
	}
	fill := col
	fill.A = 0x22
	paint.FillShape(gtx.Ops, fill, clip.Outline{Path: shield()}.Op())
	paint.FillShape(gtx.Ops, col, clip.Stroke{Path: shield(), Width: 1.6 * s}.Op())
	switch {
	case tone == isolation.ToneHeld:
		since := time.Duration(math.MaxInt64)
		for i := range v.Shown {
			if v.Shown[i] && v.Since[i] < since {
				since = v.Since[i]
			}
		}
		isoTick(gtx, []f32.Point{pt(15.5, 21.5), pt(20.2, 26.2), pt(28.7, 16.8)}, 2.4*s, col, isoProgress(since, isoShieldDraw, p.ReduceMotion))
	case tone == isolation.ToneBad, tone == isolation.ToneLimit:
		kit.FillRoundRectAt(gtx, image.Rect(int(20.7*s), int(13.5*s), int(23.3*s), int(24*s)), col, int(1.3*s))
		kit.FillEllipse(gtx, image.Rect(int(20.5*s), int(26.5*s), int(23.5*s), int(29.5*s)), col)
	case p.Run.State == isolation.Stopped:
		kit.FillRoundRectAt(gtx, image.Rect(int(17.5*s), int(16.5*s), int(26.5*s), int(25.5*s)), col, int(1.5*s))
	case tone == isolation.ToneRunning:
		box := gtx.Dp(14)
		off := op.Offset(image.Pt((px-box)/2, int(20.5*s)-box/2)).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(image.Pt(box, box))
		u.Loader(col, kit.LoaderSize{Box: 14, Text: theme.TextSize})(g)
		off.Pop()
	}
	return layout.Dimensions{Size: image.Pt(px, px)}
}

func IsolationTickDrawn(since time.Duration, reduceMotion bool) float32 {
	return isoProgress(since, isoTickDraw, reduceMotion)
}

func IsolationLineInk(since time.Duration, reduceMotion bool) float32 {
	if reduceMotion || since >= isoLineFade {
		return 1
	}
	return float32(max(since, 0)) / float32(isoLineFade)
}

func isoProgress(since, over time.Duration, reduce bool) float32 {
	if reduce || since >= over {
		return 1
	}
	if since <= 0 {
		return 0
	}
	k := 1 - float32(since)/float32(over)
	return 1 - k*k*k
}

func isoTick(gtx layout.Context, pts []f32.Point, width float32, c color.NRGBA, frac float32) {
	if frac <= 0 || len(pts) < 2 {
		return
	}
	var total float32
	for i := 1; i < len(pts); i++ {
		total += dist(pts[i-1], pts[i])
	}
	left := total * frac
	var b clip.Path
	b.Begin(gtx.Ops)
	b.MoveTo(pts[0])
	for i := 1; i < len(pts) && left > 0; i++ {
		d := dist(pts[i-1], pts[i])
		if d <= left {
			b.LineTo(pts[i])
			left -= d
			continue
		}
		k := left / d
		b.LineTo(f32.Pt(pts[i-1].X+(pts[i].X-pts[i-1].X)*k, pts[i-1].Y+(pts[i].Y-pts[i-1].Y)*k))
		left = 0
	}
	paint.FillShape(gtx.Ops, c, clip.Stroke{Path: b.End(), Width: width}.Op())
}

func dist(a, b f32.Point) float32 {
	return float32(math.Hypot(float64(b.X-a.X), float64(b.Y-a.Y)))
}

func isoMark(u *kit.Kit, gtx layout.Context, id string, o isolation.Outcome, trying bool, since time.Duration, reduce bool) layout.Dimensions {
	px := gtx.Dp(isoGlyph)
	s := float32(px) / 16
	size := image.Pt(px, px)
	name := "pending"
	switch {
	case trying:
		name = "trying"
		g := gtx
		g.Constraints = layout.Exact(size)
		u.Loader(theme.TextDim, kit.LoaderSize{Box: isoGlyph, Text: theme.TextSize})(g)
	case o.Bad():
		name = "bad"
		kit.FillEllipse(gtx, image.Rectangle{Max: size}, theme.Danger)
		ink := theme.TextOnAccent
		var b clip.Path
		b.Begin(gtx.Ops)
		b.MoveTo(f32.Pt(5.4*s, 5.4*s))
		b.LineTo(f32.Pt(10.6*s, 10.6*s))
		b.MoveTo(f32.Pt(10.6*s, 5.4*s))
		b.LineTo(f32.Pt(5.4*s, 10.6*s))
		paint.FillShape(gtx.Ops, ink, clip.Stroke{Path: b.End(), Width: 1.7 * s}.Op())
	case o == isolation.Limit:
		name = "limit"
		kit.FillEllipse(gtx, image.Rectangle{Max: size}, SbAmber())
		ink := theme.TextOnAccent
		kit.FillRoundRectAt(gtx, image.Rect(int(7.1*s), int(3.6*s), int(8.9*s), int(9.6*s)), ink, int(0.9*s))
		kit.FillEllipse(gtx, image.Rect(int(7*s), int(10.6*s), int(9*s), int(12.6*s)), ink)
	case o.Held():
		name = "held"
		green := theme.StatusColor(core.Done)
		disc := green
		disc.A = uint8(0x2e * min(float32(1), isoProgress(since, 100*time.Millisecond, reduce)))
		kit.FillEllipse(gtx, image.Rectangle{Max: size}, disc)
		isoTick(gtx, []f32.Point{f32.Pt(4.9*s, 8.3*s), f32.Pt(7*s, 10.4*s), f32.Pt(11.1*s, 5.9*s)}, 1.7*s, green, IsolationTickDrawn(since, reduce))
	case o == isolation.Allowed, o == isolation.NotTried:
		name = "aside"
		kit.FillRoundRectAt(gtx, image.Rect(int(4.5*s), int(7.2*s), int(11.5*s), int(8.8*s)), theme.TextFaint, int(0.8*s))
	default:
		ring := theme.BorderLight
		kit.FillEllipse(gtx, image.Rectangle{Max: size}.Inset(int(1.2*s)), ring)
		kit.FillEllipse(gtx, image.Rectangle{Max: size}.Inset(int(2.6*s)), theme.Bg)
	}
	return kit.LabelBox(gtx, id+":mark-"+name, func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: size}
	})
}

func isoTiles(u *kit.Kit, gtx layout.Context, p IsolationRunProps, v isolation.View) layout.Dimensions {
	tiles := v.Tiles()
	if len(tiles) == 0 {
		return layout.Dimensions{}
	}
	gap := gtx.Dp(isoTileGap)
	cols := max(1, min(len(tiles), (gtx.Constraints.Max.X+gap)/(gtx.Dp(isoTileMin)+gap)))
	var lines []layout.FlexChild
	for at := 0; at < len(tiles); at += cols {
		row := tiles[at:min(at+cols, len(tiles))]
		if at > 0 {
			lines = append(lines, kit.Vspace(isoTileGap))
		}
		lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			w := (gtx.Constraints.Max.X - gap*(cols-1)) / cols
			height := 0
			for _, t := range row {
				m := op.Record(gtx.Ops)
				g := gtx
				g.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, gtx.Constraints.Max.Y)}
				d := isoTile(u, g, p, t, 0)
				m.Stop()
				height = max(height, d.Size.Y)
			}
			var cells []layout.FlexChild
			for i, t := range row {
				if i > 0 {
					cells = append(cells, kit.Hspace(isoTileGap))
				}
				cells = append(cells, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, gtx.Constraints.Max.Y)}
					return isoTile(u, gtx, p, t, height)
				}))
			}
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, cells...)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
}

func isoTile(u *kit.Kit, gtx layout.Context, p IsolationRunProps, t isolation.Tile, height int) layout.Dimensions {
	ink := theme.TextDim
	switch {
	case t.Mark.Bad():
		ink = theme.Danger
	case t.Mark == isolation.Limit:
		ink = SbAmber()
	}
	return kit.LabelBox(gtx, p.ID+":tile:"+t.Group, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			size := image.Pt(gtx.Constraints.Min.X, max(gtx.Constraints.Min.Y, height))
			kit.GroupFace(gtx, size)
			return layout.Dimensions{Size: size}
		}, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(SbIcon(isoGroupIcon(t.Group), theme.TextDim, theme.IconInline)),
							kit.Hspace(8),
							layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
								l := u.Label(theme.FontUIBold, theme.TextSize, theme.Text, t.Name)
								l.MaxLines = 1
								return l.Layout(gtx)
							}),
							kit.Hspace(8),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return isoMark(u, gtx, p.ID+":tile:"+t.Group, t.Mark, t.Trying, t.Since, p.ReduceMotion)
							}),
						)
					}),
					kit.Vspace(6),
					layout.Rigid(u.Area(p.ID+":tile-line:"+t.Group, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSizeNote, ink, t.Line)
						l.MaxLines, l.LineHeightScale = 0, 1.35
						return l.Layout(gtx)
					})),
				)
			})
		})
	})
}

func isoBad(u *kit.Kit, gtx layout.Context, st *IsolationRunState, p IsolationRunProps, c isolation.Check) layout.Dimensions {
	title := theme.Danger
	if c.Outcome == isolation.Limit {
		title = SbAmber()
	}
	wrap := func(f font.Font, size unit.Sp, ink color.NRGBA, s string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			l := u.Label(f, size, ink, s)
			l.MaxLines, l.LineHeightScale = 0, 1.4
			return l.Layout(gtx)
		}
	}
	return kit.LabelBox(gtx, p.ID+":bad:"+c.ID, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			kit.GroupFace(gtx, gtx.Constraints.Min)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		}, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.UniformInset(12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				rows := []layout.FlexChild{
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return isoMark(u, gtx, p.ID+":bad:"+c.ID, c.Outcome, false, 0, true)
							}),
							kit.Hspace(8),
							layout.Flexed(1, wrap(theme.FontUIBold, theme.TextSize, title, c.Try+" · "+c.OutcomeWords())),
						)
					}),
				}
				if c.Place != "" {
					rows = append(rows, kit.Vspace(4), layout.Rigid(wrap(theme.FontMono, theme.TextSizeNote, theme.TextDim, c.Place)))
				}
				if c.Means != "" {
					rows = append(rows, kit.Vspace(8), layout.Rigid(wrap(theme.FontUIBold, theme.TextSizeNote, theme.Text, "What it means")),
						layout.Rigid(u.Area(p.ID+":means:"+c.ID, wrap(theme.FontUI, theme.TextSize, theme.Text, c.Means))))
				}
				rows = append(rows, kit.Vspace(8), layout.Rigid(wrap(theme.FontUIBold, theme.TextSizeNote, theme.Text, "What to do")),
					layout.Rigid(u.Area(p.ID+":todo:"+c.ID, wrap(theme.FontUI, theme.TextSize, theme.Text, p.Run.WhatToDo(c)))))
				var links []layout.FlexChild
				if p.Settings != nil && p.Run.Space != "" {
					links = append(links, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.LinkSized(gtx, &st.Settings, p.ID+":settings", "Sandbox Settings of "+p.Run.Space+"…", theme.TextSize)
					}), kit.Hspace(16))
				}
				if p.Copy != nil && p.Run.State != isolation.Failed {
					links = append(links, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.LinkSized(gtx, &st.Copy, p.ID+":copy", "Copy Report", theme.TextSize)
					}))
				}
				if len(links) > 0 {
					rows = append(rows, kit.Vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, links...)
					}))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			})
		})
	})
}

func isoList(u *kit.Kit, gtx layout.Context, p IsolationRunProps, v isolation.View) layout.Dimensions {
	var out []layout.FlexChild
	for _, t := range v.Tiles() {
		var rows []layout.FlexChild
		for _, i := range t.Checks {
			c := p.Run.Checks[i]
			shown, trying := v.Shown[i], i == v.Now
			if p.Run.State == isolation.Stopped && !shown {
				continue
			}
			if len(rows) > 0 {
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 12}.Layout(gtx, kit.Hline(theme.Hair))
				}))
			}
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return isoRow(u, gtx, p, c, shown, trying, v.Since[i]) }))
		}
		if len(rows) == 0 {
			continue
		}
		out = append(out, kit.Vspace(isoPad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 12, Bottom: 8}.Layout(gtx, u.Label(theme.FontUIBold, theme.TextSizeNote, theme.TextDim, t.Name).Layout)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Background{}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					kit.GroupFace(gtx, gtx.Constraints.Min)
					return layout.Dimensions{Size: gtx.Constraints.Min}
				}, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
				})
			}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, out...)
}

func isoRow(u *kit.Kit, gtx layout.Context, p IsolationRunProps, c isolation.Check, shown, trying bool, since time.Duration) layout.Dimensions {
	ink, whyInk := theme.TextDim, theme.TextDim
	o := isolation.Pending
	words := ""
	switch {
	case shown:
		o, ink, words = c.Outcome, theme.Text, c.OutcomeWords()
		switch {
		case o.Bad():
			ink, whyInk = theme.Danger, theme.Danger
		case o == isolation.Limit:
			ink, whyInk = SbAmber(), SbAmber()
		}
	case trying:
		ink = theme.Text
	}
	return kit.LabelBox(gtx, p.ID+":row:"+c.ID, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = 0
		return layout.Inset{Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSize, ink, c.Try)
						l.MaxLines, l.LineHeightScale = 0, 1.3
						return l.Layout(gtx)
					})
				}),
				kit.Hspace(12),
				layout.Rigid(u.Area(p.ID+":why:"+c.ID, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Max.X = gtx.Constraints.Max.X * 2 / 3
					l := u.Label(theme.FontUI, theme.TextSizeNote, whyInk, words)
					l.MaxLines = 1
					return l.Layout(gtx)
				})),
				kit.Hspace(12),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return isoMark(u, gtx, p.ID+":row:"+c.ID, o, trying, since, p.ReduceMotion)
				}),
			)
		})
	})
}
