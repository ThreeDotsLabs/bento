package ui

import (
	"strconv"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func fieldDigit(e key.Event, query string) int {
	if e.State != key.Press || len(e.Name) != 1 || e.Name < "1" || e.Name > "9" {
		return 0
	}
	switch e.Modifiers {
	case recentNumberMods:
	case 0:
		if query != "" {
			return 0
		}
	default:
		return 0
	}
	return int(e.Name[0] - '0')
}

func fieldNumberLabel(n int, query string) string {
	if n < 1 || n > 9 {
		return ""
	}
	if query == "" {
		return strconv.Itoa(n)
	}
	return keymap.Chord{Mods: recentNumberMods, Name: key.Name(strconv.Itoa(n))}.String()
}

func digitFilters(focus event.Tag, filters ...event.Filter) []event.Filter {
	for _, m := range []key.Modifiers{0, recentNumberMods} {
		for _, name := range "123456789" {
			filters = append(filters, key.Filter{Focus: focus, Name: key.Name(string(name)), Required: m})
		}
	}
	return filters
}

func (u *UI) rowNumber(id, label string) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Dp(28)
		if label == "" {
			return layout.Dimensions{Size: gtx.Constraints.Min}
		}
		return labelledBox("number:"+id, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, label).Layout)(gtx)
	})
}

func (u *UI) popupDigit(gtx layout.Context, e key.Event) bool {
	p := &u.popup
	q, ok := p.listQuery()
	if !ok || e.Modifiers != recentNumberMods {
		return false
	}
	i := p.digitRow(fieldDigit(e, q))
	if i < 0 {
		return false
	}
	p.selected, p.pickNow = i, true
	u.wakeAt(gtx.Now)
	return true
}

func (p *popupState) listQuery() (string, bool) {
	switch p.kind {
	case popupGotoFile, popupSymbols, popupLinkPick:
		return p.query.Text(), true
	}
	return "", false
}

func (p *popupState) digitRow(n int) int {
	if n < 1 {
		return -1
	}
	k := 0
	count := func(i int) int {
		k++
		if k == n {
			return i
		}
		return -1
	}
	switch p.kind {
	case popupGotoFile:
		for i, e := range p.gotoEntries {
			if e.head != "" {
				continue
			}
			if r := count(i); r >= 0 {
				return r
			}
		}
	case popupSymbols, popupNavChooser:
		if p.nav != nil && n <= len(p.nav.locs) {
			return n - 1
		}
	case popupLinkPick:
		if p.pick != nil && n <= len(p.pick.shown) {
			return n - 1
		}
	}
	return -1
}

func (p *popupState) rowKey(i int) string {
	n := 0
	for k := 1; k <= 9; k++ {
		if p.digitRow(k) == i {
			n = k
			break
		}
	}
	if n == 0 {
		return ""
	}
	if q, ok := p.listQuery(); ok {
		return fieldNumberLabel(n, q)
	}
	return strconv.Itoa(n)
}
