package ui

import (
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

var budgetSections = []rowSection{
	{name: "change", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine {
		if asks := x.It.Param("asks"); asks != "" {
			return []uiview.MergeLine{uiview.FactLine("asks", "Asks for", asks)}
		}
		return nil
	}},
	{name: "why", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine {
		why := x.It.Param(core.BudgetParamWhy)
		if why == "" {
			return nil
		}
		name := "Why"
		if x.It.SelfRequest() {
			name, why = "Its reason", "“"+why+"”"
		}
		return []uiview.MergeLine{uiview.FactLine("why", name, why)}
	}},
	{name: "lets", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine {
		if lets := x.It.Param(core.BudgetParamLets); lets != "" {
			return []uiview.MergeLine{uiview.WarnLine("lets", "This lets", lets)}
		}
		return nil
	}},
	{name: "discard", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine {
		if d := x.It.Param("discard"); d != "" {
			return []uiview.MergeLine{uiview.FactLine("discard", "Discard", "tells it no: "+d)}
		}
		return nil
	}},
}
