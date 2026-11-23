package core

import (
	"maps"
	"slices"
)

type ShipDiskSeen struct {
	CardID   ID
	Proposal int
	Disk     map[string]string
}

type ShipChangedOnDisk struct {
	CardID   ID
	Proposal int
	Paths    []string
}

func (ShipDiskSeen) isCommand()      {}
func (ShipChangedOnDisk) isCommand() {}

func (a *applier) applyShipChanged(cmd Command) error {
	switch c := cmd.(type) {
	case ShipDiskSeen:
		card := a.shipChangedCard(c.CardID, c.Proposal)
		if card == nil {
			return nil
		}
		card.SeenOnDisk = maps.Clone(c.Disk)
		if card.SeenOnDisk == nil {
			card.SeenOnDisk = map[string]string{}
		}
		card.ChangedAfter = nil
		a.emit(ApprovalsChanged{card.ID})
		return nil
	case ShipChangedOnDisk:
		card := a.shipChangedCard(c.CardID, c.Proposal)
		if card == nil || card.SeenOnDisk == nil {
			return nil
		}
		paths := slices.Sorted(slices.Values(c.Paths))
		paths = slices.Compact(paths)
		if len(paths) == 0 {
			paths = nil
		}
		if slices.Equal(card.ChangedAfter, paths) {
			return nil
		}
		card.ChangedAfter = paths
		a.emit(ApprovalsChanged{card.ID})
		return nil
	}
	return ErrUnknownCommand
}

func (a *applier) shipChangedCard(id ID, proposal int) *ApprovalCard {
	card := a.s.card(id)
	if card == nil || !card.Open() || !card.IsShip() || IsShipCaller(card.Caller) || card.Proposal != proposal {
		return nil
	}
	return card
}

func tookNewer(card *ApprovalCard, files []PinnedFile) {
	for _, f := range files {
		if card.SeenOnDisk != nil {
			blob := f.Blob
			if f.Gone {
				blob = "gone"
			}
			card.SeenOnDisk[f.Path] = blob
		}
		card.ChangedAfter = slices.DeleteFunc(card.ChangedAfter, func(p string) bool { return p == f.Path })
	}
	if len(card.ChangedAfter) == 0 {
		card.ChangedAfter = nil
	}
}
