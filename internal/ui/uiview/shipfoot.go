package uiview

import (
	"slices"
	"strconv"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
)

const (
	ShipReviewLabel = "Review"
	ShipReviewName  = "large"
)

func ShipChangedParts(card core.ApprovalCard) []string {
	var parts, fields []string
	at := -1
	byTitle := func(title string) (core.ApprovalItem, bool) {
		for _, it := range card.Items {
			if it.Title == title {
				return it, true
			}
		}
		return core.ApprovalItem{}, false
	}
	field := func(s string) {
		if at < 0 {
			at = len(parts)
			parts = append(parts, "")
		}
		if !slices.Contains(fields, s) {
			fields = append(fields, s)
		}
	}
	for _, ch := range card.Changed {
		verb, title, _ := strings.Cut(ch, " ")
		it, ok := byTitle(title)
		switch {
		case verb == "dropped":
			parts = append(parts, "dropped "+kit.LowerFirst(title))
		case verb == "added" && ok:
			parts = append(parts, "a new step: "+ShipStepName(it))
		case verb == "changed" && ok:
			n := 0
			now := ShipFieldsNow(it)
			for _, key := range ShipCompareKeys(it) {
				if was, had := it.Was[key]; had && was != now[key] {
					field(ShipWasWords(it, key, was, now[key]))
					n++
				}
			}
			if n == 0 {
				field("what " + ShipStepName(it) + " says")
			}
		default:
			parts = append(parts, ch)
		}
	}
	if at >= 0 {
		parts[at] = "changed " + strings.Join(fields, ", ")
	}
	return parts
}

func ShipFieldWords(k core.ApprovalKind, key string) string {
	switch k {
	case core.KindNewBranch:
		return "the new branch's name"
	case core.KindCommit:
		if key == core.WasFiles {
			return "the files to commit"
		}
		return "the commit message"
	case core.KindPush:
		return "where it pushes"
	case core.KindOpenPR:
		switch key {
		case "title":
			return "the PR's title"
		case "body":
			return "the description"
		case "base":
			return "the base branch"
		}
		return "whether it is a draft"
	case core.KindMergeOn:
		switch key {
		case "when":
			return "when it merges"
		case "method":
			return "the merge method"
		}
		return "the merge commit's text"
	case core.KindShipReply:
		return "a reply"
	}
	return key
}

func ShipFieldsNow(it core.ApprovalItem) map[string]string {
	out := map[string]string{}
	for k, v := range it.Params {
		out[k] = v
	}
	for k, v := range it.Proposed {
		out[k] = v
	}
	if it.Kind == core.KindCommit && it.Step != nil {
		out[core.WasMessage] = it.Step.Message
		if _, had := it.Was[core.WasFiles]; had {
			out[core.WasFiles] = strings.Join(it.Step.Files, "\n")
		}
		if _, had := it.Was[core.WasCode]; had {
			out[core.WasCode] = core.CodeOf(it.Step.Pins)
		}
	}
	return out
}

func ShipCompareKeys(it core.ApprovalItem) []string {
	switch it.Kind {
	case core.KindCommit:
		return []string{core.WasMessage, core.WasFiles, core.WasCode}
	case core.KindNewBranch:
		return []string{core.ParamNewBranch}
	case core.KindPush:
		return []string{"remote", "branch"}
	case core.KindOpenPR:
		return []string{"title", "body", "base", "draft"}
	case core.KindMergeOn:
		return []string{"when", "method", "title", "body"}
	case core.KindShipReply:
		var keys []string
		for _, r := range it.ShipReplies() {
			keys = append(keys, core.ShipReplyKey(r.Index, "body"))
		}
		return keys
	}
	return nil
}

func ShipRunning(it core.ApprovalItem) string {
	switch it.Kind {
	case core.KindNewBranch:
		return "Making the branch…"
	case core.KindCommit:
		return "Committing…"
	case core.KindPush:
		if it.Step != nil {
			return "Pushing to " + it.Step.Target.String() + "…"
		}
		return "Pushing…"
	case core.KindOpenPR:
		return "Opening the pull request…"
	case core.KindShipReply:
		return "Posting the replies…"
	case core.KindMergeOn:
		if core.MergeWhen(it.Param("when")) == core.MergeNow {
			return "Merging…"
		}
		return "Enabling auto-merge…"
	}
	return it.Title + "…"
}

func ShipWasWords(it core.ApprovalItem, key, was, now string) string {
	if key != core.WasCode {
		return ShipFieldWords(it.Kind, key)
	}
	paths := core.ChangedCode(was, now)
	switch {
	case len(paths) == 0:
		return "the code"
	case len(paths) <= 2:
		return "the code of " + strings.Join(paths, " and ")
	}
	return "the code of " + strconv.Itoa(len(paths)) + " files"
}
