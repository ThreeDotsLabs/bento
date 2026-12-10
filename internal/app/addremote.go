package app

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
)

type remoteReads struct {
	mu      sync.Mutex
	read    map[string][]core.SpaceRemote
	reading map[string]bool
}

func (a *App) SpaceRemotes(path string) ([]core.SpaceRemote, bool) {
	r := &a.remotes
	r.mu.Lock()
	if list, ok := r.read[path]; ok {
		r.mu.Unlock()
		return list, true
	}
	if r.reading[path] {
		r.mu.Unlock()
		return nil, false
	}
	if r.reading == nil {
		r.reading, r.read = map[string]bool{}, map[string][]core.SpaceRemote{}
	}
	r.reading[path] = true
	r.mu.Unlock()
	dir := expandPath(a.Files, path)
	a.background(func() {
		list := a.remoteList(dir)
		a.post(func() {
			r.mu.Lock()
			defer r.mu.Unlock()
			if r.reading[path] {
				r.read[path] = list
				delete(r.reading, path)
			}
		})
	})
	return nil, false
}

func (a *App) forgetRemotes(path string) {
	r := &a.remotes
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.read, path)
	delete(r.reading, path)
}

func (a *App) remoteList(dir string) []core.SpaceRemote {
	c, err := a.gitAt(dir).Config(context.Background())
	if err != nil {
		return nil
	}
	var list []core.SpaceRemote
	for _, rm := range c.Remotes {
		sr := core.SpaceRemote{Name: rm.Name, URL: rm.FetchURL}
		if r, err := a.remoteRepo(dir, rm.Name); err == nil {
			sr.Repo = r.String()
		}
		list = append(list, sr)
	}
	return list
}

func (a *App) addRemoteByHand(ev core.AddRemoteRequested) {
	sp, ok := a.State.Space(ev.SpaceID)
	if !ok {
		return
	}
	actor := cmp.Or(a.actor, analytics.Bento)
	failed := func(err error, facts string) {
		body := errSentence(err)
		if facts != "" {
			body += " " + fullStop(facts)
		}
		a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: "Remote " + ev.Name + " not added", Body: body, SpaceID: sp.ID}})
		a.Analytics.Error(analytics.WithActor(context.Background(), actor), analytics.WrapFailure(err, func(u *reportpb.Usage) { u.Spaces.GitRemote.AddFailed++ }))
	}
	l, err := a.parseLink(ev.Remote)
	if err != nil {
		failed(fmt.Errorf("repository: %w", err), "")
		return
	}
	seen := remoteSeen{dir: expandPath(a.Files, sp.Path), where: sp.Name}
	a.background(func() {
		why := a.remoteTaken(seen, ev.Name, l.Repo)
		a.post(func() {
			if why != "" {
				failed(errors.New(why), "")
				return
			}
			defer a.acting(actor)()
			a.addRemoteTo(sp, ev.Name, l.Repo, "", func(err error, facts string) {
				a.forgetRemotes(sp.Path)
				if err != nil {
					failed(err, facts)
					return
				}
				now := a.now()
				a.apply(now, core.AddNotice{Notice: core.Notice{
					Title: "Added remote " + ev.Name + " to " + sp.Name, Body: ev.Name + " → " + l.Repo.String(),
					Info: true, Until: now.Add(10 * time.Second), SpaceID: sp.ID,
				}})
			})
		})
	})
}
