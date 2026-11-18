package core

import (
	"cmp"
	"strings"
)

type FirstMessageParts struct {
	Instruction, About, Needs, Issue, Facts string
}

func (m FirstMessageParts) After() string {
	var added []string
	for _, s := range []string{m.About, m.Needs, m.Issue, m.Facts} {
		if s != "" {
			added = append(added, s)
		}
	}
	return strings.Join(added, "\n\n")
}

func FirstMessageOf(p map[string]string) FirstMessageParts {
	var m FirstMessageParts
	m.Instruction = strings.TrimRight(p["prompt"], "\n")
	if strings.TrimSpace(m.Instruction) == "" {
		m.Instruction = ""
	}
	quote := strings.TrimSpace(p[ParamIssueQuote])
	m.Needs = strings.TrimSpace(p[ParamPRNeeds])
	kind := cmp.Or(p[ParamIssueKind], "issue")
	if p[ParamLink] != "" {
		ref := p["issue"]
		if ref == "" {
			ref = p["repo"] + "#" + p["pull_request"]
		}
		about := kind + " " + ref
		if t := p[ParamIssueTitle]; t != "" {
			about += ", “" + t + "”"
		}
		about += ": " + p[ParamLink]
		switch {
		case m.Instruction != "":
			m.About = "This is about " + about + "."
		case quote == "" && m.Needs == "":
			m.About = "Work on " + about + ". Read it, then decide what to do."
		default:
			m.About = "Work on " + about + "."
		}
	}
	if quote != "" {
		if p[ParamLink] == "" {
			kind = "issue"
		}
		m.Issue = IssueBlockOf(kind, p[ParamIssueAuthor], p[ParamIssueStanding], quote)
	}
	m.Facts = strings.TrimSpace(p[ParamFacts])
	return m
}

func FirstMessage(p map[string]string) (instruction, after string) {
	m := FirstMessageOf(p)
	return m.Instruction, m.After()
}

func FirstMessageText(p map[string]string) string {
	instruction, after := FirstMessage(p)
	switch {
	case instruction == "":
		return after
	case after == "":
		return instruction
	}
	return instruction + "\n\n" + after
}

func FirstMessageMissing(agent string) string { return agent + " needs a first message" }

func NeedsFirstMessage(p map[string]string) bool {
	return strings.TrimSpace(p["prompt"]) == "" && p[ParamLink] == ""
}

func FolderTaken(path string, now bool) string {
	if now {
		return path + " exists now · pick another folder"
	}
	return path + " exists · pick another folder"
}
