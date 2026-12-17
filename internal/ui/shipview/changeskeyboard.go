package shipview

import (
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
)

func (v *CommitView) KeyboardMenu(u *ShipView, gtx layout.Context, wt core.Worktree) (string, []menus.MenuItem, bool) {
	if v.Sel.Active(string(wt.ID)) {
		if rows := v.SelectedRows(wt); len(rows) > 1 {
			return kit.Plural(len(FilesOf(rows)), "file", "files"), v.selectionMenu(u, wt), true
		}
	}
	i, ok := v.selectedRow(wt)
	if !ok {
		return "", nil, false
	}
	r := v.Rows[i]
	if r.Kind == RowFile {
		return r.Path, v.fileMenu(u, wt, r), true
	}
	return r.label, v.headerMenu(u, gtx, wt, r), true
}
