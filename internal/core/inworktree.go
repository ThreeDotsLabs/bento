package core

import (
	"fmt"
	"strings"
)

func InWorktree(it ApprovalItem) bool { return it.Param(ParamInWorktree) != "" }

func KeptFiles(it ApprovalItem) []string {
	var out []string
	for _, l := range strings.Split(it.Param(ParamKept), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

func KeepsWords(n int) string {
	switch n {
	case 0:
		return "nothing uncommitted in it"
	case 1:
		return "keeps its 1 uncommitted file"
	}
	return fmt.Sprintf("keeps its %d uncommitted files", n)
}

func InWorktreeTitle(agent, branch string, kept int) string {
	return InWorktreeHead(agent, branch) + " · " + KeepsWords(kept)
}

func InWorktreeHead(agent, branch string) string {
	return "Start " + cmpOr(agent, string(AgentClaude)) + " in the existing " + branch
}

func InWorktreeWords(agent, branch string, kept []string) string {
	files := "nothing uncommitted"
	switch len(kept) {
	case 0:
	case 1:
		files = "1 uncommitted file (" + kept[0] + ")"
	default:
		files = fmt.Sprintf("%d uncommitted files (%s)", len(kept), strings.Join(kept, ", "))
	}
	return fmt.Sprintf("%s exists: no agent, %s; this row starts %s in it, keeping them.", branch, files, cmpOr(agent, string(AgentClaude)))
}

func AgentWorksIn(branch string, ag Agent) string {
	return fmt.Sprintf("an agent already works in %s (%s, %s): send it a prompt with send_prompts instead", branch, cmpOr(ag.Name, string(AgentClaude)), ag.Status)
}
