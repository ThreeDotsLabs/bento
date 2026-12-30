package uiview

import (
	"gioui.org/layout"
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/spacefile"
)

type SpaceItem struct {
	Keys  []string
	Top   unit.Dp
	W     layout.Widget
	Well  int
	Close uint8
}

type SetRow struct {
	Key           string
	Keys          []string
	Id            string
	Label         string
	Control       layout.Widget
	Help          string
	LineW         layout.Widget
	Caution       bool
	More          layout.Widget
	Grey          string
	GreyW         layout.Widget
	NoTag         bool
	Tag           layout.Widget
	ProposalAbove bool
	KeepLine      bool
	Indent        bool
}

const LabelWidth = unit.Dp(176)

func ItemOf(items []SpaceItem, key string) int {
	if key == "" {
		return -1
	}
	for i, it := range items {
		for _, k := range it.Keys {
			if k == key || k != "" && spacefile.MatchPath(k, key) || spacefile.MatchPath(key, k) && k != "" {
				return i
			}
		}
	}
	return -1
}
