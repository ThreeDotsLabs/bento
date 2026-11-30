package storyboard

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"golang.org/x/exp/shiny/materialdesign/icons"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/term"
	"github.com/ThreeDotsLabs/bento/internal/ui"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type Grey struct {
	Tabs, Front int
	Panes       []GreyPane
	Wait        string
	Yes         int
	Marks       []GreyMark
	Close       *GreyClose
	Icon        bool
	Hand        GreyHand
	For         time.Duration
}

type GreyPane struct {
	Head  string
	Lines []string
	Quiet bool
}

type GreyMark struct {
	Pane int
	Text string
}

type GreyClose struct {
	Pane       int
	From, To   string
	Tab, Strip bool
	Heads      bool
	Also       []GreyMark
}

type GreyHand struct {
	Shown bool
	Tab   int
	Icon  bool
	Pane  int
	On    string
}

var (
	g5 = gray(0x8a)
	g6 = gray(0xbd)
	g7 = gray(0xec)
)

func gray(v uint8) color.NRGBA { return color.NRGBA{R: v, G: v, B: v, A: 255} }

type filmLook struct {
	room, roomEdge                    color.NRGBA
	win, chrome, edge                 color.NRGBA
	tab, tabFront, front              color.NRGBA
	ink, dim, hi                      color.NRGBA
	mark, plate, plateInk, plateLine  color.NRGBA
	dock, dockEdge                    color.NRGBA
	sq, sqEnd, sqAlt, sqAltEnd, sqTop color.NRGBA
	words                             color.NRGBA
}

func (l filmLook) scheme() theme.TerminalScheme {
	var ansi [16]color.NRGBA
	for i := range ansi {
		ansi[i] = l.ink
	}
	ansi[0], ansi[8], ansi[15] = l.chrome, l.dim, l.hi
	return theme.TerminalScheme{FG: l.ink, BG: l.win, Selection: l.edge, Cursor: l.ink, Match: l.edge, Current: l.dim, CurrentText: l.win, ANSI: ansi}
}

const (
	Hi      = "\x1b[97m"
	Dim     = "\x1b[90m"
	Inverse = "\x1b[7m"
)

const greyTextSize = 14

const (
	filmBar      = 64
	termWidth    = 1180
	termTop      = 80
	termTitle    = 34
	termTabs     = 32
	paneHead     = 26
	dockSide     = 54
	dockPad      = 9
	dockGap      = 12
	dockFromFoot = 80
	greyMaxZoom  = 2.4
)

type film struct {
	o              Options
	soundOff       bool
	soundHint      bool
	px             image.Point
	metric         unit.Metric
	view           *ui.UI
	look           filmLook
	screens        []*screen
	k              Keyframe
	z              float32
	off            f32.Point
	panes          []image.Rectangle
	tabs           []image.Rectangle
	icon           image.Rectangle
	layer          map[string]image.Rectangle
	loops          loopBuf
	still          bool
	at, clock      time.Duration
	subject, light f32.Point
	run            projector
}

var FilmSize = image.Pt(1512, 982)

func newFilm(o Options, k Keyframe) (*film, error) {
	st := core.NewState()
	st.Settings.TerminalFontSize = greyTextSize
	f := &film{o: o, k: k, px: image.Pt(int(float32(o.Size.X)*o.Scale), int(float32(o.Size.Y)*o.Scale)),
		metric: unit.Metric{PxPerDp: o.Scale, PxPerSp: o.Scale}, view: ui.New(o.Theme, st, &ui.Sink{}, nil), look: night, z: 1, layer: map[string]image.Rectangle{}, run: running}
	f.subject = f32.Pt(float32(f.px.X)/2, float32(f.px.Y)/2)
	f.light = f.subject
	if k.Grey == nil {
		return f, nil
	}
	for i, p := range k.Grey.Panes {
		sc, err := startScreen(Term{Of: fmt.Sprintf("grey:%d", i), Lines: p.Lines, Quiet: p.Quiet})
		if err != nil {
			f.close()
			return nil, err
		}
		sc.grey = true
		f.screens = append(f.screens, sc)
	}
	return f, nil
}

func (f *film) close() {
	for _, sc := range f.screens {
		sc.close()
	}
}

func (f *film) settle(user *ui.UI) error {
	var ops op.Ops
	frame := func() {
		ops.Reset()
		gtx := layout.Context{Ops: &ops, Constraints: layout.Exact(f.px), Metric: f.metric, Now: Start}
		f.drawWorld(gtx)
	}
	for range 3 {
		frame()
	}
	until := time.After(2 * time.Second)
	for _, sc := range f.screens {
		if sc.held != nil {
			continue
		}
		select {
		case sc.held = <-sc.tty:
		case <-until:
			return fmt.Errorf("keyframe %s: a grey terminal never had its grid", f.k.Name)
		}
	}
	scheme := f.look.scheme()
	for _, sc := range f.screens {
		sc.sess.SetColours(term.Colours{FG: scheme.FG, BG: scheme.BG, ANSI: scheme.ANSI, Dark: true})
		if err := sc.write(); err != nil {
			return err
		}
	}
	for range 2 {
		frame()
	}
	for _, sc := range f.screens {
		for wait := time.Now().Add(2 * time.Second); strings.TrimSpace(sc.sess.Text(false)) == "" && time.Now().Before(wait); {
			time.Sleep(5 * time.Millisecond)
		}
	}
	frame()
	f.aim()
	return nil
}

func (f *film) dp(v float32) int { return int(math.Round(float64(v * f.o.Scale))) }

func (f *film) layout() (win image.Rectangle, dock image.Rectangle) {
	g := f.k.Grey
	w, h := f.px.X, f.px.Y
	tw := f.dp(termWidth)
	top := f.dp(termTop)
	dockH := f.dp(dockSide + 2*dockPad)
	dockTop := h - f.dp(dockFromFoot) - dockH
	win = image.Rect((w-tw)/2, top, (w+tw)/2, dockTop-f.dp(96))
	f.tabs = f.tabs[:0]
	strip := image.Rect(win.Min.X, win.Min.Y+f.dp(termTitle), win.Max.X, win.Min.Y+f.dp(termTitle+termTabs))
	for i := range g.Tabs {
		x0 := strip.Min.X + strip.Dx()*i/g.Tabs
		x1 := strip.Min.X + strip.Dx()*(i+1)/g.Tabs
		f.tabs = append(f.tabs, image.Rect(x0, strip.Min.Y, x1, strip.Max.Y))
	}
	f.panes = f.panes[:0]
	body := image.Rect(win.Min.X, strip.Max.Y, win.Max.X, win.Max.Y)
	for i := range g.Panes {
		x0 := body.Min.X + body.Dx()*i/len(g.Panes)
		x1 := body.Min.X + body.Dx()*(i+1)/len(g.Panes)
		f.panes = append(f.panes, image.Rect(x0, body.Min.Y, x1, body.Max.Y))
	}
	n := 6
	if g.Icon {
		n++
	}
	dw := n*f.dp(dockSide) + (n-1)*f.dp(dockGap) + 2*f.dp(12)
	dock = image.Rect((w-dw)/2, dockTop, (w+dw)/2, dockTop+dockH)
	f.icon = image.Rectangle{}
	if g.Icon {
		x := dock.Max.X - f.dp(12) - f.dp(dockSide)
		f.icon = image.Rect(x, dock.Min.Y+f.dp(dockPad), x+f.dp(dockSide), dock.Min.Y+f.dp(dockPad+dockSide))
	}
	return win, dock
}

func (f *film) screenOf(i int) image.Rectangle {
	r := f.panes[i]
	if f.k.Grey.Panes[i].Head != "" {
		r.Min.Y += f.dp(paneHead)
	}
	return r
}

func (f *film) drawWorld(gtx layout.Context) {
	g := f.k.Grey
	win, dock := f.layout()
	r := f.dp(winRound)
	f.glowRound(gtx, win)
	l := f.look
	fillRRect(gtx, win.Inset(-1), r+1, alpha(color.NRGBA{}, shade(0.55)))
	fillRRect(gtx, win, r, l.win)
	func() {
		defer clip.UniformRRect(win, r).Push(gtx.Ops).Pop()
		title := image.Rect(win.Min.X, win.Min.Y, win.Max.X, win.Min.Y+f.dp(termTitle))
		paint.FillShape(gtx.Ops, l.chrome, clip.Rect(title).Op())
		for i := range 3 {
			c := image.Pt(win.Min.X+f.dp(18+20*float32(i)), title.Min.Y+title.Dy()/2)
			fillRRect(gtx, image.Rectangle{Min: c.Sub(image.Pt(f.dp(6), f.dp(6))), Max: c.Add(image.Pt(f.dp(6), f.dp(6)))}, f.dp(6), l.edge)
		}
		f.textAt(gtx, image.Pt(win.Min.X+f.dp(84), title.Min.Y), title.Dy(), theme.FontUI, 12, l.tab, "sam@sams-macbook: ~/src/shop")
		paint.FillShape(gtx.Ops, l.edge, clip.Rect{Min: image.Pt(win.Min.X, title.Max.Y-1), Max: image.Pt(win.Max.X, title.Max.Y)}.Op())
		dot := f.dotTab()
		for i, t := range f.tabs {
			bg, ink := l.chrome, l.tab
			if i+1 == g.Front {
				bg, ink = l.front, l.tabFront
			}
			paint.FillShape(gtx.Ops, bg, clip.Rect(t).Op())
			paint.FillShape(gtx.Ops, l.edge, clip.Rect{Min: image.Pt(t.Max.X-1, t.Min.Y), Max: t.Max}.Op())
			word := "claude"
			if i+1 == dot {
				word = "claude •"
			}
			w := f.measure(gtx, theme.FontMono, 12, word)
			f.textAt(gtx, image.Pt(t.Min.X+(t.Dx()-w)/2, t.Min.Y), t.Dy(), theme.FontMono, 12, ink, word)
		}
		if len(f.tabs) > 0 {
			s := f.tabs[0]
			paint.FillShape(gtx.Ops, l.edge, clip.Rect{Min: image.Pt(win.Min.X, s.Max.Y-1), Max: image.Pt(win.Max.X, s.Max.Y)}.Op())
		}
		for i, p := range f.panes {
			if i > 0 {
				paint.FillShape(gtx.Ops, l.edge, clip.Rect{Min: p.Min, Max: image.Pt(p.Min.X+1, p.Max.Y)}.Op())
			}
			if head := g.Panes[i].Head; head != "" {
				f.headAt(gtx, p, head)
			}
			if i >= len(f.screens) {
				continue
			}
			sr := f.screenOf(i)
			if i > 0 {
				sr.Min.X++
			}
			tgtx := gtx
			tgtx.Constraints = layout.Exact(sr.Size())
			t := op.Offset(sr.Min).Push(gtx.Ops)
			cl := clip.Rect{Max: sr.Size()}.Push(gtx.Ops)
			f.view.LayoutTerminalIn(tgtx, core.ID(fmt.Sprintf("grey-%d", i)), f.screens[i].sess, f.look.scheme())
			cl.Pop()
			t.Pop()
		}
	}()
	fillRRect(gtx, dock.Inset(-1), f.dp(18)+1, l.dockEdge)
	fillRRect(gtx, dock, f.dp(18), l.dock)
	x := dock.Min.X + f.dp(12)
	for i := range 6 {
		sq := image.Rect(x, dock.Min.Y+f.dp(dockPad), x+f.dp(dockSide), dock.Min.Y+f.dp(dockPad+dockSide))
		top, bottom := l.sq, l.sqEnd
		if i%2 == 1 {
			top, bottom = l.sqAlt, l.sqAltEnd
		}
		func() {
			defer clip.UniformRRect(sq, f.dp(13)).Push(gtx.Ops).Pop()
			paint.LinearGradientOp{Stop1: f32.Pt(0, float32(sq.Min.Y)), Color1: top, Stop2: f32.Pt(0, float32(sq.Max.Y)), Color2: bottom}.Add(gtx.Ops)
			paint.PaintOp{}.Add(gtx.Ops)
			paint.FillShape(gtx.Ops, l.sqTop, clip.Rect{Min: sq.Min, Max: image.Pt(sq.Max.X, sq.Min.Y+max(f.dp(1), 1))}.Op())
		}()
		x += f.dp(dockSide) + f.dp(dockGap)
	}
	if g.Icon && !f.run.lit && f.o.AppIcon.Size().X > 0 {
		s := float32(f.icon.Dx()) / float32(f.o.AppIcon.Size().X)
		t := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(s, s)).Offset(f32.Pt(float32(f.icon.Min.X), float32(f.icon.Min.Y)))).Push(gtx.Ops)
		f.o.AppIcon.Add(gtx.Ops)
		paint.PaintOp{}.Add(gtx.Ops)
		t.Pop()
	}
}

func (f *film) headAt(gtx layout.Context, p image.Rectangle, head string) {
	h := image.Rect(p.Min.X, p.Min.Y, p.Max.X, p.Min.Y+f.dp(paneHead))
	l := f.look
	paint.FillShape(gtx.Ops, l.win, clip.Rect(h).Op())
	x := h.Min.X + f.dp(20)
	before, folder, ok := strings.Cut(head, "~")
	f.textAt(gtx, image.Pt(x, h.Min.Y+f.dp(4)), h.Dy()-f.dp(4), theme.FontUI, 12, l.tab, before)
	if ok {
		x += f.measure(gtx, theme.FontUI, 12, before)
		w := f.measure(gtx, theme.FontUI, 12, "~"+folder)
		f.textAt(gtx, image.Pt(x, h.Min.Y+f.dp(4)), h.Dy()-f.dp(4), theme.FontUI, 12, l.tabFront, "~"+folder)
		y := h.Max.Y - f.dp(3)
		paint.FillShape(gtx.Ops, l.tab, clip.Rect{Min: image.Pt(x, y), Max: image.Pt(x+w, y+f.dp(1))}.Op())
	}
}

func (f *film) rows(i int) []string {
	sc := f.screens[i]
	cols := screenCols
	if sc.held != nil {
		cols, _ = sc.held.Size()
	}
	var out []string
	for _, l := range sc.shown() {
		for _, w := range wrap(l, cols) {
			out = append(out, unstyled(w))
		}
	}
	if sc.held != nil {
		if _, n := sc.held.Size(); n > 0 && len(out) > n {
			out = out[len(out)-n:]
		}
	}
	return out
}

func unstyled(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == 0x1b {
			j := strings.IndexByte(s[i:], 'm')
			if j < 0 {
				break
			}
			i += j + 1
			continue
		}
		r, n := utf8.DecodeRuneInString(s[i:])
		b.WriteRune(r)
		i += n
	}
	return b.String()
}

func (f *film) find(i int, text string, from int) (image.Rectangle, int, bool) {
	if i >= len(f.screens) {
		return image.Rectangle{}, 0, false
	}
	gtx := layout.Context{Metric: f.metric}
	cell, inset := f.view.TerminalCell(gtx)
	sr := f.screenOf(i)
	for row, l := range f.rows(i) {
		if row < from {
			continue
		}
		at := strings.Index(l, text)
		if at < 0 {
			continue
		}
		col := utf8.RuneCountInString(l[:at])
		n := utf8.RuneCountInString(text)
		x := sr.Min.X + inset + col*cell.X
		y := sr.Min.Y + inset + row*cell.Y
		return image.Rect(x, y, x+n*cell.X, y+cell.Y), row, true
	}
	return image.Rectangle{}, 0, false
}

func (f *film) promptBox() (image.Rectangle, bool) {
	cmd, row, ok := f.find(0, "Bash command", 0)
	if !ok || row == 0 {
		return image.Rectangle{}, false
	}
	return cmd.Sub(image.Pt(0, cmd.Dy())), true
}

func (f *film) findLast(i int, text string) (image.Rectangle, bool) {
	var last image.Rectangle
	found := false
	for from := 0; ; {
		r, row, ok := f.find(i, text, from)
		if !ok {
			return last, found
		}
		last, found, from = r, true, row+1
	}
}

func (f *film) aim() {
	f.z, f.off = 1, f32.Point{}
	win, _ := f.layout()
	f.subject = centreOf(win)
	f.light = f.subject
	c := f.k.Grey.Close
	if c == nil {
		return
	}
	a, row, ok := f.find(c.Pane, c.From, 0)
	if !ok {
		return
	}
	defer func() {
		f.subject = centreOf(f.toWindow(a))
		if b, _, ok := f.find(c.Pane, c.To, row); ok {
			f.subject = centreOf(f.toWindow(a.Union(b)))
		}
		f.subject.X = float32(f.px.X) / 2
		f.light = f.subject
	}()
	b, _, ok := f.find(c.Pane, c.To, row)
	if !ok {
		b = a
	}
	gtx := layout.Context{Metric: f.metric}
	_, inset := f.view.TerminalCell(gtx)
	subject := a.Union(b)
	subject.Min.X = f.screenOf(c.Pane).Min.X + inset
	subject.Max.X = max(subject.Max.X, f.lineEnd(c.Pane, a, b))
	for _, m := range c.Also {
		if r, ok := f.findLast(m.Pane, m.Text); ok {
			first, _, _ := f.find(m.Pane, "", 0)
			sr := f.screenOf(m.Pane)
			r.Min.X = sr.Min.X + inset
			r.Max.X = max(r.Max.X, f.lineEnd(m.Pane, first, r))
			subject = subject.Union(r)
		}
	}
	block := subject
	strip := win.Min.Y + f.dp(termTitle)
	if c.Tab || c.Strip {
		block.Min.Y = min(block.Min.Y, strip)
	}
	if c.Strip {
		for _, t := range f.tabs {
			block = block.Union(t)
		}
		_, dock := f.layout()
		block = block.Union(win).Union(dock)
	}
	if c.Heads {
		for i := range f.panes {
			block.Min.Y = min(block.Min.Y, f.panes[i].Min.Y)
		}
	}
	block = block.Inset(-f.dp(12))
	room := image.Rect(0, f.dp(filmBar), f.px.X, f.px.Y-f.dp(filmBar))
	if f.k.Problem > 0 {
		room.Max.Y -= f.dp(28 + 70 + 16)
	}
	cell, _ := f.view.TerminalCell(gtx)
	sr := f.screenOf(c.Pane)
	place := func(block image.Rectangle) (float32, f32.Point) {
		z := min(0.84*float32(room.Dx())/float32(block.Dx()), float32(room.Dy())/float32(block.Dy()), greyMaxZoom)
		z = max(z, 1)
		m := f32.Pt(float32(block.Min.X+block.Max.X)/2, float32(block.Min.Y+block.Max.Y)/2)
		want := f32.Pt(float32(room.Min.X+room.Max.X)/2, float32(room.Min.Y+room.Max.Y)/2)
		off := want.Sub(m.Mul(z))
		top := (float32(room.Min.Y) - off.Y) / z
		if rowsTop := float32(sr.Min.Y + inset); cell.Y > 0 && top > rowsTop && top < float32(sr.Max.Y) {
			next := rowsTop + float32(math.Ceil(float64((top-rowsTop)/float32(cell.Y))))*float32(cell.Y)
			off.Y -= (next - top) * z
		}
		if top := (float32(room.Min.Y) - off.Y) / z; top > float32(win.Min.Y) && top < float32(strip) {
			off.Y -= (float32(strip) - top) * z
		}
		off.X = clampf(off.X, float32(f.px.X)-float32(f.px.X)*z, 0)
		off.Y = clampf(off.Y, float32(f.px.Y)-float32(f.px.Y)*z, 0)
		off.X = f.betweenTabs(off, z, block)
		off.Y = f.dockWhole(off, z)
		return z, off
	}
	z, off := place(block)
	for range 4 {
		top, bottom := (float32(room.Min.Y)-off.Y)/z, (float32(room.Max.Y)-off.Y)/z
		right := (float32(room.Max.X) - off.X) / z
		var cut image.Rectangle
		rows := f.rows(c.Pane)
		for r := range rows {
			y0 := sr.Min.Y + inset + r*cell.Y
			if float32(y0+cell.Y) <= top || float32(y0) >= bottom {
				continue
			}
			row := image.Rect(sr.Min.X+inset, y0, sr.Min.X+inset+cell.X, y0+cell.Y)
			if end := f.lineEnd(c.Pane, row, row); float32(end) > right {
				cut = cut.Union(image.Rect(row.Min.X, row.Min.Y, end, row.Max.Y))
			}
		}
		if cut.Empty() {
			break
		}
		block.Max.X = max(block.Max.X, cut.Max.X+f.dp(12))
		z, off = place(block)
	}
	f.z, f.off = z, off
}

func (f *film) dockWhole(off f32.Point, z float32) float32 {
	_, dock := f.layout()
	foot := float32(f.px.Y - f.dp(filmBar))
	top, bottom := float32(dock.Min.Y)*z+off.Y, float32(dock.Max.Y)*z+off.Y
	if top >= foot || bottom <= foot {
		return off.Y
	}
	if down := off.Y + (foot - top); down <= 0 {
		return down
	}
	return max(off.Y-(bottom-foot)-float32(f.dp(8)), float32(f.px.Y)-float32(f.px.Y)*z)
}

func (f *film) betweenTabs(off f32.Point, z float32, block image.Rectangle) float32 {
	if len(f.tabs) == 0 || (float32(f.dp(filmBar))-off.Y)/z >= float32(f.tabs[0].Max.Y) {
		return off.X
	}
	edge := (float32(f.px.X) - off.X) / z
	lo, hi := float32(f.px.X)-float32(f.px.X)*z, float32(0)
	best, moved := off.X, float32(-1)
	for _, t := range f.tabs {
		if edge <= float32(t.Min.X) || edge >= float32(t.Max.X) {
			continue
		}
		for _, x := range []float32{float32(t.Min.X), float32(t.Max.X)} {
			o := float32(f.px.X) - x*z
			left := -o / z
			if o < lo || o > hi || x < float32(block.Max.X) || left > float32(block.Min.X) {
				continue
			}
			if d := abs32(o - off.X); moved < 0 || d < moved {
				best, moved = o, d
			}
		}
	}
	return best
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func (f *film) lineEnd(pane int, a, b image.Rectangle) int {
	gtx := layout.Context{Metric: f.metric}
	cell, inset := f.view.TerminalCell(gtx)
	sr := f.screenOf(pane)
	rows := f.rows(pane)
	from := (a.Min.Y - sr.Min.Y - inset) / max(cell.Y, 1)
	to := (b.Min.Y - sr.Min.Y - inset) / max(cell.Y, 1)
	end := a.Max.X
	for r := from; r <= to && r < len(rows); r++ {
		end = max(end, sr.Min.X+inset+utf8.RuneCountInString(strings.TrimRight(rows[r], " "))*cell.X)
	}
	return end
}

func (f *film) toWindow(r image.Rectangle) image.Rectangle {
	p := func(q image.Point) image.Point {
		return f32.Pt(float32(q.X), float32(q.Y)).Mul(f.z).Add(f.off).Round()
	}
	return image.Rectangle{Min: p(r.Min), Max: p(r.Max)}
}

func (f *film) draw(gtx layout.Context, bento func(gtx layout.Context)) {
	g := f.k.Grey
	paint.FillShape(gtx.Ops, color.NRGBA{A: 255}, clip.Rect{Max: f.px}.Op())
	picture := op.Record(gtx.Ops)
	func() {
		defer clip.UniformRRect(f.gate(), f.dp(gateRound)).Push(gtx.Ops).Pop()
		defer op.Affine(f32.Affine2D{}.Offset(f.sway().Mul(f.o.Scale))).Push(gtx.Ops).Pop()
		f.backdrop(gtx)
		cam := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(f.z, f.z)).Offset(f.off)).Push(gtx.Ops)
		f.drawWorld(gtx)
		for i, m := range g.Marks {
			if r, ok := f.markLoop(gtx, m); ok {
				f.layer[fmt.Sprintf("mark:%d", i)] = f.toWindow(r)
			}
		}
		if g.Wait != "" {
			if box, ok := f.promptBox(); ok {
				end := f.lineEnd(0, box, box)
				f.chip(gtx, image.Pt(end-f.dp(16), box.Min.Y+box.Dy()/2), g.Wait)
			}
		}
		if g.Yes > 0 {
			if box, ok := f.promptBox(); ok {
				end := f.lineEnd(0, box, box)
				words := fmt.Sprintf("Yes ×%d", g.Yes)
				w := f.measure(gtx, theme.FontUIBold, 44, words)
				h := f.dp(60)
				r := image.Rect(end-f.dp(24)-w-f.dp(16), box.Min.Y+box.Dy()/2-h/2, end-f.dp(24), box.Min.Y+box.Dy()/2+h/2)
				fillRRect(gtx, r, f.dp(6), f.look.win)
				f.textAt(gtx, image.Pt(r.Min.X+f.dp(8), r.Min.Y), h, theme.FontUIBold, 44, f.look.hi, words)
				f.layer["yes"] = f.toWindow(r)
			}
		}
		cam.Pop()
		if f.icon != (image.Rectangle{}) {
			f.layer["icon"] = f.toWindow(f.icon)
		}
		f.motes(gtx)
		f.pool(gtx)
		if f.k.Problem > 0 {
			f.card(gtx, f.k.Problem)
		}
		f.mottle(gtx)
		f.grain(gtx)
		f.dust(gtx)
		f.irisOver(gtx)
		f.lampOver(gtx)
	}()
	f.lampOn(gtx, picture.Stop())
	f.gateEdge(gtx)
	if words := f.run.lamp; words > 0 {
		at := image.Pt(f.dp(56), f.px.Y-f.dp(filmBar))
		d := f.tracked(gtx, at, f.dp(filmBar), theme.FontUIMedium, 12, alpha(g5, words), "A short film · staged · not your Mac")
		f.layer["staged"] = image.Rectangle{Min: at, Max: at.Add(d)}
		f.keysLine(gtx, f.px.Y-f.dp(filmBar), f.dp(filmBar), words)
	}
	f.demoBar(gtx)
	f.iconLit(gtx)
	if bento != nil && f.run.bento > 0 {
		o := paint.PushOpacity(gtx.Ops, float32(f.run.bento))
		bento(gtx)
		o.Pop()
	}
}

func (f *film) markLoop(gtx layout.Context, m GreyMark) (image.Rectangle, bool) {
	b, ok := f.callOf(m.Pane, m.Text)
	if !ok {
		return image.Rectangle{}, false
	}
	s := float32(max(f.dp(1), 1))
	seed := uint32(0)
	if !f.still {
		seed = uint32(f.frame() / 3)
	}
	paint.FillShape(gtx.Ops, f.look.mark, clip.Stroke{Path: loop(gtx.Ops, b, s, seed, 1, &f.loops), Width: 2 * s}.Op())
	by := 4 * s
	return image.Rectangle{
		Min: b.min.Sub(f32.Pt(by, by)).Round(),
		Max: b.max.Add(f32.Pt(by, by)).Round(),
	}, true
}

func (f *film) callOf(pane int, text string) (b loopBox, ok bool) {
	if pane >= len(f.screens) {
		return b, false
	}
	rows := f.rows(pane)
	row, at := -1, 0
	for i, l := range rows {
		if j := strings.Index(l, text); j >= 0 {
			row, at = i, j
		}
	}
	if row < 0 {
		return b, false
	}
	l := rows[row]
	from, to := at, at+len(text)
	for from > 0 && l[from-1] != ' ' {
		from--
	}
	for to < len(l) && l[to] != ' ' {
		to++
	}
	cell, inset := f.view.TerminalCell(layout.Context{Metric: f.metric})
	sr := f.screenOf(pane)
	x := float32(sr.Min.X + inset + utf8.RuneCountInString(l[:from])*cell.X)
	w := float32(utf8.RuneCountInString(l[from:to]) * cell.X)
	mid := float32(sr.Min.Y+inset+row*cell.Y) + float32(cell.Y)/2
	blank := func(i int) bool { return i < 0 || i >= len(rows) || strings.TrimSpace(rows[i]) == "" }
	low := float32(cell.Y) / 60
	reach := func(i int, way float32) float32 {
		if blank(i) {
			return 0.72 * float32(cell.Y)
		}
		return float32(cell.Y)/2 + way*low
	}
	b.min = f32.Pt(x-float32(cell.X)/2, mid-reach(row-1, -1))
	b.max = f32.Pt(x+w+float32(cell.X)/2, mid+reach(row+1, 1))
	b.free = [4]bool{
		from < 2 || l[from-2] == ' ',
		blank(row - 1),
		to+1 >= len(l) || l[to+1] == ' ',
		blank(row + 1),
	}
	return b, true
}

var irisPicture = picture(func() *image.NRGBA {
	return radial(256, 256, func(x, y float64) color.NRGBA {
		d := math.Hypot(x-0.5, y-0.5) * 2
		return color.NRGBA{A: uint8(math.Round(255 * eased((d-0.93)/0.07)))}
	})
})

func (f *film) irisOver(gtx layout.Context) {
	if f.run.iris >= 1 {
		return
	}
	gate := f.gate()
	c := gate.Min.Add(gate.Max).Div(2)
	r := int(math.Hypot(float64(gate.Dx()), float64(gate.Dy())) / 2 * 1.08 * eased(f.run.iris))
	in := image.Rect(c.X-r, c.Y-r, c.X+r, c.Y+r)
	stretchAt(gtx, irisPicture(), in)
	all := f.over()
	for _, out := range []image.Rectangle{
		{Min: all.Min, Max: image.Pt(all.Max.X, in.Min.Y)},
		{Min: image.Pt(all.Min.X, in.Max.Y), Max: all.Max},
		{Min: image.Pt(all.Min.X, in.Min.Y), Max: image.Pt(in.Min.X, in.Max.Y)},
		{Min: image.Pt(in.Max.X, in.Min.Y), Max: image.Pt(all.Max.X, in.Max.Y)},
	} {
		if out = out.Intersect(all); !out.Empty() {
			paint.FillShape(gtx.Ops, color.NRGBA{A: 255}, clip.Rect(out).Op())
		}
	}
}

func (f *film) lampOn(gtx layout.Context, picture op.CallOp) {
	if f.run.lamp > 0 {
		picture.Add(gtx.Ops)
	}
}

func (f *film) lampOver(gtx layout.Context) {
	level := f.run.lamp
	if f.run.flutter > 0 && !f.still {
		level *= 1 - f.run.flutter*roll(uint32(f.frame())*5+11).next()
	}
	if level >= 1 {
		return
	}
	paint.FillShape(gtx.Ops, alpha(color.NRGBA{}, shade(1-level)), clip.Rect(f.over()).Op())
}

const (
	iconSide      = 54
	iconRound     = 13
	iconGlowOut   = 6
	iconGlowSoft  = 17
	iconGlowPeak  = 0.2
	iconGlowReach = 56
)

func iconGlowAt(d float64) float64 {
	return 0.5 * math.Erfc((d-iconGlowOut)/(iconGlowSoft*math.Sqrt2))
}

var iconGlowPicture = picture(func() *image.NRGBA {
	const whole = iconSide + 2*iconGlowReach
	return radial(96, 96, func(x, y float64) color.NRGBA {
		qx := math.Abs(x-0.5)*whole - (iconSide/2 - iconRound)
		qy := math.Abs(y-0.5)*whole - (iconSide/2 - iconRound)
		d := math.Hypot(max(qx, 0), max(qy, 0)) + min(max(qx, qy), 0) - iconRound
		return alpha(glow, min(iconGlowAt(max(d, 0))/iconGlowAt(0), 1))
	})
})

func (f *film) iconLit(gtx layout.Context) {
	r, ok := f.layer["icon"]
	if !f.run.lit || !ok || f.run.bento >= 1 || f.o.AppIcon.Size().X == 0 {
		return
	}
	defer paint.PushOpacity(gtx.Ops, float32(1-f.run.bento)).Pop()
	if dark := 1 - f.run.lamp; dark > 0 {
		by := int(math.Round(float64(r.Dx()) * iconGlowReach / iconSide))
		o := paint.PushOpacity(gtx.Ops, float32(lit(0, iconGlowPeak*iconGlowAt(0)*dark)))
		stretchAt(gtx, iconGlowPicture(), r.Inset(-by))
		o.Pop()
	}
	s := float32(r.Dx()) / float32(f.o.AppIcon.Size().X)
	t := op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(s, s)).Offset(f32.Pt(float32(r.Min.X), float32(r.Min.Y)))).Push(gtx.Ops)
	f.o.AppIcon.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	t.Pop()
}

func (f *film) demoBar(gtx layout.Context) {
	f.layer["exit"], f.layer["sound"] = greyDemoBar(gtx, f.o.Theme, f.px, f.soundOff, f.soundHint)
}

func greyDemoBar(gtx layout.Context, th *theme.Theme, px image.Point, soundOff, hint bool) (exit, sound image.Rectangle) {
	h := gtx.Dp(unit.Dp(ui.DemoBarDp))
	words := "Demo"
	if hint {
		words += ui.DemoSoundHint
	}
	writeAt(gtx, th, image.Pt(gtx.Dp(20), 0), h, theme.FontUIBold, 12, g6, words)
	exit = greyButton(gtx, th, h, px.X-gtx.Dp(12), "Exit Demo  Esc", nil)
	mark := soundMarks.on
	if soundOff {
		mark = soundMarks.off
	}
	sound = greyButton(gtx, th, h, exit.Min.X-gtx.Dp(8), ui.DemoSoundLabel(soundOff), mark)
	return exit, sound
}

var soundMarks = struct{ on, off *widget.Icon }{kit.MustIcon(icons.AVVolumeUp), kit.MustIcon(icons.AVVolumeOff)}

func greyButton(gtx layout.Context, th *theme.Theme, h, right int, words string, mark *widget.Icon) image.Rectangle {
	w := measureText(gtx, th, theme.FontUI, 13, words) + gtx.Dp(24)
	side := gtx.Dp(14)
	if mark != nil {
		w += side + gtx.Dp(6)
	}
	eh := gtx.Dp(28)
	r := image.Rect(right-w, (h-eh)/2, right, (h+eh)/2)
	fillRRect(gtx, r, gtx.Dp(5), g5)
	fillRRect(gtx, r.Inset(gtx.Dp(1)), gtx.Dp(5)-gtx.Dp(1), color.NRGBA{A: 255})
	x := r.Min.X + gtx.Dp(12)
	if mark != nil {
		at := op.Offset(image.Pt(x, r.Min.Y+(eh-side)/2)).Push(gtx.Ops)
		igtx := gtx
		igtx.Constraints = layout.Exact(image.Pt(side, side))
		kit.DrawIcon(igtx, mark, g7)
		at.Pop()
		x += side + gtx.Dp(6)
	}
	writeAt(gtx, th, image.Pt(x, r.Min.Y), eh, theme.FontUI, 13, g7, words)
	return r
}

func (f *film) tabOf(h GreyHand) image.Rectangle {
	if h.Tab <= 0 || h.Tab > len(f.tabs) {
		return image.Rectangle{}
	}
	return f.toWindow(f.tabs[h.Tab-1])
}

func (h GreyHand) presses(front int) bool {
	return h.Shown && (h.Icon || h.On != "" || h.Tab > 0 && h.Tab != front)
}

func (f *film) handAt() (f32.Point, bool) { return f.handOf(f.k.Grey.Hand) }

func (f *film) handOf(h GreyHand) (f32.Point, bool) {
	if !h.Shown {
		return f32.Point{}, false
	}
	var at f32.Point
	switch {
	case h.Icon:
		at = f32.Pt(float32(f.icon.Max.X-f.dp(4)), float32(f.icon.Max.Y-f.dp(6)))
	case h.Tab > 0 && h.Tab <= len(f.tabs):
		t := f.tabs[h.Tab-1]
		at = f32.Pt(float32(t.Min.X+t.Dx()/2), float32(t.Max.Y-f.dp(3)))
	case h.On != "":
		r, _, ok := f.find(h.Pane, h.On, 0)
		if !ok {
			return at, false
		}
		at = f32.Pt(float32(r.Max.X+f.dp(8)), float32(r.Min.Y+r.Dy()/2))
	default:
		return at, false
	}
	return at.Mul(f.z).Add(f.off), true
}

func radial(w, h int, at func(x, y float64) color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, at((float64(x)+0.5)/float64(w), (float64(y)+0.5)/float64(h)))
		}
	}
	return img
}

func (f *film) chip(gtx layout.Context, right image.Point, words string) {
	w := f.measure(gtx, theme.FontUIBold, 15, words)
	h := f.dp(26)
	r := image.Rect(right.X-w-f.dp(20), right.Y-h/2, right.X, right.Y+h/2)
	fillRRect(gtx, r, f.dp(3), f.look.plate)
	f.textAt(gtx, image.Pt(r.Min.X+f.dp(10), r.Min.Y), h, theme.FontUIBold, 15, f.look.plateInk, words)
	f.layer["wait"] = f.toWindow(r)
}

func (f *film) card(gtx layout.Context, n int) {
	p, ok := problemOf(n)
	if !ok {
		return
	}
	l := f.look
	ring := f.dp(36)
	tw := f.measure(gtx, theme.FontUIBold, 30, p.Line)
	pad := f.dp(18)
	w := pad + ring + f.dp(16) + tw + f.dp(26)
	h := f.dp(70)
	bottom := f.px.Y - f.dp(filmBar+28)
	r := image.Rect(f.dp(56), bottom-h, f.dp(56)+w, bottom)
	fillRRect(gtx, r, f.dp(3), l.plate)
	paint.FillShape(gtx.Ops, l.plateLine, clip.Stroke{Path: clip.UniformRRect(r.Inset(f.dp(5)), f.dp(1)).Path(gtx.Ops), Width: float32(max(f.dp(1)/2, 1))}.Op())
	f.ring(gtx, image.Pt(r.Min.X+pad, r.Min.Y+(h-ring)/2), ring, l.plateInk, l.plateInk, 17, n)
	f.textAt(gtx, image.Pt(r.Min.X+pad+ring+f.dp(16), r.Min.Y), h, theme.FontUIBold, 30, l.plateInk, p.Line)
	f.layer[fmt.Sprintf("card:%d", n)] = r
}

func (f *film) ring(gtx layout.Context, at image.Point, side int, edge, ink color.NRGBA, size unit.Sp, n int) {
	drawRing(gtx, f.o.Theme, at, side, edge, ink, size, n)
}

func drawRing(gtx layout.Context, th *theme.Theme, at image.Point, side int, edge, ink color.NRGBA, size unit.Sp, n int) {
	c := f32.Pt(float32(at.X+side/2), float32(at.Y+side/2))
	rad := float32(side) / 2
	paint.FillShape(gtx.Ops, edge, clip.Stroke{Path: clip.Ellipse{Min: c.Sub(f32.Pt(rad, rad)).Round(), Max: c.Add(f32.Pt(rad, rad)).Round()}.Path(gtx.Ops), Width: float32(gtx.Dp(1.5))}.Op())
	s := fmt.Sprint(n)
	w := measureText(gtx, th, theme.FontUIBold, size, s)
	writeAt(gtx, th, image.Pt(at.X+(side-w)/2, at.Y), side, theme.FontUIBold, size, ink, s)
}

func (f *film) textAt(gtx layout.Context, at image.Point, h int, fnt font.Font, size unit.Sp, c color.NRGBA, words string) image.Point {
	return writeAt(gtx, f.o.Theme, at, h, fnt, size, c, words)
}

func (f *film) measure(gtx layout.Context, fnt font.Font, size unit.Sp, words string) int {
	return measureText(gtx, f.o.Theme, fnt, size, words)
}

func (f *film) tracked(gtx layout.Context, at image.Point, h int, fnt font.Font, size unit.Sp, c color.NRGBA, words string) image.Point {
	return writeTracked(gtx, f.o.Theme, at, h, fnt, size, c, words)
}

func writeAt(gtx layout.Context, th *theme.Theme, at image.Point, h int, fnt font.Font, size unit.Sp, c color.NRGBA, words string) image.Point {
	words = oswords.Say(words)
	gtx.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	m := op.Record(gtx.Ops)
	paint.ColorOp{Color: c}.Add(gtx.Ops)
	mat := m.Stop()
	rec := op.Record(gtx.Ops)
	d := widget.Label{MaxLines: 1}.Layout(gtx, th.Shaper, fnt, size, words, mat)
	call := rec.Stop()
	t := op.Offset(image.Pt(at.X, at.Y+(h-d.Size.Y)/2)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	t.Pop()
	return image.Pt(d.Size.X, h)
}

func measureText(gtx layout.Context, th *theme.Theme, fnt font.Font, size unit.Sp, words string) int {
	words = oswords.Say(words)
	gtx.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	m := op.Record(gtx.Ops)
	d := widget.Label{MaxLines: 1}.Layout(gtx, th.Shaper, fnt, size, words, op.CallOp{})
	m.Stop()
	return d.Size.X
}

func writeTracked(gtx layout.Context, th *theme.Theme, at image.Point, h int, fnt font.Font, size unit.Sp, c color.NRGBA, words string) image.Point {
	x := at.X
	gap := int(float32(gtx.Sp(size)) * 0.16)
	for _, r := range strings.ToUpper(oswords.Say(words)) {
		d := writeAt(gtx, th, image.Pt(x, at.Y), h, fnt, size, c, string(r))
		x += d.X + gap
	}
	return image.Pt(x-at.X-gap, h)
}

func fillRRect(gtx layout.Context, r image.Rectangle, rad int, c color.NRGBA) {
	paint.FillShape(gtx.Ops, c, clip.UniformRRect(r, rad).Op(gtx.Ops))
}

func centreOf(r image.Rectangle) f32.Point {
	return f32.Pt(float32(r.Min.X+r.Max.X)/2, float32(r.Min.Y+r.Max.Y)/2)
}

func unitDp(v float32) unit.Dp { return unit.Dp(v) }

const (
	dotEvery = 1700 * time.Millisecond
	dotFor   = 1200 * time.Millisecond
)

func (f *film) dotTab() int {
	g := f.k.Grey
	if g == nil || g.Tabs == 0 || f.at%dotEvery >= dotFor {
		return 0
	}
	n := int(f.at / dotEvery)
	for try := 0; try < g.Tabs; try++ {
		t := 1 + (n*5+2+try)%g.Tabs
		if t != g.Front && t != 7 {
			return t
		}
	}
	return 0
}

const filmKeys = "← → scenes · Space pause · Esc exit"

func (f *film) keysLine(gtx layout.Context, y, h int, light float64) {
	var probe op.Ops
	pg := gtx
	pg.Ops = &probe
	w := writeTracked(pg, f.o.Theme, image.Point{}, h, theme.FontUIMedium, 12, g5, filmKeys).X
	at := image.Pt(f.px.X-f.dp(56)-w, y)
	d := f.tracked(gtx, at, h, theme.FontUIMedium, 12, alpha(g5, light), filmKeys)
	f.layer["keys"] = image.Rectangle{Min: at, Max: at.Add(d)}
}
