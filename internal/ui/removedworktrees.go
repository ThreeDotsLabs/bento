package ui

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type removedSettings struct {
	key   uint64
	built []removedRow
	b     *settingsview.PageRows
	rows  map[core.ID]*removedRowBtns
}

type removedRowBtns struct{ restore, show, del widget.Clickable }

func (s *removedSettings) row(id core.ID) *removedRowBtns {
	if s.rows == nil {
		s.rows = map[core.ID]*removedRowBtns{}
	}
	if s.rows[id] == nil {
		s.rows[id] = &removedRowBtns{}
	}
	return s.rows[id]
}

const removedEmpty = "No removed worktrees. Deleted worktrees stay in trash for 7 days."

type removedRow struct {
	ID                                 core.ID
	Name, Sub, Where, Size, Left, Says string
	Path                               string
	Bytes                              int64
	Until                              time.Time
	Soon                               bool
	Stuck                              bool
	Waits                              bool
	Closed                             bool
	RestoreLabel, RestoreWhy           string
	Restore                            func()
	DeleteNow                          func()
	DeleteWhy                          string
	ShowLabel                          string
	Show                               func()
}

func (u *UI) OpenRemovedWorktrees() {
	u.OpenSettingsAt(uiview.PageRemovedWorktrees)
	u.sink.Push(core.ReadKeptSizes{})
}

func (u *UI) removedRows() []removedRow {
	list := u.state.RemovedList()
	out := make([]removedRow, 0, len(list))
	for _, r := range list {
		out = append(out, u.removedRowOf(r))
	}
	return out
}

func (u *UI) removedRowOf(r core.RemovedRow) removedRow {
	id := r.Worktree.ID
	place := u.state.PlaceName(r.Worktree.RemEnv)
	row := removedRow{ID: id, Name: r.Worktree.DisplayName(), Where: place, Waits: r.Waits(), Closed: r.Closed, RestoreLabel: "Restore"}
	if row.Waits {
		row.Size = u.state.RemovedSizeWords(r.RemovedWorktree)
		if strings.HasPrefix(row.Size, "size unknown") {
			row.Size = "Unknown"
		}
		if r.SizeOf == r.LeftIn() {
			row.Bytes = r.Size
		}
	}
	until, dated := r.WaitsUntil()
	switch {
	case r.Undeleted != "":
		row.Left, row.Says, row.Stuck = "Not deleted", uiview.Sentence(r.Undeleted), true
	case dated:
		row.Left, row.Until = goesWords(until, u.now), until
		row.Soon = until.Sub(u.now) <= 24*time.Hour
	default:
		row.Left = "With its balloon"
	}
	when := uiview.Ago(u.now, r.At)
	if when == "" {
		when = "just now"
	}
	closed := ""
	if r.Closed {
		closed = " (closed)"
	}
	row.Sub = r.Space + closed + ", removed " + core.RemovedByWords(r.By) + " " + when
	switch {
	case r.Missing:
		row.Says = core.MissingWords(r.Worktree.DisplayName(), place, cmp.Or(r.Head.Branch, r.Worktree.Branch))
	case row.Waits:
		row.Path = u.trashShown(r.RemovedWorktree)
	default:
		row.Path = "Made again from " + cmp.Or(r.Worktree.Branch, r.Worktree.DisplayName())
	}
	row.Restore = func() { u.sink.Push(core.UndoRemove{ID: id}) }
	if r.FromBento {
		left := u.state.RemEnvLeftName(r.Worktree)
		row.Where, row.Path = left, ""
		row.Left = goesWords(r.At.Add(core.RemovedFor), u.now)
		row.Sub = r.Space + closed + ", removed from bento " + core.RemovedByWords(r.By) + " " + when
		row.Says = uiview.Sentence(core.FromBentoStays(r.Worktree.Branch, left))
		if r.Closed {
			row.RestoreWhy = "Its space is closed: open " + uiview.TildeUI(u.Home(), r.SpacePath) + " as a space again, and it comes back with it."
		}
		return row
	}
	switch {
	case r.Unregistered:
		n := core.UnregisteredNotice(r.Worktree.DisplayName(), u.state.WorktreePlace(r.Worktree).FolderThere(r.Trash), r.Trash, u.state.OnRemEnvWhy(r.Trash) != "")
		way := n.Actions[0]
		row.RestoreLabel = way.Label
		row.Restore = func() { u.sink.Push(way.Cmd) }
		row.Says = "A plain folder: git no longer has its registration."
	case r.Closed && r.Reopens:
		space := r.SpaceID
		row.Restore = func() {
			u.sink.Push(core.UndoCloseSpace{ID: space})
			u.sink.Push(core.UndoRemove{ID: id})
		}
	case r.Closed:
		row.RestoreWhy = "Its space is closed: open " + uiview.TildeUI(u.Home(), r.SpacePath) + " as a space again, and it comes back with it."
	}
	if r.Undeleted != "" {
		if why := r.RestoreRefused(); why != "" {
			row.RestoreWhy = u.lineStart(why, r.Worktree.DisplayName()) + "."
		}
		left := r.LeftIn()
		n := core.UnregisteredNotice(r.Worktree.DisplayName(), u.state.WorktreePlace(r.Worktree).FolderThere(left), left, u.state.OnRemEnvWhy(left) != "")
		way := n.Actions[0]
		row.ShowLabel = way.Label
		row.Show = func() { u.sink.Push(way.Cmd) }
	}
	if !row.Waits || r.Trash == "" {
		return row
	}
	if r.KeptUntil.IsZero() {
		row.DeleteWhy = "Its files go by themselves when its removal's balloon closes."
	}
	rec := r.RemovedWorktree
	row.DeleteNow = func() { u.askDeleteNow(rec, place) }
	if why := u.state.RemovedSizeWhy(rec); why != "" {
		why = u.lineStart(why, r.Worktree.DisplayName()) + "."
		row.DeleteWhy = why
		if row.RestoreWhy == "" {
			row.RestoreWhy = why
		}
		row.Says = cmp.Or(row.Says, why)
	}
	return row
}

func (u *UI) RemovedLead() (string, kit.Colour) {
	n, bytes, all := 0, int64(0), true
	for _, r := range u.state.Removed {
		if !r.Gone || !(core.RemovedRow{RemovedWorktree: r}).Waits() {
			continue
		}
		n++
		if r.SizeOf == r.LeftIn() && r.LeftIn() != "" {
			bytes += r.Size
		} else {
			all = false
		}
	}
	if n == 0 {
		return "", theme.TextDim
	}
	words := plural(n, "worktree", "worktrees")
	if bytes > 0 {
		words += ", " + core.KeptSizeWords(bytes)
		if !all {
			words += " at least"
		}
	}
	return words + ". bento deletes each 7 days after it was removed.", theme.TextDim
}

func (u *UI) trashShown(r core.RemovedWorktree) string {
	there := u.state.WorktreePlace(r.Worktree).FolderThere(r.LeftIn())
	home := u.Home()
	if h, ok := u.state.RemEnv(r.Worktree.RemEnv); ok {
		home = h.Facts.Home
	}
	return uiview.TildeUI(home, there)
}

func joinDots(parts ...string) string {
	out := ""
	for _, p := range parts {
		out = joinDot(out, p)
	}
	return out
}

func (u *UI) RemovedWorktreesPage(gtx layout.Context) layout.Dimensions {
	s := &u.removedSet
	if k := u.removedKey(); s.b == nil || k != s.key {
		s.key, s.built = k, u.removedRows()
		s.b = u.NewRows(uiview.PageRemovedWorktrees)
		u.removedWorktreesRows(s.b, s.built)
	}
	for _, r := range s.built {
		btn := s.row(r.ID)
		if btn.restore.Clicked(gtx) && r.RestoreWhy == "" {
			r.Restore()
		}
		if btn.del.Clicked(gtx) && r.DeleteNow != nil && r.DeleteWhy == "" {
			r.DeleteNow()
		}
		if btn.show.Clicked(gtx) && r.Show != nil {
			r.Show()
		}
	}
	return u.LayoutRows(gtx, s.b)
}

func (u *UI) removedKey() uint64 {
	h := uint64(14695981039346656037)
	str := func(s string) {
		for i := 0; i < len(s); i++ {
			h = (h ^ uint64(s[i])) * 1099511628211
		}
		h = (h ^ 0xff) * 1099511628211
	}
	num := func(n int64) {
		for i := 0; i < 8; i++ {
			h = (h ^ uint64(byte(n>>(8*i)))) * 1099511628211
		}
	}
	flag := func(b bool) {
		if b {
			num(1)
		} else {
			num(0)
		}
	}
	num(u.now.Unix() / 60)
	str(u.Home())
	for _, r := range u.state.Removed {
		str(string(r.Worktree.ID))
		str(r.Worktree.Branch)
		str(r.Worktree.Path)
		str(string(r.Worktree.RemEnv))
		str(string(r.SpaceID))
		str(r.SpacePath)
		str(r.By)
		str(r.Trash)
		str(r.SizeOf)
		str(r.SizeWhy)
		str(r.Head.Branch)
		str(r.Undeleted)
		str(r.UndeletedIn)
		num(r.Size)
		num(r.At.UnixNano())
		num(r.KeptUntil.UnixNano())
		flag(r.Gone)
		flag(r.Missing)
		flag(r.Unregistered)
		flag(r.Lasting)
	}
	for _, sp := range u.state.Spaces {
		str(string(sp.ID))
		str(sp.Name)
	}
	for _, c := range u.state.ClosedSpaces {
		str(string(c.Space.ID))
		str(c.Space.Name)
	}
	for _, e := range u.state.Settings.RemEnvs {
		str(string(e.ID))
		str(e.Name)
		str(e.Facts.Home)
	}
	for _, f := range u.state.Reach {
		str(string(f.RemEnv))
		str(string(f.Phase))
		num(int64(f.Tries))
	}
	return h
}

func (u *UI) removedWorktreesRows(b *settingsview.PageRows, rows []removedRow) {
	if len(rows) == 0 {
		b.Group("removed-waiting", "Waiting in bento's trash", nil)
		b.Row(settingsview.LookRow{ID: "removed:none", Label: "Nothing waits", Says: removedEmpty}, removedEmpty)
		return
	}
	var waiting, branch []removedRow
	for _, r := range rows {
		if r.Waits {
			waiting = append(waiting, r)
		} else {
			branch = append(branch, r)
		}
	}
	if len(waiting) > 0 {
		slices.SortStableFunc(waiting, func(a, b removedRow) int { return a.Until.Compare(b.Until) })
		b.Group("removed-waiting", "Waiting in bento's trash", nil)
		b.Table(removedCols, u.removedTable(waiting), "Kept in trash for 7 days. Restore brings it back with its tabs, or delete it now.")
	}
	if len(branch) > 0 {
		b.Group("removed-branch", "Come back from their branch", nil)
		b.Table(removedCols, u.removedTable(branch), "Files are gone; Restore recreates it from its branch with its tabs.")
	}
}

func goesWords(until, now time.Time) string {
	days, more := strings.CutSuffix(core.DaysLeftWords(until, now), " left")
	if !more {
		return uiview.UpperFirst(days)
	}
	return "In " + days
}

var removedCols = []settingsview.Col{{Head: "Worktree", Flex: 1}, {Head: "Where", W: 92, Dim: true}, {Head: "Size", W: 64, End: true}, {Head: "Deleted", W: 116}, {W: 204, End: true}}

func (u *UI) removedTable(rows []removedRow) []settingsview.TableRow {
	out := make([]settingsview.TableRow, 0, len(rows))
	for _, r := range rows {
		sid := string(r.ID)
		row := settingsview.TableRow{ID: "removed:" + sid, Cells: []string{r.Name, r.Where, r.Size, r.Left}, Sub: r.Sub, Line: r.Says,
			CellW: map[int]layout.Widget{4: u.removedButtons(r)}, Inks: map[int]kit.Colour{}}
		if r.Path != "" {
			row.Tips = map[int]string{0: r.Path}
		}
		if r.Closed {
			row.Inks[0] = theme.TextDim
		}
		switch {
		case r.Stuck:
			row.Inks[3] = settingsview.StateBad()
		case r.Soon:
			row.Inks[3] = settingsview.StateWaits()
		}
		out = append(out, row)
	}
	return out
}

func (u *UI) removedButtons(r removedRow) layout.Widget {
	btn := u.removedSet.row(r.ID)
	sid := string(r.ID)
	var show, del layout.Widget
	if r.Show != nil {
		show = func(gtx layout.Context) layout.Dimensions {
			return u.RowButton(gtx, &btn.show, "btn:removed-show:"+sid, r.ShowLabel)
		}
	}
	if r.DeleteNow != nil {
		del = func(gtx layout.Context) layout.Dimensions {
			if r.DeleteWhy != "" {
				return u.DisabledRowButton(gtx, "btn:removed-delete-now:"+sid, "Delete Now…", r.DeleteWhy)
			}
			return u.RowRemoveButton(gtx, &btn.del, "btn:removed-delete-now:"+sid, "Delete Now…")
		}
	}
	return settingsview.Actions(func(gtx layout.Context) layout.Dimensions {
		if r.RestoreWhy != "" {
			return u.DisabledRowButton(gtx, "btn:removed-restore:"+sid, r.RestoreLabel, r.RestoreWhy)
		}
		return u.RowButton(gtx, &btn.restore, "btn:removed-restore:"+sid, r.RestoreLabel)
	}, show, del)
}
