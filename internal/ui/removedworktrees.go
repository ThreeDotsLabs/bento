package ui

import (
	"cmp"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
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

const removedNameRunes = 28

const removedEmpty = "Nothing removed waits here. A removed worktree's files stay 7 days in bento's trash."

type removedRow struct {
	ID                       core.ID
	Name, Line, Under        string
	Waits                    bool
	Closed                   bool
	RestoreLabel, RestoreWhy string
	Restore                  func()
	DeleteNow                func()
	DeleteWhy                string
	ShowLabel                string
	Show                     func()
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
	row := removedRow{ID: id, Name: codeview.TruncateRunes(r.Worktree.DisplayName(), removedNameRunes), Waits: r.Waits(), Closed: r.Closed, RestoreLabel: "Restore"}
	parts := []string{r.Space, place}
	if row.Waits {
		parts = append(parts, u.state.RemovedSizeWords(r.RemovedWorktree))
	}
	if r.Undeleted != "" {
		parts = append(parts, r.Undeleted)
	} else if until, ok := r.WaitsUntil(); ok {
		parts = append(parts, core.DaysLeftWords(until, u.now))
	} else {
		parts = append(parts, "while its balloon shows")
	}
	row.Line = joinDots(parts...)
	when := uiview.Ago(u.now, r.At)
	if when == "" {
		when = "just now"
	}
	row.Under = "removed " + core.RemovedByWords(r.By) + ", " + when + " · "
	switch {
	case r.Missing:
		row.Under += core.MissingWords(r.Worktree.DisplayName(), place, cmp.Or(r.Head.Branch, r.Worktree.Branch))
	case row.Waits:
		row.Under += u.trashShown(r.RemovedWorktree)
	default:
		row.Under += "made again from " + cmp.Or(r.Worktree.Branch, r.Worktree.DisplayName())
	}
	row.Restore = func() { u.sink.Push(core.UndoRemove{ID: id}) }
	if r.FromBento {
		left := u.state.RemEnvLeftName(r.Worktree)
		row.Line = joinDots(r.Space, left, core.DaysLeftWords(r.At.Add(core.RemovedFor), u.now))
		row.Under = "removed from Bento " + core.RemovedByWords(r.By) + ", " + when + " · " + core.FromBentoStays(r.Worktree.Branch, left)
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
		row.Under = "removed " + core.RemovedByWords(r.By) + ", " + when + " · a plain folder: git no longer has its registration · " + u.trashShown(r.RemovedWorktree)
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
	}
	return row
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
		b.Group("removed-waiting", "Waiting in bento's trash", nil)
		for _, r := range waiting {
			b.Row(u.removedLookRow(r), "A removed worktree whose files wait in bento's trash: Restore brings it back with its tabs; Delete Now… ends its files before their 7 days.")
		}
	}
	if len(branch) > 0 {
		b.Group("removed-branch", "Come back from their branch", nil)
		for _, r := range branch {
			b.Row(u.removedLookRow(r), "A removed worktree whose files are gone: Restore makes it again from its branch, with its tabs.")
		}
	}
}

func (u *UI) removedLookRow(r removedRow) settingsview.LookRow {
	btn := u.removedSet.row(r.ID)
	sid := string(r.ID)
	control := func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				ink := theme.Text
				if r.Closed {
					ink = theme.TextDim
				}
				l := u.Label(theme.FontUI, theme.TextSize, ink, r.Line)
				l.MaxLines = 2
				return kit.LabelledBox("removed-line:"+sid, l.Layout)(gtx)
			}),
			kit.Hspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if r.RestoreWhy != "" {
					return u.DisabledRowButton(gtx, "btn:removed-restore:"+sid, r.RestoreLabel, r.RestoreWhy)
				}
				return u.RowButton(gtx, &btn.restore, "btn:removed-restore:"+sid, r.RestoreLabel)
			}),
		}
		if r.Show != nil {
			children = append(children, kit.Hspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.RowButton(gtx, &btn.show, "btn:removed-show:"+sid, r.ShowLabel)
			}))
		}
		if r.DeleteNow != nil {
			children = append(children, kit.Hspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if r.DeleteWhy != "" {
					return u.DisabledRowButton(gtx, "btn:removed-delete-now:"+sid, "Delete Now…", r.DeleteWhy)
				}
				return u.RowDangerButton(gtx, &btn.del, "btn:removed-delete-now:"+sid, "Delete Now…")
			}))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	}
	return settingsview.LookRow{ID: "removed:" + sid, Label: r.Name, Named: "Removed worktree " + r.Name, Control: control, Line: r.Under}
}
