package core

import (
	"slices"
	"strings"
	"time"
)

type ServerRemoveAsk struct {
	ID            ID
	RemEnv        ID
	Place         string
	Folder        string
	Why           string
	Conversations []NotCopiedFile
	Older         uint64
	Ended         int
	Before        bool
}

func (q ServerRemoveAsk) Sessions() int {
	seen := map[string]bool{}
	for _, f := range q.Conversations {
		seen[f.Project+"\x00"+f.session()] = true
	}
	return len(seen)
}

type ServerLeftConversation struct {
	Agent, Worktree, Project string
	Files, Paths             []string
	Size                     int64
	Written                  time.Time
	Whys                     []string
}

func (q ServerRemoveAsk) Left() []ServerLeftConversation {
	var out []ServerLeftConversation
	at := map[string]int{}
	for _, f := range q.Conversations {
		k := f.Project + "\x00" + f.session()
		i, ok := at[k]
		if !ok {
			i = len(out)
			at[k] = i
			out = append(out, ServerLeftConversation{Agent: f.Agent, Worktree: f.Worktree, Project: f.Project})
		}
		c := &out[i]
		c.Files = append(c.Files, f.Name)
		c.Paths = append(c.Paths, f.Path)
		c.Size += f.Size
		if f.Written.After(c.Written) {
			c.Written = f.Written
		}
		if f.Why != "" && !slices.Contains(c.Whys, f.Why) {
			c.Whys = append(c.Whys, f.Why)
		}
	}
	return out
}

func (f NotCopiedFile) session() string {
	parts := strings.Split(f.Name, "/")
	for _, p := range parts {
		if strings.HasPrefix(p, "ses_") {
			return p
		}
	}
	return strings.TrimSuffix(parts[0], ".jsonl")
}

type NotCopiedFile struct {
	Project                 string
	Name                    string
	Path                    string
	Size                    int64
	Written                 time.Time
	Why                     string
	Volume, Agent, Worktree string
}
