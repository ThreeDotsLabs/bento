package core

import "encoding/json"

const (
	ParamPRSendNumber   = "pr_number"
	ParamPRSendWorktree = "pr_worktree"
	ParamPRSendItems    = "pr_items"
	ParamPRSendOff      = "pr_off"
	ParamPRSendWhen     = "when"
)

type PRSendItem struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Note  string `json:"note,omitempty"`
}

func IsPRSend(it ApprovalItem) bool {
	return it.Kind == KindSendPrompt && it.Param(ParamPRSendNumber) != ""
}

func PRSendItemsOf(it ApprovalItem) []PRSendItem {
	var out []PRSendItem
	_ = json.Unmarshal([]byte(it.Param(ParamPRSendItems)), &out)
	return out
}

func PRSendOffOf(it ApprovalItem) []string {
	return PRSendOff(it.Param(ParamPRSendOff))
}

func PRSendOff(raw string) []string {
	var out []string
	_ = json.Unmarshal([]byte(raw), &out)
	return out
}

func PRSendOffParam(keys []string) string {
	if keys == nil {
		keys = []string{}
	}
	b, _ := json.Marshal(keys)
	return string(b)
}
