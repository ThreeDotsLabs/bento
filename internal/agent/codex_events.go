package agent

import (
	"encoding/json"
	"net/http"
)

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

type codexTurnError struct {
	Info json.RawMessage `json:"codexErrorInfo"`
}

func (e *codexTurnError) refused() bool {
	if e == nil {
		return false
	}
	var word string
	if json.Unmarshal(e.Info, &word) == nil {
		return word == "unauthorized"
	}
	var kinds map[string]struct {
		Status int `json:"httpStatusCode"`
	}
	if json.Unmarshal(e.Info, &kinds) != nil {
		return false
	}
	for _, k := range kinds {
		if k.Status == http.StatusUnauthorized {
			return true
		}
	}
	return false
}
