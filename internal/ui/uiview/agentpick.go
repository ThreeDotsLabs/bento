package uiview

import "github.com/ThreeDotsLabs/bento/internal/core"

func SandboxAgentSupported(word string, t core.SandboxType) bool {
	return core.AgentRunsIn(word, t)
}

func NotInSandboxYet(name string) string {
	return name + " doesn't run in a sandbox yet"
}
