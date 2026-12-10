package shipview

import (
	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
)

func TextDiffStat(fd gitdiff.FileDiff) string {
	added, removed := 0, 0
	for _, h := range fd.Hunks {
		for _, l := range h.Lines {
			switch l.Kind {
			case gitdiff.AddedLine:
				added++
			case gitdiff.Removed:
				removed++
			}
		}
	}
	noun := "lines"
	if added+removed == 1 {
		noun = "line"
	}
	return "+" + Thousands(added) + " −" + Thousands(removed) + " " + noun
}
