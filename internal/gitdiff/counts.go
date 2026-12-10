package gitdiff

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type FileCount struct {
	Path    string `json:"path"`
	Status  string `json:"status"`
	Added   int    `json:"added"`
	Deleted int    `json:"deleted"`
}

func (c Changes) Counts() []FileCount {
	out := make([]FileCount, 0, len(c.Files))
	for _, f := range c.Files {
		out = append(out, FileCount{Path: f.Path, Status: string(f.Kind), Added: f.Added, Deleted: f.Deleted})
	}
	return out
}

func CountWords(files []FileCount) string {
	parts := make([]string, 0, len(files))
	for _, f := range files {
		parts = append(parts, f.Path+" +"+core.Thousands(f.Added)+" −"+core.Thousands(f.Deleted))
	}
	return strings.Join(parts, " · ")
}
