package core

type UsageSource string

const (
	UsageSourceBento     UsageSource = "bento"
	UsageSourceTerminal  UsageSource = "terminal"
	UsageSourceElsewhere UsageSource = "elsewhere"
	UsageSourceChat      UsageSource = "chat"
	UsageSourceCowork    UsageSource = "cowork"
	UsageSourceOtherApps UsageSource = "other"
	UsageSourceUntold    UsageSource = "untold"
)

var oldSurfaceSources = []UsageSource{UsageSourceChat, UsageSourceCowork, UsageSourceOtherApps, UsageSourceUntold}

func (src UsageSource) Outside() bool {
	switch src {
	case UsageSourceTerminal, UsageSourceChat, UsageSourceCowork, UsageSourceOtherApps, UsageSourceElsewhere, UsageSourceUntold:
		return true
	}
	return false
}

func (sh UsageShare) Itself() bool { return sh.AgentID == "" && sh.Source == UsageSourceBento }

func (sh UsageShare) Outside() bool { return sh.AgentID == "" && sh.Source.Outside() }

func (sh UsageShare) Legacy() bool { return sh.AgentID == "" && sh.Source == "" }

func (p UsageSplitPart) Itself() bool { return p.Agent == "" && p.Source == UsageSourceBento }

func (p UsageSplitPart) Outside() bool { return p.Agent == "" && p.Source.Outside() }

func (p UsageSplitPart) Legacy() bool { return p.Agent == "" && p.Space == "" && p.Source == "" }
