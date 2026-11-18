package uiview

import (
	"fmt"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/review"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

type HideKind int

const (
	HideNone HideKind = iota
	HideReviewed
	HideGenerated
	HideIdentical
	HideKinds
)

var HideChipKinds = [...]struct {
	Kind     HideKind
	ID, Name string
}{
	{HideReviewed, "reviewed", "Reviewed"},
	{HideGenerated, "generated", "Generated"},
	{HideIdentical, "identical", "Identical"},
}

func Hides(h core.TreeHide, k HideKind) bool {
	switch k {
	case HideReviewed:
		return h.Reviewed
	case HideGenerated:
		return h.Generated
	case HideIdentical:
		return h.Identical
	}
	return false
}

func KindOf(mark core.MarkState, auto bool, sc review.Score) HideKind {
	switch {
	case sc.Kind == review.KindGenerated:
		return HideGenerated
	case sc.CopyOf != "":
		return HideIdentical
	case mark == core.Reviewed && !auto:
		return HideReviewed
	}
	return HideNone
}

func HiddenAs(h core.TreeHide, mark core.MarkState, auto bool, sc review.Score, openThreads int) HideKind {
	k := KindOf(mark, auto, sc)
	if !Hides(h, k) || (k != HideReviewed && openThreads > 0) {
		return HideNone
	}
	return k
}

type HiddenFiles [HideKinds]int

func (h *HiddenFiles) Add(k HideKind) {
	if k != HideNone {
		h[k]++
	}
}

func (h HiddenFiles) Total() int {
	n := 0
	for _, c := range h {
		n += c
	}
	return n
}

type HiddenUnder map[string]int

func (m HiddenUnder) Add(p string) {
	for i := 0; i < len(p); i++ {
		if p[i] == '/' {
			m[p[:i+1]]++
		}
	}
}

func (m HiddenUnder) Of(dir string) int {
	if dir == "" {
		return 0
	}
	if !strings.HasSuffix(dir, "/") {
		dir += "/"
	}
	return m[dir]
}

func HiddenReason(k HideKind, paths []string, scores map[string]review.Score) (label string, rule review.Rule, made string) {
	switch k {
	case HideGenerated:
		return review.RuleGenerated.Label(), review.RuleGenerated, MadeOf(review.RuleGenerated, paths, scores)
	case HideIdentical:
		return "Identical", review.RuleIdentical, "repeat another file"
	}
	return "Reviewed", "", "marked by you"
}

func HiddenLabel(shown, total int, filtering bool, one, many string) string {
	if filtering {
		noun := many
		if total == 1 {
			noun = one
		}
		return fmt.Sprintf("%d of %d %s", shown, total, noun)
	}
	return kit.Plural(total, one, many)
}
