package ui

import (
	"image"
	"math"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const fileDragSlop unit.Dp = 5

const fileDragOpenAfter = 600 * time.Millisecond

const fileDragHome = 250 * time.Millisecond

const fileDragEdge unit.Dp = 24

type fileDrop struct {
	ok   bool
	wt   core.ID
	dir  string
	ring string
	pane core.ID
	why  string
}

type dragTag struct{ _ byte }

type fileDrag struct {
	tags             map[string]*dragTag
	host             string
	armed, moving    bool
	wt               core.ID
	paths            []string
	lead             string
	press, at        f32.Point
	origin           f32.Point
	mods             key.Modifiers
	drop             fileDrop
	hover            string
	hoverSince       time.Time
	home             time.Time
	homeFrom, homeTo f32.Point
	homeHost         string
	homeLabel        string
}

func (d *fileDrag) tag(host string) *dragTag {
	if d.tags == nil {
		d.tags = map[string]*dragTag{}
	}
	t, ok := d.tags[host]
	if !ok {
		t = new(dragTag)
		d.tags[host] = t
	}
	return t
}

func (d *fileDrag) reset() {
	*d = fileDrag{tags: d.tags, home: d.home, homeFrom: d.homeFrom, homeTo: d.homeTo, homeHost: d.homeHost, homeLabel: d.homeLabel}
}

func (d *fileDrag) cancel(now time.Time) bool {
	if !d.moving {
		return false
	}
	d.goHome(now)
	return true
}

func (d *fileDrag) goHome(now time.Time) {
	d.home, d.homeFrom, d.homeTo, d.homeHost, d.homeLabel = now, d.at, d.press, d.host, d.chipLabel()
	d.reset()
}

func (d *fileDrag) chipLabel() string {
	if d.lead == "" {
		return ""
	}
	label := path.Base(d.lead)
	if n := len(d.paths); n > 1 {
		label += "  " + kit.Plural(n, "item", "items")
	}
	if d.mods.Contain(key.ModAlt) {
		label = "+ " + label
	}
	return label
}

func (u *UI) FileDragEvents(gtx layout.Context, host string, geo uiview.TreeGeo) {
	d := &u.fileDrag
	tag := d.tag(host)
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: tag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel | pointer.Move | pointer.Leave})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Move:
			if u.finderActive() {
				u.finderOver(host, e.Position, geo)
			}
		case pointer.Leave:
			u.finderLeft(host)
		case pointer.Press:
			if d.moving {
				continue
			}
			d.reset()
			if e.Buttons != pointer.ButtonPrimary || e.Modifiers.Contain(keymap.Shortcut()) || e.Modifiers.Contain(key.ModShift) {
				continue
			}
			r, ok := geo.RowAt(int(e.Position.Y))
			if !ok || r.File == nil || r.Worktree == nil || r.File.Loading || r.File.Filter || r.File.Foot {
				continue
			}
			d.armed, d.host, d.wt, d.lead = true, host, r.Worktree.ID, r.File.Path
			d.paths = u.selectedPaths(host, r.Worktree.ID, r.File.Path)
			d.press, d.at = e.Position, e.Position
			d.origin = layoutPt(u.lastPress).Sub(e.Position)
		case pointer.Drag:
			if !d.armed || d.host != host {
				continue
			}
			d.at, d.mods = e.Position, e.Modifiers
			if !d.moving && hypot(d.at.Sub(d.press)) >= float32(gtx.Dp(fileDragSlop)) {
				d.moving = true
				gtx.Execute(pointer.GrabCmd{Tag: tag, ID: e.PointerID})
				gtx.Execute(key.FocusCmd{Tag: &u.rootTag})
				u.keepDragSelection(host)
			}
			if d.moving {
				d.drop = u.fileDropAt(gtx, geo)
			}
		case pointer.Release:
			if !d.moving || d.host != host {
				if d.host == host {
					d.reset()
				}
				continue
			}
			d.at, d.mods = e.Position, e.Modifiers
			d.drop = u.fileDropAt(gtx, geo)
			if !u.dropFiles() {
				d.goHome(gtx.Now)
				continue
			}
			d.reset()
		case pointer.Cancel:
			if d.moving && d.host == host {
				d.goHome(gtx.Now)
			} else if d.host == host {
				d.reset()
			}
		}
	}
	if d.moving && d.host == host {
		u.fileDragTick(gtx, geo)
	}
}

func (u *UI) FileDragArea(gtx layout.Context, host string) {
	d := &u.fileDrag
	if d.moving && d.host == host && !d.drop.ok {
		pointer.CursorNotAllowed.Add(gtx.Ops)
	} else if d.moving && d.host == host {
		pointer.CursorGrabbing.Add(gtx.Ops)
	}
	event.Op(gtx.Ops, d.tag(host))
}

func (u *UI) keepDragSelection(host string) {
	d := &u.fileDrag
	if len(d.paths) < 2 {
		return
	}
	sel := u.FileSel(host)
	sel.Reset(string(d.wt), d.lead)
	sel.Rows = map[string]bool{}
	for _, p := range d.paths {
		sel.Rows[p] = true
	}
}

func (u *UI) fileDropAt(gtx layout.Context, geo uiview.TreeGeo) fileDrop {
	d := &u.fileDrag
	if !geo.InList(d.at) {
		win := d.at.Add(d.origin).Round()
		for id, r := range u.main.pane.rects {
			if win.In(r.Add(u.main.paneAt)) {
				if _, w, p, ok := u.state.Pane(id); ok && (p.Kind == core.PaneAgent || p.Kind == core.PaneShell) {
					if why := u.state.RemEnvFileWhy(core.FileOpTypePaths, d.wt, w.ID); why != "" {
						return fileDrop{why: why}
					}
					return fileDrop{ok: true, pane: id}
				}
			}
		}
		return fileDrop{}
	}
	drop := u.dropAt(d.host, geo, d.at, d.wt, d.paths)
	op := core.FileOpDragMove
	if dragCopies(d.mods, d.wt, drop.wt) {
		op = core.FileOpDragCopy
	}
	if why := u.state.RemEnvFileWhy(op, d.wt, drop.wt); drop.ok && why != "" {
		return fileDrop{why: why}
	}
	return drop
}

func dragCopies(mods key.Modifiers, from, to core.ID) bool {
	if from != to {
		return !mods.Contain(keymap.Shortcut())
	}
	return mods.Contain(key.ModAlt)
}

func (u *UI) dropAt(host string, geo uiview.TreeGeo, at f32.Point, fromWT core.ID, from []string) fileDrop {
	if !geo.InList(at) {
		return fileDrop{}
	}
	drop := fileDrop{ok: true, wt: fromWT}
	if r, ok := geo.RowAt(int(at.Y)); ok {
		switch {
		case r.File != nil && r.Worktree != nil:
			drop.wt = r.Worktree.ID
			if r.File.Dir {
				drop.dir, drop.ring = r.File.Path, r.File.Path
			} else if dir := path.Dir(r.File.Path); dir != "." {
				drop.dir, drop.ring = dir, dir
			}
		case r.Worktree != nil:
			drop.wt = r.Worktree.ID
		default:
			return fileDrop{}
		}
	} else if host != u.WindowFileHost().Key {
		return fileDrop{}
	} else if drop.wt == "" {
		wt, ok := u.DockWorktree()
		if !ok {
			return fileDrop{}
		}
		drop.wt = wt.ID
	}
	if drop.wt == fromWT && slices.ContainsFunc(from, func(p string) bool { return core.Under(drop.dir, p) }) {
		return fileDrop{}
	}
	return drop
}

func (u *UI) fileDragTick(gtx layout.Context, geo uiview.TreeGeo) {
	d := &u.fileDrag
	ring := d.drop.ring
	closed := ring != "" && !u.DirOpen.Is(uiview.DirKey(d.drop.wt, ring))
	switch {
	case !closed:
		d.hover = ""
	case d.hover != ring:
		d.hover, d.hoverSince = ring, gtx.Now
	case gtx.Now.Sub(d.hoverSince) >= fileDragOpenAfter:
		u.ToggleDir(d.drop.wt, ring)
		d.hover = ""
	}
	if d.hover != "" {
		gtx.Execute(op.InvalidateCmd{At: d.hoverSince.Add(fileDragOpenAfter)})
	}
	edge := float32(gtx.Dp(fileDragEdge))
	if geo.Scroll != nil && geo.InList(f32.Pt(d.at.X, d.at.Y)) || geo.Scroll != nil && d.at.Y < edge {
		switch {
		case d.at.Y < edge:
			geo.Scroll(-gtx.Dp(4))
			gtx.Execute(op.InvalidateCmd{})
		case geo.ListH > 0 && d.at.Y > float32(geo.ListH)-edge:
			geo.Scroll(gtx.Dp(4))
			gtx.Execute(op.InvalidateCmd{})
		}
	}
}

func (u *UI) fileDragSpace(e key.Event) bool {
	d := &u.fileDrag
	if !d.moving || e.Name != key.NameSpace {
		return false
	}
	if d.drop.ring != "" && !u.DirOpen.Is(uiview.DirKey(d.drop.wt, d.drop.ring)) {
		u.ToggleDir(d.drop.wt, d.drop.ring)
	}
	return true
}

func (u *UI) dropFiles() bool {
	d := &u.fileDrag
	if !d.drop.ok {
		return false
	}
	root, ok := u.worktreeRoot(d.wt)
	from, found := u.state.Worktree(d.wt)
	if !ok || !found {
		return false
	}
	abs := make([]string, len(d.paths))
	for i, p := range d.paths {
		abs[i] = filepath.Join(root, filepath.FromSlash(p))
	}
	if d.drop.pane != "" {
		t := u.shells(d.drop.pane)
		if t == nil {
			return false
		}
		words, paste := dropWords(u.absPaths(from, d.paths))
		if paste {
			_ = t.Paste(words)
		} else {
			_ = t.Write([]byte(words))
		}
		return true
	}
	copying := dragCopies(d.mods, d.wt, d.drop.wt)
	cmd := core.PasteFiles{WorktreeID: d.drop.wt, Dir: d.drop.dir, Sources: abs, Move: !copying}
	if copying {
		u.sink.Push(cmd)
	} else {
		u.sendGuarded("moved", d.wt, d.paths, nil, []core.Command{cmd})
	}
	u.openPasteDir(d.drop.wt, d.drop.dir)
	return true
}

func shellQuote(p string) string {
	if !strings.ContainsAny(p, " \t'\"\\$`!*?[](){}<>|&;#~") && !hasControl(p) {
		return p
	}
	return "'" + strings.ReplaceAll(p, "'", `'\''`) + "'"
}

func dropWords(paths []string) (words string, paste bool) {
	quoted := make([]string, len(paths))
	for i, p := range paths {
		quoted[i] = shellQuote(p)
		paste = paste || hasControl(p)
	}
	return strings.Join(quoted, " ") + " ", paste
}

func hasControl(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return r < 0x20 || r == 0x7f || r >= 0x80 && r < 0xa0 })
}

func (u *UI) FileDragRow(host string, wt core.ID, p string) (held, ring, under bool) {
	d := &u.fileDrag
	if !d.moving {
		ring, under = u.finderRing(host, wt, p)
		return false, ring, under
	}
	if d.host == host && d.wt == wt && !d.mods.Contain(key.ModAlt) && slices.ContainsFunc(d.paths, func(h string) bool { return core.Under(p, h) }) {
		held = true
	}
	if d.drop.ok && d.drop.pane == "" && d.drop.wt == wt && d.drop.ring != "" {
		ring = p == d.drop.ring
		under = !ring && core.Under(p, d.drop.ring)
	}
	return held, ring, under
}

func (u *UI) LayoutFileDragChip(gtx layout.Context, host string) {
	d := &u.fileDrag
	var at f32.Point
	alpha := float32(1)
	var label, why string
	finderAt, finderWhy := u.finderWhy(host)
	switch {
	case d.moving && d.host == host:
		at, label = d.at, d.chipLabel()
		if !d.drop.ok {
			why = d.drop.why
		}
	case finderWhy != "":
		at, why = finderAt, finderWhy
	case !d.home.IsZero() && d.homeHost == host:
		t := float32(gtx.Now.Sub(d.home)) / float32(fileDragHome)
		if t >= 1 || d.homeLabel == "" {
			d.home = time.Time{}
			return
		}
		gtx.Execute(op.InvalidateCmd{})
		label = d.homeLabel
		if u.ReduceMotion() {
			at, alpha = d.homeFrom, 1-t
		} else {
			e := 1 - (1-t)*(1-t)*(1-t)
			at = d.homeFrom.Add(d.homeTo.Sub(d.homeFrom).Mul(e))
		}
	default:
		return
	}
	if label == "" && why == "" {
		return
	}
	m := op.Record(gtx.Ops)
	if d.moving && d.host == host {
		all := clip.Rect{Min: image.Pt(-1<<20, -1<<20), Max: image.Pt(1<<20, 1<<20)}.Push(gtx.Ops)
		if d.drop.ok {
			pointer.CursorGrabbing.Add(gtx.Ops)
		} else {
			pointer.CursorNotAllowed.Add(gtx.Ops)
		}
		all.Pop()
	}
	off := op.Offset(at.Round().Add(image.Pt(gtx.Dp(12), gtx.Dp(4)))).Push(gtx.Ops)
	macro := op.Record(gtx.Ops)
	gtx.Constraints.Min = image.Point{}
	dims := layout.UniformInset(theme.PadSmall).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		var rows []layout.FlexChild
		if label != "" {
			rows = append(rows, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, label).Layout))
		}
		if why != "" {
			rows = append(rows, layout.Rigid(kit.Labelled("file-drag-why", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, why).Layout)))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
	call := macro.Stop()
	rr := gtx.Dp(4)
	fill := theme.Popup
	fill.A = uint8(float32(0xf0) * alpha)
	kit.FillRoundRect(gtx, dims.Size, fill, rr)
	edge := theme.Accent
	edge.A = uint8(float32(edge.A) * alpha)
	u.Strokes.Rrect(gtx, image.Rectangle{Max: dims.Size}, rr, float32(gtx.Dp(1)), edge)
	call.Add(gtx.Ops)
	off.Pop()
	op.Defer(gtx.Ops, m.Stop())
}

func hypot(p f32.Point) float32 { return float32(math.Hypot(float64(p.X), float64(p.Y))) }

func layoutPt(p image.Point) f32.Point { return f32.Pt(float32(p.X), float32(p.Y)) }
