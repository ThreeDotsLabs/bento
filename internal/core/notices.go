package core

func sameNotice(a, b Notice) bool {
	if a.Progress != nil || b.Progress != nil {
		return false
	}
	return a.Title == b.Title && a.Body == b.Body && a.Info == b.Info &&
		a.Kind == b.Kind && a.WorktreeID == b.WorktreeID && a.SpaceID == b.SpaceID
}

func OnlyNotices(cmd Command) bool {
	switch cmd.(type) {
	case UpdateNotice, HoverNotice, SetNoticeHidden, DismissNotice:
		return true
	}
	return false
}
