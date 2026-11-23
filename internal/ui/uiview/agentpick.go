package uiview

import "github.com/ThreeDotsLabs/bento/internal/core"

func SandboxAgentSupported(word string) bool {
	return core.AgentRunsInSandbox(word)
}

func NotInSandboxYet(name string) string {
	return name + " doesn't run in a sandbox yet"
}
