package ui

import (
	"image"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/keytally"
	"github.com/ThreeDotsLabs/bento/internal/ui/keyslist"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/search"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	keysTop       = searchTop
	keysCap       = 18
	keysCapSide   = 5
	keysKeyColumn = 156
	keysShareBar  = 120
	keysMostRows  = 1000
)

type keysPopup struct {
	keysAll      []keyslist.Row
	keysHits     []keyslist.Hit
	keysSettings widget.Clickable
	keysUses     map[keymap.Action]keytally.Split
	keysSince    time.Time
	keysPlace    keyPlace
}

func (u *UI) toggleKeyboardShortcuts() {
	if u.popup.Kind == uiview.PopupKeys {
		u.dismissPopup()
		return
	}
	u.openKeyboardShortcuts()
}

func (u *UI) clickKeyboardShortcuts() {
	if u.popup.Kind == uiview.PopupKeys {
		u.dismissPopup()
		return
	}
	u.OpenKeyboardShortcutsBy(analytics.Click)
}

func (u *UI) keysButton(gtx layout.Context, c *widget.Clickable) layout.Dimensions {
	open := u.popup.Kind == uiview.PopupKeys
	dims := u.ActionTip(gtx, "btn:keys", "", keymap.KeyboardShortcuts, kit.TipBelowEnd, func(gtx layout.Context) layout.Dimensions {
		return u.IconButton(gtx, c, "btn:keys", u.icons.Keyboard, open, 28)
	})
	if u.KeysHeld {
		u.HeldKey(gtx, "btn:keys", keymap.KeyboardShortcuts, dims.Size, kit.KeyOnCorner)
	}
	return dims
}

func (u *UI) OpenKeyboardShortcuts() { u.OpenKeyboardShortcutsBy(analytics.Menu) }

func (u *UI) OpenKeyboardShortcutsBy(how analytics.How) {
	if u.popup.Kind == uiview.PopupKeys || u.Modal() != "" {
		return
	}
	u.CountAction(keymap.KeyboardShortcuts, how)
	u.openKeyboardShortcuts()
}

func (u *UI) ShowKeyboardShortcuts() {
	u.CloseDialog()
	u.OpenKeyboardShortcutsBy(analytics.Click)
}

func (u *UI) openKeyboardShortcuts() {
	if u.Modal() != "" {
		return
	}
	uses, since := u.keys.Splits(u.now)
	rows := keyslist.Order(keyslist.Rows(u.Km(), u.keysHere()), uses, u.keyUses())
	here, place := u.keysHereRows()
	u.openPopup(popupState{keysPopup: keysPopup{keysAll: slices.Concat(here, rows), keysPlace: place, keysUses: uses, keysSince: since}, PopupList: uiview.PopupList{Kind: uiview.PopupKeys}})
	u.popup.Query.SingleLine, u.popup.Query.Submit = true, true
	u.popup.findKeys()
	u.popup.Rows.Most = keysMostRows
}

func (u *UI) keysHere() []keymap.Scope {
	here := u.Scopes()
	if u.focusArea == uiview.AreaPane && u.terminalFocused() {
		here = append(here, keymap.Terminal)
	}
	return here
}

func (u *UI) keyUses() map[keymap.Action]float64 { return u.keys.Counts(u.now) }

func (u *UI) keysWhy(r keyslist.Row) string { return u.ActionWhy(r.ID) }

func (u *UI) keysRunnable(r keyslist.Row) bool { return r.Here && u.keysWhy(r) == "" }

func (p *popupState) clearKeysQuery() bool {
	if p.Kind != uiview.PopupKeys || p.Query.Text() == "" {
		return false
	}
	p.Query.SetText("")
	p.findKeys()
	return true
}

func (p *popupState) findKeys() {
	p.keysHits = keyslist.Filter(p.keysAll, p.Query.Text())
	p.Selected = p.keysFirst()
	p.Rows.Restart()
}

func (u *UI) runKeysRow() bool {
	p := &u.popup
	if p.Selected < 0 || p.Selected >= len(p.keysHits) {
		return false
	}
	r := p.keysHits[p.Selected].Row
	if r.Head {
		return false
	}
	if r.HereKey != "" {
		return u.runHereRow(r)
	}
	switch {
	case slices.Contains(keysListActions, r.ID), r.ID == keymap.Prefix:
		u.dismissPopup()
		return true
	case !u.keysRunnable(r):
		return false
	}
	origin := p.Origin
	u.ClosePopup()
	if !u.OverviewOpen() {
		u.focusArea = origin
	}
	u.pendingAction, u.pendingList = r.ID, true
	return true
}

func (u *UI) keysFindAction() {
	q := u.popup.Query.Text()
	u.ClosePopup()
	u.openSearchOn(search.FilterActions)
	u.popup.Query.SetText(q)
	u.popup.Query.SetCaret(len(q), len(q))
}

func (u *UI) keysToSettings() {
	p := &u.popup
	find := ""
	if p.Selected >= 0 && p.Selected < len(p.keysHits) {
		find = p.keysHits[p.Selected].Find
	}
	u.ClosePopup()
	u.OpenKeymapOn(find)
}

func (u *UI) layoutKeysList(gtx layout.Context) {
	p := &u.popup
	if !p.Focused {
		p.Focused = true
		gtx.Execute(key.FocusCmd{Tag: &p.Query})
	}
	km := u.Km()
	filters := []event.Filter{
		key.Filter{Focus: &p.Query, Name: key.NameUpArrow},
		key.Filter{Focus: &p.Query, Name: key.NameDownArrow},
		key.Filter{Focus: &p.Query, Name: key.NamePageUp},
		key.Filter{Focus: &p.Query, Name: key.NamePageDown},
		key.Filter{Focus: &p.Query, Name: key.NameReturn},
		key.Filter{Focus: &p.Query, Name: key.NameEscape},
	}
	for _, a := range keysListActions {
		for _, f := range km.Chord(a).Filters() {
			f.Focus = &p.Query
			filters = append(filters, f)
		}
	}
	n := len(p.keysHits)
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch {
		case keysListChord(km, e):
			u.dismissPopup()
			return
		case e.Name == key.NameEscape:
			u.Escape()
			return
		case e.Name == key.NameReturn && n == 0:
			u.keysFindAction()
			return
		case e.Name == key.NameReturn:
			if u.runKeysRow() {
				return
			}
		case n == 0:
		case e.Name == key.NameDownArrow:
			p.Selected = p.keysStep(p.Selected, 1)
		case e.Name == key.NameUpArrow:
			p.Selected = p.keysStep(p.Selected, -1)
		case e.Name == key.NamePageDown:
			p.Selected = p.keysStep(min(p.Selected+p.Rows.Page(), n-1)-1, 1)
		case e.Name == key.NamePageUp:
			p.Selected = p.keysStep(max(p.Selected-p.Rows.Page(), 0)-1, 1)
		}
	}
	for {
		ev, ok := p.Query.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.ChangeEvent:
			p.findKeys()
			n = len(p.keysHits)
		case widget.SubmitEvent:
		}
	}
	if p.keysSettings.Clicked(gtx) {
		u.keysToSettings()
		return
	}
	for len(p.Clicks) < n {
		p.Clicks = append(p.Clicks, widget.Clickable{})
	}
	for i := range p.keysHits {
		if p.Clicks[i].Clicked(gtx) {
			p.Selected = i
			if u.runKeysRow() {
				return
			}
		}
	}
	u.ListPopup(gtx, kit.ListPopup{
		ID:  uiview.PopupIDs[uiview.PopupKeys],
		Tag: &p.Tag,
		Top: keysTop,
		Head: func(gtx layout.Context) layout.Dimensions {
			return u.ListField(gtx, u.icons.Search, u.Area("field:keys", kit.ListEditor(u.Editor(&p.Query, "Find a shortcut by its name or its keys"))))
		},
		Rows: func(gtx layout.Context) layout.Dimensions {
			if n == 0 {
				return u.ListEmpty(gtx, "keys:empty", "No shortcut for “"+p.Query.Text()+"”.", keymap.Spell("↩ Search all actions"))
			}
			return kit.LabelledBox("keys:rows", func(gtx layout.Context) layout.Dimensions {
				return u.ListRows(gtx, &p.Rows, n, p.Selected, p.keysFirst(), u.keysRow)
			})(gtx)
		},
		Foot: u.keysFoot,
	})
}

func (u *UI) keysRow(gtx layout.Context, i int) layout.Dimensions {
	p := &u.popup
	h := p.keysHits[i]
	if h.Head {
		return u.keysHereHead(gtx, h.Label)
	}
	if h.HereEnd {
		defer u.keysHereEnd(gtx)
	}
	id := "keys:row:" + string(h.ID)
	if h.HereKey != "" {
		id = "keys:here:" + h.HereKey
	}
	selected := i == p.Selected
	runs := u.keysRunnable(h.Row) || slices.Contains(keysListActions, h.ID)
	ink := theme.Text
	if !runs {
		ink = theme.TextDim
	}
	return u.popupRowFace(gtx, &p.Clicks[i], id, selected, runs, theme.MenuRowHeight, func(gtx layout.Context) layout.Dimensions {
		dim := kit.RowInk(gtx, theme.TextDim)
		return layout.Inset{Left: kit.ListRowSide, Right: kit.ListRowSide}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					w := gtx.Dp(keysKeyColumn)
					gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
					return u.keysCaps(gtx, h.Caps, ink)
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return kit.ListWords(gtx, uiview.MarkedLabel(u.Label(theme.FontUI, theme.TextSize, kit.RowInk(gtx, ink), h.Label), h.Marks), nil)
				}),
			}
			if h.Place != "" {
				children = append(children, kit.Hspace(theme.Pad), layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, dim, h.Place).Layout))
			}
			if uses := u.keysUsesOf(h.Row, dim); uses != nil {
				children = append(children, kit.Hspace(theme.Pad), layout.Rigid(uses))
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
		})
	})
}

func (u *UI) keysCaps(gtx layout.Context, caps []keyslist.Cap, ink color.NRGBA) layout.Dimensions {
	children := make([]layout.FlexChild, 0, 2*len(caps))
	for i, c := range caps {
		switch {
		case c.Gap:
			children = append(children, kit.Hspace(theme.Pad))
		case i > 0:
			children = append(children, kit.Hspace(theme.PadSmall))
		}
		if c.Dots {
			children = append(children, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, c.Text).Layout))
			continue
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.keyCap(gtx, c.Text, ink)
		}))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

func (u *UI) keyCap(gtx layout.Context, text string, ink color.NRGBA) layout.Dimensions {
	m := op.Record(gtx.Ops)
	lg := gtx
	lg.Constraints.Min = image.Point{}
	label := u.Label(theme.FontUIMedium, theme.TextSizeNote, ink, text)
	label.MaxLines = 1
	dims := label.Layout(lg)
	call := m.Stop()
	h := gtx.Dp(keysCap)
	pad := gtx.Dp(keysCapSide)
	size := image.Pt(max(dims.Size.X+2*pad, h), h)
	kit.KeyFace(gtx, size)
	at := op.Offset(image.Pt((size.X-dims.Size.X)/2, (size.Y-dims.Size.Y)/2)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	at.Pop()
	return layout.Dimensions{Size: size, Baseline: (size.Y-dims.Size.Y)/2 + dims.Baseline}
}

func (u *UI) keysFoot(gtx layout.Context) layout.Dimensions {
	p := &u.popup
	var keys []kit.FootKey
	if p.Selected >= 0 && p.Selected < len(p.keysHits) {
		if says := u.keysSays(p.keysHits[p.Selected].Row); says != "" {
			keys = []kit.FootKey{kit.FootSays(says)}
		}
	}
	link := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Change keys in ").Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.LinkSized(gtx, &p.keysSettings, "keys:settings", "Settings › Keymap", theme.TextSizeNote)
			}),
		)
	}
	if keys != nil {
		return u.ListFoot(gtx, "keys", keys, link)
	}
	return u.ListFoot(gtx, "keys", nil, kit.LabelledBox("foot-keys:keys", func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, kit.LabelledBox("keys:share", u.keysShare)), kit.Hspace(theme.Pad), layout.Rigid(link))
	}))
}

func (u *UI) keysSays(r keyslist.Row) string {
	switch {
	case r.HereKey != "":
		return u.keysHereSays(r)
	case u.keysWhy(r) != "":
		return u.keysWhy(r)
	case !r.Here && !slices.Contains(keysListActions, r.ID):
		return "Works " + r.Place + ", not here."
	}
	return ""
}

func (u *UI) keysUsesOf(r keyslist.Row, ink kit.Colour) layout.Widget {
	s := keyslist.Shown(r, u.popup.keysUses)
	if s == (keytally.Split{}) || r.HereKey != "" {
		return nil
	}
	id := "keys:uses:" + string(r.ID)
	if s.Hand > s.Key {
		id, ink = id+":by-hand", theme.Caution
	}
	return kit.LabelledBox(id, u.Label(theme.FontUI, theme.TextSizeNote, ink, keysUsesWords(s)).Layout)
}

func keysUsesWords(s keytally.Split) string {
	var parts []string
	if s.Key > 0 {
		parts = append(parts, strconv.Itoa(s.Key)+" by key")
	}
	if s.Hand > 0 {
		parts = append(parts, strconv.Itoa(s.Hand)+" by hand")
	}
	return strings.Join(parts, ", ")
}

func (u *UI) keysShare(gtx layout.Context) layout.Dimensions {
	p := &u.popup
	var all keytally.Split
	for _, s := range p.keysUses {
		all.Hand += s.Hand
		all.Key += s.Key
	}
	words := func(ink color.NRGBA, words string) layout.Widget {
		return u.Label(theme.FontUI, theme.TextSizeNote, ink, words).Layout
	}
	total := all.Hand + all.Key
	if total == 0 {
		return words(theme.TextDim, "bento counts what you do by key and by hand from now on.")(gtx)
	}
	when := "Last 30 days"
	if p.keysSince.After(u.now.AddDate(0, 0, -keytally.SplitDays)) {
		when = "Since " + p.keysSince.In(u.now.Location()).Format("Jan 2")
	}
	share := (all.Key*100 + total/2) / total
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(words(theme.TextDim, when+": ")),
		layout.Rigid(words(theme.Text, strconv.Itoa(share)+"% by keys")),
		kit.Hspace(theme.Pad),
		layout.Rigid(kit.LabelledBox("keys:share:bar", func(gtx layout.Context) layout.Dimensions {
			size := image.Pt(gtx.Dp(keysShareBar), gtx.Dp(6))
			kit.MeterFace(gtx, size, float32(all.Key)/float32(total), theme.Accent)
			return layout.Dimensions{Size: size}
		})),
		kit.Hspace(theme.Pad),
		layout.Rigid(words(theme.TextDim, keysUsesWords(all))),
	)
}
