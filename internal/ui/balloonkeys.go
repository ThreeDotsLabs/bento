package ui

import (
	"image"
	"slices"
	"strconv"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/analytics"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type balloonBtn struct {
	id, word string
	danger   bool
	whole    bool
	inWords  bool
	menu     *menus.Menu
	rows     int
	press    func()
}

type balloonStop struct {
	id      string
	rank    int
	since   time.Time
	btns    []balloonBtn
	main    string
	dismiss func()
}

const (
	balloonRankToast    = 1000
	balloonRankPingHead = 2000
	balloonRankPing     = 3000
	balloonRankPingMore = 4000
	balloonRankMore     = 5000
	balloonRankCorner   = 6000
)

type balloonKeys struct {
	tag         byte
	on, sel     string
	walked      bool
	cameAt      time.Time
	pane        core.ID
	taking      int
	ask         bool
	stops, next []balloonStop
	askPane     core.ID
	askAt       time.Time
	askFrame    uint64
	filters     []event.Filter
	cur         balloonStop
	look        balloonLook
	curPrev     []balloonBtn
	toasts      int
	headStop    balloonStop
	headLook    balloonLook
}

const balloonGuardFrames = 3

func (u *UI) balloonStop(s balloonStop) {
	u.balloonKeys.next = append(u.balloonKeys.next, s)
}

func (bk *balloonKeys) stop(id string) (balloonStop, bool) {
	for _, s := range bk.stops {
		if s.id == id {
			return s, true
		}
	}
	return balloonStop{}, false
}

func (bk *balloonKeys) holds() bool { return bk.on != "" }

func (u *UI) BalloonKeysOn() string { return u.balloonKeys.on }

type balloonLook struct {
	on       bool
	lit      string
	faint    bool
	keys     []string
	dotsFrom int
}

func (l balloonLook) keyOf(btns []balloonBtn, id string) string {
	if !l.on {
		return ""
	}
	for i, b := range btns {
		if b.id == id && i < len(l.keys) {
			return l.keys[i]
		}
	}
	return ""
}

func (l balloonLook) ring(id string) bool { return l.on && l.lit == id && id != "" }

func (u *UI) balloonLookOf(gtx layout.Context, id string, since time.Time, btns []balloonBtn) balloonLook {
	bk := &u.balloonKeys
	if bk.on != id || id == "" {
		return balloonLook{}
	}
	l := balloonLook{on: true, lit: bk.sel}
	l.keys, l.dotsFrom = u.balloonKeyWords(btns)
	if held, until := bk.deaf(since, gtx.Now); held {
		l.faint = true
		u.WakeAt(until)
	}
	return l
}

func (u *UI) balloonKeyWords(btns []balloonBtn) (keys []string, dotsFrom int) {
	keys = make([]string, len(btns))
	n, red := 0, 0
	for _, b := range btns {
		if b.danger {
			red++
		}
	}
	for i, b := range btns {
		switch {
		case b.menu != nil, b.whole, b.inWords:
		case b.danger:
			if red == 1 {
				keys[i] = u.Hint(keymap.TerminalRerun)
			}
		case n < 9:
			n++
			keys[i] = strconv.Itoa(n)
		}
	}
	return keys, n + 1
}

func (bk *balloonKeys) deaf(since, now time.Time) (bool, time.Time) {
	held, until := uiview.JustCame(since, now)
	if h, t := uiview.JustCame(bk.cameAt, now); h && (!held || t.After(until)) {
		held, until = true, t
	}
	return held, until
}

func balloonFirst(s balloonStop) string {
	safe := func(b balloonBtn) bool { return !b.danger && b.menu == nil }
	last := ""
	for _, b := range s.btns {
		if !safe(b) {
			continue
		}
		if b.id == s.main {
			return b.id
		}
		last = b.id
	}
	return last
}

func (u *UI) keyboardPane() (core.ID, bool) {
	switch u.focusArea {
	case uiview.AreaConcierge:
		return core.CallerConcierge, true
	case uiview.AreaTerminal:
		if tab, ok := u.state.TerminalTabActive(); ok && len(tab.Panes) > 0 {
			return tab.Active().ID, true
		}
	case uiview.AreaPane:
		if tab, ok := u.state.ActiveTab(); ok && len(tab.Panes) > 0 && u.terminalFocused() {
			return tab.Active().ID, true
		}
	}
	return "", false
}

func (u *UI) askInFront(pane core.ID) bool {
	w := u.Asks[uiview.PromptKey{Caller: pane, Home: uiview.PromptHomeOf(pane)}]
	return w != nil && len(w.Items) > 0
}

func (u *UI) noteAsk(gtx layout.Context) {
	bk := &u.balloonKeys
	pane := bk.pane
	if !bk.holds() {
		p, ok := u.keyboardPane()
		if !ok {
			return
		}
		pane = p
	}
	if pane != "" && u.askInFront(pane) {
		bk.askPane, bk.askAt, bk.askFrame = pane, gtx.Now, u.frameN
	}
}

func (bk *balloonKeys) askJustLeft(pane core.ID, now time.Time, frame uint64) bool {
	if pane == "" || pane != bk.askPane || bk.askFrame+1 >= frame {
		return false
	}
	held, _ := uiview.JustCame(bk.askAt, now)
	return held
}

func (u *UI) goToBalloon(gtx layout.Context) {
	bk := &u.balloonKeys
	if u.Modal() != "" {
		return
	}
	pane, _ := u.keyboardPane()
	if bk.holds() {
		if bk.pane != "" && u.TakeAskKeys(gtx, bk.pane) {
			bk.on = ""
		}
		return
	}
	if bk.askJustLeft(pane, gtx.Now, u.frameN) || u.turnBarTakesKeys(gtx, pane) {
		return
	}
	if len(bk.stops) == 0 {
		if pane == core.CallerConcierge && u.SuggestionsTakeKeys(gtx) {
			return
		}
		u.OpenHistory()
		u.notifs.selected = 0
		return
	}
	s := bk.stops[len(bk.stops)-1]
	bk.on, bk.sel, bk.walked = s.id, balloonFirst(s), false
	bk.cameAt, bk.pane, bk.taking, bk.ask = gtx.Now, pane, balloonGuardFrames, true
	u.WakeAt(gtx.Now)
}

func (u *UI) balloonGiveBack(gtx layout.Context) {
	bk := &u.balloonKeys
	bk.on, bk.sel, bk.taking, bk.ask = "", "", 0, false
	if bk.pane != "" {
		u.Term.Refocus = bk.pane
	} else {
		gtx.Execute(key.FocusCmd{Tag: &u.rootTag})
		u.askRefocus()
	}
	u.WakeAt(gtx.Now)
}

func (bk *balloonKeys) menuOpen() (*menus.Menu, bool) {
	s, ok := bk.stop(bk.on)
	if !ok {
		return nil, false
	}
	for _, b := range s.btns {
		if b.menu != nil && b.menu.Area.Active() {
			return b.menu, true
		}
	}
	return nil, false
}

func (u *UI) balloonKeysRead(gtx layout.Context) {
	bk := &u.balloonKeys
	bk.stops, bk.next, bk.toasts = bk.next, bk.stops[:0], 0
	bk.cur, bk.curPrev, bk.look = balloonStop{}, nil, balloonLook{}
	slices.SortStableFunc(bk.stops, func(a, b balloonStop) int { return a.rank - b.rank })
	st := clip.Rect{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &bk.tag)
	st.Pop()
	u.noteAsk(gtx)
	focused := gtx.Focused(&bk.tag)
	menu, menuOpen := bk.menuOpen()
	if bk.holds() {
		_, there := bk.stop(bk.on)
		switch {
		case !there:
			u.balloonGiveBack(gtx)
		case u.Term.WindowOut:
			u.balloonGiveBack(gtx)
		case focused:
			bk.taking = 0
		case menuOpen:
		case bk.taking > 0:
			bk.taking--
		default:
			bk.on, bk.sel = "", ""
		}
	}
	km := u.Km()
	filters := bk.filters[:0]
	if bk.holds() {
		filters = append(filters, key.FocusFilter{Target: &bk.tag})
		for _, n := range balloonKeyNames {
			filters = append(filters, key.Filter{Focus: &bk.tag, Name: n})
		}
		filters = append(filters, key.Filter{Focus: &bk.tag, Name: key.NameTab, Optional: key.ModShift})
		for _, a := range balloonChords {
			for _, f := range km.Chord(a).Filters() {
				f.Focus = &bk.tag
				filters = append(filters, f)
			}
		}
	}
	askKeys := false
	if pane, ok := u.keyboardPane(); ok && !bk.holds() && u.Modal() == "" && u.AskHasKeys(gtx, pane) {
		askKeys = true
		for _, f := range km.Chord(keymap.BalloonKeys).Filters() {
			filters = append(filters, f)
		}
	}
	if menuOpen {
		for _, n := range balloonDigits {
			filters = append(filters, key.Filter{Focus: &u.rootTag, Name: n})
		}
	}
	bk.filters = filters
	if len(filters) == 0 {
		return
	}
	defer func() {
		if bk.ask && bk.holds() {
			bk.ask = false
			gtx.Execute(key.FocusCmd{Tag: &bk.tag})
		}
	}()
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if ok && askKeys && !bk.holds() && km.Chord(keymap.BalloonKeys).Matches(e) {
			if !e.Repeat {
				u.CountAction(keymap.BalloonKeys, analytics.Shortcut)
				u.goToBalloon(gtx)
			}
			continue
		}
		if !ok || e.State != key.Press || !bk.holds() {
			continue
		}
		if menuOpen {
			if e.Modifiers == 0 && !e.Repeat && slices.Contains(balloonDigits[:], e.Name) {
				menu.Pick(string(e.Name))
			}
			continue
		}
		if focused {
			u.balloonKey(gtx, km, e)
		}
	}
}

var balloonDigits = [...]key.Name{"1", "2", "3", "4", "5", "6", "7", "8", "9"}

var balloonKeyNames = append([]key.Name{
	key.NameLeftArrow, key.NameRightArrow, key.NameUpArrow, key.NameDownArrow,
	key.NameReturn, key.NameEnter, key.NameSpace, key.NameEscape,
	key.NameDeleteBackward, key.NameDeleteForward,
}, balloonDigits[:]...)

var balloonChords = []keymap.Action{keymap.TerminalRerun, keymap.BalloonKeys, keymap.ContextMenu, keymap.ContextMenuKey}

func (u *UI) balloonKey(gtx layout.Context, km keymap.Keymap, e key.Event) {
	bk := &u.balloonKeys
	s, ok := bk.stop(bk.on)
	if !ok {
		return
	}
	at := slices.IndexFunc(s.btns, func(b balloonBtn) bool { return b.id == bk.sel && bk.sel != "" })
	deaf, _ := bk.deaf(s.since, gtx.Now)
	press := func(b balloonBtn) {
		if e.Repeat || deaf || b.press == nil {
			return
		}
		u.SetKeyAnswered(e.Name)
		b.press()
		u.WakeAt(gtx.Now)
	}
	open := func(b balloonBtn) {
		if !e.Repeat {
			b.menu.OpenByKey(gtx, &u.Menus, &bk.tag)
			u.WakeAt(gtx.Now)
		}
	}
	move := func(d int) {
		if len(s.btns) == 0 {
			return
		}
		to := min(max(at+d, 0), len(s.btns)-1)
		if at < 0 && d < 0 {
			to = len(s.btns) - 1
		}
		bk.sel, bk.walked = s.btns[to].id, true
	}
	switch {
	case keymap.Dismisses(e):
		if !e.Repeat {
			u.balloonDismiss(gtx, s)
		}
	case km.Chord(keymap.TerminalRerun).Matches(e):
		keys, _ := u.balloonKeyWords(s.btns)
		for i, b := range s.btns {
			if b.danger && keys[i] != "" {
				press(b)
			}
		}
	case km.Chord(keymap.BalloonKeys).Matches(e):
		u.goToBalloon(gtx)
	case km.Chord(keymap.ContextMenu).Matches(e), km.Chord(keymap.ContextMenuKey).Matches(e):
		for _, b := range s.btns {
			if b.menu != nil {
				bk.sel, bk.walked = b.id, true
				open(b)
			}
		}
	case e.Name == key.NameTab:
		if e.Modifiers.Contain(key.ModShift) {
			move(-1)
		} else {
			move(+1)
		}
	case e.Modifiers != 0:
	case e.Name == key.NameLeftArrow:
		move(-1)
	case e.Name == key.NameRightArrow:
		move(+1)
	case e.Name == key.NameUpArrow, e.Name == key.NameDownArrow:
		d := +1
		if e.Name == key.NameUpArrow {
			d = -1
		}
		i := slices.IndexFunc(bk.stops, func(o balloonStop) bool { return o.id == s.id })
		if to := i + d; to >= 0 && to < len(bk.stops) {
			bk.on, bk.sel, bk.walked = bk.stops[to].id, balloonFirst(bk.stops[to]), false
		}
	case e.Name == key.NameReturn, e.Name == key.NameEnter, e.Name == key.NameSpace:
		switch {
		case at < 0:
		case s.btns[at].menu != nil:
			open(s.btns[at])
		case e.Name == key.NameSpace:
		case s.btns[at].danger && !bk.walked:
		default:
			press(s.btns[at])
		}
	case e.Name == key.NameEscape:
		if u.suggestionEscCloses(s.id) && s.dismiss != nil && !e.Repeat {
			s.dismiss()
		}
		u.balloonGiveBack(gtx)
	default:
		keys, _ := u.balloonKeyWords(s.btns)
		for i, b := range s.btns {
			if keys[i] == string(e.Name) && !b.danger {
				press(b)
			}
		}
	}
	u.WakeAt(gtx.Now)
}

func (u *UI) balloonDismiss(gtx layout.Context, s balloonStop) {
	bk := &u.balloonKeys
	if s.dismiss == nil {
		return
	}
	i := slices.IndexFunc(bk.stops, func(o balloonStop) bool { return o.id == s.id })
	s.dismiss()
	var to *balloonStop
	switch {
	case i+1 < len(bk.stops):
		to = &bk.stops[i+1]
	case i > 0:
		to = &bk.stops[i-1]
	}
	if to == nil {
		u.balloonGiveBack(gtx)
		return
	}
	bk.on, bk.sel, bk.walked = to.id, balloonFirst(*to), false
	bk.stops = slices.Delete(bk.stops, i, i+1)
	u.WakeAt(gtx.Now)
}

func (u *UI) balloonRing(gtx layout.Context, l balloonLook, btns []balloonBtn, id string, size image.Point) {
	if !l.on {
		return
	}
	whole := l.lit == ""
	for _, b := range btns {
		if b.whole && b.id == l.lit {
			whole = true
		}
	}
	if !whole {
		return
	}
	u.RingHere(gtx, &u.balloonKeys.tag, image.Rectangle{Max: size}, gtx.Dp(asksheet.Radius))
	g := gtx
	g.Constraints = layout.Exact(size)
	u.Area(id+":lit", func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: size} })(g)
}

var (
	fieldLeaves = []keymap.Action{keymap.BalloonKeys, keymap.ContextMenu}
	textLeaves  = []keymap.Action{keymap.ContextMenu}
)

func leftToField(km keymap.Keymap, f key.Filter, leaves []keymap.Action) bool {
	for _, a := range leaves {
		if c := km.Chord(a); !c.IsZero() && !c.Prefix && f.Name == c.Name && f.Required == c.Mods {
			return true
		}
	}
	return false
}

func (u *UI) BalloonStopBegin(gtx layout.Context, id string, rank int, since time.Time) {
	bk := &u.balloonKeys
	prev, _ := bk.stop(id)
	bk.cur = balloonStop{id: id, rank: rank, since: since}
	bk.curPrev = prev.btns
	bk.look = u.balloonLookOf(gtx, id, since, prev.btns)
}

func (u *UI) BalloonToastBegin(gtx layout.Context, label string) {
	bk := &u.balloonKeys
	bk.toasts++
	u.BalloonStopBegin(gtx, "toast:"+label, balloonRankToast+bk.toasts, time.Time{})
}

func (u *UI) balloonWhole(bid, word string, press func()) {
	bk := &u.balloonKeys
	bk.cur.btns = append(bk.cur.btns, balloonBtn{id: bid, word: word, whole: true, press: press})
	if bk.cur.main == "" {
		bk.cur.main = bid
	}
}

func (u *UI) BalloonButton(gtx layout.Context, c *widget.Clickable, bid, id, label string, primary bool) layout.Dimensions {
	bk := &u.balloonKeys
	kind := kit.ButtonPlain
	if primary {
		kind = kit.ButtonPrimary
		bk.cur.main = bid
	}
	bk.cur.btns = append(bk.cur.btns, balloonBtn{id: bid, word: label, press: c.Click})
	l := bk.look
	k := l.keyOf(bk.curPrev, bid)
	content := u.ButtonLabel(kit.ButtonRegular, label)
	if k != "" {
		content = asksheet.ChordLabel(&u.Menus, asksheet.Button{Label: label, Kind: kind, Chord: k, ChordFaint: l.faint})
	}
	dims := u.ButtonWith(gtx, c, id, kind, kit.ButtonRegular, content)
	if l.ring(bid) {
		u.Ring(gtx, &bk.tag, image.Rectangle{Max: dims.Size}, kit.ButtonRadius(gtx))
		kit.LabelledBox(id+":lit", func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: dims.Size} })(gtx)
	}
	return dims
}

func (u *UI) BalloonLink(gtx layout.Context, c *widget.Clickable, bid, word string, link layout.Widget) layout.Dimensions {
	bk := &u.balloonKeys
	bk.cur.btns = append(bk.cur.btns, balloonBtn{id: bid, word: word, press: c.Click})
	return u.keyedLinkOf(gtx, bk.look, bk.curPrev, bk.cur.id, bid, link)
}

func (u *UI) keyedLinkOf(gtx layout.Context, l balloonLook, btns []balloonBtn, stop, bid string, link layout.Widget) layout.Dimensions {
	if !l.on {
		return link(gtx)
	}
	k := l.keyOf(btns, bid)
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			dims := link(gtx)
			if l.ring(bid) {
				u.Ring(gtx, &u.balloonKeys.tag, image.Rectangle{Max: dims.Size}.Inset(-gtx.Dp(3)), gtx.Dp(theme.Radius))
				kit.LabelledBox(stop+":"+bid+":lit", func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: dims.Size} })(gtx)
			}
			return dims
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if k == "" {
				return layout.Dimensions{}
			}
			ink := theme.TextDim
			if l.faint {
				ink = theme.TextFaint
			}
			return layout.Inset{Left: 8}.Layout(gtx, u.Area(stop+":"+bid+":key", u.Label(theme.FontUI, theme.TextSizeSmall, ink, k).Layout))
		}),
	)
}

func (u *UI) BalloonStopEnd(gtx layout.Context, size image.Point) {
	bk := &u.balloonKeys
	if bk.cur.id == "" {
		return
	}
	u.balloonStop(bk.cur)
	u.balloonRing(gtx, bk.look, bk.cur.btns, bk.cur.id, size)
	bk.cur, bk.curPrev, bk.look = balloonStop{}, nil, balloonLook{}
}

func (u *UI) balloonHeld(id string) bool { return u.balloonKeys.on == id && id != "" }
