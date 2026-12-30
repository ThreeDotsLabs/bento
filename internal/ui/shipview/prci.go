package shipview

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"

	"gioui.org/unit"
	"gioui.org/widget"
)

const ciQueuedFor = 3 * time.Minute

type ciRun struct {
	run     uiview.ActionRun
	seq     int64
	outcome string
	at      time.Time
	queued  bool
}

type ciTarget struct {
	wt         core.Worktree
	number     int
	head, base string
}

func checkKey(l checkList, c *forge.Check) string {
	return l.key + ":" + c.Workflow + "/" + c.Name + "#" + strconv.FormatInt(c.JobID, 10)
}

func (v *mergeBox) ciRunOf(key string) *ciRun {
	if v.ciRuns == nil {
		v.ciRuns = map[string]*ciRun{}
	}
	r := v.ciRuns[key]
	if r == nil {
		r = &ciRun{}
		v.ciRuns[key] = r
	}
	return r
}

func otherAppWhy(c *forge.Check) string {
	app := c.App
	if app == "" {
		app = "Another app"
	}
	return app + " runs this check; re-run it on its side (Details ↗)"
}

func (v *mergeBox) ciActOf(c *forge.Check, outcome string) (act core.CIAction, label string, ok bool) {
	to := v.ciTo
	switch {
	case to.wt.ID == "" || c.RunID == 0:
		return act, "", false
	case outcome == "FAILURE" && c.JobID != 0:
		return core.CIAction{WorktreeID: to.wt.ID, Kind: core.CIRerunJob, Job: c.JobID, Name: c.Name, Number: to.number}, "Re-run", true
	case outcome == "PENDING":
		name := c.Workflow
		if name == "" {
			name = c.Name
		}
		return core.CIAction{WorktreeID: to.wt.ID, Kind: core.CICancel, Runs: []int64{c.RunID}, Name: name, Number: to.number}, "Cancel", true
	}
	return act, "", false
}

type checkRowState struct {
	v                            *mergeBox
	l                            checkList
	c                            *forge.Check
	key, ciID, greyedID, why     string
	rowID, timeID, whyID         string
	linkKey, linkID, linkWord    string
	manualID                     string
	menu                         *menus.Menu
	framed, body, greyed, ciLink layout.Widget
	actions, details             layout.Widget
	build                        func() []menus.MenuItem
	u                            *ShipView
	outcome                      string
	lead                         unit.Dp
	field, refused               layout.Widget
	refusal                      layout.Widget
	name, workflow, took         string
	link                         *widget.Clickable
}

func (rs *checkRowState) shown() string { return shownCheckName(rs.name, rs.c.Workflow) }

func (rs *checkRowState) about() string {
	if rs.c.Manual {
		return manualWords(kit.CmpOr(rs.v.site, "GitLab"))
	}
	return rs.workflow
}

func (v *mergeBox) rowState(l checkList, c *forge.Check) *checkRowState {
	m := v.checkTrees[l.key]
	if st := v.checkTrees[l.key+":stages"]; st != nil && (m == nil || st.built > m.built) {
		m = st
	}
	if m != nil {
		if rs := m.rows[c]; rs != nil {
			return rs
		}
	}
	rs := &checkRowState{v: v, l: l, c: c, key: checkKey(l, c), ciID: l.check + "-ci:" + c.Name, outcome: forge.CheckOutcome(*c)}
	rs.rowID, rs.timeID, rs.whyID = l.check+":"+c.Name+":"+strings.ToLower(rs.outcome), l.check+"-time:"+c.Name, l.check+"-why:"+c.Name
	rs.linkKey, rs.linkID, rs.linkWord = l.key+":check:"+c.Name, l.check+"-details:"+c.Name, "Details ↗"
	if c.Manual {
		rs.manualID, rs.linkID, rs.linkWord = l.check+"-manual:"+c.Name, l.check+"-open:"+c.Name, "Open on "+kit.CmpOr(v.site, "GitLab")+" ↗"
	}
	rs.greyedID, rs.why = rs.ciID+":greyed", otherAppWhy(c)
	if v.checkMenus == nil {
		v.checkMenus = map[string]*menus.Menu{}
	}
	if rs.menu = v.checkMenus[rs.key]; rs.menu == nil {
		rs.menu = &menus.Menu{Width: 340}
		v.checkMenus[rs.key] = rs.menu
	}
	rs.details = func(gtx layout.Context) layout.Dimensions {
		switch {
		case c.URL == "":
			return layout.Dimensions{}
		case needsYou(rs.outcome):
			return rs.u.Link(gtx, rs.link, rs.linkID, rs.linkWord)
		}
		return rs.u.LinkWith(gtx, rs.link, rs.linkID, rs.linkWord, theme.TextSizeSmall, theme.TextDim, theme.Text, theme.Text)
	}
	rs.actions = func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(v.ciLinkOf(rs, rs.outcome)), layout.Rigid(v.sendLinkOf(rs.u, l, c, rs.outcome)), layout.Rigid(rs.details))
	}
	rs.body = func(gtx layout.Context) layout.Dimensions { return v.checkRowBody(gtx, rs) }
	rs.build = func() []menus.MenuItem { return v.checkMenu(rs.u, l, c, rs.outcome) }
	rs.framed = func(gtx layout.Context) layout.Dimensions {
		return rs.menu.LayoutLazy(rs.u.MenusOf(), gtx, rs.body, rs.build)
	}
	rs.greyed = func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			label := "Re-run"
			if rs.outcome == "PENDING" {
				label = "Cancel"
			}
			return rs.u.TextTip(gtx, rs.greyedID, rs.why, rs.u.Area(rs.greyedID, rs.u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, label).Layout))
		})
	}
	rs.ciLink = func(gtx layout.Context) layout.Dimensions { return v.ciLink(rs, gtx) }
	rs.refusal = func(gtx layout.Context) layout.Dimensions {
		return rs.u.Refusal(gtx, rs.ciID, &v.ciRunOf(rs.key).run)
	}
	m.rows[c] = rs
	return rs
}

func (v *mergeBox) ciLinkOf(rs *checkRowState, outcome string) layout.Widget {
	switch {
	case outcome != "FAILURE" && outcome != "PENDING", v.ciTo.wt.ID == "":
		return NoWidget
	case rs.c.RunID == 0:
		return rs.greyed
	}
	if _, _, ok := v.ciActOf(rs.c, outcome); !ok {
		return NoWidget
	}
	return rs.ciLink
}

func (v *mergeBox) ciLink(rs *checkRowState, gtx layout.Context) layout.Dimensions {
	u, c := rs.u, rs.c
	act, label, _ := v.ciActOf(c, rs.outcome)
	r := v.ciRunOf(rs.key)
	running, done, took := r.run.Poll(u.RunHost(), gtx)
	if done && took {
		r.queued = true
	}
	if r.queued && (c.Seq != r.seq || forge.CheckOutcome(*c) != r.outcome || gtx.Now.Sub(r.at) > ciQueuedFor) {
		r.queued = false
	}
	click := v.link("ci:" + rs.key)
	if click.Clicked(gtx) && !running && !r.queued {
		r.run.Start(u.RunHost(), gtx, act)
		r.seq, r.outcome, r.at = c.Seq, forge.CheckOutcome(*c), gtx.Now
	}
	return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		switch {
		case r.queued && act.Kind == core.CICancel:
			return u.Area(rs.ciID+":cancelling", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Cancelling").Layout)(gtx)
		case r.queued:
			return u.Area(rs.ciID+":queued", u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Re-run queued").Layout)(gtx)
		}
		if !running {
			return u.BusyLink(gtx, click, rs.ciID, label, running)
		}
		what := u.WordsOf(v.ciTo.wt.ID).Site + " is re-running " + c.Name
		if act.Kind == core.CICancel {
			what = u.WordsOf(v.ciTo.wt.ID).Site + " is cancelling " + c.Name
		}
		return u.UnderLoad(gtx, rs.ciID+":wait", kit.Load{What: what, Op: "ci/" + string(act.Kind), Since: r.run.Since()}, layout.Inset{}, func(gtx layout.Context) layout.Dimensions {
			return u.BusyLink(gtx, click, rs.ciID, label, running)
		})
	})
}

func (v *mergeBox) ciRefusal(rs *checkRowState) layout.Widget {
	r := v.ciRuns[rs.key]
	if r == nil || !r.run.Refused || r.run.Active {
		return nil
	}
	return rs.refusal
}

func (v *mergeBox) checkMenu(u *ShipView, l checkList, c *forge.Check, outcome string) []menus.MenuItem {
	to := v.ciTo
	workflow := c.Workflow
	if workflow == "" {
		workflow = "its workflow"
	}
	push := func(act core.CIAction) func() { return func() { u.Sink().Push(act) } }
	var tail []menus.MenuItem
	if c.URL != "" {
		url := c.URL
		tail = []menus.MenuItem{
			menus.Separator(),
			{Id: "check-details", Label: "Details ↗", Action: func() { u.Pulls().OpenURL(url) }},
			{Id: "check-copy-link", Label: "Copy Link", Action: func() { u.SetPendingCopy(url) }},
		}
	}
	if c.RunID == 0 {
		label := "Re-run"
		if outcome == "PENDING" {
			label = "Cancel"
		}
		return append([]menus.MenuItem{{Id: "check-rerun", Label: label, Disabled: true, Line: otherAppWhy(c)}}, tail...)
	}
	act := func(kind core.CIActionKind, name string) core.CIAction {
		return core.CIAction{WorktreeID: to.wt.ID, Kind: kind, Runs: []int64{c.RunID}, Name: name, Number: to.number}
	}
	job := core.CIAction{WorktreeID: to.wt.ID, Kind: core.CIRerunJob, Job: c.JobID, Name: c.Name, Number: to.number}
	items := []menus.MenuItem{
		{Id: "check-rerun", Label: "Re-run Job", Action: push(job)},
		{Id: "check-rerun-failed", Label: "Re-run Failed Jobs of " + workflow, Action: push(act(core.CIRerunFailed, workflow))},
		{Id: "check-rerun-all", Label: "Re-run All Jobs of " + workflow, Action: push(act(core.CIRerunAll, workflow))},
		{Id: "check-cancel", Label: "Cancel " + workflow, Action: push(act(core.CICancel, workflow))},
	}
	running := outcome == "PENDING"
	for i := range items {
		switch {
		case to.wt.ID == "":
			items[i].Disabled, items[i].Line = true, "No worktree of this space to act from"
		case items[i].Id == "check-cancel" && !running:
			items[i].Disabled, items[i].Line = true, fmt.Sprintf("%s isn't running", c.Name)
		case items[i].Id != "check-cancel" && running:
			items[i].Disabled, items[i].Line = true, fmt.Sprintf("%s is still running: cancel it, or wait until it ends", c.Name)
		case items[i].Id == "check-rerun-failed" && outcome != "FAILURE":
			items[i].Disabled, items[i].Line = true, fmt.Sprintf("%s didn't fail", c.Name)
		case items[i].Id == "check-rerun" && c.JobID == 0:
			items[i].Disabled, items[i].Line = true, u.WordsOf(to.wt.ID).Site+" didn't say which job this is"
		}
	}
	if c.RunID != 0 && to.wt.ID != "" && c.Workflow != "" {
		head := to.head
		if l.key == mainCheckList.key {
			head = to.base
		}
		items = append(items, menus.MenuItem{Id: "check-run-workflow", Label: "Run " + c.Workflow + " Again on " + head + "…", Action: func() { u.OpenRunWorkflow(to.wt, c.Workflow, head) }})
	}
	return append(items, tail...)
}

func rerunFailedOf(wt core.Worktree, d forge.Detail) (core.CIAction, bool) {
	runs, names := forge.FailedRuns(d.Checks)
	if len(runs) == 0 {
		return core.CIAction{}, false
	}
	name := core.AndList(names)
	if name == "" {
		name = kit.Plural(len(runs), "run", "runs")
	}
	return core.CIAction{WorktreeID: wt.ID, Kind: core.CIRerunFailed, Runs: runs, Name: name, Number: d.PR.Number}, true
}

func (u *ShipView) RerunFailedItem(wt core.Worktree, n int) menus.MenuItem {
	item := menus.MenuItem{Id: "pr-rerun-failed", Label: "Re-run Failed Jobs", Hint: u.Hint(keymap.PRRerunFailed), Of: keymap.PRRerunFailed}
	d, ok := forge.Detail{}, false
	if u.Pulls() != nil {
		d, ok = u.Pulls().PRDetail(wt.ID, n)
	}
	if !ok {
		item.Disabled, item.Line = true, "Reading "+u.WordsOf(wt.ID).Ref(n)+"'s checks"
		return item
	}
	act, ok := rerunFailedOf(wt, d)
	if !ok {
		item.Disabled, item.Line = true, "No CI job of "+u.WordsOf(wt.ID).Ref(n)+" failed"
		return item
	}
	item.Label = "Re-run Failed Jobs of " + act.Name
	if u.CommandBusy(act) {
		item = item.Unless("under way")
	}
	item.Action = func() { u.Sink().Push(act) }
	return item
}

func (u *ShipView) RerunFailedKey() (run func(), no core.Notice) {
	const name = "Re-run Failed Jobs"
	wt, pr, ok := u.PRInFront()
	if !ok {
		return nil, core.Notice{Title: name, Body: noPRInFront}
	}
	return pressItem(u.RerunFailedItem(wt, pr.Number), name)
}

func (u *ShipView) RunWorkflowItem(wt core.Worktree) menus.MenuItem {
	return menus.MenuItem{Id: "run-workflow", Label: "Run Workflow…", Hint: u.Hint(keymap.RunWorkflow), Of: keymap.RunWorkflow, Action: func() { u.OpenRunWorkflow(wt, "", "") }}
}

func (v *mergeBox) rerunFailedLink(u *ShipView, wt core.Worktree, d forge.Detail) layout.Widget {
	act, ok := rerunFailedOf(wt, d)
	if !ok {
		return nil
	}
	return func(gtx layout.Context) layout.Dimensions {
		click := v.link("ci:rerun-failed")
		busy := u.CommandBusy(act)
		if click.Clicked(gtx) && !busy {
			u.Sink().Push(act)
		}
		link := func(gtx layout.Context) layout.Dimensions {
			return u.BusyLink(gtx, click, "pr-checks:rerun-failed", "Re-run Failed Jobs", busy)
		}
		if !busy {
			return link(gtx)
		}
		return u.UnderLoad(gtx, "pr-checks:rerun-failed-wait", kit.Load{What: u.WordsOf(wt.ID).Site + " is re-running the failed jobs", Op: "ci/rerun-failed", Since: u.CommandSince(act)}, layout.Inset{}, link)
	}
}
