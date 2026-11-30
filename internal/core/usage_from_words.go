package core

import "time"

const (
	UsageItselfWords  = "bento itself"
	UsageItselfAbout  = "the Concierge, tabs closed mid-answer"
	UsageOutsideWords = "Outside bento"
)

func (f UsageFrom) SourceWords(p UsageSourcePart, agent AgentKind, now time.Time) (name, about string) {
	asOf := ""
	if f.Split && !f.Fresh {
		asOf = "as of " + usageClock(f.SplitAt, now)
	}
	switch p.Source {
	case UsageSourceTerminal:
		return p.Program.Display() + " in a terminal on this Mac", ""
	case UsageSourceChat:
		return "Chats", joinWords("claude.ai and the Claude apps", asOf)
	case UsageSourceCowork:
		return "Cowork", asOf
	case UsageSourceOtherApps:
		return "Other Claude apps", asOf
	case UsageSourceUntold:
		return "not told apart yet", "Anthropic's split is from " + usageClock(f.SplitAt, now)
	case UsageSourceElsewhere:
		switch {
		case agent == AgentCodex:
			return "Codex elsewhere", "the Codex app, cloud tasks, another computer"
		case f.Split:
			return "Claude Code elsewhere", "another computer, or here without a transcript"
		}
		return "elsewhere", "chats or another computer"
	}
	return string(p.Source), ""
}

func joinWords(a, b string) string {
	switch {
	case a == "":
		return b
	case b == "":
		return a
	}
	return a + " · " + b
}
