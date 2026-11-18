package shipview

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/spacesettings"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
)

const (
	cardDotForTeam = "for-team"
	cardDotForYou  = "for-you"
)

func (u *ShipView) sideRow(it core.ApprovalItem, side core.ChangeSide) bool {
	ch, ok := core.SettingChangeOf(it)
	if !ok || it.Off || ch.ThisMac() {
		return false
	}
	r, ok := spacesettings.Find(ch.Key)
	if !ok {
		return false
	}
	switch side {
	case core.SideTeam:
		sp, ok := u.State().Space(ch.SpaceID)
		return ch.Side == core.SideYou && !ch.Secret && ok && !sp.NoGit && r.Files&spacesettings.InTeam != 0
	case core.SideYou:
		return ch.Side == core.SideTeam && r.Files&spacesettings.InYou != 0
	}
	return false
}

func (u *ShipView) sideRows(card core.ApprovalCard, side core.ChangeSide) []core.ID {
	var out []core.ID
	for _, it := range card.Items {
		if u.sideRow(it, side) {
			out = append(out, it.ID)
		}
	}
	return out
}

func (u *ShipView) sideItems(card core.ApprovalCard, cid string, dots []asksheet.Item) []asksheet.Item {
	if !card.Open() || card.IsShip() {
		return dots
	}
	team, you, space := false, false, ""
	for _, it := range card.Items {
		t, y := u.sideRow(it, core.SideTeam), u.sideRow(it, core.SideYou)
		if !t && !y {
			continue
		}
		team, you = team || t, you || y
		name := it.Param(core.ChangeParamSpaceName)
		switch {
		case space == "":
			space = name + "'s"
		case space != name+"'s":
			space = "each space's"
		}
	}
	if team {
		dots = append(dots, asksheet.Item{ID: cid + ":" + cardDotForTeam, Label: "For the Team Instead",
			Line: "Into " + space + " .bento/space.yml, committed: teammates get it once you push"})
	}
	if you {
		dots = append(dots, asksheet.Item{ID: cid + ":" + cardDotForYou, Label: "For Only You Instead",
			Line: "Into " + space + " space.local.yml: only you, nothing committed"})
	}
	return dots
}
