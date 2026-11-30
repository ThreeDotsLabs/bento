package core

type UsageSource string

const (
	UsageSourceBento     UsageSource = "bento"
	UsageSourceTerminal  UsageSource = "terminal"
	UsageSourceChat      UsageSource = "chat"
	UsageSourceCowork    UsageSource = "cowork"
	UsageSourceOtherApps UsageSource = "other"
	UsageSourceElsewhere UsageSource = "elsewhere"
	UsageSourceUntold    UsageSource = "untold"
)

func (src UsageSource) Outside() bool {
	switch src {
	case UsageSourceTerminal, UsageSourceChat, UsageSourceCowork, UsageSourceOtherApps, UsageSourceElsewhere, UsageSourceUntold:
		return true
	}
	return false
}

func (src UsageSource) Surface() bool {
	switch src {
	case UsageSourceChat, UsageSourceCowork, UsageSourceOtherApps:
		return true
	}
	return false
}

const surfaceClaudeCode = "claude_code"

func UsageSourceOfSurface(key string) (UsageSource, bool) {
	switch key {
	case surfaceClaudeCode, "":
		return "", false
	case string(UsageSourceChat):
		return UsageSourceChat, true
	case string(UsageSourceCowork):
		return UsageSourceCowork, true
	}
	return UsageSourceOtherApps, true
}

func (sh UsageShare) Itself() bool { return sh.AgentID == "" && sh.Source == UsageSourceBento }

func (sh UsageShare) Outside() bool { return sh.AgentID == "" && sh.Source.Outside() }

func (sh UsageShare) Legacy() bool { return sh.AgentID == "" && sh.Source == "" }

func (p UsageSplitPart) Itself() bool { return p.Agent == "" && p.Source == UsageSourceBento }

func (p UsageSplitPart) Outside() bool { return p.Agent == "" && p.Source.Outside() }

func (p UsageSplitPart) Legacy() bool { return p.Agent == "" && p.Space == "" && p.Source == "" }
