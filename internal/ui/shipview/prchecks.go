package shipview

import (
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type checkList struct {
	key   string
	check string
	folds string
}

var (
	prCheckList   = checkList{key: "pr", check: "pr-check", folds: "pr-checks"}
	mainCheckList = checkList{key: "main", check: "pr-merge-check", folds: "pr-merge-checks"}
)

var checkSections = []struct{ word, outcome string }{{"passed", "SUCCESS"}, {"skipped", ""}, {"cancelled", "CANCELLED"}}

const checkTreeIndent = theme.IconChevron + theme.PadSmall

func (v *mergeBox) foldOpen(key string, byDefault bool) bool {
	if open, ok := v.checkFolds[key]; ok {
		return open
	}
	return byDefault
}

func (v *mergeBox) toggleFold(gtx layout.Context, key string, byDefault bool) bool {
	open := v.foldOpen(key, byDefault)
	if v.link(key).Clicked(gtx) {
		open = !open
		if v.checkFolds == nil {
			v.checkFolds = map[string]bool{}
		}
		v.checkFolds[key] = open
	}
	return open
}

func needsYou(outcome string) bool { return outcome == "FAILURE" || outcome == "PENDING" }

type checkTreeMemo struct {
	first    *forge.Check
	n        int
	tree     []forge.CheckNode
	stages   bool
	required []bool
	counts   map[string]int
	leaves   map[string][]forge.Check
	rows     map[*forge.Check]*checkRowState
	built    uint64
}

func (v *mergeBox) checkTreeOf(key string, cs []forge.Check) *checkTreeMemo {
	return v.checkTreeWith(key, cs, false)
}

func (v *mergeBox) checkTreeWith(key string, cs []forge.Check, stages bool) *checkTreeMemo {
	var first *forge.Check
	if len(cs) > 0 {
		first = &cs[0]
	}
	if m := v.checkTrees[key]; m != nil && m.first == first && m.n == len(cs) {
		return m
	}
	tree := forge.CheckTree(cs)
	if stages {
		tree = stageTree(cs)
	}
	m := &checkTreeMemo{first: first, n: len(cs), tree: tree, stages: stages, counts: map[string]int{}, leaves: map[string][]forge.Check{}, rows: map[*forge.Check]*checkRowState{}}
	var walk func(n forge.CheckNode)
	walk = func(n forge.CheckNode) {
		if n.Check != nil {
			return
		}
		m.leaves[n.Path] = n.Leaves()
		for _, c := range n.Children {
			walk(c)
		}
	}
	for _, n := range m.tree {
		walk(n)
		required, outcome := false, n.Outcome()
		for _, c := range n.Leaves() {
			required = required || c.Required
			if forge.CheckOutcome(c) == outcome {
				m.counts[outcome]++
			}
		}
		m.required = append(m.required, required)
	}
	if v.checkTrees == nil {
		v.checkTrees = map[string]*checkTreeMemo{}
	}
	v.treesBuilt++
	m.built = v.treesBuilt
	v.checkTrees[key] = m
	return m
}

func (v *mergeBox) checkRows(u *ShipView, gtx layout.Context, l checkList, cs []forge.Check) []layout.FlexChild {
	m := v.checkTreeOf(l.key, cs)
	rows := make([]layout.FlexChild, 0, len(m.tree)+len(checkSections))
	quiet := true
	for _, want := range []string{"FAILURE", "PENDING"} {
		for _, required := range []bool{true, false} {
			for i, n := range m.tree {
				if n.Outcome() == want && m.required[i] == required {
					quiet = false
					rows = v.appendNodeRows(rows, u, gtx, l, m, n, 0)
				}
			}
		}
	}
	for _, s := range checkSections {
		count := m.counts[s.outcome]
		if count == 0 {
			continue
		}
		open := v.toggleFold(gtx, l.key+":"+s.word, quiet && s.word == "passed")
		mark := "▸ "
		if open {
			mark = "▾ "
		}
		click := v.link(l.key + ":" + s.word)
		text := mark + kit.Plural(count, "check", "checks") + " " + s.word
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.IconInline + theme.Pad, Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.Link(gtx, click, l.folds+":fold:"+s.word, text)
			})
		}))
		if !open {
			continue
		}
		for _, n := range m.tree {
			if n.Outcome() == s.outcome {
				rows = v.appendNodeRows(rows, u, gtx, l, m, n, 0)
			}
		}
	}
	return rows
}

func (v *mergeBox) appendNodeRows(rows []layout.FlexChild, u *ShipView, gtx layout.Context, l checkList, m *checkTreeMemo, n forge.CheckNode, depth int) []layout.FlexChild {
	return v.appendNodeRowsOpen(rows, u, gtx, l, m, n, depth, needsYou(n.Outcome()))
}

func (v *mergeBox) appendNodeRowsOpen(rows []layout.FlexChild, u *ShipView, gtx layout.Context, l checkList, m *checkTreeMemo, n forge.CheckNode, depth int, byDefault bool) []layout.FlexChild {
	if n.Check != nil {
		c, name := n.Check, n.Name
		return append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return v.checkRow(u, gtx, l, c, name, depth)
		}))
	}
	key := l.key + ":node:" + n.Path
	open := v.toggleFold(gtx, key, byDefault)
	click := v.link(key)
	stage := m.stages && depth == 0
	rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return v.checkGroupRow(u, gtx, l, n, m.leaves[n.Path], depth, open, stage, click)
	}))
	if open {
		for _, ch := range n.Children {
			rows = v.appendNodeRows(rows, u, gtx, l, m, ch, depth+1)
		}
	}
	return rows
}

func (u *ShipView) treeLead(gtx layout.Context, depth int, chevron layout.Widget) layout.Dimensions {
	indent := gtx.Dp(theme.IconInline+theme.Pad) + depth*gtx.Dp(checkTreeIndent)
	w := gtx.Dp(theme.IconChevron)
	if chevron != nil {
		m := op.Record(gtx.Ops)
		cgtx := gtx
		cgtx.Constraints = layout.Exact(image.Pt(w, gtx.Dp(theme.IconInline)))
		layout.Center.Layout(cgtx, chevron)
		call := m.Stop()
		st := op.Offset(image.Pt(indent, 0)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		st.Pop()
	}
	return layout.Dimensions{Size: image.Pt(indent+w+gtx.Dp(theme.PadSmall), gtx.Dp(theme.IconInline))}
}

func (u *ShipView) checkMark(gtx layout.Context, outcome string) layout.Dimensions {
	ic, colour := u.checksGlyph(outcome)
	if ic == nil {
		ic, colour = u.Icons().CheckOK, theme.TextFaint
	}
	return u.ChecksIcon(gtx, ic, theme.IconInline, colour)
}

func checkTimeColour(outcome string) color.NRGBA {
	switch outcome {
	case "FAILURE":
		return theme.PRClosed
	case "PENDING":
		return theme.CheckPending
	}
	return theme.TextDim
}

func (v *mergeBox) checkRow(u *ShipView, gtx layout.Context, l checkList, c *forge.Check, name string, depth int) layout.Dimensions {
	outcome := forge.CheckOutcome(*c)
	link := v.link(l.key + ":check:" + c.Name)
	if link.Clicked(gtx) {
		u.Pulls().OpenURL(c.URL)
	}
	if outcome == "PENDING" && !c.Manual {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(time.Second)})
	}
	took := CheckTime(gtx.Now, *c)
	if c.Manual {
		took = ""
	}
	workflow := ""
	if depth == 0 {
		workflow = c.Workflow
	}
	lead := theme.IconInline + theme.Pad + unit.Dp(depth+1)*checkTreeIndent
	rs := v.rowState(l, c)
	rs.u, rs.outcome, rs.lead = u, outcome, lead
	rs.name, rs.workflow, rs.took, rs.link = name, workflow, took, link
	rs.field, rs.refused = v.sendField(u, l, c, outcome), v.ciRefusal(rs)
	return layout.Inset{Top: 2, Bottom: 2}.Layout(gtx, u.Area(l.check+":"+c.Name+":"+strings.ToLower(outcome), rs.framed))
}

func (v *mergeBox) checkRowBody(u *ShipView, gtx layout.Context, l checkList, c *forge.Check, outcome string, lead unit.Dp, row, field, refused layout.Widget) layout.Dimensions {
	{
		if (c.Why == "" || outcome != "FAILURE") && field == nil && refused == nil {
			return row(gtx)
		}
		why, under := layout.Widget(NoWidget), layout.Widget(NoWidget)
		if c.Why != "" && outcome == "FAILURE" {
			why = func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: lead + theme.IconInline + theme.Pad, Top: 1}.Layout(gtx, kit.LabelledBox(l.check+"-why:"+c.Name, func(gtx layout.Context) layout.Dimensions {
					lb := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, c.Why)
					lb.MaxLines = 1
					return lb.Layout(gtx)
				}))
			}
		}
		if field != nil {
			under = func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: lead + theme.IconInline + theme.Pad, Top: theme.Pad, Bottom: theme.Pad}.Layout(gtx, field)
			}
		}
		no := layout.Widget(NoWidget)
		if refused != nil {
			no = func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: lead + theme.IconInline + theme.Pad, Top: 1}.Layout(gtx, refused)
			}
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(row), layout.Rigid(why), layout.Rigid(no), layout.Rigid(under))
	}
}

type prCheckSend struct {
	wt     core.Worktree
	ok     bool
	agent  core.ID
	number int
	title  string
}

func (u *ShipView) prCheckSendOf(wt core.Worktree, d forge.Detail) prCheckSend {
	if !d.PR.Open() {
		return prCheckSend{}
	}
	w, ok := wt, wt.Branch == d.PR.HeadRef
	if !ok {
		w, ok = u.worktreeFor(d.PR.HeadRef)
	}
	if !ok {
		return prCheckSend{}
	}
	s := prCheckSend{wt: w, ok: true, number: d.PR.Number, title: d.PR.Title}
	if ag, ok := u.shipAgentOf(w.ID); ok {
		s.agent = ag.ID
	}
	return s
}

func (v *mergeBox) sendField(u *ShipView, l checkList, c *forge.Check, outcome string) layout.Widget {
	if l.key != prCheckList.key || outcome != "FAILURE" || !v.sendTo.ok {
		return nil
	}
	ps, ok := u.PrSends()[v.sendTo.wt.ID]
	if !ok || !ps.Open || !ps.From.One || ps.From.Number != v.sendTo.number || len(ps.From.Failed) != 1 || ps.From.Failed[0] != c.Name {
		return nil
	}
	wt := v.sendTo.wt
	return func(gtx layout.Context) layout.Dimensions { return u.PrSendBody(gtx, wt, ps, true) }
}

func (v *mergeBox) checkRowLine(u *ShipView, gtx layout.Context, l checkList, c *forge.Check, outcome, name, workflow, took string, link *widget.Clickable) layout.Dimensions {
	if c.Manual {
		return v.manualRowLine(u, gtx, l, c, name, link)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.checkMark(gtx, outcome) }),
		kit.Hspace(theme.Pad),
		layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.Text, shownCheckName(name, c.Workflow)).Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !c.Required {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: theme.Pad}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Required").Layout)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if workflow == "" {
				return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
			}
			return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				lb := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, workflow)
				lb.MaxLines = 1
				return lb.Layout(gtx)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if took == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Right: theme.Pad}.Layout(gtx, kit.LabelledBox(l.check+"-time:"+c.Name, u.Label(theme.FontMono, theme.TextSizeSmall, checkTimeColour(outcome), took).Layout))
		}),
		layout.Rigid(v.ciLinkOf(v.rowState(l, c), outcome)),
		layout.Rigid(v.sendLinkOf(u, l, c, outcome)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if c.URL == "" {
				return layout.Dimensions{}
			}
			return u.Link(gtx, link, l.check+"-details:"+c.Name, "Details ↗")
		}),
	)
}

func shownCheckName(name, workflow string) string {
	if !strings.Contains(name, "${{") {
		return name
	}
	var parts []string
	for _, part := range strings.Split(name, " / ") {
		part = templateExpr.ReplaceAllString(part, "")
		part = strings.Join(strings.FieldsFunc(part, func(r rune) bool { return r == '/' }), "/")
		if part = strings.TrimSpace(part); part != "" {
			parts = append(parts, part)
		}
	}
	if len(parts) == 0 {
		if workflow != "" {
			return workflow + " job, not expanded"
		}
		return "a matrix job, not expanded"
	}
	return strings.Join(parts, " / ")
}

func NoWidget(layout.Context) layout.Dimensions { return layout.Dimensions{} }

func (v *mergeBox) sendLinkOf(u *ShipView, l checkList, c *forge.Check, outcome string) layout.Widget {
	if l.key != prCheckList.key || outcome != "FAILURE" || !v.sendTo.ok {
		return NoWidget
	}
	return func(gtx layout.Context) layout.Dimensions { return v.sendLink(u, gtx, l, c) }
}

func (v *mergeBox) sendLink(u *ShipView, gtx layout.Context, l checkList, c *forge.Check) layout.Dimensions {
	to := v.sendTo
	click := v.link(l.key + ":send:" + c.Name)
	if click.Clicked(gtx) {
		ps := u.PrSendOf(to.wt.ID)
		if ps.Open && ps.From.One && ps.From.Number == to.number && len(ps.From.Failed) == 1 && ps.From.Failed[0] == c.Name {
			ps.Open = false
		} else {
			u.OpenPRSend(to.wt.ID, "", uiview.PrSendFrom{Number: to.number, Title: to.title, Failed: []string{c.Name}, One: true})
		}
	}
	label := "Send to Agent…"
	if to.agent == "" {
		label = "Start claude on It…"
	}
	return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.Link(gtx, click, l.check+"-send:"+c.Name, label)
	})
}

func groupTime(now time.Time, leaves []forge.Check) string {
	var from, to time.Time
	running := false
	for _, c := range leaves {
		if c.Started.IsZero() {
			continue
		}
		if from.IsZero() || c.Started.Before(from) {
			from = c.Started
		}
		if forge.CheckOutcome(c) == "PENDING" {
			running = true
		}
		if c.Completed.After(to) {
			to = c.Completed
		}
	}
	if running {
		to = now
	}
	if from.IsZero() || !to.After(from) {
		return ""
	}
	return uiview.ShortDuration(to.Sub(from))
}

func sharedWorkflow(leaves []forge.Check) string {
	w := ""
	for i, c := range leaves {
		if i == 0 {
			w = c.Workflow
		} else if c.Workflow != w {
			return ""
		}
	}
	return w
}

func (v *mergeBox) checkGroupRow(u *ShipView, gtx layout.Context, l checkList, n forge.CheckNode, leaves []forge.Check, depth int, open, stage bool, click *widget.Clickable) layout.Dimensions {
	outcome := n.Outcome()
	if outcome == "PENDING" {
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(time.Second)})
	}
	summary := forge.GroupSummary(leaves)
	if stage {
		summary = stageSummary(leaves)
	}
	if depth == 0 && !stage {
		if w := sharedWorkflow(leaves); w != "" {
			summary += " · " + w
		}
	}
	took := groupTime(gtx.Now, leaves)
	state, chevron := "closed", u.Icons().Collapsed
	if open {
		state, chevron = "open", u.Icons().Expanded
	}
	label := l.check + "-group:" + n.Path + ":" + strings.ToLower(outcome) + ":" + state
	return layout.Inset{Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return click.Layout(gtx, kit.Labelled(label, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.treeLead(gtx, depth, func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, chevron, theme.IconChevron, theme.TextDim)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.checkMark(gtx, outcome) }),
				kit.Hspace(theme.Pad),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.Text, shownCheckName(n.Name, sharedWorkflow(leaves))).Layout),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						lb := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, summary)
						lb.MaxLines = 1
						return lb.Layout(gtx)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if took == "" {
						return layout.Dimensions{}
					}
					return layout.Inset{Right: theme.Pad}.Layout(gtx, u.Label(theme.FontMono, theme.TextSizeSmall, checkTimeColour(outcome), took).Layout)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					m := op.Record(gtx.Ops)
					d := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Accent, "Details ↗").Layout(gtx)
					m.Stop()
					return layout.Dimensions{Size: image.Pt(d.Size.X, 0)}
				}),
			)
		}))
	})
}
