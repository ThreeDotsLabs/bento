package codeview

import (
	"gioui.org/io/event"
	"gioui.org/io/key"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func DigitFilters(focus event.Tag, filters ...event.Filter) []event.Filter {
	for _, m := range []key.Modifiers{0, uiview.RecentNumberMods()} {
		for _, name := range "123456789" {
			filters = append(filters, key.Filter{Focus: focus, Name: key.Name(string(name)), Required: m})
		}
	}
	return filters
}
