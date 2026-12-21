package ui

import (
	"image"
	"image/color"
	"strings"
	"unicode/utf8"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/semantic"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type lineEntry struct {
	id               string
	keys             []key.Name
	action           keymap.Action
	typed            bool
	says             func(u *UI) (strong, words string)
	word, name       string
	vimWord, vimName string
	wordOf           func(u *UI) string
	keyText          string
	sep              string
	hereOnly         bool
	lit              func(u *UI) bool
	hideUnlit        bool
	press            func(u *UI, gtx layout.Context, k key.Name)
	pair             []lineEntry
}

func (e *lineEntry) isLit(u *UI) bool { return e.lit == nil || e.lit(u) }

func (e *lineEntry) wordsNow(u *UI) string {
	if e.wordOf != nil {
		return e.wordOf(u)
	}
	return e.word
}

func (e *lineEntry) keyWords(km keymap.Keymap) string {
	switch {
	case e.keyText != "":
		return e.keyText
	case e.typed:
		return "Type"
	case e.action != "":
		return actionKeyWords(km, e.action)
	}
	var b strings.Builder
	for _, k := range e.keys {
		b.WriteString(lineKeyWord(k))
	}
	return b.String()
}

func actionKeyWords(km keymap.Keymap, a keymap.Action) string {
	c := km.Chord(a)
	switch {
	case c.Prefix && keymap.TextOwns(km.PrefixChord()):
		return ""
	case !c.Prefix && c.Mods == 0 && !c.IsZero():
		return keymap.KeyWord(c.Name)
	}
	return km.Hint(a)
}

type keysLine struct {
	byKey, before bool
	press         bool
	btns          map[string]*widget.Clickable
	more          widget.Clickable
	items         []lineItem
	drawn, cut    bool
	place         keyPlace
	stopWindow    uiview.ToolWindowID
	pending       *lineEntry
}

type lineItem struct {
	call op.CallOp
	w    int
	keep bool
}

func (l *keysLine) keyCame(n key.Name) {
	switch n {
	case key.NameShift, key.NameCtrl, key.NameAlt, key.NameSuper, key.NameCommand:
		return
	}
	l.byKey = true
}

func (l *keysLine) pressCame() { l.before, l.byKey = l.byKey, false }

func (u *UI) lineKey(gtx layout.Context, k key.Name) {
	e := key.Event{Name: k, State: key.Press}
	if k == key.NameEscape {
		u.Escape()
		return
	}
	if vimKey(k) || k == "/" {
		u.vimListKey(gtx, e)
		return
	}
	if a, ok := u.Km().Match(e, u.Scopes()...); ok {
		u.RunAction(gtx, a, analytics.Click)
		return
	}
	u.navigate(e)
}

func (u *UI) pressLineEntry(gtx layout.Context, e *lineEntry, k key.Name) {
	if u.prefix.armed && e.press == nil {
		u.prefix.armed = false
	}
	switch {
	case !e.isLit(u):
	case e.press != nil:
		if e.action != "" {
			u.CountAction(e.action, analytics.Click)
		}
		e.press(u, gtx, k)
	case e.action != "":
		u.RunAction(gtx, e.action, analytics.Click)
	case e.typed:
		u.openTreeFilter(gtx)
	case u.line.place == placeListStop && k != key.NameTab:
		u.FocusToolWindow(gtx, u.line.stopWindow)
		u.lineKey(gtx, k)
	default:
		u.lineKey(gtx, k)
	}
}

func (u *UI) keysLineShown(gtx layout.Context) *placeSpec {
	if !u.line.byKey && u.line.place != placeBalloon {
		return nil
	}
	p, ok := keyPlaces[u.line.place]
	if !ok || p.none != "" {
		return nil
	}
	return &p
}

func (l *keysLine) btn(id string) *widget.Clickable {
	c, ok := l.btns[id]
	if !ok {
		if l.btns == nil {
			l.btns = map[string]*widget.Clickable{}
		}
		c = &widget.Clickable{}
		l.btns[id] = c
	}
	return c
}

const (
	lineGap = 14
	lineSep = 5
)

func (u *UI) layoutKeysLine(gtx layout.Context) layout.Dimensions {
	l := &u.line
	size := image.Pt(gtx.Constraints.Max.X, 0)
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &l.press, Kinds: pointer.Press})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok && e.Kind == pointer.Press {
			l.byKey = l.before
		}
	}
	l.drawn, l.cut = false, false
	l.place = u.keyPlaceNow(gtx)
	if e := l.pending; e != nil {
		l.pending = nil
		u.pressLineEntry(gtx, e, hereKey(e))
	}
	var head lineHead
	var entries []lineEntry
	if u.resize.on && !l.byKey {
		u.endResize()
	}
	switch {
	case u.resize.on:
		head, entries = u.resizeLine()
	case u.prefixSays(gtx):
		head, entries = u.prefixLine()
	default:
		p := u.keysLineShown(gtx)
		if p == nil {
			return layout.Dimensions{Size: size}
		}
		head, entries = lineHead{words: p.title(u)}, p.entriesNow(u)
		if len(entries) == 0 {
			return layout.Dimensions{Size: size}
		}
	}
	l.drawn = true
	km := u.Km()
	room := size.X - 2*gtx.Dp(lineGap)
	if room <= 0 {
		return layout.Dimensions{Size: size}
	}
	free := gtx
	free.Constraints = layout.Constraints{Max: image.Pt(1<<20, gtx.Constraints.Max.Y)}
	record := func(w layout.Widget) (op.CallOp, layout.Dimensions) {
		m := op.Record(gtx.Ops)
		dims := w(free)
		return m.Stop(), dims
	}
	headCall, headDims := record(func(gtx layout.Context) layout.Dimensions { return u.lineHead(gtx, head) })
	sepCall, sepDims := record(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: lineSep, Right: lineSep}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, "·").Layout)
	})
	moreCall, moreDims := record(func(gtx layout.Context) layout.Dimensions {
		if l.more.Clicked(gtx) {
			u.OpenKeyboardShortcutsBy(analytics.Click)
		}
		return layout.Inset{Left: lineSep}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.QuietControl(gtx, &l.more, "keys-line:more", u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.Text, "…").Layout)
		})
	})
	l.items = l.items[:0]
	total, h := headDims.Size.X, max(headDims.Size.Y, sepDims.Size.Y)
	shown := 0
	for i := range entries {
		e := &entries[i]
		if e.hereOnly {
			l.items = append(l.items, lineItem{})
			continue
		}
		call, dims := record(func(gtx layout.Context) layout.Dimensions { return u.lineEntry(gtx, km, e) })
		l.items = append(l.items, lineItem{call: call, w: dims.Size.X, keep: true})
		total += dims.Size.X
		if shown > 0 {
			total += sepDims.Size.X
		}
		shown++
		h = max(h, dims.Size.Y)
	}
	if total > room {
		l.cut = true
		total += moreDims.Size.X
		drop := func(i int) {
			if !l.items[i].keep {
				return
			}
			l.items[i].keep = false
			total -= l.items[i].w + sepDims.Size.X
			shown--
		}
		last := len(l.items) - 1
		for last >= 0 && !l.items[last].keep {
			last--
		}
		if last >= 0 && entries[last].id == entryBack.id {
			short := entries[last]
			short.wordOf = nil
			call, dims := record(func(gtx layout.Context) layout.Dimensions { return u.lineEntry(gtx, km, &short) })
			total += dims.Size.X - l.items[last].w
			l.items[last] = lineItem{call: call, w: dims.Size.X, keep: true}
		}
		for i := last - 1; i >= 0 && total > room; i-- {
			drop(i)
		}
		if total > room && last >= 0 {
			drop(last)
		}
		if shown == 0 {
			total += sepDims.Size.X
		}
		if total > room {
			l.drawn = false
			return layout.Dimensions{Size: size}
		}
	}
	defer clip.Rect{Max: image.Pt(size.X, gtx.Constraints.Max.Y)}.Push(gtx.Ops).Pop()
	semantic.LabelOp("keys-line").Add(gtx.Ops)
	event.Op(gtx.Ops, &l.press)
	x := gtx.Dp(lineGap)
	place := func(call op.CallOp, w, height int) {
		t := op.Offset(image.Pt(x, (h-height)/2)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		t.Pop()
		x += w
	}
	place(headCall, headDims.Size.X, headDims.Size.Y)
	first := true
	for i := range l.items {
		it := &l.items[i]
		if !it.keep {
			continue
		}
		if !first {
			place(sepCall, sepDims.Size.X, sepDims.Size.Y)
		}
		first = false
		place(it.call, it.w, h)
	}
	if l.cut {
		place(moreCall, moreDims.Size.X, moreDims.Size.Y)
	}
	return layout.Dimensions{Size: image.Pt(size.X, h)}
}

type lineHead struct {
	words string
	chip  bool
	id    string
}

func (u *UI) lineHead(gtx layout.Context, h lineHead) layout.Dimensions {
	if h.words == "" {
		return layout.Dimensions{}
	}
	if !h.chip {
		return layout.Inset{Right: 2 * lineSep}.Layout(gtx, kit.LabelledBox("keys-line:place", u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.Text, h.words).Layout))
	}
	return layout.Inset{Right: 2 * lineSep}.Layout(gtx, kit.LabelledBox(h.id, func(gtx layout.Context) layout.Dimensions {
		m := op.Record(gtx.Ops)
		dims := layout.Inset{Left: 6, Right: 6}.Layout(gtx, u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.TextOnAccent, h.words).Layout)
		call := m.Stop()
		kit.FillRoundRect(gtx, dims.Size, theme.Accent, gtx.Dp(theme.Radius))
		call.Add(gtx.Ops)
		return dims
	}))
}

func (u *UI) lineEntry(gtx layout.Context, km keymap.Keymap, e *lineEntry) layout.Dimensions {
	l := &u.line
	lit := e.isLit(u)
	keyInk, wordInk := theme.Text, theme.TextDim
	suffix := ""
	if !lit {
		keyInk, wordInk, suffix = theme.TextFaint, theme.TextFaint, ":dim"
	}
	label := func(f font.Font, ink color.NRGBA, s string) layout.Widget {
		return u.Label(f, theme.TextSizeSmall, ink, s).Layout
	}
	word := e.wordsNow(u)
	if e.says != nil {
		strong, words := e.says(u)
		return kit.LabelBox(gtx, "keys-line:"+e.id, func(gtx layout.Context) layout.Dimensions {
			if words == "" {
				return label(theme.FontUIMedium, theme.Text, strong)(gtx)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(label(theme.FontUIMedium, theme.Text, strong)),
				layout.Rigid(label(theme.FontUI, theme.TextDim, " "+words)),
			)
		})
	}
	button := func(gtx layout.Context, id string, k key.Name, w layout.Widget) layout.Dimensions {
		c := l.btn(id)
		if c.Clicked(gtx) {
			l.byKey = true
			u.pressLineEntry(gtx, e, k)
		}
		if !lit {
			return kit.LabelBox(gtx, id+suffix, w)
		}
		return u.QuietControl(gtx, c, id, w)
	}
	if len(e.pair) == 2 {
		return u.linePair(gtx, km, e, keyInk, wordInk, suffix, lit)
	}
	keys := e.keyWords(km)
	if len(e.keys) < 2 {
		var k key.Name
		if len(e.keys) == 1 {
			k = e.keys[0]
		}
		return button(gtx, "keys-line:"+e.id, k, func(gtx layout.Context) layout.Dimensions {
			if keys == "" {
				return label(theme.FontUI, wordInk, word)(gtx)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(label(theme.FontUIMedium, keyInk, keys)),
				layout.Rigid(label(theme.FontUI, wordInk, " "+word)),
			)
		})
	}
	children := make([]layout.FlexChild, 0, len(e.keys))
	for i, k := range e.keys {
		last := i == len(e.keys)-1
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return button(gtx, "keys-line:"+e.id+":"+keyID(k), k, func(gtx layout.Context) layout.Dimensions {
				if !last {
					return label(theme.FontUIMedium, keyInk, lineKeyWord(k)+e.sep)(gtx)
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(label(theme.FontUIMedium, keyInk, lineKeyWord(k))),
					layout.Rigid(label(theme.FontUI, wordInk, " "+word)),
				)
			})
		}))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, children...)
}

func (u *UI) linePair(gtx layout.Context, km keymap.Keymap, e *lineEntry, keyInk, wordInk color.NRGBA, suffix string, lit bool) layout.Dimensions {
	l := &u.line
	label := func(f font.Font, ink color.NRGBA, s string) layout.Widget {
		return u.Label(f, theme.TextSizeSmall, ink, s).Layout
	}
	first, second := &e.pair[0], &e.pair[1]
	k1, k2 := actionKeyWords(km, first.action), actionKeyWords(km, second.action)
	button := func(gtx layout.Context, part *lineEntry, w layout.Widget) layout.Dimensions {
		id := "keys-line:" + part.id
		c := l.btn(id)
		if c.Clicked(gtx) {
			l.byKey = true
			u.pressLineEntry(gtx, part, "")
		}
		if !lit {
			return kit.LabelBox(gtx, id+suffix, w)
		}
		return u.QuietControl(gtx, c, id, w)
	}
	word := " " + e.wordsNow(u)
	switch {
	case k1 == "" && k2 == "":
		return button(gtx, first, label(theme.FontUI, wordInk, e.wordsNow(u)))
	case k1 == "" || k2 == "":
		part, k := first, k1
		if k1 == "" {
			part, k = second, k2
		}
		return button(gtx, part, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(label(theme.FontUIMedium, keyInk, k)), layout.Rigid(label(theme.FontUI, wordInk, word)))
		})
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return button(gtx, first, label(theme.FontUIMedium, keyInk, k1+" / "))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return button(gtx, second, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(label(theme.FontUIMedium, keyInk, pairTail(k1, k2))), layout.Rigid(label(theme.FontUI, wordInk, word)))
			})
		}),
	)
}

func pairTail(first, second string) string {
	a, b := []rune(first), []rune(second)
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	for n > 0 && !strings.ContainsRune("+⌘⌥⇧⌃", b[n-1]) {
		n--
	}
	if n == len(b) {
		return second
	}
	return string(b[n:])
}

func lineKeyWord(k key.Name) string {
	if vimKey(k) {
		return " " + strings.ToLower(string(k))
	}
	return keymap.KeyWord(k)
}

func keyID(k key.Name) string {
	switch k {
	case key.NameUpArrow:
		return "up"
	case key.NameDownArrow:
		return "down"
	case key.NameLeftArrow:
		return "left"
	case key.NameRightArrow:
		return "right"
	case key.NameReturn:
		return "return"
	case key.NameEscape:
		return "esc"
	case key.NameSpace:
		return "space"
	}
	return strings.ToLower(string(k))
}

const lineTitleMost = 24

func cutTitle(s string) string {
	if utf8.RuneCountInString(s) <= lineTitleMost {
		return s
	}
	rs := []rune(s)
	return strings.TrimRight(string(rs[:lineTitleMost-1]), " ") + "…"
}

func (u *UI) backToWords() string {
	tab, ok := u.state.ActiveTab()
	wt, has := u.state.ActiveWorktree()
	if !ok || !has || len(tab.Panes) == 0 {
		return "Back"
	}
	return "Back to " + cutTitle(u.shownTabTitle(wt, tab))
}

func (u *UI) paneTitle() string {
	tab, ok := u.state.ActiveTab()
	wt, has := u.state.ActiveWorktree()
	if !ok || !has {
		return ""
	}
	return cutTitle(u.shownTabTitle(wt, tab))
}

func toolTitle(id uiview.ToolWindowID) func(*UI) string {
	return func(*UI) string { return toolWindows[id].title }
}
