package core

func sameNotice(a, b Notice) bool {
	if a.Progress != nil || b.Progress != nil {
		return false
	}
	return a.Title == b.Title && a.Body == b.Body && a.Ends == b.Ends && a.Info == b.Info && a.Line == b.Line &&
		a.Kind == b.Kind && a.WorktreeID == b.WorktreeID && a.SpaceID == b.SpaceID && a.Suggestion == b.Suggestion
}

const RemEnvSetupKind = "remote-environment-setup"

func replacesNotice(a, b Notice) bool {
	switch b.Kind {
	case RemEnvSetupKind:
		return a.Kind == b.Kind && a.RemEnvID == b.RemEnvID
	case TeamNoticeKind:
		return a.Kind == b.Kind && b.SpaceID != "" && a.SpaceID == b.SpaceID
	}
	return false
}

func OnlyNotices(cmd Command) bool {
	switch cmd.(type) {
	case UpdateNotice, HoverNotice, SetNoticeHidden, DismissNotice, TickNotice:
		return true
	}
	return false
}

func (a *applier) holdNoticesAway(away bool) {
	changed := false
	for i := range a.s.Notices {
		n := &a.s.Notices[i]
		if n.Until.IsZero() || n.Progress != nil && n.Progress.Running {
			continue
		}
		switch {
		case away && !n.Held:
			n.Held, n.Away, n.Left = true, true, max(n.Until.Sub(a.now), 0)
			changed = true
		case !away && n.Away:
			n.Held, n.Away = false, false
			n.Until, n.Left = a.now.Add(max(n.Left, NoticeLinger)), 0
			a.moveCloseDeadline(*n)
			changed = true
		}
	}
	if changed {
		a.emit(NoticesChanged{})
	}
}
