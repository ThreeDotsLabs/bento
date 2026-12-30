package core

import "sync"

type lookupIndex struct {
	walks    int
	built    bool
	worktree map[ID]wtPos
	tab      map[ID]tabPos
	pane     map[ID]panePos
	agent    map[ID]int
	agentOf  map[ID]int
}

type (
	wtPos   struct{ sp, wt int }
	tabPos  struct{ sp, wt, tab int }
	panePos struct{ sp, wt, tab, p int }
)

const lookupEvery = 8

var lookupMu sync.Mutex

func (s *State) indexWalked() {
	if s.lookup == nil {
		s.lookup = &lookupIndex{}
	}
	ix := s.lookup
	ix.walks++
	if ix.walks >= lookupEvery {
		s.buildLookup(ix)
	}
}

func (s *State) buildLookup(ix *lookupIndex) {
	ix.walks, ix.built = 0, true
	n := 0
	for i := range s.Spaces {
		n += len(s.Spaces[i].Worktrees)
	}
	ix.worktree = make(map[ID]wtPos, n)
	ix.tab = make(map[ID]tabPos, 2*n)
	ix.pane = make(map[ID]panePos, 2*n)
	for i := range s.Spaces {
		wts := s.Spaces[i].Worktrees
		for j := range wts {
			if _, dup := ix.worktree[wts[j].ID]; !dup {
				ix.worktree[wts[j].ID] = wtPos{i, j}
			}
			tabs := wts[j].Tabs
			for k := range tabs {
				if _, dup := ix.tab[tabs[k].ID]; !dup {
					ix.tab[tabs[k].ID] = tabPos{i, j, k}
				}
				panes := tabs[k].Panes
				for p := range panes {
					if _, dup := ix.pane[panes[p].ID]; !dup {
						ix.pane[panes[p].ID] = panePos{i, j, k, p}
					}
				}
			}
		}
	}
	ix.agent = make(map[ID]int, len(s.Agents))
	ix.agentOf = make(map[ID]int, len(s.Agents))
	for i := range s.Agents {
		if _, dup := ix.agent[s.Agents[i].ID]; !dup {
			ix.agent[s.Agents[i].ID] = i
		}
		if _, dup := ix.agentOf[s.Agents[i].PaneID]; !dup {
			ix.agentOf[s.Agents[i].PaneID] = i
		}
	}
}

func (s *State) idxWorktree(id ID) (wtPos, bool) {
	lookupMu.Lock()
	defer lookupMu.Unlock()
	if ix := s.lookup; ix != nil && ix.built {
		if at, ok := ix.worktree[id]; ok && s.isWorktreeAt(at, id) {
			return at, true
		}
	}
	for i := range s.Spaces {
		wts := s.Spaces[i].Worktrees
		for j := range wts {
			if wts[j].ID == id {
				s.indexWalked()
				return wtPos{i, j}, true
			}
		}
	}
	return wtPos{}, false
}

func (s *State) isWorktreeAt(at wtPos, id ID) bool {
	if at.sp >= len(s.Spaces) {
		return false
	}
	wts := s.Spaces[at.sp].Worktrees
	return at.wt < len(wts) && wts[at.wt].ID == id
}

func (s *State) idxTab(id ID) (tabPos, bool) {
	lookupMu.Lock()
	defer lookupMu.Unlock()
	if ix := s.lookup; ix != nil && ix.built {
		if at, ok := ix.tab[id]; ok && s.tabsAt(wtPos{at.sp, at.wt}, at.tab) && s.Spaces[at.sp].Worktrees[at.wt].Tabs[at.tab].ID == id {
			return at, true
		}
	}
	for i := range s.Spaces {
		wts := s.Spaces[i].Worktrees
		for j := range wts {
			tabs := wts[j].Tabs
			for k := range tabs {
				if tabs[k].ID == id {
					s.indexWalked()
					return tabPos{i, j, k}, true
				}
			}
		}
	}
	return tabPos{}, false
}

func (s *State) tabsAt(w wtPos, k int) bool {
	if w.sp >= len(s.Spaces) {
		return false
	}
	wts := s.Spaces[w.sp].Worktrees
	return w.wt < len(wts) && k < len(wts[w.wt].Tabs)
}

func (s *State) idxPane(id ID) (panePos, bool) {
	lookupMu.Lock()
	defer lookupMu.Unlock()
	if ix := s.lookup; ix != nil && ix.built {
		if at, ok := ix.pane[id]; ok && s.tabsAt(wtPos{at.sp, at.wt}, at.tab) {
			if panes := s.Spaces[at.sp].Worktrees[at.wt].Tabs[at.tab].Panes; at.p < len(panes) && panes[at.p].ID == id {
				return at, true
			}
		}
	}
	for i := range s.Spaces {
		wts := s.Spaces[i].Worktrees
		for j := range wts {
			tabs := wts[j].Tabs
			for k := range tabs {
				panes := tabs[k].Panes
				for p := range panes {
					if panes[p].ID == id {
						s.indexWalked()
						return panePos{i, j, k, p}, true
					}
				}
			}
		}
	}
	return panePos{}, false
}

func (s *State) spacePane(id ID) *Pane {
	at, ok := s.idxPane(id)
	if !ok {
		if _, _, t := s.tryTabOfPane(id); t != nil {
			return t.pane(id)
		}
		return nil
	}
	return &s.Spaces[at.sp].Worktrees[at.wt].Tabs[at.tab].Panes[at.p]
}

func (s *State) idxAgent(id ID) (int, bool) {
	lookupMu.Lock()
	defer lookupMu.Unlock()
	if ix := s.lookup; ix != nil && ix.built {
		if i, ok := ix.agent[id]; ok && i < len(s.Agents) && s.Agents[i].ID == id {
			return i, true
		}
	}
	for i := range s.Agents {
		if s.Agents[i].ID == id {
			s.indexWalked()
			return i, true
		}
	}
	return 0, false
}

func (s *State) idxAgentOfPane(paneID ID) (int, bool) {
	lookupMu.Lock()
	defer lookupMu.Unlock()
	if ix := s.lookup; ix != nil && ix.built {
		if i, ok := ix.agentOf[paneID]; ok && i < len(s.Agents) && s.Agents[i].PaneID == paneID {
			return i, true
		}
	}
	for i := range s.Agents {
		if s.Agents[i].PaneID == paneID {
			s.indexWalked()
			return i, true
		}
	}
	return 0, false
}
