package core

const (
	AgentTerminalProgram = "ghostty"
	AgentTerminalVersion = "1.2.0"
)

func AgentTerminalEnv() []string {
	return []string{"TERM_PROGRAM=" + AgentTerminalProgram, "TERM_PROGRAM_VERSION=" + AgentTerminalVersion}
}
