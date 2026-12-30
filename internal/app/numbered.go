package app

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
)

const numberedFor = time.Minute

type numberKey struct {
	number int
	pull   bool
}

func (a *App) ReadNumber(wt core.ID, number int, pull bool) {
	sp, _, ok := a.spaceOfWorktree(wt)
	if !ok || number <= 0 {
		return
	}
	a.pulls.mu.Lock()
	s := a.pulls.space(sp.ID)
	repo := s.list.Repo
	key := a.numberKey(repo, number, pull)
	now := a.now()
	if r, ok := s.numbered[key]; ok && (r.Reading || r.Err == "" && now.Sub(r.At) < numberedFor) || repo.Owner == "" {
		a.pulls.mu.Unlock()
		return
	}
	if s.numbered == nil {
		s.numbered = map[numberKey]forge.NumberRead{}
	}
	for k, r := range s.numbered {
		if !r.Reading && now.Sub(r.At) > 10*numberedFor {
			delete(s.numbered, k)
		}
	}
	s.numbered[key] = forge.NumberRead{Reading: true}
	a.pulls.mu.Unlock()
	a.background(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		var got forge.Numbered
		c, err := a.repoAPI(repo)
		if err == nil {
			got, err = c.ByNumber(ctx, repo, number, key.pull)
		}
		a.post(func() {
			r := forge.NumberRead{Item: got, At: a.now()}
			switch {
			case errors.Is(err, forge.ErrNoNumber):
				r.None = true
			case err != nil:
				r.Unreached = unreachableHost(err)
				r.Err = hostSentence(a.siteOf(repo)+" can't show #"+strconv.Itoa(number), err)
			}
			a.pulls.mu.Lock()
			defer a.pulls.mu.Unlock()
			a.pulls.space(sp.ID).numbered[key] = r
		})
	})
}

func (a *App) Numbered(wt core.ID, number int, pull bool) (forge.NumberRead, bool) {
	sp, _, ok := a.spaceOfWorktree(wt)
	if !ok {
		return forge.NumberRead{}, false
	}
	a.pulls.mu.Lock()
	defer a.pulls.mu.Unlock()
	s := a.pulls.space(sp.ID)
	r, ok := s.numbered[a.numberKey(s.list.Repo, number, pull)]
	return r, ok
}

func (a *App) numberKey(repo forge.Repo, number int, pull bool) numberKey {
	return numberKey{number: number, pull: pull && a.forgeFor(repo).Kind == forge.KindGitLab}
}
