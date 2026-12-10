package ui

import (
	"image"
	"image/color"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/keytally"
	"github.com/ThreeDotsLabs/bento/internal/ui/keyslist"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/search"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	keysWidth       = 760
	keysTop         = 80
	keysPage        = 9
	keysKeyColumn   = 172
	keysNarrow      = 560
	keysSide        = 22
	keysRowSide     = 14
	keysFieldHeight = 50
	keysFootHeight  = 34
	keysShareHeight = 34
	keysShareBar    = 160
	keysCap         = 22
	keysCapSide     = 6
)

type keysPopup struct {
	keysAll      []keyslist.Row
	keysHits     []keyslist.Hit
	keysList     layout.List
	keysFollow   bool
	keysSettings widget.Clickable
	keysUses     map[keymap.Action]keytally.Split
	keysSince    time.Time
	keysShown    int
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
	rows = append(here, rows...)
	u.openPopup(popupState{keysPopup: keysPopup{keysAll: rows, keysHits: keyslist.Filter(rows, ""), keysPlace: place, keysUses: uses, keysSince: since, keysShown: keysPage}, PopupList: uiview.PopupList{Kind: uiview.PopupKeys}})
	u.popup.Query.SingleLine, u.popup.Query.Submit = true, true
	u.popup.Selected = u.popup.keysFirst()
}

func (u *UI) keysHere() []keymap.Scope {
	here := u.Scopes()
	if u.focusArea == uiview.AreaPane && u.terminalFocused() {
		here = append(here, keymap.Terminal)
	}
	return here
}

func (u *UI) keyUses() map[keymap.Action]float64 { return u.keys.Counts(u.now) }

func (u *UI) keysWhy(r keyslist.Row) string {
	if !gitChords[r.ID] {
		return u.ActionWhy(r.ID)
	}
	if sp, ok := u.ActiveNoGit(); ok {
		return core.NoGitWhy(sp.Name)
	}
	return ""
}

func (u *UI) keysRunnable(r keyslist.Row) bool { return r.Here && u.keysWhy(r) == "" }

func (p *popupState) clearKeysQuery() bool {
	if p.Kind != uiview.PopupKeys || p.Query.Text() == "" {
		return false
	}
	p.Query.SetText("")
	p.keysHits = keyslist.Filter(p.keysAll, "")
	p.Selected = p.keysFirst()
	p.keysList.Position = layout.Position{}
	return true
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
	if r.Scope == keymap.Terminal {
		u.pendingTermAction = r.ID
		return true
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
			p.Selected, p.keysFollow = p.keysStep(p.Selected, 1), true
		case e.Name == key.NameUpArrow:
			p.Selected, p.keysFollow = p.keysStep(p.Selected, -1), true
		case e.Name == key.NamePageDown:
			p.Selected, p.keysFollow = p.keysStep(min(p.Selected+p.keysShown, n-1)-1, 1), true
		case e.Name == key.NamePageUp:
			p.Selected, p.keysFollow = p.keysStep(max(p.Selected-p.keysShown, 0)-1, 1), true
		}
	}
	for {
		ev, ok := p.Query.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.ChangeEvent:
			p.keysHits = keyslist.Filter(p.keysAll, p.Query.Text())
			p.Selected, p.keysList.Position = p.keysFirst(), layout.Position{}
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
	if p.keysFollow {
		p.keysFollow = false
		pos := &p.keysList.Position
		if first := kit.ScrollToShow(pos.First, p.Selected, p.keysShown, n); first != pos.First {
			pos.First, pos.Offset = first, 0
		}
		if p.Selected == p.keysFirst() {
			*pos = layout.Position{}
		}
	}
	u.Overlay(gtx, layout.N, keysTop, keysWidth, uiview.PopupIDs[uiview.PopupKeys], func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &p.Tag)
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.keysField),
			layout.Rigid(u.keysRows),
			layout.Rigid(kit.Hline(theme.Border)),
			layout.Rigid(u.keysShare),
			layout.Rigid(u.keysFoot),
		)
	})
}

func (u *UI) keysField(gtx layout.Context) layout.Dimensions {
	p := &u.popup
	return keysBand(gtx, keysFieldHeight, u.Area("field:keys", func(gtx layout.Context) layout.Dimensions {
		ed := u.Editor(&p.Query, "Search keyboard shortcuts")
		ed.TextSize, ed.Color, ed.HintColor = theme.TextSizeTitle, theme.Text, theme.TextFaint
		return ed.Layout(gtx)
	}))
}

func keysBand(gtx layout.Context, height unit.Dp, w layout.Widget) layout.Dimensions {
	gtx.Constraints = layout.Exact(image.Pt(gtx.Constraints.Max.X, gtx.Dp(height)))
	return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Inset{Left: keysSide, Right: keysSide}.Layout(gtx, w)
	})
}

func (u *UI) keysRows(gtx layout.Context) layout.Dimensions {
	p := &u.popup
	n := len(p.keysHits)
	if n == 0 {
		return layout.Inset{Left: keysSide, Right: keysSide, Top: 18, Bottom: 22}.Layout(gtx, kit.Labelled("keys:empty", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeTitle, theme.TextDim, "No shortcut for “"+p.Query.Text()+"”.").Layout),
				kit.Vspace(theme.PadSmall),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeTitle, theme.Text, keymap.Spell("↩ Search all actions")).Layout),
			)
		}))
	}
	row := gtx.Dp(theme.RoomyRowHeight)
	room := gtx.Constraints.Max.Y - gtx.Dp(keysShareHeight+keysFootHeight+keysTop) - 1
	p.keysShown = keysRowsShown(room, row)
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	gtx.Constraints.Max.Y = min(n*row, row*(2*p.keysShown+1)/2)
	gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
	place := gtx.Constraints.Max.X >= gtx.Dp(keysNarrow)
	defer kit.LabelledBox("keys:rows", func(layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: gtx.Constraints.Min}
	})(gtx)
	return layout.Inset{Left: theme.Pad, Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		p.keysList.Axis = layout.Vertical
		return kit.LayoutList(gtx, &p.keysList, n, func(gtx layout.Context, i int) layout.Dimensions {
			return u.keysRow(gtx, i, place)
		})
	})
}

func (u *UI) keysRow(gtx layout.Context, i int, place bool) layout.Dimensions {
	p := &u.popup
	h := p.keysHits[i]
	if h.Head {
		return u.keysHereHead(gtx, h.Label)
	}
	c := &p.Clicks[i]
	id := "keys:row:" + string(h.ID)
	if h.HereKey != "" {
		id = "keys:here:" + h.HereKey
	}
	if h.HereEnd {
		defer u.keysHereEnd(gtx)
	}
	selected := i == p.Selected
	ink, capInk := theme.Text, theme.Text
	if !u.keysRunnable(h.Row) && !slices.Contains(keysListActions, h.ID) {
		ink, capInk = theme.TextFaint, theme.TextFaint
	}
	return u.RingedRow(gtx, c, selected, func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
			size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(theme.RoomyRowHeight))
			gtx.Constraints = layout.Exact(size)
			semantic.SelectedOp(selected).Add(gtx.Ops)
			switch {
			case selected:
				kit.RowFace(gtx, size, theme.Selected)
			case u.Held(c, id):
				kit.RowFace(gtx, size, theme.Pressed)
			case c.Hovered():
				kit.RowFace(gtx, size, theme.Hover)
			}
			return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Inset{Left: keysRowSide, Right: keysRowSide}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							w := gtx.Dp(keysKeyColumn)
							gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
							return u.keysCaps(gtx, h.Caps, capInk)
						}),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							w := gtx.Constraints.Max.X
							gtx.Constraints.Min.X = 0
							l := u.Label(theme.FontUI, theme.TextSizeTitle, ink, h.Label)
							l.MaxLines = 1
							markInk := theme.Accent
							if ink == theme.TextFaint {
								markInk = ink
							}
							dims := keysMarked(l, h.Marks, markInk)(gtx)
							dims.Size.X = w
							return dims
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !place || h.Place == "" {
								return layout.Dimensions{}
							}
							return layout.Inset{Left: theme.Pad}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, h.Place).Layout)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !place || h.HereKey != "" {
								return layout.Dimensions{}
							}
							return u.keysUsesOf(gtx, h.Row)
						}),
					)
				})
			})
		}))
	})
}

func keysMarked(l material.LabelStyle, marks []int, ink color.NRGBA) layout.Widget {
	if len(marks) == 0 {
		return l.Layout
	}
	in := map[int]bool{}
	for _, m := range marks {
		in[m] = true
	}
	var segs []material.LabelStyle
	start := 0
	cut := func(end int) {
		seg := l
		seg.Text = l.Text[start:end]
		if in[start] {
			seg.Font, seg.Color = theme.FontUIBold, ink
		}
		segs = append(segs, seg)
		start = end
	}
	for i := 0; i < len(l.Text); {
		_, size := utf8.DecodeRuneInString(l.Text[i:])
		if i > start && in[i] != in[start] {
			cut(i)
		}
		i += size
	}
	cut(len(l.Text))
	return func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, len(segs))
		for _, seg := range segs {
			children = append(children, layout.Rigid(seg.Layout))
		}
		gtx.Constraints.Min = image.Point{}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, children...)
	}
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

func keysFootRun() []kit.FootKey {
	return []kit.FootKey{
		kit.FootKeyOf("move", "Move", key.NameUpArrow, key.NameDownArrow),
		kit.FootKeyOf("return", "Run", key.NameReturn),
		kit.FootEsc("Close"),
	}
}

func (u *UI) keysFoot(gtx layout.Context) layout.Dimensions {
	p := &u.popup
	keys := keysFootRun()
	switch {
	case len(p.keysHits) == 0:
		keys = []kit.FootKey{kit.FootKeyOf("return", "Search All Actions", key.NameReturn), kit.FootEsc("Close")}
	case p.Selected >= 0 && p.Selected < len(p.keysHits) && p.keysHits[p.Selected].HereKey != "":
		keys = u.keysHereFoot(p.keysHits[p.Selected].Row)
	case p.Selected >= 0 && p.Selected < len(p.keysHits):
		r := p.keysHits[p.Selected].Row
		if why := u.keysWhy(r); why != "" {
			keys = []kit.FootKey{kit.FootSays(why), kit.FootEsc("Close")}
		} else if !r.Here && !slices.Contains(keysListActions, r.ID) {
			keys = []kit.FootKey{kit.FootSays("Works " + r.Place + ", not here"), kit.FootEsc("Close")}
		}
	}
	return keysBand(gtx, keysFootHeight, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				w := gtx.Constraints.Max.X
				gtx.Constraints.Min.X = 0
				dims := u.FootKeysOf(gtx, "keys", keys)
				dims.Size.X = w
				return dims
			}),
			kit.Hspace(theme.Pad),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Change keys in ").Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.LinkSized(gtx, &p.keysSettings, "keys:settings", "Settings › Keymap", theme.TextSizeNote)
			}),
		)
	})
}

func keysRowsShown(room, row int) int {
	return max(keysPage, (room-row/2)/row)
}

func (u *UI) keysUsesOf(gtx layout.Context, r keyslist.Row) layout.Dimensions {
	s := keyslist.Shown(r, u.popup.keysUses)
	if s == (keytally.Split{}) {
		return layout.Dimensions{}
	}
	id, ink := "keys:uses:"+string(r.ID), theme.TextDim
	if s.Hand > s.Key {
		id, ink = id+":by-hand", theme.Caution
	}
	return layout.Inset{Left: theme.Pad}.Layout(gtx, kit.LabelledBox(id, u.Label(theme.FontUI, theme.TextSizeNote, ink, keysUsesWords(s)).Layout))
}

func keysUsesWords(s keytally.Split) string {
	var parts []string
	if s.Key > 0 {
		parts = append(parts, strconv.Itoa(s.Key)+" by key")
	}
	if s.Hand > 0 {
		parts = append(parts, strconv.Itoa(s.Hand)+" by hand")
	}
	return strings.Join(parts, " · ")
}

func (u *UI) keysShare(gtx layout.Context) layout.Dimensions {
	p := &u.popup
	var all keytally.Split
	for _, s := range p.keysUses {
		all.Hand += s.Hand
		all.Key += s.Key
	}
	total := all.Hand + all.Key
	return keysBand(gtx, keysShareHeight, kit.LabelledBox("keys:share", func(gtx layout.Context) layout.Dimensions {
		dim := func(words string) layout.Widget {
			return u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, words).Layout
		}
		if total == 0 {
			return dim("Counting by key and by hand from now")(gtx)
		}
		when := "Last 30 days"
		if p.keysSince.After(u.now.AddDate(0, 0, -keytally.SplitDays)) {
			when = "Since " + p.keysSince.In(u.now.Location()).Format("Jan 2")
		}
		share := (all.Key*100 + total/2) / total
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(dim(when+": ")),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, strconv.Itoa(share)+"% by keys").Layout),
			kit.Hspace(theme.Pad),
			layout.Rigid(kit.LabelledBox("keys:share:bar", func(gtx layout.Context) layout.Dimensions {
				size := image.Pt(gtx.Dp(keysShareBar), gtx.Dp(6))
				kit.MeterFace(gtx, size, float32(all.Key)/float32(total), theme.Accent)
				return layout.Dimensions{Size: size}
			})),
			kit.Hspace(theme.Pad),
			layout.Rigid(dim(keysUsesWords(all))),
		)
	}))
}
