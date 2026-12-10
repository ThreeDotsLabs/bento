package app

import (
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/lang"
	"github.com/ThreeDotsLabs/bento/internal/review"
)

const languagesCounted = 20000

type spaceLanguages struct {
	order    map[core.ID][]string
	counting map[core.ID]bool
}

func (a *App) SpaceLanguages(wt core.ID) (order []string, ok bool) {
	sp := a.spaceIDOfWorktree(wt)
	if sp == "" {
		return nil, false
	}
	l := &a.languages
	if order, ok := l.order[sp]; ok {
		return order, true
	}
	if l.counting[sp] {
		return nil, false
	}
	paths, _, listed := a.FileList(wt)
	if !listed {
		return nil, false
	}
	if l.counting == nil {
		l.order, l.counting = map[core.ID][]string{}, map[core.ID]bool{}
	}
	l.counting[sp] = true
	id := sp
	a.background(func() {
		order := review.LanguageOrder(languagesSample(paths), lang.CountedAs)
		a.post(func() {
			delete(l.counting, id)
			l.order[id] = order
		})
	})
	return nil, false
}

func (a *App) spaceIDOfWorktree(wt core.ID) core.ID {
	spaces := a.State.Spaces
	for i := range spaces {
		for j := range spaces[i].Worktrees {
			if spaces[i].Worktrees[j].ID == wt {
				return spaces[i].ID
			}
		}
	}
	return ""
}

func languagesSample(paths []string) []string {
	step := (len(paths) + languagesCounted - 1) / languagesCounted
	if step <= 1 {
		return paths
	}
	sample := make([]string, 0, languagesCounted)
	for i := 0; i < len(paths); i += step {
		sample = append(sample, paths[i])
	}
	return slices.Clip(sample)
}
