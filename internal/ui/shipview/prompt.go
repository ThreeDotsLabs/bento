package shipview

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *ShipView) PromptStateOf(caller core.ID, home uiview.PromptHome) *uiview.PromptState {
	k := uiview.PromptKey{Caller: caller, Home: home}
	if u.PromptStates == nil {
		u.PromptStates = map[uiview.PromptKey]*uiview.PromptState{}
	}
	st := u.PromptStates[k]
	if st == nil {
		if len(u.PromptStates) > 64 {
			for k, x := range u.PromptStates {
				if x.Seen+600 < u.FrameN() && x.ShownFrame+600 < u.FrameN() {
					delete(u.PromptStates, k)
				}
			}
		}
		st = &uiview.PromptState{}
		u.PromptStates[k] = st
	}
	return st
}

func (u *ShipView) PromptWidgetsOf(ref core.AskRef) *uiview.PromptWidgets {
	if u.PromptWs == nil {
		u.PromptWs = map[core.AskRef]*uiview.PromptWidgets{}
	}
	w := u.PromptWs[ref]
	if w == nil {
		w = &uiview.PromptWidgets{}
		u.PromptWs[ref] = w
	}
	if len(u.PromptWs) > 64 {
		for k, x := range u.PromptWs {
			if x.Frame+600 < u.FrameN() && k != ref {
				delete(u.PromptWs, k)
			}
		}
	}
	w.Frame = u.FrameN()
	return w
}

func (u *ShipView) PromptSee(caller core.ID, home uiview.PromptHome) {
	st := u.PromptStateOf(caller, home)
	if st.Seen != u.FrameN() {
		st.OnScreen = st.Seen+1 == u.FrameN()
		st.Seen = u.FrameN()
	}
}

func (u *ShipView) PromptCount(caller core.ID) int {
	n := 0
	for i := range u.State().Approvals {
		if c := &u.State().Approvals[i]; c.Caller == caller && uiview.HeldAsk(c) {
			n++
		}
	}
	for i := range u.State().MCP.Asks {
		if x := &u.State().MCP.Asks[i]; x.Caller == caller && x.Answered == "" {
			n++
		}
	}
	for i := range u.State().MCP.GitHubReads {
		if u.State().MCP.GitHubReads[i].Caller == caller {
			n++
		}
	}
	return n
}

func (u *ShipView) CollectAsks(caller core.ID, out []uiview.PromptAsk) []uiview.PromptAsk {
	for i := range u.State().Approvals {
		if c := &u.State().Approvals[i]; c.Caller == caller && uiview.HeldAsk(c) {
			out = append(out, uiview.PromptAsk{Ref: core.AskRef{Kind: core.AskHeld, ID: c.ID}, At: c.Created, Card: *c})
		}
	}
	for _, x := range u.State().MCP.Asks {
		if x.Caller == caller && x.Answered == "" {
			out = append(out, uiview.PromptAsk{Ref: core.AskRef{Kind: core.AskClaude, ID: x.ID}, At: x.At, Ask: x})
		}
	}
	for _, r := range u.State().MCP.GitHubReads {
		if r.Caller == caller {
			out = append(out, uiview.PromptAsk{Ref: core.AskRef{Kind: core.AskRead, ID: r.ID}, At: r.At, Read: r})
		}
	}
	slices.SortStableFunc(out, func(a, b uiview.PromptAsk) int { return a.At.Compare(b.At) })
	return out
}

func (u *ShipView) PromptFront(caller core.ID, home uiview.PromptHome) (*uiview.PromptState, uiview.PromptAsk, bool) {
	st := u.PromptStateOf(caller, home)
	st.Asks = u.CollectAsks(caller, st.Asks[:0])
	if len(st.Asks) == 0 {
		return st, uiview.PromptAsk{}, false
	}
	if st.Front.ID != "" {
		for _, a := range st.Asks {
			if a.Ref == st.Front {
				return st, a, true
			}
		}
		st.Front = core.AskRef{}
	}
	return st, st.Asks[0], true
}

func (u *ShipView) promptWho(ref core.AskRef) string {
	sub, ok := u.State().AskSubjectOf(ref)
	if !ok {
		return "The agent"
	}
	who := sub.Agent
	if sub.Worktree != "" {
		who += " in " + sub.Worktree
	}
	if strings.HasPrefix(who, "the ") {
		who = uiview.Capitalise(who)
	}
	return who
}

func (u *ShipView) PromptOf(caller core.ID, home uiview.PromptHome, now time.Time) (*uiview.PromptDraw, bool) {
	st, a, ok := u.PromptFront(caller, home)
	if !ok {
		return nil, false
	}
	w := u.PromptWidgetsOf(a.Ref)
	p := &uiview.PromptDraw{Home: home, Caller: caller, A: a, St: st, W: w, Id: uiview.PromptID(a.Ref), Now: now, Leaks: uiview.PromptLeaks(a)}
	p.Much = w.MuchOf(a)
	p.Rungs = u.State().Ladder(a.Ref, p.Much)
	p.No, _ = u.State().RefusalOf(a.Ref)
	if a.Ref.Kind == core.AskHeld {
		p.Blocked = a.Card.Blocked()
	}
	if home != uiview.PromptOverview {
		p.Typed = u.ShipTermLineTyped(caller)
	}
	u.promptGroup(p)
	return p, true
}

func (u *ShipView) promptLand(gtx layout.Context, p *uiview.PromptDraw) {
	st := p.St
	if st.Shown != p.A.Ref || st.ShownFrame+1 < u.FrameN() {
		if st.OnScreen {
			st.Landed = gtx.Now
		}
		if st.Shown != p.A.Ref && st.Shown.ID != "" && gtx.Focused(&st.Tag) {
			u.PromptGiveKeysBack(p.Caller)
		}
		st.Sel = 0
	}
	st.Shown, st.ShownFrame = p.A.Ref, u.FrameN()
	if held, until := uiview.JustCame(st.Landed, gtx.Now); held {
		p.Deaf = true
		u.WakeAt(until)
	}
	if held, until := uiview.JustCameForPress(st.Landed, gtx.Now); held {
		p.PressDeaf = true
		u.WakeAt(until)
	}
	if u.ShipAskDeaf(uiview.PromptKey{Caller: p.Caller, Home: p.Home}, gtx.Now) {
		p.Deaf = true
	}
	if u.ShipAskPressDeaf(uiview.PromptKey{Caller: p.Caller, Home: p.Home}, gtx.Now) {
		p.PressDeaf = true
	}
	p.Keys = gtx.Focused(&st.Tag) || u.ShipAskRing(uiview.PromptKey{Caller: p.Caller, Home: p.Home})
}

func (u *ShipView) PromptGiveKeysBack(caller core.ID) { u.ShipTermRefocus(caller) }

func (u *ShipView) PromptAllow(p *uiview.PromptDraw, scope core.GrantScope) bool {
	r, ok := p.Rung(scope)
	if !ok || r.Why != "" || p.Silent() || p.Blocked != "" {
		return false
	}
	label := r.Label
	if len(p.Group) > 0 {
		u.answerReads(p, true, scope)
		u.promptAnswered(p, label)
		return true
	}
	answer := core.AnswerAsk{Ask: p.A.Ref, Allow: true, Scope: scope, Much: p.Much, Home: p.Home.AnswerHome(), At: p.Now}
	if forwardAsk(p) {
		if u.forwardOff(p, scope) != "" {
			return false
		}
		_, answer.MacPort, _ = u.forwardField(p)
	}
	u.promptSend(p, label, answer)
	return true
}

func (u *ShipView) promptSend(p *uiview.PromptDraw, label string, c core.Command) {
	u.Sink().Push(c)
	p.W.Sent = c
	u.promptAnswered(p, label)
}

func (u *ShipView) promptRefuse(p *uiview.PromptDraw, off bool) bool {
	if p.Silent() || off && p.No.Off.Why != "" || u.State().WaitsFor(p.A.Ref) != "" {
		return false
	}
	label := "Don't Allow"
	if off {
		label = p.No.Off.Label
	}
	if len(p.Group) > 0 {
		u.answerReads(p, false, "")
		u.promptAnswered(p, label)
		return true
	}
	u.promptSend(p, label, core.AnswerAsk{Ask: p.A.Ref, Off: off, Home: p.Home.AnswerHome(), At: p.Now})
	return true
}

func (u *ShipView) promptAnswered(p *uiview.PromptDraw, label string) {
	if p.Keys {
		u.ShipAskAnsweredOnKeys(uiview.PromptKey{Caller: p.Caller, Home: p.Home}, p.Now)
		u.PromptGiveKeysBack(p.Caller)
	}
	p.St.Answered = true
	p.W.SentAt, p.W.SentAs, p.W.Refused = p.Now, label, ""
	u.WakeAt(p.Now)
	u.WakeAt(p.Now.Add(promptUndelivered))
}

func (u *ShipView) PromptAllowOnce(caller core.ID, home uiview.PromptHome) bool {
	p, ok := u.PromptOf(caller, home, u.Now())
	if !ok || p.Leaks {
		return false
	}
	st := p.St
	if u.ShipAskDeaf(uiview.PromptKey{Caller: caller, Home: home}, u.Now()) {
		return true
	}
	p.Keys = u.ShipAskRing(uiview.PromptKey{Caller: caller, Home: home})
	if held, _ := uiview.JustCame(st.Landed, u.Now()); held {
		return true
	}
	return u.PromptAllow(p, core.ScopeOnce) || p.Blocked != ""
}

func (u *ShipView) promptShown(caller core.ID, home uiview.PromptHome) (*uiview.PromptState, bool) {
	st := u.PromptStates[uiview.PromptKey{Caller: caller, Home: home}]
	if st == nil || st.ShownFrame+1 < u.FrameN() || st.Shown.ID == "" {
		return nil, false
	}
	return st, true
}

func (u *ShipView) PromptTakeKeys(gtx layout.Context, caller core.ID) bool {
	st, ok := u.promptShown(caller, uiview.PromptHomeOf(caller))
	if !ok {
		return false
	}
	st.Sel = 0
	gtx.Execute(key.FocusCmd{Tag: &st.Tag})
	u.WakeAt(gtx.Now)
	return true
}

func (u *ShipView) promptAsked(p *uiview.PromptDraw) string {
	if len(p.Group) > 0 {
		return u.promptGroupAsked(p)
	}
	agent := u.promptAgent(p.A.Ref)
	switch p.A.Ref.Kind {
	case core.AskHeld:
		gone := ""
		if p.A.Card.Away {
			gone = "its call ended: your answer goes to " + agent + " as a message"
		}
		return uiview.JoinNonEmpty(" · ", u.AskedAgo(p.A.At), gone)
	case core.AskClaude:
		if p.A.Ask.Server == core.BentoServer && (p.A.Ask.Tool == core.ReadTerminalTool || p.A.Ask.Tool == core.ReadTerminalWindowTool) {
			return u.AskedAgo(p.A.At)
		}
		return uiview.JoinNonEmpty(" · ", u.AskedAgo(p.A.At), agent+"'s terminal asks the same: either answer counts")
	}
	asked := "asked"
	if p.A.Read.Tool != "" {
		asked += " with " + p.A.Read.Tool
	}
	if ago := u.AskedAgo(p.A.At); ago != "" {
		asked += strings.TrimPrefix(ago, "asked")
	}
	facts := uiview.ReadFacts(p.A.Read)
	if p.A.Read.Leaks() {
		facts = uiview.LeakWords(p.A.Read)
	}
	return uiview.JoinNonEmpty(" · ", asked, facts, u.CallGoneWords(p.A.Read))
}

func (u *ShipView) promptAgent(ref core.AskRef) string {
	if sub, ok := u.State().AskSubjectOf(ref); ok {
		return sub.Agent
	}
	return "the agent"
}

func (u *ShipView) promptWhyPage(p *uiview.PromptDraw) (string, core.OpenPermissions) {
	sub, ok := u.State().AskSubjectOf(p.A.Ref)
	if !ok || sub.SpaceID == "" {
		return "", core.OpenPermissions{}
	}
	open := core.OpenPermissions{SpaceID: sub.SpaceID, Server: sub.Server, Tool: sub.Tool}
	if sub.Read != nil {
		open = core.OpenPermissions{SpaceID: sub.SpaceID, Read: &core.GitHubGrant{Repo: sub.Read.Repo, Area: sub.Read.Area}}
	}
	return core.PermissionsPage(sub.Space), open
}

func (u *ShipView) promptMuch(gtx layout.Context, p *uiview.PromptDraw) layout.Dimensions {
	return u.promptMuchIn(gtx, p, true)
}

func (u *ShipView) promptMuchIn(gtx layout.Context, p *uiview.PromptDraw, label bool) layout.Dimensions {
	r := p.A.Read
	ms := p.Muchs()
	labels, ids := make([]string, len(ms)), make([]string, len(ms))
	btns := make([]*widget.Clickable, len(ms))
	on := 0
	for i, m := range ms {
		btns[i], ids[i] = &p.W.Much[i], string(m)
		if ids[i] == "" {
			ids[i] = "area"
		}
		switch m {
		case core.MuchObject:
			labels[i] = "Only #" + strconv.Itoa(r.Number)
		case core.MuchArea:
			labels[i] = r.Area.Label() + " of " + r.Repo
			if r.Across() {
				labels[i] = uiview.UpperFirst(r.Noun()) + " searches"
			}
			if gtx.Constraints.Max.X < gtx.Dp(promptNarrow) {
				labels[i] = r.Area.Label()
			}
		case core.MuchRepo:
			labels[i] = "Everything in it"
			if r.Across() {
				labels[i] = "Every search"
			}
		}
		if m == p.Much {
			on = i
		}
	}
	p.W.MuchPointed = -1
	look := uiview.SegLookOf(kit.ButtonSmall)
	segH := u.SegHeight(gtx, look)
	id := p.Id + ":much"
	children := make([]layout.FlexChild, len(btns))
	for i := range btns {
		children[i] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if p.W.MuchHover[i].Update(gtx.Source) {
				p.W.MuchPointed = i
			}
			return u.TextTip(gtx, id+":"+ids[i], muchLine(r, ms[i]), func(gtx layout.Context) layout.Dimensions {
				dims := u.Segment(gtx, look, segH, id, btns, labels, ids, i, on)
				pass := pointer.PassOp{}.Push(gtx.Ops)
				area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
				p.W.MuchHover[i].Add(gtx.Ops)
				area.Pop()
				pass.Pop()
				return dims
			})
		})
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !label {
				return layout.Dimensions{}
			}
			gtx.Constraints.Min.X = gtx.Dp(58)
			return layout.Inset{Right: theme.Pad}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "How much").Layout)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return u.SegTrackOf(gtx, look, id, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
			})
		}),
	)
}

func muchLine(r core.GitHubRead, much core.ReadMuch) string {
	return "This session, the space and everywhere then cover " + core.ReadMuchWords(r, much) + "."
}

func Sentence(s string) string {
	if s == "" {
		return s
	}
	first, _, _ := strings.Cut(s, " ")
	switch strings.ToLower(first) {
	case "a", "an", "the", "every", "everywhere", "only", "it", "it's", "none", "no", "this", "wider", "asks", "nothing":
		s = uiview.Capitalise(s)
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

type PromptDrawn struct {
	ID, Label, Line string
	Off             bool
}

func (u *ShipView) BarCard(caller core.ID) (core.ApprovalCard, bool) {
	for i := len(u.State().Approvals) - 1; i >= 0; i-- {
		if c := &u.State().Approvals[i]; c.Caller == caller && !uiview.HeldAsk(c) {
			return *c, true
		}
	}
	return core.ApprovalCard{}, false
}

const promptNarrow unit.Dp = 560

func (u *ShipView) NoteRefused(cmd core.Command, err error) {
	if err == nil {
		return
	}
	var ref core.AskRef
	switch c := cmd.(type) {
	case core.AnswerAsk:
		ref = c.Ask
	case core.AnswerReads:
		if len(c.Answers) == 0 {
			return
		}
		ref = core.AskRef{Kind: readsKind, ID: c.Answers[0].Ask.ID}
	default:
		return
	}
	w := u.PromptWidgetsOf(ref)
	if w.Sent != nil {
		w.Refused = err.Error()
		u.WakeAt(u.Now())
	}
}
