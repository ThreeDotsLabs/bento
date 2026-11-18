package core

import (
	"encoding/json"
	"strconv"
)

const (
	PromptParamCancel = "cancel"
	PromptParamNotes  = "notes"
)

type PromptNote struct {
	Path  string   `json:"path"`
	Start int      `json:"start"`
	End   int      `json:"end"`
	Quote []string `json:"quote,omitempty"`
}

func PromptNoteKey(i int) string { return "note." + strconv.Itoa(i) }

func PromptNotes(it ApprovalItem) []PromptNote {
	var out []PromptNote
	_ = json.Unmarshal([]byte(it.Param(PromptParamNotes)), &out)
	return out
}

func promptLeaving(it ApprovalItem) []string {
	out := []string{"text"}
	for i := range PromptNotes(it) {
		out = append(out, PromptNoteKey(i))
	}
	return out
}
