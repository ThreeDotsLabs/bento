package ui

import (
	"strconv"

	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func fieldNumberLabel(n int, query string) string {
	if n < 1 || n > 9 {
		return ""
	}
	if query == "" {
		return strconv.Itoa(n)
	}
	return keymap.Chord{Mods: uiview.RecentNumberMods(), Name: key.Name(strconv.Itoa(n))}.String()
}

func (u *UI) RowNumber(id, label string) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Dp(28)
		if label == "" {
			return layout.Dimensions{Size: gtx.Constraints.Min}
		}
		return kit.LabelledBox("number:"+id, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, label).Layout)(gtx)
	})
}

func (u *UI) popupDigit(gtx layout.Context, e key.Event) bool {
	p := &u.popup
	q, ok := p.listQuery()
	if !ok || e.Modifiers != uiview.RecentNumberMods() {
		return false
	}
	i := p.digitRow(uiview.FieldDigit(e, q))
	if i < 0 {
		return false
	}
	p.Selected, p.PickNow = i, true
	u.WakeAt(gtx.Now)
	return true
}

func (p *popupState) listQuery() (string, bool) {
	switch p.Kind {
	case uiview.PopupGotoFile, uiview.PopupSymbols, uiview.PopupLinkPick:
		return p.Query.Text(), true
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
	switch p.Kind {
	case uiview.PopupGotoFile:
		for i, e := range p.gotoEntries {
			if e.head != "" {
				continue
			}
			if r := count(i); r >= 0 {
				return r
			}
		}
	case uiview.PopupSymbols, uiview.PopupNavChooser:
		if p.Nav != nil && n <= len(p.Nav.Locs) {
			return n - 1
		}
	case uiview.PopupLinkPick:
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
