package shipview

func (u *ShipView) CommitRowOn() (on, folds bool) {
	wt, ok := u.DockWorktree()
	if !ok || len(u.Commit.Rows) == 0 {
		return false, false
	}
	cur, has := u.Commit.selectedRow(wt)
	if !has {
		return false, false
	}
	return true, u.Commit.Rows[cur].Kind != RowFile
}

func (u *ShipView) PullsHeaderOn() bool {
	wt, ok := u.DockWorktree()
	v := u.Review()
	if !ok || !v.TreeShown() {
		return false
	}
	_, header := v.headerFiles(wt)
	return header
}
