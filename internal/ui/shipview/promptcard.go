package shipview

import (
	"image"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const promptUndelivered = 3 * time.Second

func (u *ShipView) Prompt(gtx layout.Context, caller core.ID, home uiview.PromptHome) layout.Dimensions {
	p, ok := u.PromptOf(caller, home, gtx.Now)
	if !ok {
		return layout.Dimensions{}
	}
	u.promptLand(gtx, p)
	if p.St.TakeKeys {
		p.St.TakeKeys, p.St.Sel = false, 0
		gtx.Execute(key.FocusCmd{Tag: &p.St.Tag})
	}
	u.promptInput(gtx, p)
	p.Much = p.W.MuchOf(p.A)
	p.Rungs = u.State().Ladder(p.A.Ref, p.Much)
	if len(p.Group) > 0 {
		u.promptGroupRungs(p)
	}
	if w := gtx.Dp(uiview.AskMaxWidth); gtx.Constraints.Max.X > w {
		gtx.Constraints.Max.X = w
	}
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	gtx.Constraints.Min.Y = 0
	a := u.promptSheet(gtx, p)
	noting := p.A.Ref.Kind == core.AskHeld && u.NoteHere(p.A.Card, "card")
	if noting {
		a.No, a.Yes, a.More, a.Dots = asksheet.Button{}, asksheet.Button{}, nil, nil
	}
	w := p.W
	undelivered := !noting && w.Sent != nil && (w.Refused != "" || p.Now.Sub(w.SentAt) >= promptUndelivered)
	var underC op.CallOp
	underH := 0
	if noting || undelivered {
		m := op.Record(gtx.Ops)
		g := gtx
		g.Constraints.Max.Y = 1 << 20
		d := layout.Inset{Top: theme.Pad}.Layout(g, func(gtx layout.Context) layout.Dimensions {
			if noting {
				return u.LayoutComposer(gtx, core.Worktree{})
			}
			return u.promptUndelivered(gtx, p)
		})
		underC, underH = m.Stop(), d.Size.Y
	}
	dims := u.Area(p.Id, func(gtx layout.Context) layout.Dimensions {
		g := gtx
		g.Constraints.Max.Y = max(gtx.Constraints.Max.Y-underH, 0)
		d, press := w.Sheet.Layout(u.MenusOf(), g, &a)
		u.promptSheetPress(gtx, p, press)
		if underH > 0 {
			st := op.Offset(image.Pt(0, d.Size.Y)).Push(gtx.Ops)
			underC.Add(gtx.Ops)
			st.Pop()
			d.Size.Y += underH
		}
		return d
	})(gtx)
	u.AddAskShrink(w.Sheet.Shrink)
	area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &p.St.Tag)
	pass.Pop()
	area.Pop()
	return dims
}

func (u *ShipView) promptInput(gtx layout.Context, p *uiview.PromptDraw) {
	w := p.W
	u.promptKeys(gtx, p)
	if w.Retry.Clicked(gtx) && w.Sent != nil && !p.PressDeaf {
		u.Sink().Push(w.Sent)
		w.SentAt = p.Now
		u.WakeAt(p.Now.Add(promptUndelivered))
	}
	if len(p.Group) > 0 {
		u.promptGroupInput(gtx, p)
	} else {
		for i, m := range p.Muchs() {
			if i < len(w.Much) && w.Much[i].Clicked(gtx) && p.A.Ref.Kind == core.AskRead {
				p.PickMuch(m)
			}
		}
	}
	u.promptArgEdits(gtx, p)
}

func (u *ShipView) promptKeys(gtx layout.Context, p *uiview.PromptDraw) {
	st := p.St
	if st.Filters == nil {
		st.Filters = []event.Filter{key.FocusFilter{Target: &st.Tag}}
		for _, n := range []key.Name{"1", "2", "3", "4", key.NameUpArrow, key.NameDownArrow, key.NameLeftArrow, key.NameRightArrow, key.NameEscape, key.NameEnter} {
			st.Filters = append(st.Filters, key.Filter{Focus: &st.Tag, Name: n})
		}
		st.Filters = append(st.Filters, key.Filter{Focus: &st.Tag, Name: key.NameReturn, Optional: keymap.Shortcut()})
	}
	for {
		ev, ok := gtx.Event(st.Filters...)
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok {
			u.promptKey(p, e)
		}
	}
	home := uiview.PromptKey{Caller: p.Caller, Home: p.Home}
	for _, e := range u.ShipAskRingKeys(home) {
		if !u.ShipAskRing(home) {
			break
		}
		u.promptKey(p, e)
	}
}

func (u *ShipView) promptKey(p *uiview.PromptDraw, e key.Event) {
	st := p.St
	if e.State != key.Press {
		return
	}
	if e.Repeat && (e.Name == key.NameReturn || e.Name == key.NameEnter || e.Name >= "1" && e.Name <= "4") {
		return
	}
	read := p.A.Ref.Kind == core.AskRead
	switch e.Name {
	case "1", "2", "3", "4":
		u.SetKeyAnswered(e.Name)
		i := int(e.Name[0] - '1')
		st.OnMuch = false
		if i < len(p.Rungs) && u.PromptAllow(p, p.Rungs[i].Scope) {
			st.Sel = i
		}
	case key.NameLeftArrow, key.NameRightArrow:
		d := 1
		if e.Name == key.NameLeftArrow {
			d = -1
		}
		switch {
		case st.OnMuch && len(p.Group) > 0:
			u.stepGroupMuch(p, d)
		case st.OnMuch:
			p.PickMuch(p.MuchStep(d))
		default:
			if d > 0 {
				st.Sel = 0
			} else {
				st.Sel = len(p.Rungs)
			}
		}
	case key.NameUpArrow:
		st.OnMuch = read
	case key.NameDownArrow:
		st.OnMuch = false
	case key.NameEscape:
		st.OnMuch = false
		u.PromptGiveKeysBack(p.Caller)
	case key.NameReturn, key.NameEnter:
		u.SetKeyAnswered(e.Name)
		switch {
		case e.Modifiers.Contain(keymap.Shortcut()):
			if !p.Leaks {
				u.PromptAllow(p, core.ScopeOnce)
			}
		case st.OnMuch:
			st.OnMuch = false
		case st.Sel == len(p.Rungs):
			u.promptRefuse(p, false)
		case st.Sel < len(p.Rungs):
			u.PromptAllow(p, p.Rungs[st.Sel].Scope)
		}
	}
}

func (u *ShipView) AskHeadOf(a uiview.PromptAsk, group []uiview.PromptAsk) string {
	p := &uiview.PromptDraw{A: a, Group: group}
	return u.promptTitle(p)
}

func (u *ShipView) promptWhyWords(p *uiview.PromptDraw) string {
	if len(p.Group) > 0 {
		return ""
	}
	because := func(why string) string {
		why = strings.TrimSuffix(strings.TrimSpace(why), ".")
		if why == "" {
			return ""
		}
		if strings.HasPrefix(strings.ToLower(why), "asks") {
			return kit.LowerFirst(why)
		}
		return "asks because " + why
	}
	switch p.A.Ref.Kind {
	case core.AskHeld:
		return because(strings.TrimPrefix(u.McpWhyAsks(p.A.Card, p.A.Card.Items[0]), "Asks: "))
	case core.AskClaude:
		x := p.A.Ask
		if forwardAsk(p) {
			return ""
		}
		why := because(kit.CmpOr(x.Asks, "its server doesn't mark it read-only"))
		if x.Why != "" {
			why += "; " + strings.TrimSuffix(x.Why, ".")
		}
		return why
	}
	if p.Leaks {
		return ""
	}
	return because(kit.CmpOr(p.A.Read.Asks, u.State().GitHubAskWhy(p.A.Read)))
}

func (u *ShipView) promptArgsOf(p *uiview.PromptDraw) (args [][2]string) {
	switch p.A.Ref.Kind {
	case core.AskHeld:
		it := p.A.Card.Items[0]
		for _, f := range u.McpFieldsOf(it) {
			args = append(args, [2]string{f.Label, it.Param(f.Key)})
		}
	case core.AskClaude:
		for _, f := range p.A.Ask.Fields {
			args = append(args, [2]string{f.Name, f.Value})
		}
		if len(p.A.Ask.Fields) == 0 && p.A.Ask.Args != "" {
			for _, line := range strings.Split(p.A.Ask.Args, "\n") {
				name, value, _ := strings.Cut(line, ": ")
				args = append(args, [2]string{name, value})
			}
		}
	case core.AskRead:
		for _, line := range strings.Split(p.A.Read.Args, "\n") {
			if name, value, ok := strings.Cut(line, ": "); ok {
				args = append(args, [2]string{name, value})
			}
		}
	}
	return args
}

func promptRungID(p *uiview.PromptDraw, r core.Rung) string { return p.Id + ":rung:" + string(r.Scope) }

func (u *ShipView) promptLineOf(p *uiview.PromptDraw, i int) string {
	if i >= len(p.Rungs) {
		return p.No.Words
	}
	r := p.Rungs[i]
	switch {
	case r.Why != "":
		return Sentence(r.Why)
	case p.Blocked != "":
		return Sentence(p.Blocked)
	}
	line := r.Words.Line()
	if i > 0 {
		not := ""
		if s, ok := p.Rung(core.ScopeSession); ok {
			not = s.Words.Not
		} else if len(p.Rungs) > 1 {
			not = p.Rungs[1].Words.Not
		}
		if not != "" {
			line += " " + Sentence(not)
		}
	}
	return line
}

func (u *ShipView) promptUndelivered(gtx layout.Context, p *uiview.PromptDraw) layout.Dimensions {
	words := p.W.SentAs + " was not delivered: " + u.promptAgent(p.A.Ref) + "'s call hasn't taken it. Nothing ran; the call still waits."
	if p.W.Refused != "" {
		words = p.W.SentAs + " was not delivered: " + strings.TrimSuffix(p.W.Refused, ".") + ". Nothing ran."
	}
	u.NotePromptRow(p.Id+":undelivered", "", words, false)
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Danger, words)
			l.MaxLines = 2
			return u.Area(p.Id+":undelivered", l.Layout)(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &p.W.Retry, p.Id+":retry", "Retry", false)
			})
		}),
	)
}
