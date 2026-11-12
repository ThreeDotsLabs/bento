package ui

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type stopView struct {
	row         core.ApprovalItem
	n           int
	words       string
	why         string
	retry, skip bool
	skipLabel   string
}

func (u *UI) stopOf(card core.ApprovalCard, num func(core.ApprovalItem) int) (stopView, bool) {
	f, ok := card.Failed()
	if !ok || card.State != core.CardDone {
		return stopView{}, false
	}
	v := stopView{row: f.Item, n: num(f.Item)}
	v.words = card.StopWords(v.n)
	mark := core.StepMark(v.n)
	var why []string
	fixing := false
	if ag, ok := u.state.AgentForPane(card.Caller); ok && card.Delivered && ag.Status == core.Working {
		fixing = true
		v.words = "Stopped at " + mark + " " + core.StepWord(f.Item) + " · " + u.cardCallee(card) + " is fixing it"
		if a := strings.TrimSpace(ag.Activity); a != "" {
			v.words = "Stopped at " + mark + " " + core.StepWord(f.Item) + " · " + u.cardCallee(card) + " is fixing " + mark + ": " + a
		}
	}
	v.retry = !f.Item.NoRetry
	if fixing {
		_, no := card.CanSkip(f.Item.ID)
		v.skip = no == ""
		if v.skip {
			v.skipLabel = "Skip " + mark + " and Go On"
		}
		return v, true
	}
	if !v.retry {
		why = append(why, "Retry is hidden: "+strings.TrimSuffix(cmpOr(f.Item.RetryWhy, "it would fail the same way"), ".")+".")
	}
	if ok, no := card.CanSkip(f.Item.ID); ok {
		v.skip, v.skipLabel = true, "Skip "+mark+" and Go On"
	} else if no != "" {
		why = append(why, "Skip and Go On is not offered: "+strings.TrimSuffix(no, ".")+".")
	}
	v.why = strings.Join(why, " ")
	return v, true
}

func cardStepNumber(card core.ApprovalCard) func(core.ApprovalItem) int {
	return func(it core.ApprovalItem) int {
		n := 0
		for _, o := range card.Items {
			if o.Result == core.ResultRejected {
				continue
			}
			n++
			if o.ID == it.ID {
				return n
			}
		}
		return n
	}
}
