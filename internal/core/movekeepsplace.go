package core

import "slices"

func (a *applier) movedInFront(from ID) bool {
	t, ok := a.s.ActiveTab()
	if !ok {
		return false
	}
	p, ok := t.ActivePane()
	return ok && p.ID == from
}

func (a *applier) keepMovedPlace(from, to ID, front bool) {
	if p := a.s.pane(to); p != nil {
		p.MovingFrom = ""
	}
	if front {
		if sp, wt, t := a.s.tabOfPane(to); t != nil {
			a.landSelection(sp.ID, wt.ID, t.ID)
		}
	}
	o := &a.s.Overview
	if slices.ContainsFunc(o.Columns, func(c OverviewColumn) bool { return slices.Contains(c.Panes, from) }) {
		cols := slices.Clone(o.Columns)
		for i := range cols {
			cols[i].Panes = takeOver(cols[i].Panes, from, to)
			cols[i].Tiles = takeOver(cols[i].Tiles, from, to)
		}
		o.Columns = cols
	}
	if slices.Contains(o.Joined, from) {
		o.Joined = takeOver(o.Joined, from, to)
	} else if slices.Contains(o.Joined, to) {
		o.Joined = without(o.Joined, to)
	}
	if slices.Contains(o.Hidden, from) {
		o.Hidden = takeOver(o.Hidden, from, to)
	}
	if slices.ContainsFunc(o.Digits, func(d OverviewDigit) bool { return d.PaneID == from }) {
		digits := slices.DeleteFunc(slices.Clone(o.Digits), func(d OverviewDigit) bool { return d.PaneID == to })
		for i := range digits {
			if digits[i].PaneID == from {
				digits[i].PaneID = to
			}
		}
		o.Digits = digits
	}
	for _, id := range []*ID{&o.Selected, &o.Folded, &o.Deck.Front} {
		if *id == from {
			*id = to
		}
	}
	if slices.Contains(o.Deck.Behind, from) {
		o.Deck.Behind = takeOver(o.Deck.Behind, from, to)
	}
	if slices.Contains(o.Deck.Passed, from) {
		o.Deck.Passed = takeOver(o.Deck.Passed, from, to)
	}
	a.emit(OverviewChanged{})
}

func takeOver(ids []ID, from, to ID) []ID {
	if !slices.Contains(ids, from) {
		return ids
	}
	out := slices.DeleteFunc(slices.Clone(ids), func(id ID) bool { return id == to })
	out[slices.Index(out, from)] = to
	return out
}
