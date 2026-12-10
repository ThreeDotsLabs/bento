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
	return f.AgentPromptFor(false, ref, branch)
}

const DefaultRebaseAgentPrompt = "Rebase {branch} onto {ref} ({ref} was just fetched; do not fetch again). " +
	"Resolve any conflicts, keeping the intent of both sides, run the tests, " +
	"and tell me what you chose in each conflict."

func (f FreshnessSettings) RebaseAgentPromptText() string {
	if p := strings.TrimSpace(f.RebaseAgentPrompt); p != "" {
		return p
	}
	return DefaultRebaseAgentPrompt
}

const OtherAgentWorksSentence = "Another agent is working in this checkout: leave its uncommitted changes as they are, and if git refuses because of them, stop and tell me."

func (f FreshnessSettings) AgentTaskFor(rebase bool, ref, branch string, otherWorks bool) string {
	text := f.AgentPromptFor(rebase, ref, branch)
	if otherWorks {
		text += " " + OtherAgentWorksSentence
	}
	return text
}

func (f FreshnessSettings) AgentPromptFor(rebase bool, ref, branch string) string {
	text := f.MergeAgentPromptText()
	if rebase {
		text = f.RebaseAgentPromptText()
	}
	return strings.NewReplacer("{ref}", ref, "{branch}", branch).Replace(text)
}
