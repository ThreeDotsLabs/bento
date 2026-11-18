package uiview

type McpWait uint8

const (
	McpWaitNone McpWait = iota
	McpWaitSignIn
	McpWaitServer
	McpWaitPrompt
)
