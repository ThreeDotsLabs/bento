package windowview

import (
	"image"
	"slices"
	"time"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	spacesDragSlop = 5
	spacesDragEdge = 24
	spacesDragStep = 6
	spacesLandFor  = 400 * time.Millisecond
)

type spacesDragKind int8

const (
	dragNone spacesDragKind = iota
	dragSpace
	dragWorktree
)

type spacesDrag struct {
	tag                   int
	kind                  spacesDragKind
	space                 core.ID
	ids                   []core.ID
	selected              []core.ID
	press, at             f32.Point
	grab                  int
	moving                bool
	slot                  int
	landing               time.Time
	listTop, listW, listH int
	first, offset         int
	rowH                  int
	area                  image.Point
	shown                 map[string]float64
	shownAt               time.Time
	items                 []dragItem
	heldY                 int
}

type dragItem struct {
	r   uiview.TreeRow
	gap int
	key string
}

func (d *spacesDrag) active() bool { return d.kind != dragNone && (d.moving || !d.landing.IsZero()) }

func (d *spacesDrag) folds(id core.ID) bool { return d.kind == dragSpace && d.moving && d.space == id }

func (d *spacesDrag) foldsAny() bool { return d.kind == dragSpace && d.moving }

func (d *spacesDrag) reset() {
	shown, at := d.shown, d.shownAt
	geo := *d
	*d = spacesDrag{tag: d.tag, listTop: geo.listTop, listW: geo.listW, listH: geo.listH, first: geo.first, offset: geo.offset, rowH: geo.rowH, area: geo.area}
	d.shown, d.shownAt = shown, at
}

func (v *SpacesView) CancelDrag() bool {
	if !v.drag.moving {
		return false
	}
	v.drag.reset()
	return true
}

func (v *SpacesView) Dragging() bool { return v.drag.moving }

func rowKey(r uiview.TreeRow) string {
	switch {
	case r.Said && r.Worktree != nil:
		return "said:w:" + string(r.Worktree.ID)
	case r.Said:
		return "said:sp:" + string(r.Space.ID)
	case r.File != nil && r.Worktree != nil:
		return "f:" + string(r.Worktree.ID) + ":" + r.File.Path
	case r.Hidden:
		return "h:" + string(r.Space.ID)
	case r.Reason != core.WorktreeKept:
		return "r:" + string(r.Space.ID) + ":" + string(rune('0'+int(r.Reason)))
	case r.Coming:
		return "c:" + string(r.Space.ID) + ":" + string(rune('0'+r.N))
	case r.ScratchHead:
		return "sh"
	case r.Scratch != "":
		return "s:" + r.Scratch
	case r.Worktree != nil && r.InGroup:
		return "g:" + string(r.Worktree.ID)
	case r.Worktree != nil:
		return "w:" + string(r.Worktree.ID)
	case r.Space != nil:
		return "sp:" + string(r.Space.ID)
	}
	return ""
}

func draggable(u *WindowView, r uiview.TreeRow) spacesDragKind {
	switch {
	case r.Said || r.File != nil || r.Hidden || r.InGroup || r.Coming || r.Scratch != "" || r.ScratchHead || r.Reason != core.WorktreeKept || r.Space == nil:
		return dragNone
	case r.Worktree != nil:
		if r.Worktree.Removing || len(core.WorktreeSiblings(r.Space, r.Worktree.ID)) < 2 {
			return dragNone
		}
		return dragWorktree
	case u.Renaming(uiview.RenameSpace, r.Space.ID) || len(u.State().Spaces) < 2:
		return dragNone
	}
	return dragSpace
}

func (v *SpacesView) dragEvents(u *WindowView, gtx layout.Context, rows []uiview.TreeRow) {
	d := &v.drag
	d.area = gtx.Constraints.Max
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &d.tag, Kinds: pointer.Press | pointer.Drag | pointer.Release | pointer.Cancel})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}
		switch e.Kind {
		case pointer.Press:
			if d.active() {
				continue
			}
			d.reset()
			if e.Buttons != pointer.ButtonPrimary || e.Modifiers != 0 {
				continue
			}
			r, ok := v.rowAt(rows, int(e.Position.Y))
			if !ok {
				continue
			}
			kind := draggable(u, r)
			if kind == dragNone {
				continue
			}
			d.kind, d.space, d.press, d.at = kind, r.Space.ID, e.Position, e.Position
			d.grab = int(e.Position.Y) - d.listTop - (v.indexAt(int(e.Position.Y))*d.rowH - d.scrollTop())
			if kind == dragWorktree {
				d.ids = []core.ID{r.Worktree.ID}
				d.selected = d.selected[:0]
				for _, id := range core.WorktreeSiblings(r.Space, r.Worktree.ID) {
					if u.SpacesSel.Has(uiview.SpacesSelOwner, string(id)) {
						d.selected = append(d.selected, id)
					}
				}
			}
		case pointer.Drag:
			if d.kind == dragNone {
				continue
			}
			d.at = e.Position
			if !d.moving && max(abs32(d.at.Y-d.press.Y), abs32(d.at.X-d.press.X)) >= float32(gtx.Dp(spacesDragSlop)) {
				v.startDrag(u, gtx, rows, e.PointerID)
			}
		case pointer.Release:
			if !d.moving {
				if d.landing.IsZero() {
					d.reset()
				}
				continue
			}
			d.at = e.Position
			if v.outside(d.at) {
				d.reset()
				continue
			}
			v.drop(u)
		case pointer.Cancel:
			if d.moving {
				d.reset()
			}
		}
	}
}

func (v *SpacesView) startDrag(u *WindowView, gtx layout.Context, rows []uiview.TreeRow, id pointer.ID) {
	d := &v.drag
	d.moving = true
	gtx.Execute(pointer.GrabCmd{Tag: &d.tag, ID: id})
	if d.kind == dragWorktree && len(d.selected) > 1 && slices.Contains(d.selected, d.ids[0]) {
		d.ids = slices.Clone(d.selected)
	}
	if d.kind == dragSpace {
		d.grab = min(max(d.grab, 0), d.rowH-1)
	}
	if d.shown == nil {
		d.shown = map[string]float64{}
	}
	top := d.scrollTop()
	for i := range rows {
		y := float64(i * d.rowH)
		if y+float64(d.rowH) < float64(top) || y > float64(top+d.listH) {
			continue
		}
		d.shown[rowKey(rows[i])] = y
	}
	d.shownAt = gtx.Now
	d.slot = -1
}

func (d *spacesDrag) scrollTop() int { return d.first*d.rowH + d.offset }

func (v *SpacesView) indexAt(y int) int {
	d := &v.drag
	if d.rowH == 0 {
		return -1
	}
	return (y - d.listTop + d.scrollTop()) / d.rowH
}

func (v *SpacesView) rowAt(rows []uiview.TreeRow, y int) (uiview.TreeRow, bool) {
	d := &v.drag
	if y < d.listTop || y >= d.listTop+d.listH {
		return uiview.TreeRow{}, false
	}
	i := v.indexAt(y)
	if i < 0 || i >= len(rows) {
		return uiview.TreeRow{}, false
	}
	return rows[i], true
}

func (v *SpacesView) outside(p f32.Point) bool {
	a := v.drag.area
	return p.X < 0 || p.Y < 0 || p.X >= float32(a.X) || p.Y >= float32(a.Y)
}

func (v *SpacesView) held(u *WindowView, r uiview.TreeRow) bool {
	d := &v.drag
	if r.Space == nil || r.Space.ID != d.space {
		return false
	}
	if d.kind == dragSpace {
		return true
	}
	if r.Worktree == nil || r.InGroup {
		return false
	}
	for wt := r.Worktree; wt != nil; {
		if slices.Contains(d.ids, wt.ID) {
			return true
		}
		parent := wt.Parent
		wt = nil
		for i := range r.Space.Worktrees {
			if r.Space.Worktrees[i].ID == parent && parent != "" {
				wt = &r.Space.Worktrees[i]
			}
		}
	}
	return false
}

type dragPlan struct {
	others, held []uiview.TreeRow
	at           []int
	before       []core.ID
	from         int
}

func (v *SpacesView) plan(u *WindowView, rows []uiview.TreeRow) (dragPlan, bool) {
	d := &v.drag
	var p dragPlan
	for _, r := range rows {
		switch {
		case !v.held(u, r):
			p.others = append(p.others, r)
		case r.File == nil:
			p.held = append(p.held, r)
		}
	}
	if len(p.held) == 0 {
		return p, false
	}
	if d.kind == dragSpace {
		order := u.State().Spaces
		for i, r := range p.others {
			if r.Worktree == nil && r.File == nil && !r.Said && !r.Hidden && !r.Coming && r.Scratch == "" && !r.ScratchHead && r.Reason == core.WorktreeKept && r.Space != nil {
				p.at, p.before = append(p.at, i), append(p.before, r.Space.ID)
			}
		}
		end := len(p.others)
		for i, r := range p.others {
			if r.ScratchHead || r.Scratch != "" {
				end = i
				break
			}
		}
		p.at, p.before = append(p.at, end), append(p.before, "")
		p.from = len(p.before) - 1
		at := slices.IndexFunc(order, func(s core.Space) bool { return s.ID == d.space })
		for k, id := range p.before {
			if id == "" {
				break
			}
			if slices.IndexFunc(order, func(s core.Space) bool { return s.ID == id }) > at {
				p.from = k
				break
			}
		}
		return p, true
	}
	sp, ok := u.State().Space(d.space)
	if !ok {
		return p, false
	}
	all := core.WorktreeSiblings(&sp, d.ids[0])
	rest := slices.DeleteFunc(slices.Clone(all), func(id core.ID) bool { return slices.Contains(d.ids, id) })
	var shown []core.ID
	for i, r := range p.others {
		if r.Worktree != nil && r.File == nil && !r.Said && !r.InGroup && r.Space.ID == d.space && slices.Contains(rest, r.Worktree.ID) {
			shown = append(shown, r.Worktree.ID)
			p.at, p.before = append(p.at, i), append(p.before, r.Worktree.ID)
		}
	}
	end := -1
	if len(shown) > 0 {
		last := shown[len(shown)-1]
		for i, r := range p.others {
			if r.Space != nil && r.Space.ID == d.space && r.Worktree != nil && !r.InGroup && inFamily(&sp, r.Worktree, last) {
				end = i + 1
			}
		}
		next := ""
		if k := slices.Index(rest, last); k+1 < len(rest) {
			next = string(rest[k+1])
		}
		p.at, p.before = append(p.at, end), append(p.before, core.ID(next))
	}
	if len(p.at) < 2 {
		return p, false
	}
	p.from = len(p.before) - 1
	at := slices.Index(all, d.ids[0])
	for k, id := range shown {
		if slices.Index(all, id) > at {
			p.from = k
			break
		}
	}
	return p, true
}

func inFamily(sp *core.Space, wt *core.Worktree, id core.ID) bool {
	for seen := 0; wt != nil && seen < len(sp.Worktrees); seen++ {
		if wt.ID == id {
			return true
		}
		parent := wt.Parent
		wt = nil
		for i := range sp.Worktrees {
			if sp.Worktrees[i].ID == parent && parent != "" {
				wt = &sp.Worktrees[i]
			}
		}
	}
	return false
}

func (v *SpacesView) drop(u *WindowView) {
	d := &v.drag
	p, ok := v.plan(u, v.Rows(u))
	if !ok || d.slot < 0 || d.slot == p.from {
		d.reset()
		return
	}
	switch d.kind {
	case dragSpace:
		order := u.State().Spaces
		from := slices.IndexFunc(order, func(s core.Space) bool { return s.ID == d.space })
		rest := slices.DeleteFunc(slices.Clone(order), func(s core.Space) bool { return s.ID == d.space })
		to := len(rest)
		if id := p.before[d.slot]; id != "" {
			to = slices.IndexFunc(rest, func(s core.Space) bool { return s.ID == id })
		}
		if sp, ok := u.State().Space(d.space); ok && to != from {
			u.MoveSpace(&sp, to-from)
			u.CountUse(func(c *reportpb.Usage) { c.Spaces.RowsDragged.Space++ })
		}
	case dragWorktree:
		if sp, ok := u.State().Space(d.space); ok {
			u.PlaceWorktrees(&sp, d.ids, p.before[d.slot])
			u.CountUse(func(c *reportpb.Usage) { c.Spaces.RowsDragged.Worktree++ })
		}
	}
	d.moving, d.landing = false, u.Now()
}

func (v *SpacesView) landed(u *WindowView, p dragPlan) bool {
	d := &v.drag
	return u.Now().Sub(d.landing) > spacesLandFor || p.from == d.slot
}

func (v *SpacesView) layoutDragging(u *WindowView, gtx layout.Context, rows []uiview.TreeRow) layout.Dimensions {
	d := &v.drag
	p, ok := v.plan(u, rows)
	if !ok || (!d.moving && v.landed(u, p)) {
		d.reset()
		return v.layoutList(u, gtx, rows)
	}
	rowH := d.rowH
	heldH := len(p.held) * rowH
	top := d.scrollTop()
	if d.moving {
		heldTop := int(d.at.Y) - d.listTop + top - d.grab
		lo, hi := p.at[0]*rowH, p.at[len(p.at)-1]*rowH
		heldTop = min(max(heldTop, lo), hi)
		best := -1
		for k, at := range p.at {
			if best < 0 || abs(at*rowH-heldTop) < abs(p.at[best]*rowH-heldTop) {
				best = k
			}
		}
		d.slot = best
		v.layoutHeldAt(heldTop)
	}
	if d.slot < 0 {
		d.slot = p.from
	}
	gapAt := p.at[d.slot]
	d.items = d.items[:0]
	for i, r := range p.others {
		if i == gapAt {
			d.items = append(d.items, dragItem{gap: heldH, key: "gap"})
		}
		d.items = append(d.items, dragItem{r: r, key: rowKey(r)})
	}
	if gapAt >= len(p.others) {
		d.items = append(d.items, dragItem{gap: heldH, key: "gap"})
	}
	dt := gtx.Now.Sub(d.shownAt)
	d.shownAt = gtx.Now
	reduce := u.ReduceMotion() || uiview.StillFrames
	y, settled := 0, true
	offsets := make([]int, len(d.items))
	for i, it := range d.items {
		target := float64(y)
		shown, seen := d.shown[it.key]
		switch {
		case !seen || reduce:
			shown = target
		default:
			shown = uiview.Chase(shown, target, dt, uiview.TauQuick)
		}
		if shown != target {
			settled = false
		}
		d.shown[it.key] = shown
		offsets[i] = int(shown) - y
		if it.gap > 0 {
			y += it.gap
		} else {
			y += rowH
		}
	}
	if !settled {
		gtx.Execute(op.InvalidateCmd{})
	}
	if d.moving {
		edge, step := gtx.Dp(spacesDragEdge), gtx.Dp(spacesDragStep)
		py := int(d.at.Y) - d.listTop
		switch {
		case py < edge && top > 0:
			v.List.Position.Offset -= step
			gtx.Execute(op.InvalidateCmd{})
		case py > d.listH-edge && top+d.listH < y:
			v.List.Position.Offset += step
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	dims := kit.LayoutList(gtx, &v.List.List, len(d.items), func(gtx layout.Context, i int) layout.Dimensions {
		it := d.items[i]
		if it.gap > 0 {
			return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, it.gap)}
		}
		off := op.Offset(image.Pt(0, offsets[i])).Push(gtx.Ops)
		dims := v.layoutRow(u, gtx, it.r)
		off.Pop()
		return dims
	})
	v.noteGeometry(gtx, dims)
	heldTop := gapAt*rowH + 0
	if d.moving {
		heldTop = d.heldY
	}
	target := float64(heldTop)
	shown, seen := d.shown["held"]
	if !seen || d.moving || reduce {
		shown = target
	} else {
		shown = uiview.Chase(shown, target, dt, uiview.TauQuick)
	}
	d.shown["held"] = shown
	at := int(shown) - d.scrollTop()
	clipped := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	off := op.Offset(image.Pt(0, at)).Push(gtx.Ops)
	r := image.Rectangle{Max: image.Pt(dims.Size.X, heldH)}
	for i := 1; i <= 4; i++ {
		kit.FillRoundRectAt(gtx, r.Add(image.Pt(0, 2*i)).Inset(-i), theme.Shadow, i)
	}
	kit.FillRoundRectAt(gtx, r.Inset(-1), theme.BorderLight, 0)
	kit.FillRoundRectAt(gtx, r, theme.SurfaceRaised, 0)
	for _, hr := range p.held {
		rgtx := gtx
		rgtx.Constraints = layout.Exact(image.Pt(dims.Size.X, rowH))
		v.layoutRow(u, rgtx, hr)
		op.Offset(image.Pt(0, rowH)).Add(gtx.Ops)
	}
	off.Pop()
	clipped.Pop()
	if d.moving {
		pointer.CursorGrabbing.Add(gtx.Ops)
	}
	return dims
}

func (v *SpacesView) layoutHeldAt(top int) { v.drag.heldY = top }

func (v *SpacesView) layoutList(u *WindowView, gtx layout.Context, rows []uiview.TreeRow) layout.Dimensions {
	held := u.HoldSpacesTop(gtx, &v.List.List, rows)
	v.follow(u, gtx, rows, held)
	dims := kit.LayoutList(gtx, &v.List.List, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		return v.layoutRow(u, gtx, rows[i])
	})
	v.noteGeometry(gtx, dims)
	if v.drag.shown != nil && !v.drag.active() {
		v.drag.shown = nil
	}
	return dims
}

func (v *SpacesView) follow(u *WindowView, gtx layout.Context, rows []uiview.TreeRow, held bool) {
	i := u.SpacesCursor(rows)
	var key followRow
	if i >= 0 {
		key = spacesFollowRow(rows[i])
	}
	if v.followed.moved(key, gtx.Now, u.KeyAt()) && i >= 0 && !held {
		kit.ShowRow(&v.List.List, i, gtx.Constraints.Max.Y)
	}
}

func (v *SpacesView) FollowAgain() { v.followed.again() }

func spacesFollowRow(r uiview.TreeRow) followRow {
	var k followRow
	if r.Space != nil {
		k.space = r.Space.ID
	}
	if r.Worktree != nil {
		k.row = r.Worktree.ID
	}
	switch {
	case r.File != nil:
		k.path, k.kind = r.File.Path, 'f'
	case r.Scratch != "":
		k.path, k.kind = r.Scratch, 's'
	case r.ScratchHead:
		k.kind = 'S'
	case r.Hidden:
		k.kind = 'H'
	}
	return k
}

func (v *SpacesView) noteGeometry(gtx layout.Context, dims layout.Dimensions) {
	d := &v.drag
	d.listW, d.listH = dims.Size.X, dims.Size.Y
	d.first, d.offset = v.List.Position.First, v.List.Position.Offset
	d.rowH = gtx.Dp(theme.RowHeight)
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func abs32(f float32) float32 {
	if f < 0 {
		return -f
	}
	return f
}
