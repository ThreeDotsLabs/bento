package ui

import (
	"fmt"
	"image"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const placeLoadWidth unit.Dp = 72

type placeLoad struct {
	id                  string
	loads               []remenv.LoadAt
	until               time.Time
	load                float64
	cores               int
	memUsed, memTotal   int64
	disk                bool
	diskFree, diskTotal int64
	faint               bool
}

func (p placeLoad) busy() bool { return p.cores > 0 && p.load >= 0.9*float64(p.cores) }

func (p placeLoad) coresWords() (number, rest string) {
	return fmt.Sprintf("%.1f", p.load), fmt.Sprintf(" of %d cores", p.cores)
}

func (p placeLoad) memoryWords() (number, rest string) {
	return strings.TrimSuffix(remenv.GB(p.memUsed), " GB"), " of " + remenv.GB(p.memTotal)
}

func (p placeLoad) diskWords() (number, rest string) {
	return strings.TrimSuffix(remenv.GB(p.diskFree), " GB"), " GB disk free"
}

func placeMeter(gtx layout.Context, used, total int64, ink kit.Colour) layout.Dimensions {
	w, h := gtx.Dp(placeLoadWidth), gtx.Dp(4)
	share := float32(0)
	if total > 0 {
		share = float32(min(max(used, 0), total)) / float32(total)
	}
	kit.MeterFace(gtx, image.Pt(w, h), share, ink)
	return layout.Dimensions{Size: image.Pt(w, h)}
}

func (u *UI) placeLoadWidget(p placeLoad) layout.Widget {
	ink, line, words, meter := kit.Colour(theme.Text), sparkInk(p), kit.Colour(theme.TextDim), kit.Colour(theme.Accent)
	if p.busy() {
		ink = uiview.SbAmber()
	}
	plain := kit.Colour(theme.Text)
	if p.faint {
		ink, words, meter, plain = theme.TextFaint, theme.TextFaint, theme.TextFaint, theme.TextFaint
	}
	figureWidth := func(gtx layout.Context) int {
		return u.TextWidth(gtx, theme.FontUIMedium, theme.TextSizeSmall, "888") + u.TextWidth(gtx, theme.FontUI, theme.TextSizeSmall, " GB disk free")
	}
	figure := func(id, number, rest string, numberInk kit.Colour) layout.Widget {
		return u.Area(id, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = figureWidth(gtx)
			return layout.E.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = 0
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeSmall, numberInk, number).Layout),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, words, rest).Layout),
				)
			})
		})
	}
	var rows []layout.FlexChild
	row := func(w layout.Widget) {
		if len(rows) > 0 {
			rows = append(rows, kit.Vspace(4))
		}
		rows = append(rows, layout.Rigid(w))
	}
	if p.cores > 0 {
		row(func(gtx layout.Context) layout.Dimensions {
			n, r := p.coresWords()
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return sparkline(gtx, p.loads, p.until, p.cores, line) }),
				kit.Hspace(8),
				layout.Rigid(figure("place-cores:"+p.id, n, r, ink)),
			)
		})
	}
	if p.memTotal > 0 {
		row(func(gtx layout.Context) layout.Dimensions {
			n, r := p.memoryWords()
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return placeMeter(gtx, p.memUsed, p.memTotal, meter)
				}),
				kit.Hspace(8),
				layout.Rigid(figure("place-memory:"+p.id, n, r, plain)),
			)
		})
	}
	if p.disk {
		low := remenv.LowDisk(p.diskFree) && !p.faint
		diskInk, id := plain, "place-disk:"+p.id
		meterInk := meter
		if low {
			diskInk, meterInk, id = uiview.SbAmber(), uiview.SbAmber(), id+":amber"
		}
		row(func(gtx layout.Context) layout.Dimensions {
			n, r := p.diskWords()
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if p.diskTotal <= 0 {
						return layout.Dimensions{Size: image.Pt(gtx.Dp(placeLoadWidth), gtx.Dp(4))}
					}
					return u.Area("place-disk-meter:"+p.id, func(gtx layout.Context) layout.Dimensions {
						return placeMeter(gtx, p.diskTotal-p.diskFree, p.diskTotal, meterInk)
					})(gtx)
				}),
				kit.Hspace(8),
				layout.Rigid(figure(id, n, r, diskInk)),
			)
		})
	}
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = 0
		return layout.Flex{Axis: layout.Vertical, Alignment: layout.End}.Layout(gtx, rows...)
	}
}

func sparkInk(p placeLoad) kit.Colour {
	if p.faint {
		return theme.TextFaint
	}
	if p.busy() {
		return uiview.SbAmber()
	}
	return theme.Accent
}

const (
	sparkHeight unit.Dp = 16
	sparkInset  unit.Dp = 2
)

func sparkXs(loads []remenv.LoadAt, until time.Time) ([]float32, []float64) {
	var xs []float32
	var vs []float64
	for i, l := range loads {
		x := float32(1)
		switch {
		case until.IsZero() && len(loads) > 1:
			x = float32(i) / float32(len(loads)-1)
		case !until.IsZero():
			ago := until.Sub(l.At)
			if ago > remenv.LoadWindow {
				continue
			}
			x = 1 - float32(max(ago, 0))/float32(remenv.LoadWindow)
		}
		xs, vs = append(xs, x), append(vs, l.Load)
	}
	if len(xs) == 1 {
		xs, vs = []float32{0, 1}, []float64{vs[0], vs[0]}
	}
	return xs, vs
}

func sparkline(gtx layout.Context, loads []remenv.LoadAt, until time.Time, cores int, c kit.Colour) layout.Dimensions {
	w, h := gtx.Dp(placeLoadWidth), gtx.Dp(sparkHeight)
	size := image.Pt(w, h)
	xs, vs := sparkXs(loads, until)
	if len(xs) == 0 || cores <= 0 {
		return layout.Dimensions{Size: size}
	}
	kit.FillRoundRectAt(gtx, image.Rect(0, 0, w, h), theme.Border, gtx.Dp(2))
	in := float32(gtx.Dp(sparkInset))
	iw, ih := float32(w)-2*in, float32(h)-2*in
	at := func(i int) f32.Point {
		v := min(max(vs[i]/float64(cores), 0), 1)
		return f32.Pt(in+xs[i]*iw, in+ih-float32(v)*ih)
	}
	var area clip.Path
	area.Begin(gtx.Ops)
	area.MoveTo(f32.Pt(at(0).X, in+ih))
	for i := range xs {
		area.LineTo(at(i))
	}
	area.LineTo(f32.Pt(at(len(xs)-1).X, in+ih))
	area.Close()
	fill := c
	fill.A = c.A / 6
	paint.FillShape(gtx.Ops, fill, clip.Outline{Path: area.End()}.Op())
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(at(0))
	for i := 1; i < len(xs); i++ {
		p.LineTo(at(i))
	}
	paint.FillShape(gtx.Ops, c, clip.Stroke{Path: p.End(), Width: float32(gtx.Dp(1.5))}.Op())
	return layout.Dimensions{Size: size}
}

func (u *UI) macLoadOf() (placeLoad, bool) {
	p := placeLoad{id: "This Mac"}
	if u.perf != nil {
		store := u.perf.Store()
		if ml, ok := store.MacLoad(); ok && ml.Cores > 0 {
			p.cores, p.load = ml.Cores, ml.CPU/100
			for _, s := range store.Samples(2 * time.Minute) {
				p.loads = append(p.loads, remenv.LoadAt{At: s.At, Load: s.MachineCPU / 100})
			}
		}
	}
	if u.remEnvSrc != nil {
		if free, total, ok := u.remEnvSrc.MacDisk(); ok && total > 0 {
			p.disk, p.diskFree, p.diskTotal = true, free, total
		}
	}
	return p, p.cores > 0 || p.disk
}

func (u *UI) remEnvLoadOf(name string, l remenv.Live) (placeLoad, bool) {
	if l.Problem != "" {
		return placeLoad{}, false
	}
	st := l.Stats
	p := placeLoad{id: name, loads: l.Loads, until: u.now, load: st.Load, cores: st.Cores}
	if st.MemoryTotal > 0 {
		p.memUsed, p.memTotal = st.MemoryTotal-min(st.MemoryAvailable, st.MemoryTotal), st.MemoryTotal
	}
	switch {
	case st.DiskTotal > 0:
		p.disk, p.diskFree, p.diskTotal = true, st.DiskFree, st.DiskTotal
	case l.Disk.Free > 0:
		p.disk, p.diskFree = true, l.Disk.Free
	}
	return p, st.Cores > 0 || p.disk
}

func pingRuns(name string, l remenv.Live) []menus.LineRun {
	p, ok := l.Ping()
	if !ok || l.Problem != "" {
		return nil
	}
	slow := remenv.SlowPing(p)
	id := "place-ping:" + name
	if slow {
		id += ":amber"
	}
	return []menus.LineRun{{Id: id, Text: pingNumber(p), Strong: true, Caution: slow}, {Text: " ms ping"}}
}

func pingNumber(p time.Duration) string {
	ms := float64(p) / float64(time.Millisecond)
	if ms < 10 {
		return fmt.Sprintf("%.1f", ms)
	}
	return fmt.Sprintf("%.0f", ms)
}
