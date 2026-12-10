package core

const TeamFile = ".bento/space.yml"

const ParamYours = "yours"

type TeamStep struct {
	Space     ID     `json:"space"`
	SpaceName string `json:"spaceName,omitempty"`
	Branch    string `json:"branch,omitempty"`
	Head      string `json:"head,omitempty"`
	Disk      string `json:"disk,omitempty"`
}

func (t TeamStep) OwnEdits() bool { return t.Disk != t.Head }

func (i ApprovalItem) TeamCommit() bool {
	return i.Kind == KindCommit && i.Step != nil && i.Step.Team != nil
}

func (c ApprovalCard) TakesYours(it ApprovalItem) bool {
	if !it.TeamCommit() {
		return false
	}
	return it.Param(ParamYours) == "true" || len(c.TeamChanges(it)) == 0
}

func (c ApprovalCard) TeamChanges(it ApprovalItem) []SettingChange {
	if !it.TeamCommit() {
		return nil
	}
	var out []SettingChange
	for _, o := range c.Items {
		if o.Off {
			continue
		}
		if ch, ok := SettingChangeOf(o); ok && ch.Side == SideTeam && ch.SpaceID == it.Step.Team.Space {
			out = append(out, ch)
		}
	}
	return out
}

func (c ApprovalCard) TeamCommitRow() (ApprovalItem, bool) {
	for _, it := range c.Items {
		if it.TeamCommit() {
			return it, true
		}
	}
	return ApprovalItem{}, false
}

func (s Space) MainCheckout() (Worktree, bool) {
	for i := range s.Worktrees {
		wt := &s.Worktrees[i]
		if wt.Path == s.Path {
			return *wt, true
		}
	}
	if len(s.Worktrees) > 0 {
		return s.Worktrees[0], true
	}
	return Worktree{}, false
}
