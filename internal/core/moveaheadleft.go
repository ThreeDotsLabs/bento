package core

import "strconv"

type AheadLeft struct {
	Commits       string
	Conversations int
	ClaudeFiles   bool
	Keys          bool
	Memory        bool
}

func AheadLeftWords(place, agent string, l AheadLeft) string {
	var parts []string
	whose := agent + "'s"
	if l.Commits != "" {
		parts = append(parts, "the commits of "+l.Commits)
	}
	switch {
	case l.Conversations == 1:
		parts = append(parts, "a copy of "+whose+" conversation so far")
		whose = "its"
	case l.Conversations > 1:
		parts = append(parts, "copies of "+strconv.Itoa(l.Conversations)+" conversations so far")
	}
	if l.ClaudeFiles {
		parts = append(parts, "files from ~/.claude")
	}
	if l.Keys {
		parts = append(parts, "the keys of "+whose+" account")
		whose = "its"
	}
	if l.Memory {
		parts = append(parts, whose+" memory files")
	}
	if len(parts) == 0 {
		return ""
	}
	return "What bento already put on " + place + " stays there: " + AndList(parts) + "."
}
