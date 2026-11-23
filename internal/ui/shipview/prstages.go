package shipview

import (
	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (v *mergeBox) checkRowsOn(u *ShipView, gtx layout.Context, l checkList, cs []forge.Check, h forge.HostView) []layout.FlexChild {
	v.site = h.Words.Site
	if uiview.OnGitHub(h.Words) || !hasStages(cs) {
		return v.checkRows(u, gtx, l, cs)
	}
	return v.stageRows(u, gtx, l, cs)
}

func hasStages(cs []forge.Check) bool {
	for _, c := range cs {
		if c.Workflow != "" {
			return true
		}
	}
	return false
}

func stageTree(cs []forge.Check) []forge.CheckNode {
	var order []string
	byStage := map[string][]forge.Check{}
	var loose []forge.Check
	for _, c := range cs {
		if c.Workflow == "" {
			loose = append(loose, c)
			continue
		}
		if _, ok := byStage[c.Workflow]; !ok {
			order = append(order, c.Workflow)
		}
		byStage[c.Workflow] = append(byStage[c.Workflow], c)
	}
	out := make([]forge.CheckNode, 0, len(order)+len(loose))
	for _, s := range order {
		n := forge.CheckNode{Name: s, Path: s, Children: forge.CheckTree(byStage[s])}
		underStage(&n)
		out = append(out, n)
	}
	return append(out, forge.CheckTree(loose)...)
}

func underStage(n *forge.CheckNode) {
	for i := range n.Children {
		n.Children[i].Path = n.Path + "/" + n.Children[i].Path
		underStageKids(&n.Children[i], n.Path)
	}
}

func underStageKids(n *forge.CheckNode, stage string) {
	for i := range n.Children {
		n.Children[i].Path = stage + "/" + n.Children[i].Path
		underStageKids(&n.Children[i], stage)
	}
}

func (v *mergeBox) stageRows(u *ShipView, gtx layout.Context, l checkList, cs []forge.Check) []layout.FlexChild {
	m := v.checkTreeWith(l.key+":stages", cs, true)
	quiet := true
	for _, n := range m.tree {
		if needsYou(n.Outcome()) {
			quiet = false
		}
	}
	rows := make([]layout.FlexChild, 0, len(m.tree)*2)
	for _, n := range m.tree {
		rows = v.appendNodeRowsOpen(rows, u, gtx, l, m, n, 0, quiet || needsYou(n.Outcome()))
	}
	return rows
}

func waitingManual(cs []forge.Check) int {
	n := 0
	for _, c := range cs {
		if c.Manual && forge.CheckOutcome(c) == "PENDING" {
			n++
		}
	}
	return n
}

func stageSummary(leaves []forge.Check) string {
	manual := waitingManual(leaves)
	if manual == 0 {
		return forge.GroupSummary(leaves)
	}
	rest := make([]forge.Check, 0, len(leaves))
	for _, c := range leaves {
		if !c.Manual || forge.CheckOutcome(c) != "PENDING" {
			rest = append(rest, c)
		}
	}
	waits := kit.Plural(manual, "manual job waits", "manual jobs wait")
	if len(rest) == 0 {
		return waits
	}
	return forge.GroupSummary(rest) + " · " + waits
}

func manualWords(site string) string {
	return "manual · waits for someone to run it on " + site
}

func (v *mergeBox) manualRowLine(u *ShipView, gtx layout.Context, l checkList, c *forge.Check, name string, link *widget.Clickable) layout.Dimensions {
	site := kit.CmpOr(v.site, "GitLab")
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.ChecksIcon(gtx, u.Icons().Todo, theme.IconInline, theme.TextDim)
		}),
		kit.Hspace(theme.Pad),
		layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.Text, shownCheckName(name, c.Workflow)).Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !c.Required {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: theme.Pad}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Required").Layout)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				lb := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, manualWords(site))
				lb.MaxLines = 1
				return u.Area(l.check+"-manual:"+c.Name, lb.Layout)(gtx)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if c.URL == "" {
				return layout.Dimensions{}
			}
			return u.Link(gtx, link, l.check+"-open:"+c.Name, "Open on "+site+" ↗")
		}),
	)
}
