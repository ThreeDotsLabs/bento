package core

import (
	"maps"
	"slices"
	"strings"
)

const (
	KindNewBranch  ApprovalKind = "new_branch"
	RefBranch                   = "branch"
	ParamNewBranch              = "branch"
)

const ownBaseWords = " is the branch pull requests go into."

func OwnBaseWhy(base string) string { return base + ownBaseWords }

const (
	DetachedHead = "HEAD"
	NoBranchWhy  = "This checkout is on no branch."
)

func (w Worktree) WorkPlace() string {
	if w.Branch == DetachedHead {
		return ""
	}
	return w.Branch
}

func Placed(lead, place string) string {
	if place == "" {
		return ""
	}
	return lead + place
}

func needsBranchWhy(from, base string) string {
	if from == DetachedHead {
		return NoBranchWhy
	}
	return OwnBaseWhy(base)
}

func NeedOfNewBranch(from, base string) RowNeed {
	return RowNeed{Ref: RefBranch, Why: needsBranchWhy(from, base)}
}

func NewBranchTitle(name string) string { return strings.TrimSpace("New Branch " + name) }

func NotOnRemoteWhy(branch, remote string) string { return branch + " isn't on " + remote + " yet" }

func (a *applier) settleNewBranches() {
	for i := range a.s.Approvals {
		if c := &a.s.Approvals[i]; c.Open() {
			settleNewBranch(c)
			settleOwnBase(c)
		}
	}
}

func settleNewBranch(c *ApprovalCard) {
	c.Items = newBranchFirst(c.Items)
	b := c.itemByRef(RefBranch)
	if b < 0 || c.Items[b].Step == nil || c.Items[b].Result.Ended() {
		return
	}
	row := &c.Items[b]
	name := row.Param(ParamNewBranch)
	row.Title = NewBranchTitle(name)
	from, was, to := row.Step.From, row.Step.Target, name
	if row.Off {
		to = from
	}
	follows := func(it ApprovalItem, branch, remote string) bool {
		if it.Step == nil || it.Step.Worktree != row.Step.Worktree || remote != was.Remote || branch == to {
			return false
		}
		_, picked := it.Proposed["branch"]
		return branch == was.Branch || !row.Off && branch == from && !picked
	}
	for i := range c.Items {
		it := &c.Items[i]
		if it.Kind == KindOpenPR || it.Kind == KindPush {
			needsNewBranch(it, from)
		}
		if !row.Off && it.Cannot == "" && it.OffReason() != "" {
			it.OffWhy = ""
		}
		switch {
		case it.Kind == KindPush && follows(*it, it.Param("branch"), it.Param("remote")) && !it.Step.Force:
			it.Params = maps.Clone(it.Params)
			it.Params["branch"] = to
			st := *it.Step
			st.Target.Branch, st.RemoteHead, st.RemoteTip = to, "", ""
			it.Detail = "new branch on " + st.Target.Remote
			if to == from {
				st.RemoteHead, st.RemoteTip, it.Detail = row.Step.RemoteHead, row.Step.RemoteTip, ""
			}
			st.Targets = row.Step.choices(to)
			it.Step, it.Title = &st, "Push to "+st.Target.String()
		case it.Kind == KindOpenPR && it.Step != nil && follows(*it, it.Step.targetBranch(), it.Step.targetRemote()):
			st := *it.Step
			st.Target.Branch = to
			it.Step = &st
			if head, _, ok := strings.Cut(it.Detail, " · "); ok {
				it.Detail = head + " · " + to
			}
			it.Needs = slices.Clone(it.Needs)
			for j := range it.Needs {
				if it.Needs[j].Ref == RefPush {
					it.Needs[j].Met, it.Needs[j].Why = false, NotOnRemoteWhy(to, st.Target.Remote)
				}
			}
		}
	}
	if was.Branch != to {
		st := *row.Step
		st.Target.Branch = to
		row.Step = &st
	}
}

func needsNewBranch(pr *ApprovalItem, from string) {
	base := pr.Param("base")
	met, why := from != base && from != DetachedHead, needsBranchWhy(from, base)
	for j := range pr.Needs {
		if n := pr.Needs[j]; n.Ref == RefBranch && (n.Met != met || n.Why != why) {
			pr.Needs = slices.Clone(pr.Needs)
			pr.Needs[j].Met, pr.Needs[j].Why = met, why
		}
	}
}

func (s *ShipStep) choices(branch string) []PushChoice {
	if branch == s.From {
		return s.Targets
	}
	out := slices.Clone(s.NewTargets)
	for i := range out {
		out[i].Branch = branch
	}
	return out
}

func (s *ShipStep) targetBranch() string {
	if s == nil {
		return ""
	}
	return s.Target.Branch
}

func (s *ShipStep) targetRemote() string {
	if s == nil {
		return ""
	}
	return s.Target.Remote
}

func newBranchFirst(items []ApprovalItem) []ApprovalItem {
	at := slices.IndexFunc(items, func(it ApprovalItem) bool { return it.Kind == KindNewBranch })
	first := slices.IndexFunc(items, func(it ApprovalItem) bool { return it.Kind.Ships() })
	if at < 0 || at == first {
		return items
	}
	it := items[at]
	return slices.Insert(slices.Delete(slices.Clone(items), at, at+1), first, it)
}

func settleOwnBase(c *ApprovalCard) {
	i := c.itemByRef(RefOpenPR)
	if i < 0 || c.Items[i].Step == nil || c.Items[i].Result != ResultPending {
		return
	}
	pr := &c.Items[i]
	head := pr.Step.Target
	if p := c.itemByRef(RefPush); p >= 0 && !c.Items[p].Off {
		head = PushTarget{Remote: c.Items[p].Param("remote"), Branch: c.Items[p].Param("branch")}
	}
	base := pr.Param("base")
	own := !pr.Off && base != "" && head.Branch == base && head.Remote == pr.Step.Target.Remote && pr.Step.HeadRepo == ""
	switch {
	case own:
		pr.Problem = OwnBaseWhy(base)
	case strings.HasSuffix(pr.Problem, ownBaseWords):
		pr.Problem = ""
	}
}

func carryNewBranch(card *ApprovalCard, rows []landing) []landing {
	if !slices.ContainsFunc(rows, func(p landing) bool {
		return slices.ContainsFunc(p.it.Needs, func(n RowNeed) bool { return n.Ref == RefBranch && !n.Met })
	}) || slices.ContainsFunc(rows, func(p landing) bool { return p.it.Kind == KindNewBranch }) {
		return rows
	}
	is := func(it ApprovalItem) bool { return it.Kind == KindNewBranch }
	if k := slices.IndexFunc(card.Next, is); k >= 0 {
		return slices.Insert(rows, 0, landing{it: card.Next[k], staged: true})
	}
	if j := slices.IndexFunc(card.Items, is); j >= 0 {
		return slices.Insert(rows, 0, landing{it: card.Items[j]})
	}
	return rows
}

type NameNewBranch struct {
	CardID    ID
	Was, Name string
}

func (NameNewBranch) isCommand() {}

func (a *applier) nameNewBranch(c NameNewBranch) error {
	card := a.s.card(c.CardID)
	if card == nil || !card.Open() {
		return NotFoundError{"approval card", c.CardID}
	}
	i := card.itemByRef(RefBranch)
	if i < 0 || card.Items[i].Param(ParamNewBranch) != c.Was {
		return NotFoundError{"new branch", c.CardID}
	}
	card.Items[i].Params = maps.Clone(card.Items[i].Params)
	card.Items[i].Params[ParamNewBranch] = c.Name
	a.emit(ApprovalsChanged{card.ID})
	return nil
}

func setCannot(it *ApprovalItem, why string) {
	switch {
	case why != "":
		it.Off, it.OffWhy = true, why
	case it.Cannot != "" && it.OffWhy == it.Cannot:
		it.Off, it.OffWhy = false, ""
	}
	it.Cannot = why
}

func (it ApprovalItem) OffLine() string {
	if it.OffWhy == "" || ByHand(it) || it.OffReason() != "" {
		return it.OffWhy
	}
	return it.OffWhy + " · ticking this ticks it again"
}

func (it ApprovalItem) OffReason() string {
	if it.Off && (it.Cannot != "" || it.OffWhy == NoBranchWhy || strings.HasSuffix(it.OffWhy, ownBaseWords)) {
		return it.OffWhy
	}
	return ""
}

func (c ApprovalCard) ReasonHere(it ApprovalItem) (words string, short bool) {
	why := it.OffReason()
	if why == "" || it.CannotShort == "" {
		return why, false
	}
	for _, o := range c.Items {
		if o.ID == it.ID {
			break
		}
		if o.OffReason() == why {
			return it.CannotShort, true
		}
	}
	return why, false
}
