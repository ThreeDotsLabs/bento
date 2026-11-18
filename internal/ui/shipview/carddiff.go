package shipview

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/gitdiff"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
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
	return "+" + uiview.Itoa(added) + " −" + uiview.Itoa(removed) + " " + strings.TrimPrefix(kit.Plural(added+removed, "line", "lines"), uiview.Itoa(added+removed)+" ")
}
