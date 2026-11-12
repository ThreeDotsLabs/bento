package agent

func NormalizeCodexEvent(e Event) Event {
	switch e.ToolName {
	case "exec_command", "shell_command", "shell", "local_shell":
		e.ToolName = "Bash"
	case "request_user_input":
		e.ToolName = "AskUserQuestion"
	case "spawn_agent":
		e.ToolName = "Agent"
	case "read_file":
		e.ToolName = "Read"
	case "list_files":
		e.ToolName = "Glob"
	case "search":
		e.ToolName = "Grep"
	}
	return e
}
