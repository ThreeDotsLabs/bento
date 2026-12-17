package ui

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/ui/search"
)

func (u *UI) commitRows(query string) []search.SearchItem {
	q := strings.TrimSpace(query)
	if u.commits == nil || !gitdiff.IsCommitHash(q) {
		return nil
	}
	wt, ok := u.state.ActiveWorktree()
	if !ok {
		return nil
	}
	found, _ := u.commits.CommitsNamed(wt.ID, q)
	rows := make([]search.SearchItem, 0, len(found))
	for _, c := range found {
		rows = append(rows, search.SearchItem{
			Kind:   search.SearchCommit,
			Id:     "show-commit:" + c.OID,
			Title:  strings.TrimSpace(c.Short + " " + c.Subject),
			Detail: "commit · " + wt.DisplayName(),
			Cmd:    core.OpenCommit{WorktreeID: wt.ID, OID: c.OID, Short: c.Short, Subject: c.Subject},
		})
	}
	return rows
}

func (u *UI) CommitLink(pane core.ID, hash string) (core.OpenCommit, bool) {
	if u.commits == nil {
		return core.OpenCommit{}, false
	}
	_, wt, _, ok := u.state.Pane(pane)
	if !ok {
		return core.OpenCommit{}, false
	}
	found, ready := u.commits.CommitsNamed(wt.ID, hash)
	if !ready {
		u.linksPending = true
		return core.OpenCommit{}, false
	}
	if len(found) != 1 {
		return core.OpenCommit{}, false
	}
	c := found[0]
	return core.OpenCommit{WorktreeID: wt.ID, OID: c.OID, Short: c.Short, Subject: c.Subject}, true
}
