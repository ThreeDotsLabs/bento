package ui

import (
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) StopOf(card core.ApprovalCard, num func(core.ApprovalItem) int) (uiview.StopView, bool) {
	f, ok := card.Failed()
	if !ok || card.State != core.CardDone {
		return uiview.StopView{}, false
	}
	v := uiview.StopView{Row: f.Item, N: num(f.Item)}
	v.Words = card.StopWords(v.N)
	mark := core.StepMark(v.N)
	var why []string
	fixing := false
	if ag, ok := u.state.AgentForPane(card.Caller); ok && card.Delivered && ag.Status == core.Working {
		fixing = true
		v.Words = "Stopped at " + mark + " " + core.StepWord(f.Item) + " · " + u.CardCallee(card) + " is fixing it"
		if a := strings.TrimSpace(ag.Activity); a != "" {
			v.Words = "Stopped at " + mark + " " + core.StepWord(f.Item) + " · " + u.CardCallee(card) + " is fixing " + mark + ": " + a
		}
	}
	v.Retry = !f.Item.NoRetry
	if fixing {
		_, no := card.CanSkip(f.Item.ID)
		v.Skip = no == ""
		if v.Skip {
			v.SkipLabel = "Skip " + mark + " and Go On"
		}
		return v, true
	}
	if !v.Retry {
		why = append(why, "Retry is hidden: "+strings.TrimSuffix(kit.CmpOr(f.Item.RetryWhy, "it would fail the same way"), ".")+".")
	}
	if ok, no := card.CanSkip(f.Item.ID); ok {
		v.Skip, v.SkipLabel = true, "Skip "+mark+" and Go On"
	} else if no != "" {
		why = append(why, "Skip and Go On is not offered: "+strings.TrimSuffix(no, ".")+".")
	}
	v.Why = strings.Join(why, " ")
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
