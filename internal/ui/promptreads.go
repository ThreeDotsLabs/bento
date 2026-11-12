package ui

import (
	"slices"
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const readsKind core.AskKind = "reads"

func (u *UI) readGroupOf(st *promptState, a promptAsk) []promptAsk {
	if a.ref.Kind != core.AskRead {
		return nil
	}
	group := u.state.ReadGroup(a.read.ID)
	if len(group) < 2 || st.split[group[0].ID] {
		return nil
	}
	out := make([]promptAsk, len(group))
	for i, r := range group {
		out[i] = promptAsk{ref: core.AskRef{Kind: core.AskRead, ID: r.ID}, at: r.At, read: r}
	}
	return out
}

func (u *UI) promptGroup(p *promptDraw) {
	p.group = u.readGroupOf(p.st, p.a)
	if len(p.group) == 0 {
		return
	}
	first := p.group[0].ref.ID
	p.id = "prompt:reads:" + string(first)
	p.w = u.promptWidgetsOf(core.AskRef{Kind: readsKind, ID: first})
	p.leaks = slices.ContainsFunc(p.group, promptLeaks)
	p.no, _ = u.state.ReadsRefusal(p.groupRefs())
	u.promptGroupRungs(p)
}

func (u *UI) promptGroupRungs(p *promptDraw) {
	p.groupMuch = p.groupMuch[:0]
	for _, m := range p.group {
		p.groupMuch = append(p.groupMuch, u.promptWidgetsOf(m.ref).muchOf(m))
	}
	p.rungs = u.state.ReadsLadder(p.groupRefs(), p.groupMuch)
}

func (p *promptDraw) groupRefs() []core.AskRef {
	refs := make([]core.AskRef, len(p.group))
	for i, m := range p.group {
		refs[i] = m.ref
	}
	return refs
}

func (p *promptDraw) inGroup(ref core.AskRef) bool {
	return slices.ContainsFunc(p.group, func(m promptAsk) bool { return m.ref == ref })
}

func (u *UI) memberDraw(p *promptDraw, m promptAsk) *promptDraw {
	w := u.promptWidgetsOf(m.ref)
	return &promptDraw{home: p.home, caller: p.caller, a: m, st: p.st, w: w, id: promptID(m.ref), much: w.muchOf(m), now: p.now}
}

func (u *UI) answerReads(p *promptDraw, allow bool, scope core.GrantScope) {
	var c core.AnswerReads
	for i, m := range p.group {
		x := core.AnswerAsk{Ask: m.ref, Allow: allow, Home: p.home.answerHome(), At: p.now}
		if allow {
			x.Scope, x.Much = scope, p.groupMuch[i]
		}
		c.Answers = append(c.Answers, x)
	}
	u.sink.Push(c)
}

func groupObjects(group []promptAsk) []string {
	out := make([]string, len(group))
	for i, m := range group {
		out[i] = m.read.Object()
	}
	return out
}

func (u *UI) promptGroupHead(group []promptAsk) string {
	return u.promptWho(group[0].ref) + " wants to read on GitHub: " + andWords(groupObjects(group))
}

func (u *UI) promptGroupTitle(group []promptAsk) string {
	return joinNonEmpty(" · ", plural(len(group), "read", "reads")+" on GitHub", u.askedAgo(group[0].at))
}

func (u *UI) promptGroupAsked(p *promptDraw) string {
	var tools []string
	for _, m := range p.group {
		if m.read.Tool != "" && !slices.Contains(tools, m.read.Tool) {
			tools = append(tools, m.read.Tool)
		}
	}
	asked := plural(len(p.group), "call", "calls") + " asked together"
	if len(tools) > 0 {
		asked += " with " + strings.Join(tools, ", ")
	}
	if ago := u.askedAgo(p.group[0].at); ago != "" {
		asked += strings.TrimPrefix(ago, "asked")
	}
	return asked
}

func (u *UI) promptReadsList(gtx layout.Context, p *promptDraw) layout.Dimensions {
	var rows []layout.FlexChild
	for i, m := range p.group {
		sub := u.memberDraw(p, m)
		sub.much = p.groupMuch[i]
		id := p.id + ":read:" + string(m.ref.ID)
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			top := theme.Pad
			if i == 0 {
				top = theme.PadSmall
			}
			return layout.Inset{Top: top}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				var args []string
				for _, line := range strings.Split(m.read.Args, "\n") {
					if line != "" {
						args = append(args, line)
					}
				}
				call := joinNonEmpty(" · ", m.read.Tool, strings.Join(args, " · "))
				why := "Asks: " + cmpOr(m.read.Asks, u.state.GitHubAskWhy(m.read)) + "."
				return u.area(id, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.area(id+":what", u.label(theme.FontUIMedium, theme.TextSize, theme.Text, upperFirst(m.read.Object())).Layout)(gtx)
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if call == "" {
								return layout.Dimensions{}
							}
							return layout.Inset{Top: 2}.Layout(gtx, u.area(id+":call", u.label(theme.FontMono, theme.TextSizeNote, theme.TextDim, call).Layout))
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							ink := theme.TextDim
							if m.read.Leaks() {
								ink = sbAmber()
								why = leakWords(m.read)
							}
							return layout.Inset{Top: 2}.Layout(gtx, u.area(id+":why", u.noteColour(why, ink)))
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.promptMuch(gtx, sub) })
						}),
					)
				})(gtx)
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (u *UI) promptGroupInput(gtx layout.Context, p *promptDraw) {
	for _, m := range p.group {
		sub := u.memberDraw(p, m)
		for i, mu := range sub.muchs() {
			if i < len(sub.w.much) && sub.w.much[i].Clicked(gtx) {
				sub.pickMuch(mu)
			}
		}
	}
	if p.w.each.Clicked(gtx) {
		u.answerEach(p)
	}
}

func (u *UI) answerEach(p *promptDraw) {
	if p.st.split == nil {
		p.st.split = map[core.ID]bool{}
	}
	p.st.split[p.group[0].ref.ID] = true
	if p.keys {
		u.promptGiveKeysBack(p.caller)
	}
	u.wakeAt(p.now)
}

func (u *UI) stepGroupMuch(p *promptDraw, d int) {
	for _, m := range p.group {
		sub := u.memberDraw(p, m)
		sub.pickMuch(sub.muchStep(d))
	}
}
