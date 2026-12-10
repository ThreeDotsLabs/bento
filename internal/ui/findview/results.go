package findview

import (
	"image"
	"slices"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/search/grep"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type Results struct {
	grouped    bool
	matches    []grep.Match
	built      int
	src        *grep.Match
	order      []core.ID
	groups     []resultGroup
	rows       []resultRow
	folded     map[string]bool
	sel, first int
	rest       float32
	shown      int
	wheel      byte
	bar        widget.Scrollbar
	clicks     []widget.Clickable
	barRest    float32
	moved      bool
}

type resultGroup struct {
	wt, path string
	first, n int
}

type resultRow struct {
	group, match int
}

func (g resultGroup) key() string { return g.wt + "\x00" + g.path }

func (r *Results) reset() {
	r.matches, r.built, r.src, r.groups, r.rows = nil, 0, nil, nil, nil
	r.sel, r.first, r.rest, r.moved = 0, 0, 0, false
}

func (r *Results) sync(matches []grep.Match, order []core.ID) {
	var src *grep.Match
	if len(matches) > 0 {
		src = &matches[0]
	}
	if len(matches) == r.built && src == r.src && slices.Equal(order, r.order) {
		return
	}
	var keep *grep.Match
	if m, ok := r.Selected(); ok {
		keep = &m
	}
	seen := r.sel >= r.first && r.sel < r.first+max(r.shown, 1)
	r.built, r.src, r.order = len(matches), src, slices.Clone(order)
	r.matches = append(r.matches[:0], matches...)
	rank := map[string]int{}
	for i, wt := range order {
		rank[string(wt)] = i
	}
	slices.SortStableFunc(r.matches, func(a, b grep.Match) int {
		if d := rank[a.Worktree] - rank[b.Worktree]; d != 0 {
			return d
		}
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}
		if a.Line != b.Line {
			return a.Line - b.Line
		}
		return a.Col - b.Col
	})
	r.groups = r.groups[:0]
	for i, m := range r.matches {
		if n := len(r.groups); n > 0 && r.groups[n-1].wt == m.Worktree && r.groups[n-1].path == m.Path {
			r.groups[n-1].n++
			continue
		}
		r.groups = append(r.groups, resultGroup{wt: m.Worktree, path: m.Path, first: i, n: 1})
	}
	r.layoutRows()
	if !r.moved {
		r.sel = r.nextMatchRow(-1, 1, false)
		r.first = r.toShow(max(r.sel, 0))
		return
	}
	r.sel = -1
	if keep != nil {
		r.sel = r.rowOf(*keep)
	}
	if r.sel < 0 {
		r.sel = r.nextMatchRow(-1, 1, false)
	}
	if seen && r.sel >= 0 {
		r.first = r.toShow(r.sel)
	}
}

func (r *Results) layoutRows() {
	r.rows = r.rows[:0]
	for gi, g := range r.groups {
		if r.grouped {
			r.rows = append(r.rows, resultRow{group: gi, match: -1})
			if r.folded[g.key()] {
				continue
			}
		}
		for j := range g.n {
			r.rows = append(r.rows, resultRow{group: gi, match: g.first + j})
		}
	}
	for len(r.clicks) < len(r.rows) {
		r.clicks = append(r.clicks, widget.Clickable{})
	}
}

func (r *Results) rowOf(m grep.Match) int {
	for i, row := range r.rows {
		if row.match < 0 {
			continue
		}
		o := r.matches[row.match]
		if o.Worktree == m.Worktree && o.Path == m.Path && o.Line == m.Line && o.Col == m.Col {
			return i
		}
	}
	return -1
}

func (r *Results) fold(group int) {
	if r.folded == nil {
		r.folded = map[string]bool{}
	}
	g := r.groups[group]
	var keep *grep.Match
	if m, ok := r.Selected(); ok {
		keep = &m
	}
	r.folded[g.key()] = !r.folded[g.key()]
	r.layoutRows()
	r.sel = -1
	if keep != nil {
		r.sel = r.rowOf(*keep)
	}
	if r.sel < 0 {
		r.sel = r.nextMatchRow(slices.IndexFunc(r.rows, func(row resultRow) bool { return row.group == group }), 1, true)
	}
}

func (r *Results) Selected() (grep.Match, bool) {
	if r.sel < 0 || r.sel >= len(r.rows) || r.rows[r.sel].match < 0 {
		return grep.Match{}, false
	}
	return r.matches[r.rows[r.sel].match], true
}

func (r *Results) count() int { return len(r.rows) }

func (r *Results) nextMatchRow(from, step int, wrap bool) int {
	n := len(r.rows)
	for k := 1; k <= n; k++ {
		i := from + k*step
		if wrap {
			i = ((i % n) + n) % n
		} else if i < 0 || i >= n {
			return -1
		}
		if r.rows[i].match >= 0 {
			return i
		}
	}
	return -1
}

func (r *Results) Key(name key.Name) bool {
	if len(r.rows) == 0 {
		return name == key.NameUpArrow || name == key.NameDownArrow || name == key.NamePageUp || name == key.NamePageDown || name == key.NameHome || name == key.NameEnd
	}
	page := max(r.shown-1, 1)
	at := r.sel
	switch name {
	case key.NameDownArrow:
		at = r.nextMatchRow(r.sel, 1, true)
	case key.NameUpArrow:
		at = r.nextMatchRow(max(r.sel, 0), -1, true)
	case key.NamePageDown:
		at = r.matchNear(min(max(r.sel, 0)+page, len(r.rows)-1), -1)
	case key.NamePageUp:
		at = r.matchNear(max(r.sel-page, 0), 1)
	case key.NameHome:
		at = r.nextMatchRow(-1, 1, false)
	case key.NameEnd:
		at = r.nextMatchRow(len(r.rows), -1, false)
	default:
		return false
	}
	if at >= 0 {
		r.sel = at
		r.first = r.toShow(at)
		r.moved = true
	}
	return true
}

func (r *Results) matchNear(i, back int) int {
	if r.rows[i].match >= 0 {
		return i
	}
	if j := r.nextMatchRow(i, -back, false); j >= 0 {
		return j
	}
	return r.nextMatchRow(i, back, false)
}

func (r *Results) toShow(i int) int {
	rows := max(r.shown, 1)
	first := r.first
	if i < first {
		first = i
	}
	if i >= first+rows {
		first = i - rows + 1
	}
	return max(0, min(first, len(r.rows)-rows))
}

func (r *Results) selectRow(i int) {
	if i >= 0 && i < len(r.rows) && r.rows[i].match >= 0 {
		r.sel, r.moved = i, true
	}
}

type rowClick struct {
	row   int
	count int
}

func (r *Results) takeClicks(gtx layout.Context, k *FindView, id string) rowClick {
	clicked := rowClick{row: -1}
	for i := r.first; i < min(r.first+r.shown, len(r.rows), len(r.clicks)); i++ {
		for {
			if _, ok := r.clicks[i].Update(gtx); !ok {
				break
			}
			clicked = rowClick{row: i, count: k.ClickCount(gtx, id+":row")}
		}
	}
	return clicked
}

func (r *Results) layout(gtx layout.Context, rowH unit.Dp, stale bool, draw func(gtx layout.Context, i int, row resultRow, c *widget.Clickable) layout.Dimensions) layout.Dimensions {
	size := gtx.Constraints.Max
	h := gtx.Dp(rowH)
	n := len(r.rows)
	shown := max(size.Y/max(h, 1), 1)
	if shown != r.shown {
		r.shown = shown
		if r.sel >= 0 {
			r.first = r.toShow(r.sel)
		}
	}
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &r.wheel, Kinds: pointer.Scroll, ScrollY: pointer.ScrollRange{Min: -1 << 20, Max: 1 << 20}})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok || e.Kind != pointer.Scroll || n == 0 {
			continue
		}
		r.rest += e.Scroll.Y / float32(h)
		rows := int(r.rest)
		r.rest -= float32(rows)
		r.first += rows
	}
	track := image.Rect(size.X-gtx.Dp(14), 0, size.X-gtx.Dp(4), size.Y)
	if n > 0 {
		start, end := r.viewport()
		if d := uiview.ScrollbarDelta(gtx, &r.bar, layout.Vertical, track, start, end); d != 0 {
			if r.bar.Dragging() {
				r.barRest += d * float32(n)
				rows := int(r.barRest)
				r.barRest -= float32(rows)
				r.first += rows
			} else if d > 0 {
				r.first += max(r.shown-1, 1)
			} else {
				r.first -= max(r.shown-1, 1)
			}
		}
	}
	r.first = max(0, min(r.first, n-r.shown))
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	macro := op.Record(gtx.Ops)
	for i := r.first; i < min(r.first+r.shown, n); i++ {
		at := op.Offset(image.Pt(0, (i-r.first)*h)).Push(gtx.Ops)
		g := gtx
		g.Constraints = layout.Exact(image.Pt(size.X, h))
		draw(g, i, r.rows[i], &r.clicks[i])
		at.Pop()
	}
	rows := macro.Stop()
	event.Op(gtx.Ops, &r.wheel)
	if stale {
		fade := paint.PushOpacity(gtx.Ops, findStaleOpacity)
		rows.Add(gtx.Ops)
		fade.Pop()
	} else {
		rows.Add(gtx.Ops)
	}
	if n > 0 {
		start, end := r.viewport()
		uiview.LayoutScrollbar(gtx, &r.bar, layout.Vertical, track, start, end)
	}
	return layout.Dimensions{Size: size}
}

func (r *Results) viewport() (start, end float32) {
	n := len(r.rows)
	if n == 0 {
		return 0, 1
	}
	return float32(r.first) / float32(n), min(float32(r.first+r.shown)/float32(n), 1)
}

func (r *Results) showWithFile(i int) {
	if i < 0 || i >= len(r.rows) {
		return
	}
	r.first = r.toShow(i)
	head := slices.IndexFunc(r.rows, func(row resultRow) bool { return row.group == r.rows[i].group })
	if head >= 0 && head < r.first && i-head < max(r.shown, 1) {
		r.first = head
	}
}
