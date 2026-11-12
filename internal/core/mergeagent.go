package core

import "strings"

const DefaultMergeAgentPrompt = "Merge {ref} into {branch} ({ref} was just fetched; do not fetch again). " +
	"Resolve any conflicts, keeping the intent of both sides, run the tests, commit the merge, " +
	"and tell me what you chose in each conflict."

func (f FreshnessSettings) MergeAgentPromptText() string {
	if p := strings.TrimSpace(f.MergeAgentPrompt); p != "" {
		return p
	}
	return DefaultMergeAgentPrompt
}

func (f FreshnessSettings) MergeAgentPromptFor(ref, branch string) string {
	return strings.NewReplacer("{ref}", ref, "{branch}", branch).Replace(f.MergeAgentPromptText())
}
