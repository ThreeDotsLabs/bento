package core

import "time"

const (
	UsageItselfWords  = "bento itself"
	UsageItselfAbout  = "the Concierge, tabs closed mid-answer"
	UsageOutsideWords = "Outside bento"
)

func (f UsageFrom) SourceWords(p UsageSourcePart, agent AgentKind, now time.Time) (name, about string) {
	switch p.Source {
	case UsageSourceTerminal:
		return p.Program.Display() + " in a terminal on this Mac", ""
	case UsageSourceElsewhere:
		if agent == AgentCodex {
			return "Codex elsewhere", "the Codex app, cloud tasks, another computer"
		}
		return "elsewhere", "chats or another computer"
	}
	return string(p.Source), ""
}
