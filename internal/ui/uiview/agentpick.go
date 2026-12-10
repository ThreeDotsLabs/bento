package uiview

import "github.com/ThreeDotsLabs/bento/internal/core"

func SandboxAgentSupported(word string, t core.SandboxType) bool {
	return core.AgentRunsIn(word, t)
}

func NotInSandbox(name, word string, t core.SandboxType) string {
	return name + " doesn't run in " + t.Name() + ": " + core.SandboxGap(word, t)
}

func SandboxPickWords(agent, space string, spaceType, picked core.SandboxType) string {
	who, rest := SandboxPickSentence(agent, space, spaceType, picked)
	return who + rest + " Later tabs in this worktree run in " + spaceType.Name() + "."
}

func SandboxPickSentence(agent, space string, spaceType, picked core.SandboxType) (who, rest string) {
	where := "runs on your Mac as you"
	if picked != core.SandboxNone {
		where = "runs in the " + picked.Name()
	}
	return agent + " " + where, ", outside " + space + "'s " + spaceType.Name() + " sandbox, until you close its tab."
}
