package core

import (
	"slices"
	"strings"
)

const PaneShip PaneKind = "ship"

const (
	ShipViewChanges  = "changes"
	ShipViewPR       = "pr"
	ShipViewMerge    = "merge"
	ShipViewTerminal = "terminal"
	ShipViewSteps    = "steps"
	ShipViewFiles    = "files"
)

var shipViews = []string{ShipViewChanges, ShipViewPR, ShipViewMerge, ShipViewTerminal}

func ShipStepView(k ApprovalKind) string {
	switch k {
	case KindCommit:
		return ShipViewChanges
	case KindNewBranch, KindPull, KindPush, KindOpenPR, KindShipReply:
		return ShipViewPR
	case KindMergeOn:
		return ShipViewMerge
	}
	return ""
}

func (s *State) ShipFirstView(card ApprovalCard) string {
	if card.Open() {
		for _, it := range card.Items {
			if !it.Kind.Ships() || it.Off {
				continue
			}
			if it.Problem != "" {
				return ShipStepView(it.Kind)
			}
			for _, f := range it.Facts {
				if f.SecretWaits() {
					return ShipStepView(it.Kind)
				}
			}
		}
		if why := s.ShipBlocked(card); why == ShipNeedsMessage {
			return ShipViewChanges
		}
	}
	has := func(ks ...ApprovalKind) bool {
		return slices.ContainsFunc(card.Items, func(it ApprovalItem) bool { return slices.Contains(ks, it.Kind) })
	}
	unread, counted := s.ShipUnread[card.ID]
	switch {
	case card.ShipCarries() && (!counted || unread > 0):
		return ShipViewChanges
	case has(KindOpenPR, KindShipReply, KindPush):
		return ShipViewPR
	case has(KindMergeOn):
		return ShipViewMerge
	}
	return ShipViewChanges
}

type SetShipUnread struct {
	CardID ID
	Unread int
}

func (SetShipUnread) isCommand() {}

func (c ApprovalCard) ShipCarries() bool {
	for _, it := range c.Items {
		if it.Kind.Ships() && it.Step != nil && (len(it.Step.Files) > 0 || len(it.Step.Commits) > 0 || len(it.Step.Seen) > 0 || len(it.Step.LeftOut) > 0) {
			return true
		}
	}
	return false
}

func ShipTabTitle(branch string) string { return "Ship: " + branch }

type OpenShip struct {
	WorktreeID ID
	CardID     ID
}

type ShipWorktree struct {
	WorktreeID ID
	IfLeft     bool
}

type ShipLookRequested struct{ WorktreeID ID }

type ShipDraftRequested struct{ WorktreeID ID }

type ShipDraftFailed struct {
	WorktreeID ID
	Err        string
}

func (OpenShip) isCommand()         {}
func (ShipWorktree) isCommand()     {}
func (ShipDraftFailed) isCommand()  {}
func (ShipDraftRequested) isEvent() {}
func (ShipLookRequested) isEvent()  {}

func ShipCaller(wt ID) ID { return "ship:" + wt }

func IsShipCaller(id ID) bool { return strings.HasPrefix(string(id), "ship:") }

func (s *State) ShipDrafting(wt ID) bool { return s.ShipDrafts[wt] }

func (s *State) ShipDraftErr(wt ID) string { return s.ShipDraftErrs[wt] }

const ShipNeedsMessage = "The commit needs a message"

func (s *State) ShipBlocked(card ApprovalCard) string {
	if why := card.Blocked(); why != "" {
		return why
	}
	for _, it := range card.Items {
		if it.Kind != KindCommit || it.Off || it.Result == ResultDone || it.Step == nil || len(it.Step.Files) == 0 {
			continue
		}
		if strings.TrimSpace(it.CommitMessage()) == "" {
			return ShipNeedsMessage
		}
	}
	return ""
}

func (s *State) ShipShown(wt ID) (ApprovalCard, bool) {
	if c, ok := s.ShipCardOf(wt); ok {
		return c, true
	}
	for i := len(s.Approvals) - 1; i >= 0; i-- {
		if c := s.Approvals[i]; c.ShipFor() == wt {
			return c, true
		}
	}
	return ApprovalCard{}, false
}

func (c ApprovalCard) IsShip() bool { return c.ShipFor() != "" }

func shipTabOf(wt *Worktree) *Tab {
	for i := range wt.Tabs {
		if t := &wt.Tabs[i]; t.Kind() == PaneShip {
			return t
		}
	}
	return nil
}

func (s *State) ShowsShip(tabID ID, card *ApprovalCard) bool {
	wt := card.ShipFor()
	if wt == "" || tabID == "" {
		return false
	}
	_, w := s.worktree(wt)
	if w == nil {
		return false
	}
	t := shipTabOf(w)
	return t != nil && t.ID == tabID
}

func (a *applier) openShip(c OpenShip, land bool) error {
	sp, wt := a.s.worktree(c.WorktreeID)
	if wt == nil {
		return NotFoundError{"worktree", c.WorktreeID}
	}
	if c.CardID != "" {
		wt.ShipCard = c.CardID
	}
	view, has := "", false
	if card, ok := a.s.ShipShown(wt.ID); ok && land {
		a.shipSaysUncommitted(card)
		view, has = shipPaneView(a.s.ShipFirstView(card)), true
	}
	if tab := shipTabOf(wt); tab != nil {
		if has {
			tab.only().View = view
		}
		a.setSelection(sp.ID, wt.ID, tab.ID)
		return nil
	}
	a.addShipTab(sp, wt, a.s.newID("tab"), view)
	return nil
}

func shipPaneView(v string) string {
	if v == shipViews[0] {
		return ""
	}
	return v
}

func (a *applier) shipViewFromStart(card *ApprovalCard) {
	_, wt := a.s.worktree(card.ShipFor())
	if wt == nil {
		return
	}
	if t := shipTabOf(wt); t != nil {
		t.only().View = shipPaneView(a.s.ShipFirstView(*card))
		a.shipSaysUncommitted(*card)
	}
}

func (a *applier) shipSaysUncommitted(card ApprovalCard) {
	f := &a.s.Settings.Freshness
	if f.DirtyHintDone || !slices.ContainsFunc(card.Items, func(it ApprovalItem) bool { return it.Kind == KindCommit }) {
		return
	}
	f.DirtyHintDone = true
	a.emit(SettingsChanged{})
}

func (a *applier) addShipTab(sp *Space, wt *Worktree, id ID, view string) {
	card, _ := a.s.ShipShown(wt.ID)
	at := -1
	if i := slices.IndexFunc(wt.Tabs, func(t Tab) bool {
		return slices.ContainsFunc(t.Panes, func(p Pane) bool { return p.ID == card.Caller })
	}); i >= 0 {
		at = i + 1
	}
	a.insertTab(a.s.homeOf(wt), Tab{ID: id, Title: ShipTabTitleOf(card, wt.Branch)}, PaneShip, "", "", "", at, nil)
	if _, _, t := a.s.tab(id); t != nil {
		t.only().View = view
	}
	a.setSelection(sp.ID, wt.ID, id)
}

func (s *State) upgradeShipViews() {
	old := func(v string) bool { return v == ShipViewSteps || v == ShipViewFiles }
	for si := range s.Spaces {
		for wi := range s.Spaces[si].Worktrees {
			wt := &s.Spaces[si].Worktrees[wi]
			for ti := range wt.Tabs {
				for pi := range wt.Tabs[ti].Panes {
					if p := &wt.Tabs[ti].Panes[pi]; p.Kind == PaneShip && old(p.View) {
						p.View = ""
					}
				}
			}
		}
	}
	for i := range s.Nav.Places {
		if p := &s.Nav.Places[i]; p.Kind == PaneShip && old(p.View) {
			p.View = ""
		}
	}
}

func (c ApprovalCard) CannotNow() bool {
	return c.Open() && IsShipCaller(c.Caller) && slices.ContainsFunc(c.Items, func(it ApprovalItem) bool { return it.CannotNow })
}

func (a *applier) shipWorktree(c ShipWorktree) error {
	if _, open := a.s.ShipCardOf(c.WorktreeID); c.IfLeft && !open {
		if _, wt := a.s.worktree(c.WorktreeID); wt == nil {
			return NotFoundError{"worktree", c.WorktreeID}
		}
		a.emit(ShipLookRequested{WorktreeID: c.WorktreeID})
		return nil
	}
	if err := a.openShip(OpenShip{WorktreeID: c.WorktreeID}, true); err != nil {
		return err
	}
	if card, open := a.s.ShipCardOf(c.WorktreeID); open && !card.CannotNow() {
		return nil
	}
	if _, wt := a.s.worktree(c.WorktreeID); wt != nil {
		if err := a.shipByHand(wt); err != nil {
			return err
		}
	}
	if a.s.ShipDrafts == nil {
		a.s.ShipDrafts = map[ID]bool{}
	}
	a.s.ShipDrafts[c.WorktreeID] = true
	delete(a.s.ShipDraftErrs, c.WorktreeID)
	a.emit(ShipDraftRequested{WorktreeID: c.WorktreeID})
	a.emit(ApprovalsChanged{})
	return nil
}

func (s *State) OpenShipCards(wt ID) []ApprovalCard {
	var out []ApprovalCard
	for _, c := range s.Approvals {
		if c.ShipFor() == wt && c.Open() {
			out = append(out, c)
		}
	}
	return out
}

func (s *State) OtherShipCards(card ApprovalCard) []ApprovalCard {
	wt := card.ShipFor()
	if wt == "" {
		return nil
	}
	var out []ApprovalCard
	for _, c := range s.Approvals {
		if c.ID != card.ID && c.ShipFor() == wt && c.Open() && slices.ContainsFunc(c.Items, func(it ApprovalItem) bool { return it.Kind == KindPush }) {
			out = append(out, c)
		}
	}
	return out
}
