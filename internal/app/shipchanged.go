package app

import (
	"context"
	"maps"
	"slices"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

func (a *App) seeShipDisk(card core.ApprovalCard) {
	if !card.IsShip() || core.IsShipCaller(card.Caller) {
		return
	}
	_, wt, ok := a.worktreeOf(card.ShipFor())
	if !ok {
		return
	}
	dir, id, proposal := expandHome(a.Files, wt.Path), card.ID, card.Proposal
	a.background(func() {
		ctx, g := context.Background(), a.gitAt(dir)
		ch, err := gitdiff.Status(ctx, g)
		if err != nil {
			return
		}
		disk, err := gitdiff.DiskBlobs(a.Files, ctx, g, dir, changedPaths(ch))
		if err != nil {
			return
		}
		a.post(func() { a.apply(a.now(), core.ShipDiskSeen{CardID: id, Proposal: proposal, Disk: disk}) })
	})
}

func (a *App) checkShipDisk(wtID core.ID, ch gitdiff.Changes) {
	_, wt, ok := a.worktreeOf(wtID)
	if !ok {
		return
	}
	type seen struct {
		id       core.ID
		proposal int
		disk     map[string]string
	}
	var cards []seen
	paths := changedPaths(ch)
	for _, card := range a.State.OpenShipCards(wtID) {
		if card.SeenOnDisk == nil || core.IsShipCaller(card.Caller) {
			continue
		}
		cards = append(cards, seen{card.ID, card.Proposal, maps.Clone(card.SeenOnDisk)})
		for p := range card.SeenOnDisk {
			if !slices.Contains(paths, p) {
				paths = append(paths, p)
			}
		}
	}
	if len(cards) == 0 {
		return
	}
	dir, yours := expandHome(a.Files, wt.Path), slices.Clone(wt.UserEdited)
	a.background(func() {
		disk, err := gitdiff.DiskBlobs(a.Files, context.Background(), a.gitAt(dir), dir, paths)
		if err != nil {
			return
		}
		a.post(func() {
			for _, c := range cards {
				a.apply(a.now(), core.ShipChangedOnDisk{CardID: c.id, Proposal: c.proposal, Paths: changedSince(c.disk, disk, paths, yours)})
			}
		})
	})
}

func changedSince(was, now map[string]string, paths, yours []string) []string {
	var out []string
	for _, p := range paths {
		if was[p] == now[p] || slices.Contains(yours, p) {
			continue
		}
		out = append(out, p)
	}
	slices.Sort(out)
	return out
}

func changedPaths(ch gitdiff.Changes) []string {
	out := make([]string, 0, len(ch.Files))
	for _, f := range ch.Files {
		out = append(out, f.Path)
	}
	return out
}
