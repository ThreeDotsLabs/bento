package ui

import (
	"fmt"
	"image"
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const promptGuard = 400 * time.Millisecond

const promptMaxWidth unit.Dp = 720

type promptHome uint8

const (
	promptPane promptHome = iota
	promptColumn
	promptOverview
)

func promptHomeOf(caller core.ID) promptHome {
	if caller == core.CallerConcierge {
		return promptColumn
	}
	return promptPane
}

func (h promptHome) answerHome() string {
	if h == promptOverview {
		return "Overview card"
	}
	return "prompt"
}

type promptAsk struct {
	ref  core.AskRef
	at   time.Time
	card core.ApprovalCard
	ask  core.MCPAsk
	read core.GitHubRead
}

type promptState struct {
	asks       []promptAsk
	front      core.AskRef
	shown      core.AskRef
	shownFrame uint64
	landed     time.Time
	seen       uint64
	onScreen   bool
	tag        bool
	sel        int
	filters    []event.Filter
	more       widget.Clickable
	moreMenu   menu
	answered   bool
	split      map[core.ID]bool
}

type promptWidgets struct {
	rungs, pages                 [4]widget.Clickable
	dont, dontMore, offPage, why widget.Clickable
	dontMenu                     menu
	revise, send                 widget.Clickable
	much                         [3]widget.Clickable
	picked                       core.ReadMuch
	set                          bool
	each                         widget.Clickable
	list                         widget.List
	frame                        uint64
}

type promptKey struct {
	caller core.ID
	home   promptHome
}

func (u *UI) promptStateOf(caller core.ID, home promptHome) *promptState {
	k := promptKey{caller, home}
	if u.promptStates == nil {
		u.promptStates = map[promptKey]*promptState{}
	}
	st := u.promptStates[k]
	if st == nil {
		if len(u.promptStates) > 64 {
			for k, x := range u.promptStates {
				if x.seen+600 < u.frameN && x.shownFrame+600 < u.frameN {
					delete(u.promptStates, k)
				}
			}
		}
		st = &promptState{}
		st.moreMenu.area.Activation = pointer.ButtonPrimary
		st.moreMenu.area.AbsolutePosition = true
		st.moreMenu.width = 360
		u.promptStates[k] = st
	}
	return st
}

func (u *UI) promptWidgetsOf(ref core.AskRef) *promptWidgets {
	if u.promptWs == nil {
		u.promptWs = map[core.AskRef]*promptWidgets{}
	}
	w := u.promptWs[ref]
	if w == nil {
		w = &promptWidgets{}
		w.list.Axis = layout.Vertical
		w.dontMenu.area.Activation = pointer.ButtonPrimary
		w.dontMenu.area.AbsolutePosition = true
		w.dontMenu.width = 420
		u.promptWs[ref] = w
	}
	if len(u.promptWs) > 64 {
		for k, x := range u.promptWs {
			if x.frame+600 < u.frameN && k != ref {
				delete(u.promptWs, k)
			}
		}
	}
	w.frame = u.frameN
	return w
}

func (u *UI) promptSee(caller core.ID, home promptHome) {
	st := u.promptStateOf(caller, home)
	if st.seen != u.frameN {
		st.onScreen = st.seen+1 == u.frameN
		st.seen = u.frameN
	}
}

func (u *UI) promptCount(caller core.ID) int {
	n := 0
	for i := range u.state.Approvals {
		if c := &u.state.Approvals[i]; c.Caller == caller && heldAsk(c) {
			n++
		}
	}
	for i := range u.state.MCP.Asks {
		if x := &u.state.MCP.Asks[i]; x.Caller == caller && x.Answered == "" {
			n++
		}
	}
	for i := range u.state.MCP.GitHubReads {
		if u.state.MCP.GitHubReads[i].Caller == caller {
			n++
		}
	}
	return n
}

func heldAsk(c *core.ApprovalCard) bool { return c.MCP && c.Open() && len(c.Items) == 1 }

func (u *UI) collectAsks(caller core.ID, out []promptAsk) []promptAsk {
	for i := range u.state.Approvals {
		if c := &u.state.Approvals[i]; c.Caller == caller && heldAsk(c) {
			out = append(out, promptAsk{ref: core.AskRef{Kind: core.AskHeld, ID: c.ID}, at: c.Created, card: *c})
		}
	}
	for _, x := range u.state.MCP.Asks {
		if x.Caller == caller && x.Answered == "" {
			out = append(out, promptAsk{ref: core.AskRef{Kind: core.AskClaude, ID: x.ID}, at: x.At, ask: x})
		}
	}
	for _, r := range u.state.MCP.GitHubReads {
		if r.Caller == caller {
			out = append(out, promptAsk{ref: core.AskRef{Kind: core.AskRead, ID: r.ID}, at: r.At, read: r})
		}
	}
	slices.Reverse(out)
	slices.SortStableFunc(out, func(a, b promptAsk) int { return b.at.Compare(a.at) })
	return out
}

func (u *UI) promptFront(caller core.ID, home promptHome) (*promptState, promptAsk, bool) {
	st := u.promptStateOf(caller, home)
	st.asks = u.collectAsks(caller, st.asks[:0])
	if len(st.asks) == 0 {
		return st, promptAsk{}, false
	}
	if st.front.ID != "" {
		for _, a := range st.asks {
			if a.ref == st.front {
				return st, a, true
			}
		}
		st.front = core.AskRef{}
	}
	return st, st.asks[0], true
}

func promptID(ref core.AskRef) string { return "prompt:" + string(ref.Kind) + ":" + string(ref.ID) }

func (u *UI) promptWho(ref core.AskRef) string {
	sub, ok := u.state.AskSubjectOf(ref)
	if !ok {
		return "The agent"
	}
	who := sub.Agent
	if sub.Worktree != "" {
		who += " in " + sub.Worktree
	}
	if strings.HasPrefix(who, "the ") {
		who = capitalise(who)
	}
	return who
}

func (u *UI) promptHead(a promptAsk) string {
	who := u.promptWho(a.ref)
	switch a.ref.Kind {
	case core.AskHeld:
		it := a.card.Items[0]
		return who + " wants to call " + core.MCPServerWords(it.Param(core.MCPParamServer)) + " · " + it.Param(core.MCPParamTool)
	case core.AskClaude:
		return who + " wants to call " + core.MCPServerWords(a.ask.Server) + " · " + a.ask.Tool
	}
	return who + " wants to read " + a.read.Object()
}

func (u *UI) promptTitle(a promptAsk) string {
	what := ""
	switch a.ref.Kind {
	case core.AskHeld:
		it := a.card.Items[0]
		what = core.MCPServerWords(it.Param(core.MCPParamServer)) + " · " + it.Param(core.MCPParamTool)
	case core.AskClaude:
		what = core.MCPServerWords(a.ask.Server) + " · " + a.ask.Tool
	default:
		what = "read " + a.read.Object()
	}
	return joinNonEmpty(" · ", what, u.askedAgo(a.at))
}

func (u *UI) promptBar(pane core.Pane) slotView {
	id := "prompt-bar:" + string(pane.ID)
	v := slotView{strip: id, accent: theme.Batch, icon: u.icons.lock, iconInk: theme.Batch, textID: id, ink: theme.Text, bold: true}
	st, a, ok := u.promptFront(pane.ID, promptHomeOf(pane.ID))
	if !ok {
		return v
	}
	v.text = u.promptHead(a)
	if group := u.readGroupOf(st, a); len(group) > 0 {
		v.text = u.promptGroupHead(group)
		if slices.ContainsFunc(group, promptLeaks) {
			v.accent, v.iconInk = sbAmber(), sbAmber()
		}
		return v
	}
	if a.ref.Kind == core.AskRead {
		v.note = readFacts(a.read)
		if a.read.Leaks() {
			v.accent, v.iconInk, v.noteInk, v.note = sbAmber(), sbAmber(), sbAmber(), leakWords(a.read)
		}
	}
	return v
}

func promptLeaks(a promptAsk) bool { return a.ref.Kind == core.AskRead && a.read.Leaks() }

func (w *promptWidgets) muchOf(a promptAsk) core.ReadMuch {
	if a.ref.Kind != core.AskRead {
		return core.MuchArea
	}
	if w.set {
		return w.picked
	}
	if a.read.Number > 0 {
		return core.MuchObject
	}
	return core.MuchArea
}

type promptDraw struct {
	home      promptHome
	caller    core.ID
	a         promptAsk
	st        *promptState
	w         *promptWidgets
	id        string
	rungs     []core.Rung
	no        core.Refusal
	much      core.ReadMuch
	now       time.Time
	deaf      bool
	keys      bool
	leaks     bool
	typed     bool
	blocked   string
	group     []promptAsk
	groupMuch []core.ReadMuch
}

func (u *UI) promptOf(caller core.ID, home promptHome, now time.Time) (*promptDraw, bool) {
	st, a, ok := u.promptFront(caller, home)
	if !ok {
		return nil, false
	}
	w := u.promptWidgetsOf(a.ref)
	p := &promptDraw{home: home, caller: caller, a: a, st: st, w: w, id: promptID(a.ref), now: now, leaks: promptLeaks(a)}
	p.much = w.muchOf(a)
	p.rungs = u.state.Ladder(a.ref, p.much)
	p.no, _ = u.state.RefusalOf(a.ref)
	if a.ref.Kind == core.AskHeld {
		p.blocked = a.card.Blocked()
	}
	if home != promptOverview {
		p.typed = u.term.state(caller).lineTyped
	}
	u.promptGroup(p)
	return p, true
}

func (u *UI) promptLand(gtx layout.Context, p *promptDraw) {
	st := p.st
	if st.shown != p.a.ref || st.shownFrame+1 < u.frameN {
		if st.onScreen {
			st.landed = gtx.Now
		}
		if st.shown != p.a.ref && st.shown.ID != "" && gtx.Focused(&st.tag) {
			u.promptGiveKeysBack(p.caller)
		}
		st.sel = 0
	}
	st.shown, st.shownFrame = p.a.ref, u.frameN
	if !st.landed.IsZero() {
		if left := promptGuard - gtx.Now.Sub(st.landed); left > 0 {
			p.deaf = true
			u.wakeAt(gtx.Now.Add(left))
		}
	}
	p.keys = gtx.Focused(&st.tag)
}

func (u *UI) promptGiveKeysBack(caller core.ID) { u.term.refocus = caller }

func (p *promptDraw) rung(scope core.GrantScope) (core.Rung, bool) {
	for _, r := range p.rungs {
		if r.Scope == scope {
			return r, true
		}
	}
	return core.Rung{}, false
}

func (u *UI) promptAllow(p *promptDraw, scope core.GrantScope) bool {
	r, ok := p.rung(scope)
	if !ok || r.Why != "" || p.deaf || p.blocked != "" {
		return false
	}
	if len(p.group) > 0 {
		u.answerReads(p, true, scope)
		u.promptAnswered(p)
		return true
	}
	u.sink.Push(core.AnswerAsk{Ask: p.a.ref, Allow: true, Scope: scope, Much: p.much, Home: p.home.answerHome(), At: p.now})
	u.promptAnswered(p)
	return true
}

func (u *UI) promptRefuse(p *promptDraw, off bool) bool {
	if p.deaf || off && p.no.Off.Why != "" {
		return false
	}
	if len(p.group) > 0 {
		u.answerReads(p, false, "")
		u.promptAnswered(p)
		return true
	}
	u.sink.Push(core.AnswerAsk{Ask: p.a.ref, Off: off, Home: p.home.answerHome(), At: p.now})
	u.promptAnswered(p)
	return true
}

func (u *UI) promptAnswered(p *promptDraw) {
	if p.keys {
		u.promptGiveKeysBack(p.caller)
	}
	p.st.answered = true
	u.wakeAt(p.now)
}

func (u *UI) promptAllowOnce(caller core.ID, home promptHome) bool {
	p, ok := u.promptOf(caller, home, u.now)
	if !ok || p.leaks {
		return false
	}
	st := p.st
	if !st.landed.IsZero() && u.now.Sub(st.landed) < promptGuard {
		return true
	}
	return u.promptAllow(p, core.ScopeOnce) || p.blocked != ""
}

func (u *UI) promptShown(caller core.ID, home promptHome) (*promptState, bool) {
	st := u.promptStates[promptKey{caller, home}]
	if st == nil || st.shownFrame+1 < u.frameN || st.shown.ID == "" {
		return nil, false
	}
	return st, true
}

func (u *UI) promptTakeKeys(gtx layout.Context, caller core.ID) bool {
	st, ok := u.promptShown(caller, promptHomeOf(caller))
	if !ok {
		return false
	}
	st.sel = 0
	gtx.Execute(key.FocusCmd{Tag: &st.tag})
	u.wakeAt(gtx.Now)
	return true
}

func (u *UI) promptKeys(gtx layout.Context, p *promptDraw) {
	st := p.st
	if st.filters == nil {
		st.filters = []event.Filter{key.FocusFilter{Target: &st.tag}}
		for _, n := range []key.Name{"1", "2", "3", "4", key.NameUpArrow, key.NameDownArrow, key.NameLeftArrow, key.NameRightArrow, key.NameEscape, key.NameEnter} {
			st.filters = append(st.filters, key.Filter{Focus: &st.tag, Name: n})
		}
		st.filters = append(st.filters, key.Filter{Focus: &st.tag, Name: key.NameReturn, Optional: key.ModShortcut})
	}
	for {
		ev, ok := gtx.Event(st.filters...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		switch e.Name {
		case "1", "2", "3", "4":
			i := int(e.Name[0] - '1')
			st.sel = i
			if i < len(p.rungs) {
				u.promptAllow(p, p.rungs[i].Scope)
			}
		case key.NameUpArrow:
			st.sel = p.step(st.sel, -1)
		case key.NameDownArrow:
			st.sel = p.step(st.sel, 1)
		case key.NameLeftArrow, key.NameRightArrow:
			if p.a.ref.Kind == core.AskRead {
				d := 1
				if e.Name == key.NameLeftArrow {
					d = -1
				}
				if len(p.group) > 0 {
					u.stepGroupMuch(p, d)
				} else {
					p.pickMuch(p.muchStep(d))
				}
			}
		case key.NameEscape:
			u.promptGiveKeysBack(p.caller)
		case key.NameReturn, key.NameEnter:
			switch {
			case e.Modifiers.Contain(key.ModShortcut):
				if !p.leaks {
					u.promptAllow(p, core.ScopeOnce)
				}
			case st.sel == len(p.rungs):
				u.promptRefuse(p, false)
			case st.sel < len(p.rungs):
				u.promptAllow(p, p.rungs[st.sel].Scope)
			}
		}
	}
}

func (p *promptDraw) step(sel, d int) int {
	n := len(p.rungs) + 1
	for range n {
		sel = ((sel+d)%n + n) % n
		if sel == len(p.rungs) || p.rungs[sel].Why == "" {
			return sel
		}
	}
	return sel
}

func (p *promptDraw) muchs() []core.ReadMuch {
	if p.a.read.Number > 0 {
		return []core.ReadMuch{core.MuchObject, core.MuchArea, core.MuchRepo}
	}
	return []core.ReadMuch{core.MuchArea, core.MuchRepo}
}

func (p *promptDraw) muchStep(d int) core.ReadMuch {
	ms := p.muchs()
	i := max(slices.Index(ms, p.much), 0)
	return ms[min(max(i+d, 0), len(ms)-1)]
}

func (p *promptDraw) pickMuch(m core.ReadMuch) {
	p.w.picked, p.w.set = m, true
}

func (u *UI) prompt(gtx layout.Context, caller core.ID, home promptHome, head bool) layout.Dimensions {
	p, ok := u.promptOf(caller, home, gtx.Now)
	if !ok {
		return layout.Dimensions{}
	}
	u.promptLand(gtx, p)
	u.promptInput(gtx, p)
	p.much = p.w.muchOf(p.a)
	p.rungs = u.state.Ladder(p.a.ref, p.much)
	if len(p.group) > 0 {
		u.promptGroupRungs(p)
	}
	if w := gtx.Dp(promptMaxWidth); gtx.Constraints.Max.X > w {
		gtx.Constraints.Max.X = w
	}
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	gtx.Constraints.Min.Y = 0
	children := make([]layout.FlexChild, 0, 12)
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.promptTop(gtx, p, head) }))
	noting := p.a.ref.Kind == core.AskHeld && u.noteHere(p.a.card, "card")
	children = append(children, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.Y = 0
		return u.materialList(gtx, &p.w.list, 1, func(gtx layout.Context, _ int) layout.Dimensions {
			return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.promptCall(gtx, p) })
		})
	}))
	children = append(children, vspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.promptWhy(gtx, p) }))
	if noting {
		children = append(children, vspace(theme.Pad), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.layoutComposer(gtx, core.Worktree{})
		}))
		dims := u.area(p.id, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})(gtx)
		return dims
	}
	if p.a.ref.Kind == core.AskRead && len(p.group) == 0 {
		children = append(children, vspace(theme.Pad), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.promptMuch(gtx, p) }))
	}
	children = append(children, vspace(theme.Pad), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.promptStack(gtx, p) }))
	children = append(children, vspace(theme.PadSmall+2), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.promptNot(gtx, p) }))
	children = append(children, vspace(theme.PadSmall+2), layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.promptQuiet(gtx, p) }))
	dims := u.area(p.id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})(gtx)
	area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &p.st.tag)
	pass.Pop()
	area.Pop()
	return dims
}

func (u *UI) promptInput(gtx layout.Context, p *promptDraw) {
	w := p.w
	u.promptKeys(gtx, p)
	for i := range w.rungs {
		if w.rungs[i].Clicked(gtx) && i < len(p.rungs) {
			p.st.sel = i
			u.promptAllow(p, p.rungs[i].Scope)
		}
		if w.pages[i].Clicked(gtx) && i < len(p.rungs) && p.rungs[i].Page != "" {
			u.runCommand(p.rungs[i].Open)
		}
	}
	if w.offPage.Clicked(gtx) && p.no.Off.Page != "" {
		u.runCommand(p.no.Off.Open)
	}
	if w.why.Clicked(gtx) {
		if page, open := u.promptWhyPage(p); page != "" {
			u.runCommand(open)
		}
	}
	if w.dont.Clicked(gtx) {
		u.promptRefuse(p, false)
	}
	if len(p.group) > 0 {
		u.promptGroupInput(gtx, p)
	} else {
		for i, m := range p.muchs() {
			if i < len(w.much) && w.much[i].Clicked(gtx) && p.a.ref.Kind == core.AskRead {
				p.pickMuch(m)
			}
		}
	}
	if p.a.ref.Kind == core.AskHeld && w.revise.Clicked(gtx) && !p.deaf {
		if u.noteHere(p.a.card, "card") {
			u.closeComposer()
		} else {
			u.noteOnCard(gtx, p.a.card)
		}
	}
}

func (u *UI) promptTop(gtx layout.Context, p *promptDraw, head bool) layout.Dimensions {
	asked := u.promptAsked(p)
	more := func(gtx layout.Context) layout.Dimensions {
		behind := slices.DeleteFunc(slices.Clone(p.st.asks), func(a promptAsk) bool { return a.ref == p.a.ref || p.inGroup(a.ref) })
		n := len(behind)
		if n <= 0 {
			return layout.Dimensions{}
		}
		tip := plural(n, "more call asks", "more calls ask") + ": " + u.promptTitle(behind[0])
		return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return p.st.moreMenu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
				return u.tipped(gtx, "tooltip:"+p.id+":more", tip, func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &p.st.more, p.id+":more", fmt.Sprintf("+%d ▾", n), false)
				})
			}, func() []menuItem {
				items := make([]menuItem, 0, n)
				for _, a := range behind {
					ref := a.ref
					items = append(items, menuItem{id: "prompt-front:" + string(ref.Kind) + ":" + string(ref.ID), label: u.promptTitle(a), line: u.promptHead(a), action: func() {
						p.st.front = ref
						u.wakeAt(u.now)
					}})
				}
				return items
			})
		})
	}
	askedLine := func(gtx layout.Context) layout.Dimensions {
		l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, asked)
		l.MaxLines = 2
		return u.area(p.id+":asked", l.Layout)(gtx)
	}
	each := func(gtx layout.Context) layout.Dimensions {
		if len(p.group) == 0 {
			return layout.Dimensions{}
		}
		return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.tipped(gtx, "tooltip:"+p.id+":each", "A prompt for each read, each with its own choices", func(gtx layout.Context) layout.Dimensions {
				return u.link(gtx, &p.w.each, p.id+":each", "Answer Each")
			})
		})
	}
	if !head {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, askedLine),
			layout.Rigid(each),
			layout.Rigid(more),
		)
	}
	size, face := theme.TextSize, theme.FontUIBold
	if p.home == promptOverview {
		size, face = theme.TextSizeDisplay, theme.FontUIMedium
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					headline := u.promptHead(p.a)
					if len(p.group) > 0 {
						headline = u.promptGroupHead(p.group)
					}
					l := u.label(face, size, theme.Text, headline)
					l.MaxLines = 3
					return u.area(p.id+":head", l.Layout)(gtx)
				}),
				layout.Rigid(each),
				layout.Rigid(more),
			)
		}),
		vspace(theme.PadSmall),
		layout.Rigid(askedLine),
	)
}

func (u *UI) promptAsked(p *promptDraw) string {
	if len(p.group) > 0 {
		return u.promptGroupAsked(p)
	}
	agent := u.promptAgent(p.a.ref)
	switch p.a.ref.Kind {
	case core.AskHeld:
		gone := ""
		if p.a.card.Away {
			gone = "its call ended: your answer goes to " + agent + " as a message"
		}
		return joinNonEmpty(" · ", u.askedAgo(p.a.at), gone)
	case core.AskClaude:
		return joinNonEmpty(" · ", u.askedAgo(p.a.at), agent+"'s terminal asks the same: either answer counts")
	}
	asked := "asked"
	if p.a.read.Tool != "" {
		asked += " with " + p.a.read.Tool
	}
	if ago := u.askedAgo(p.a.at); ago != "" {
		asked += strings.TrimPrefix(ago, "asked")
	}
	return joinNonEmpty(" · ", asked, u.callGoneWords(p.a.read))
}

func (u *UI) promptAgent(ref core.AskRef) string {
	if sub, ok := u.state.AskSubjectOf(ref); ok {
		return sub.Agent
	}
	return "the agent"
}

func (u *UI) promptCall(gtx layout.Context, p *promptDraw) layout.Dimensions {
	var parts []layout.FlexChild
	text := func(id, s string, ink colour) {
		if s == "" {
			return
		}
		parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: theme.PadSmall}.Layout(gtx, u.area(id, u.noteColour(s, ink)))
		}))
	}
	arg := func(name, value string) {
		parts = append(parts, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.promptArg(gtx, p.id+":arg:"+name, name, value)
			})
		}))
	}
	switch p.a.ref.Kind {
	case core.AskHeld:
		card, it := p.a.card, p.a.card.Items[0]
		desc := it.Param(core.MCPParamDescription)
		if t, ok := u.mcpToolOf(it); ok && desc == "" {
			desc = t.Description
		}
		text(p.id+":description", desc, theme.TextDim)
		r := u.rowOf(card, it, true)
		u.rowInput(gtx, card, it, r)
		parts = append(parts, u.mcpForm(gtx, card, it, r, "card:"+string(card.Caller)+":row:"+string(it.ID), p.home == promptOverview)...)
		call := parts
		return u.area(rowLabel(card, it)+":sec:call", func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, call...)
		})(gtx)
	case core.AskClaude:
		text(p.id+":description", p.a.ask.Description, theme.TextDim)
		for _, f := range p.a.ask.Fields {
			arg(f.Name, f.Value)
		}
		if len(p.a.ask.Fields) == 0 && p.a.ask.Args != "" {
			for _, line := range strings.Split(p.a.ask.Args, "\n") {
				name, value, _ := strings.Cut(line, ": ")
				arg(name, value)
			}
		}
	case core.AskRead:
		if len(p.group) > 0 {
			return u.promptReadsList(gtx, p)
		}
		r := p.a.read
		text(p.id+":description", r.Description, theme.TextDim)
		for _, line := range strings.Split(r.Args, "\n") {
			if name, value, ok := strings.Cut(line, ": "); ok {
				arg(name, value)
			}
		}
		shows, where, amber := readFactsLines(r)
		text("github-read:shows", shows, theme.Text)
		ink := theme.TextDim
		if amber {
			ink = sbAmber()
		}
		text("github-read:where", where, ink)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, parts...)
}

func (u *UI) promptArg(gtx layout.Context, id, name, value string) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Dp(58)
			return layout.Inset{Top: 5, Right: theme.Pad}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, name).Layout)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return u.boxPadded(gtx, theme.BorderLight, theme.Surface, theme.PadSmall+2, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontMono, theme.TextSizeNote, theme.Text, value)
				l.MaxLines = 0
				return u.area(id, l.Layout)(gtx)
			})
		}),
	)
}

func (u *UI) promptWhyPage(p *promptDraw) (string, core.OpenPermissions) {
	sub, ok := u.state.AskSubjectOf(p.a.ref)
	if !ok || sub.SpaceID == "" {
		return "", core.OpenPermissions{}
	}
	open := core.OpenPermissions{SpaceID: sub.SpaceID, Server: sub.Server, Tool: sub.Tool}
	if sub.Read != nil {
		open = core.OpenPermissions{SpaceID: sub.SpaceID, Read: &core.GitHubGrant{Repo: sub.Read.Repo, Area: sub.Read.Area}}
	}
	return core.PermissionsPage(sub.Space), open
}

func (u *UI) promptWhy(gtx layout.Context, p *promptDraw) layout.Dimensions {
	if len(p.group) > 0 {
		return layout.Dimensions{}
	}
	why := ""
	switch p.a.ref.Kind {
	case core.AskHeld:
		why = u.mcpWhyAsks(p.a.card, p.a.card.Items[0])
	case core.AskClaude:
		x := p.a.ask
		var parts []string
		if x.Asks != "" {
			parts = append(parts, "Asks: "+x.Asks+".")
		}
		if x.Why != "" {
			parts = append(parts, upperFirst(x.Why)+", so "+u.promptAgent(p.a.ref)+" asks before each call.")
		}
		why = cmpOr(strings.Join(parts, " "), "Asks: its server doesn't mark it read-only.")
	case core.AskRead:
		why = "Asks: " + cmpOr(p.a.read.Asks, u.state.GitHubAskWhy(p.a.read)) + "."
	}
	page, _ := u.promptWhyPage(p)
	w := func(gtx layout.Context) layout.Dimensions {
		if page == "" {
			return u.area(p.id+":why", u.noteColour(why, theme.TextDim))(gtx)
		}
		return u.linkedText(gtx, p.id+":why", why+" Change it in "+page+".", page, &p.w.why, p.id+":why-page", theme.TextSizeSmall, theme.TextDim)
	}
	if p.a.ref.Kind != core.AskHeld {
		return w(gtx)
	}
	row := rowLabel(p.a.card, p.a.card.Items[0])
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.area(row+":sec:why", w)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 2}.Layout(gtx, u.area(row+":sec:limit", u.noteColour(mcpLimit(p.a.card.Items[0])+".", theme.TextDim)))
		}),
	)
}

func (u *UI) promptMuch(gtx layout.Context, p *promptDraw) layout.Dimensions {
	r := p.a.read
	ms := p.muchs()
	labels, ids := make([]string, len(ms)), make([]string, len(ms))
	btns := make([]*widget.Clickable, len(ms))
	on := 0
	for i, m := range ms {
		btns[i], ids[i] = &p.w.much[i], string(m)
		if ids[i] == "" {
			ids[i] = "area"
		}
		switch m {
		case core.MuchObject:
			labels[i] = "Only #" + strconv.Itoa(r.Number)
		case core.MuchArea:
			labels[i] = r.Area.Label() + " of " + r.Repo
			if gtx.Constraints.Max.X < gtx.Dp(promptNarrow) {
				labels[i] = r.Area.Label()
			}
		case core.MuchRepo:
			labels[i] = "Everything in it"
		}
		if m == p.much {
			on = i
		}
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Dp(58)
			return layout.Inset{Right: theme.Pad}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "How much").Layout)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return u.segmentedSmall(gtx, p.id+":much", btns, labels, ids, on)
		}),
	)
}

func (u *UI) promptStack(gtx layout.Context, p *promptDraw) layout.Dimensions {
	children := make([]layout.FlexChild, 0, 2*len(p.rungs))
	for i, r := range p.rungs {
		if i > 0 {
			children = append(children, vspace(theme.PadSmall+2))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.promptRung(gtx, p, i, r) }))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func promptRungID(p *promptDraw, r core.Rung) string { return p.id + ":rung:" + string(r.Scope) }

func (u *UI) promptRung(gtx layout.Context, p *promptDraw, i int, r core.Rung) layout.Dimensions {
	id := promptRungID(p, r)
	c := &p.w.rungs[i]
	off := r.Why != "" || p.blocked != ""
	primary := i == 0 && !p.leaks && !off
	ink, lineInk := theme.Text, theme.TextDim
	switch {
	case primary:
		ink, lineInk = theme.TextOnAccent, theme.TextOnAccent
	case off:
		ink = theme.TextFaint
	}
	line := r.Words.Line()
	switch {
	case r.Why != "":
		line = sentence(r.Why)
	case p.blocked != "":
		line = sentence(p.blocked)
	}
	u.notePromptRow(id, r.Label, line, off)
	right := ""
	switch {
	case p.keys:
	case i == 0 && !p.leaks && p.typed:
		right = u.hint(keymap.PromptKeys) + " to answer"
	case i == 0 && !p.leaks:
		right = u.barChord()
	}
	content := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Inset{Left: 12, Right: 12, Top: 6, Bottom: 7}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !p.keys {
								return layout.Dimensions{}
							}
							gtx.Constraints.Min.X = gtx.Dp(18)
							return labelledBox(id+":digit", u.label(theme.FontUIMedium, theme.TextSize, ink, strconv.Itoa(i+1)).Layout)(gtx)
						}),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							l := u.label(theme.FontUIMedium, theme.TextSize, ink, r.Label)
							return labelledBox(id+":label", l.Layout)(gtx)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if r.Scope == core.ScopeSession && r.Repeats >= 2 && !off {
								return labelledBox(id+":repeats", u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.Accent, allowedWords(r.Repeats)).Layout)(gtx)
							}
							if right == "" {
								return layout.Dimensions{}
							}
							return labelledBox(id+":chord", u.label(theme.FontUI, theme.TextSizeSmall, lineInk, right).Layout)(gtx)
						}),
					)
				}),
				vspace(2),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					var page *widget.Clickable
					if r.Page != "" && !primary {
						page = &p.w.pages[i]
					}
					return u.linkedText(gtx, id+":line", line, r.Page, page, id+":page", theme.TextSizeNote, lineInk)
				}),
			)
		})
	}
	ring := func(gtx layout.Context, dims layout.Dimensions) {
		if p.keys && p.st.sel == i {
			r := buttonRadius(gtx)
			u.strokes.rrect(gtx, image.Rectangle{Max: dims.Size}.Inset(-2), r+2, 2, theme.Accent)
		}
	}
	if off {
		dims := u.area(id+":disabled", func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx, disabledFace(u), content)
		})(gtx)
		ring(gtx, dims)
		return dims
	}
	kind := buttonPlain
	if primary {
		kind = buttonPrimary
		u.primaryIDs = append(u.primaryIDs, id)
	}
	dims := layout.Stack{}.Layout(gtx,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			return c.Layout(gtx, labelled(id, func(gtx layout.Context) layout.Dimensions {
				return u.buttonFace(gtx, c, id, kind)
			}))
		}),
		layout.Stacked(content),
	)
	if gtx.Source.Focused(c) {
		u.strokes.rrect(gtx, image.Rectangle{Max: dims.Size}.Inset(-2), buttonRadius(gtx)+2, 2, theme.Accent)
	}
	ring(gtx, dims)
	return dims
}

func sentence(s string) string {
	if s == "" {
		return s
	}
	first, _, _ := strings.Cut(s, " ")
	switch strings.ToLower(first) {
	case "a", "an", "the", "every", "everywhere", "only", "it", "it's", "none", "no", "this", "wider", "asks", "nothing":
		s = capitalise(s)
	}
	if !strings.HasSuffix(s, ".") {
		s += "."
	}
	return s
}

func allowedWords(n int) string {
	if n == 2 {
		return "you allowed this twice here"
	}
	return "you allowed this " + strconv.Itoa(n) + " times here"
}

func (u *UI) promptNot(gtx layout.Context, p *promptDraw) layout.Dimensions {
	not := ""
	if r, ok := p.rung(core.ScopeSession); ok {
		not = sentence(r.Words.Not)
	}
	keys := u.hint(keymap.PromptKeys) + " to choose with the keyboard"
	switch {
	case p.keys:
		keys = "1–4 choose, or ↑↓ and Return · Esc gives the keyboard back"
	case p.home == promptOverview:
		keys = ""
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
		layout.Flexed(1, u.area(p.id+":not", u.noteColour(not, theme.TextDim))),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if keys == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: theme.Pad}.Layout(gtx, u.area(p.id+":keys", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, keys).Layout))
		}),
	)
}

func (u *UI) promptQuiet(gtx layout.Context, p *promptDraw) layout.Dimensions {
	w := p.w
	id := p.id + ":dont-allow"
	u.notePromptRow(id, "Don't Allow", p.no.Words, false)
	lit := p.keys && p.st.sel == len(p.rungs)
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			dims := u.button(gtx, &w.dont, id, "Don't Allow", false)
			if lit {
				u.strokes.rrect(gtx, image.Rectangle{Max: dims.Size}.Inset(-2), buttonRadius(gtx)+2, 2, theme.Accent)
			}
			return dims
		}),
	}
	if p.no.Off.Label != "" {
		children = append(children, hspace(2), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return w.dontMenu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
				return u.tipped(gtx, "tooltip:"+id+"-more", p.no.Off.Label, func(gtx layout.Context) layout.Dimensions {
					return u.iconButton(gtx, &w.dontMore, id+"-more", u.icons.dropdown, w.dontMenu.area.Active(), 28)
				})
			}, func() []menuItem {
				line := p.no.Off.Words.Line()
				if p.no.Off.Why != "" {
					line = sentence(p.no.Off.Why)
				}
				return []menuItem{{id: "prompt-off", label: p.no.Off.Label, line: line, disabled: p.no.Off.Why != "", action: func() {
					u.promptRefuse(p, true)
				}}}
			})
		}))
	}
	children = append(children, hspace(theme.Pad), layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
		l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, p.no.Words)
		l.MaxLines = 2
		return u.area(id+":line", l.Layout)(gtx)
	}))
	if p.a.ref.Kind == core.AskHeld && !u.noteHere(p.a.card, "card") {
		children = append(children, hspace(theme.Pad), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.tipped(gtx, "tooltip:"+p.id+":revise", "Nothing runs: the call goes back to "+u.promptAgent(p.a.ref)+" with your note.", func(gtx layout.Context) layout.Dimensions {
				return u.link(gtx, &w.revise, p.id+":revise", "Revise…")
			})
		}))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

type promptDrawn struct {
	ID, Label, Line string
	Off             bool
}

func (u *UI) notePromptRow(id, label, line string, off bool) {
	if u.promptRowsAt != u.frameN {
		u.promptRowsAt, u.promptRows = u.frameN, u.promptRows[:0]
	}
	u.promptRows = append(u.promptRows, promptDrawn{ID: id, Label: label, Line: line, Off: off})
}

func (u *UI) barCard(caller core.ID) (core.ApprovalCard, bool) {
	for i := len(u.state.Approvals) - 1; i >= 0; i-- {
		if c := &u.state.Approvals[i]; c.Caller == caller && !heldAsk(c) {
			return *c, true
		}
	}
	return core.ApprovalCard{}, false
}

const promptShare = 72

const promptNarrow unit.Dp = 560

func (u *UI) promptUnderBar(gtx layout.Context, caller core.ID) layout.Dimensions {
	home := promptHomeOf(caller)
	head := home == promptColumn || gtx.Constraints.Max.X < gtx.Dp(promptNarrow)
	if home == promptPane {
		gtx.Constraints.Max.Y = gtx.Constraints.Max.Y * promptShare / 100
	}
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			fillRect(gtx, gtx.Constraints.Min, theme.SurfaceRaised)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			left := theme.Pad + 4 + theme.IconInline + theme.PadSmall + 2
			if home == promptColumn {
				left = theme.Pad + 4
			}
			dims := layout.Inset{Left: left, Right: theme.Pad, Top: theme.PadSmall + 2, Bottom: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.prompt(gtx, caller, home, head)
			})
			dims.Size.X = gtx.Constraints.Max.X
			return dims
		},
	)
}

func (u *UI) openPermissions(c core.OpenPermissions) {
	u.permissionsTarget = c
	if c.SpaceID == "" {
		u.openSettingsPermissions(c)
		return
	}
	sp, ok := u.state.Space(c.SpaceID)
	if !ok {
		return
	}
	u.openSpaceSettingsOn(sp, spaceTabMCP)
	f := &u.dialog.mcp
	f.load(u.state, sp)
	f.perms.land = permLanding{pending: true, server: c.Server, tool: c.Tool, read: c.Read}
	f.perms.picked, f.perms.task = true, c.Task
}
