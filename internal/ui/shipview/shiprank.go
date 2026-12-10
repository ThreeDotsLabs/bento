package shipview

import (
	"path"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/review"
)

func RankedTip(p string, sc review.Score) (title string, lines []string, ok bool) {
	if sc.RankedBy == "" || sc.Fold != "" {
		return "", nil, false
	}
	name := path.Base(p)
	switch {
	case sc.Mark.Level.Known():
		title = name + " · " + sc.RankedBy + ", " + string(sc.Mark.Level)
		if sc.Mark.Why != "" {
			lines = append(lines, sc.Mark.Why)
		}
	case sc.Always != "":
		title = name + " · " + sc.Tier.String()
		lines = append(lines, "Always reviewed: "+sc.Always)
	case sc.Tier == review.TierFirst && sc.Why != "":
		title = name + " · " + sc.Tier.String()
		lines = append(lines, sc.Why)
	default:
		title = name + " · " + sc.Tier.String()
		lines = append(lines, review.NormalWords(sc.RankedBy))
	}
	if sc.NotWrittenBy != "" {
		lines = append(lines, "not written by "+sc.NotWrittenBy)
	}
	return title, lines, true
}

func BarCells(sc review.Score) (lit int, show bool) {
	if sc.Mark.Level.Known() {
		return sc.Mark.Level.Cells(), true
	}
	if sc.RankedBy != "" {
		return 0, false
	}
	return max(0, min(5, (sc.Points+1)/2)), true
}

func ShipOrderWords(card core.ApprovalCard, by string) string {
	if len(card.ShipImportant()) > 0 {
		return ""
	}
	if core.IsShipCaller(card.Caller) {
		return "bento's order · your own Ship"
	}
	for _, it := range card.Items {
		if it.Kind == core.KindCommit && it.Step != nil && len(it.Step.Files) > 0 {
			return "bento's order · " + by + " marked no files"
		}
	}
	for _, it := range card.Items {
		if it.Kind == core.KindPush && it.Step != nil && len(it.Step.Commits) > 0 {
			return "bento's order · shipped with git"
		}
	}
	return "bento's order · " + by + " marked no files"
}
