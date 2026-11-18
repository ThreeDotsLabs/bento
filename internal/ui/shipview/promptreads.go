package shipview

import (
	"slices"
	"strings"

	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const readsKind core.AskKind = "reads"

func (u *ShipView) ReadGroupOf(st *uiview.PromptState, a uiview.PromptAsk) []uiview.PromptAsk {
	if a.Ref.Kind != core.AskRead {
		return nil
	}
	group := u.State().ReadGroup(a.Read.ID)
	if len(group) < 2 || st.Split[group[0].ID] {
		return nil
	}
	out := make([]uiview.PromptAsk, len(group))
	for i, r := range group {
		out[i] = uiview.PromptAsk{Ref: core.AskRef{Kind: core.AskRead, ID: r.ID}, At: r.At, Read: r}
	}
	return out
}

func (u *ShipView) promptGroup(p *uiview.PromptDraw) {
	p.Group = u.ReadGroupOf(p.St, p.A)
	if len(p.Group) == 0 {
		return
	}
	first := p.Group[0].Ref.ID
	p.Id = "prompt:reads:" + string(first)
	p.W = u.PromptWidgetsOf(core.AskRef{Kind: readsKind, ID: first})
	p.Leaks = slices.ContainsFunc(p.Group, uiview.PromptLeaks)
	p.No, _ = u.State().ReadsRefusal(p.GroupRefs())
	u.promptGroupRungs(p)
}

func (u *ShipView) promptGroupRungs(p *uiview.PromptDraw) {
	p.GroupMuch = p.GroupMuch[:0]
	for _, m := range p.Group {
		p.GroupMuch = append(p.GroupMuch, u.PromptWidgetsOf(m.Ref).MuchOf(m))
	}
	refs, muchs := u.tickedReads(p)
	p.Rungs = u.State().ReadsLadder(refs, muchs)
}

func (u *ShipView) tickedReads(p *uiview.PromptDraw) ([]core.AskRef, []core.ReadMuch) {
	var refs []core.AskRef
	var muchs []core.ReadMuch
	for i, m := range p.Group {
		if u.readTicked(m) {
			refs, muchs = append(refs, m.Ref), append(muchs, p.GroupMuch[i])
		}
	}
	if len(refs) == 0 {
		return p.GroupRefs(), p.GroupMuch
	}
	return refs, muchs
}

func (u *ShipView) memberDraw(p *uiview.PromptDraw, m uiview.PromptAsk) *uiview.PromptDraw {
	w := u.PromptWidgetsOf(m.Ref)
	return &uiview.PromptDraw{Home: p.Home, Caller: p.Caller, A: m, St: p.St, W: w, Id: uiview.PromptID(m.Ref), Much: w.MuchOf(m), Now: p.Now}
}

func (u *ShipView) answerReads(p *uiview.PromptDraw, allow bool, scope core.GrantScope) {
	var c core.AnswerReads
	for i, m := range p.Group {
		if !u.readTicked(m) {
			continue
		}
		x := core.AnswerAsk{Ask: m.Ref, Allow: allow, Home: p.Home.AnswerHome(), At: p.Now}
		if allow {
			x.Scope, x.Much = scope, p.GroupMuch[i]
		}
		c.Answers = append(c.Answers, x)
	}
	u.Sink().Push(c)
	p.W.Sent = c
}

func (u *ShipView) promptGroupHead(group []uiview.PromptAsk) string {
	return u.promptWho(group[0].Ref) + " wants to read on GitHub: " + uiview.AndWords(uiview.GroupObjects(group))
}

func (u *ShipView) promptGroupAsked(p *uiview.PromptDraw) string {
	var tools []string
	for _, m := range p.Group {
		if m.Read.Tool != "" && !slices.Contains(tools, m.Read.Tool) {
			tools = append(tools, m.Read.Tool)
		}
	}
	asked := kit.Plural(len(p.Group), "call", "calls") + " asked together"
	if len(tools) > 0 {
		asked += " with " + strings.Join(tools, ", ")
	}
	if ago := u.AskedAgo(p.Group[0].At); ago != "" {
		asked += strings.TrimPrefix(ago, "asked")
	}
	return asked
}

func (u *ShipView) promptGroupInput(gtx layout.Context, p *uiview.PromptDraw) {
	for _, m := range p.Group {
		sub := u.memberDraw(p, m)
		for i, mu := range sub.Muchs() {
			if i < len(sub.W.Much) && sub.W.Much[i].Clicked(gtx) {
				sub.PickMuch(mu)
			}
		}
	}
}

func (u *ShipView) answerEach(p *uiview.PromptDraw) {
	if p.St.Split == nil {
		p.St.Split = map[core.ID]bool{}
	}
	p.St.Split[p.Group[0].Ref.ID] = true
	if p.Keys {
		u.PromptGiveKeysBack(p.Caller)
	}
	u.WakeAt(p.Now)
}

func (u *ShipView) stepGroupMuch(p *uiview.PromptDraw, d int) {
	for _, m := range p.Group {
		sub := u.memberDraw(p, m)
		sub.PickMuch(sub.MuchStep(d))
	}
}
