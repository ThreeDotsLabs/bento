package uiview

import "github.com/ThreeDotsLabs/bento/internal/core"

type ProjectMatches struct {
	Wt      core.ID
	Version uint64
	Text    string
	Paths   map[string]bool
	Dirs    map[string]bool
	Total   int
}
