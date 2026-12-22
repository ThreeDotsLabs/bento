package core

const SpacesWithAgentsMax = OpenTabsMax

func AddsSpace(it ApprovalItem) bool {
	if it.Kind != KindUseSpace {
		return false
	}
	pick, _ := ParseUsePick(it.Param(UseParamPick))
	return pick.Folder != "" || pick.Clone
}

func (c ApprovalCard) AddsSpacesWithoutAgents() bool {
	n := 0
	for _, it := range c.Items {
		if !it.Off && AddsSpace(it) {
			n++
		}
	}
	return n > SpacesWithAgentsMax
}

func (s *State) NoAgentFor(it ApprovalItem) bool {
	if !AddsSpace(it) {
		return false
	}
	for _, c := range s.Approvals {
		if _, ok := c.Item(it.ID); ok {
			return c.AddsSpacesWithoutAgents()
		}
	}
	return false
}

func addsFolder(it ApprovalItem) bool {
	if it.Kind != KindUseSpace {
		return false
	}
	pick, _ := ParseUsePick(it.Param(UseParamPick))
	return pick.Folder != ""
}
