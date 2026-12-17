package shipview

import (
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

type listKeyRow struct {
	id    string
	at    int
	click *widget.Clickable
}

type listKeys struct {
	rows []listKeyRow
	lit  string
	n    int
}

func (k *listKeys) reset(n int) { k.rows, k.n = k.rows[:0], n }

func (k *listKeys) add(id string, at int, click *widget.Clickable) {
	k.rows = append(k.rows, listKeyRow{id: id, at: at, click: click})
}

func (k *listKeys) lights(id string) bool { return id != "" && k.lit == id }

func (k *listKeys) index() int {
	for i, r := range k.rows {
		if r.id == k.lit {
			return i
		}
	}
	return -1
}

func (k *listKeys) key(l *layout.List, e key.Event) bool {
	if e.Modifiers != 0 || len(k.rows) == 0 {
		return false
	}
	switch e.Name {
	case key.NameDownArrow:
		k.step(l, 1)
	case key.NameUpArrow:
		k.step(l, -1)
	case key.NameHome:
		k.step(l, -len(k.rows))
	case key.NameEnd:
		k.step(l, len(k.rows))
	case key.NameReturn, key.NameEnter:
		cur := k.index()
		if cur < 0 {
			return false
		}
		k.rows[cur].click.Click()
	default:
		return false
	}
	return true
}

func (k *listKeys) step(l *layout.List, step int) {
	if len(k.rows) == 0 {
		return
	}
	cur := k.index()
	next := min(max(cur+step, 0), len(k.rows)-1)
	if cur < 0 && step < 0 {
		next = 0
	}
	r := k.rows[next]
	k.lit = r.id
	if r.at < l.Position.First || l.Position.Count > 0 && r.at >= l.Position.First+l.Position.Count-1 {
		l.Position.First = kit.ScrollToShow(l.Position.First, r.at, max(l.Position.Count-1, 1), k.n)
		l.Position.Offset = 0
	}
}

func (v *PullsView) ListShown() bool { return v.ListFrame == v.Frame && !v.TreeShown() }

func (v *PullsView) ShownList() *layout.List {
	switch {
	case v.TreeShown():
		return &v.files.List
	case v.filter == prFilterMerged:
		return &v.mergedList.List
	}
	return &v.List.List
}

func (v *PullsView) ListLitForTest() string { return v.keys.lit }

func (u *ShipView) TypeIntoSearch(gtx layout.Context, c string) {
	v := &u.Prs
	v.Search.SetCaret(v.Search.Len(), v.Search.Len())
	v.Search.Insert(c)
	gtx.Execute(key.FocusCmd{Tag: &v.Search})
}
