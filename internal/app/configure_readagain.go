package app

import (
	"slices"
	"time"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

func (a *App) readProposalAgain(now time.Time, card core.ApprovalCard) {
	sc := a.scopeOf(card.Caller)
	for _, it := range card.Items {
		if it.Kind != core.KindChangeSetting {
			continue
		}
		m := make(map[string]any, len(it.Params))
		for k, v := range it.Params {
			m[k] = v
		}
		facts := slices.DeleteFunc(slices.Clone(it.Facts), func(f core.RowFact) bool { return f.Kind == core.FactChangedSince })
		if it.Param(core.ChangeParamSecret) == "true" {
			a.apply(now, core.SetRowFacts{CardID: card.ID, ItemID: it.ID, Facts: facts})
			continue
		}
		again, err := a.stageRow(sc, it.Kind, m)
		if err != nil {
			a.apply(now, core.SetRowFacts{CardID: card.ID, ItemID: it.ID, Facts: facts})
			a.apply(now, core.DescribeApprovalItem{CardID: card.ID, ItemID: it.ID, Title: it.Title, Detail: it.Detail, Problem: errLine(err)})
			continue
		}
		a.apply(now, core.SetRowFacts{CardID: card.ID, ItemID: it.ID, Facts: facts, Params: again.Params})
		a.apply(now, core.DescribeApprovalItem{CardID: card.ID, ItemID: it.ID, Title: again.Title, Detail: again.Detail, Problem: again.Problem})
	}
	a.apply(now, core.MarkCardStale{CardID: card.ID})
}
