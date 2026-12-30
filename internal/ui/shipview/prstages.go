package shipview

import (
	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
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
	m := v.checkTreeWith(l, l.key+":stages", cs, true)
	quiet := true
	for _, t := range m.tops {
		if needsYou(t.outcome) {
			quiet = false
		}
	}
	rows := make([]layout.FlexChild, 0, len(m.tops)*2)
	for i := range m.tops {
		t := &m.tops[i]
		if needsYou(t.outcome) {
			rows = v.appendTopRows(rows, u, gtx, l, m, t)
			continue
		}
		rows = v.appendNodeRows(rows, u, gtx, l, m, t.node, 0, true, quiet)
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
