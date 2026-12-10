package app

import (
	"context"
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type moveLinkWait struct {
	envs  []core.ID
	title string
	again core.Command
}

func (a *App) moveLinks(at ...core.ID) map[core.ID]core.RemEnv {
	out := map[core.ID]core.RemEnv{}
	for _, id := range at {
		if id == "" {
			continue
		}
		h, _ := a.State.RemEnv(id)
		h.ID = id
		out[id] = h
	}
	return out
}

func (a *App) moveLinkDown(envs map[core.ID]core.RemEnv) (core.ID, bool) {
	ids := make([]core.ID, 0, len(envs))
	for id := range envs {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		a.lookMu.Lock()
		down, set := a.linkDownSet[id]
		a.lookMu.Unlock()
		if set {
			if down {
				return id, true
			}
			continue
		}
		if envs[id].Name != "" && a.remEnvLinkLost(context.Background(), envs[id]) {
			return id, true
		}
	}
	return "", false
}

func (a *App) waitMoveLink(key core.ID, envs map[core.ID]core.RemEnv, down core.ID, title, body string, again core.Command) {
	if a.moveLinkWaits == nil {
		a.moveLinkWaits = map[core.ID]moveLinkWait{}
	}
	title = a.State.PlaceName(down) + " stopped answering: " + title + " goes on when it answers"
	ids := make([]core.ID, 0, len(envs))
	for id := range envs {
		ids = append(ids, id)
	}
	a.moveLinkWaits[key] = moveLinkWait{envs: ids, title: title, again: again}
	a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: title,
		Body:    "Try Again tries now. " + body,
		Actions: []core.NoticeAction{{Label: "Try Again", Cmd: again}}}})
}

func (a *App) endMoveLinkWait(key core.ID) {
	w, ok := a.moveLinkWaits[key]
	if !ok {
		return
	}
	delete(a.moveLinkWaits, key)
	for _, n := range a.State.Notices {
		if n.Title == w.title {
			a.apply(a.now(), core.DismissNotice{ID: n.ID})
		}
	}
}

func (a *App) movesOnLinkBack(id core.ID) {
	var keys []core.ID
	for key, w := range a.moveLinkWaits {
		if slices.Contains(w.envs, id) {
			keys = append(keys, key)
		}
	}
	slices.Sort(keys)
	for _, key := range keys {
		again := a.moveLinkWaits[key].again
		a.endMoveLinkWait(key)
		_ = a.Dispatch(a.now(), again)
	}
}
