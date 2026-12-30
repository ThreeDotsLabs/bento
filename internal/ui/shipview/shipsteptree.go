package shipview

import (
	"strings"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/unit"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type shipStepRef struct {
	n      int
	key    string
	row    bool
	it     *core.ApprovalItem
	commit *core.ShipCommit
}

func (s shipStepRef) runs() bool {
	return s.it == nil || !s.it.Off && s.it.OffReason() == ""
}

func shipListSteps(card core.ApprovalCard) []shipStepRef {
	return appendListSteps(nil, card)
}

func appendListSteps(out []shipStepRef, card core.ApprovalCard) []shipStepRef {
	commits := card.ShipCommits()
	for i := len(commits) - 1; i >= 0; i-- {
		c := &commits[i]
		if c.Pushed || !c.Approved.IsZero() {
			continue
		}
		out = append(out, shipStepRef{n: len(out) + 1, key: c.OID, commit: c})
	}
	steps := len(out)
	for i := range card.Items {
		it := &card.Items[i]
		if !it.Listed() {
			continue
		}
		n := 0
		if it.Counts() {
			steps++
			n = steps
		}
		out = append(out, shipStepRef{n: n, key: string(it.ID), row: true, it: it})
	}
	return out
}

func shipStepGroup(card core.ApprovalCard, it core.ApprovalItem) string {
	if cs := card.CommitSteps(); len(cs) > 0 && cs[0].ID == it.ID {
		return "ship:draft"
	}
	return "ship:cstep:" + string(it.ID)
}

func shipStepForRow(card core.ApprovalCard, id string) (core.ApprovalItem, bool) {
	switch g := shipGroupOf(id); {
	case g == "ship:draft":
		if cs := card.CommitSteps(); len(cs) > 0 {
			return cs[0], true
		}
	case strings.HasPrefix(g, "ship:cstep:"):
		return card.Item(core.ID(strings.TrimPrefix(g, "ship:cstep:")))
	}
	return shipCommitStep(card)
}

func (v *CommitView) shipStepRow(rows []changeRow, gid string, st shipStepRef) {
	for i := len(rows) - 1; i >= 0; i-- {
		if rows[i].Id != gid {
			continue
		}
		if st.it.Off {
			v.shipSet(&rows[i]).who = "unticked"
		} else if v.Ship.card.Proposal > 1 && len(st.it.Was) > 0 {
			v.shipSet(&rows[i]).who = "changed"
		}
		if st.it.Result == core.ResultDone {
			v.shipSet(&rows[i]).who = "done"
		}
		return
	}
}

func stepMarkBefore(n int) string {
	if n == 0 {
		return ""
	}
	return core.StepMark(n) + " "
}

func (v *CommitView) shipLeafStep(in shipTreeIn, st shipStepRef) changeRow {
	it := *st.it
	title := it.Title
	if title == "" {
		title = uiview.ShipStepName(it)
	}
	r := changeRow{Id: "ship:srow:" + string(it.ID), Kind: rowGroup, group: groupShipCommit, label: stepMarkBefore(st.n) + title, dim: it.Off}
	v.shipStepTag(&r, in, it)
	info := v.shipSet(&r)
	info.noTick, info.noMarks = true, true
	v.Ship.stepOf[r.Id] = st.key
	return r
}

func (v *CommitView) shipStepTag(r *changeRow, in shipTreeIn, it core.ApprovalItem) {
	card := in.card
	switch {
	case it.OffReason() != "":
	case it.Off:
		v.shipSet(r).who = "unticked"
	case it.Kind == core.KindPull && it.Step != nil && it.Step.Pull != nil && it.Result == core.ResultPending && card.Open():
		v.shipSet(r).who, v.shipSet(r).warn = shipPullTag(it, in.callee)
	case it.Problem != "":
		v.shipSet(r).who, v.shipSet(r).warn = "needs you", true
	case in.signIn == it.ID && it.ID != "":
		v.shipSet(r).who, v.shipSet(r).warn = in.signInTag, true
	case it.RemoteMoved() != "":
		v.shipSet(r).who, v.shipSet(r).warn = it.Step.Target.Remote+" moved", true
	case it.PRNow != "":
		happened := it.PRNow
		if in.site != "" {
			happened, _, _ = strings.Cut(happened, " on "+in.site)
		}
		happened, _, _ = strings.Cut(happened, " on GitHub")
		v.shipSet(r).who, v.shipSet(r).warn = happened, true
	case card.Proposal > 1 && len(it.Was) > 0 && !it.StepSeen():
		v.shipSet(r).who = "changed"
	}
	r.count = "on this Mac"
	if s := it.LeavesApp(); s != "" {
		r.count = s
		if in.site != "" && it.Kind.LeavesApp() == "posts to code host" {
			r.count = "posts to " + in.site
		}
	}
	if where := shipStepElsewhere(in, it); where != "" {
		r.count = where
	}
}

func shipStepElsewhere(in shipTreeIn, it core.ApprovalItem) string {
	if it.Step != nil {
		return ""
	}
	wt, sp := core.ID(it.Param("worktree")), core.ID(it.Param("space"))
	for _, s := range in.spaces {
		for _, w := range s.Worktrees {
			switch {
			case w.ID == in.wt.ID && s.ID == sp:
				sp = ""
			case w.ID == wt && wt != in.wt.ID:
				return "in " + w.DisplayName()
			}
		}
	}
	for _, s := range in.spaces {
		if s.ID == sp {
			return "in " + s.Name
		}
	}
	return ""
}

func ShipCommitTitle(c core.ShipCommit, branch string) string {
	if c.Merge == nil {
		return c.Subject
	}
	s := c.Subject
	if branch != "" {
		s = strings.TrimSuffix(s, " into "+branch)
	}
	for _, kind := range []string{"remote-tracking branch ", "branch "} {
		before, after, ok := strings.Cut(s, "Merge "+kind+"'")
		if !ok {
			continue
		}
		if name, rest, ok := strings.Cut(after, "'"); ok {
			if from, ok := strings.CutPrefix(rest, " of "); ok && !strings.Contains(from, " ") {
				rest = ""
			}
			s = before + "Merge " + name + rest
		}
		break
	}
	return s
}

func (u *ShipView) titleTip(gtx layout.Context, id, text string, w layout.Widget) layout.Dimensions {
	t := u.Tip(id)
	dims := u.HoverArea(gtx, t, w)
	if t.Showing(gtx.Now) && u.Modal() == "" {
		u.TooltipBox(gtx, "tooltip:"+id, dims.Size, kit.TipAbove, 320, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Text, text)
			l.MaxLines = 0
			return l.Layout(gtx)
		})
	}
	return dims
}

func (u *ShipView) keepEnd(gtx layout.Context, f font.Font, size unit.Sp, text, short string, lead int) string {
	room := gtx.Constraints.Max.X
	if short == "" || u.TextWidth(gtx, f, size, text) <= room {
		return text
	}
	if u.TextWidth(gtx, f, size, short) <= room {
		return short
	}
	r := []rune(short)
	if lead <= 0 || lead >= len(r) {
		return text
	}
	cut := func(tail int) string { return string(r[:lead]) + "…" + string(r[len(r)-tail:]) }
	lo, hi := 0, len(r)-lead-1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if u.TextWidth(gtx, f, size, cut(mid)) <= room {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	if lo == 0 {
		return text
	}
	return cut(lo)
}

func shipWhoseWords(callee string, c core.ShipCommit) string {
	switch {
	case c.New && c.Caller && callee != "":
		return callee + "'s · new"
	case c.New:
		return "new"
	case c.Caller && callee != "":
		return callee + "'s · not pushed"
	}
	return "not pushed yet"
}

func shipStepReviewed(st shipStepRef, read *shipReadState) bool {
	group := ""
	switch {
	case st.row && st.it.Kind != core.KindCommit:
		return st.it.StepSeen() || st.it.Off || st.it.Result == core.ResultDone
	case st.row:
		if st.it.Off || st.it.Result == core.ResultDone {
			return true
		}
		group = read.stepGroup[st.key]
	default:
		group = read.commitGroup(st.commit.OID)
	}
	if read == nil {
		return false
	}
	for _, f := range read.files {
		if f.Group == group && !f.Reviewed {
			return false
		}
	}
	return true
}

func shipStepsRead(steps []shipStepRef, read *shipReadState) (reviewed, total int, notRead []string) {
	for _, st := range steps {
		if !st.runs() || st.row && st.it.LeavesOpen() {
			continue
		}
		total++
		if shipStepReviewed(st, read) {
			reviewed++
			continue
		}
		word := core.StepMark(st.n) + " "
		switch {
		case st.row && st.it.Kind != core.KindCommit:
			word += core.StepWord(*st.it)
		case st.row:
			word = shipUnreadFiles(read, read.stepGroup[st.key]) + " in " + word + "Commit"
		default:
			word = shipUnreadFiles(read, "ship:commit:"+st.commit.OID) + " in " + word + st.commit.Short
		}
		notRead = append(notRead, word)
	}
	return reviewed, total, notRead
}

func shipUnreadFiles(read *shipReadState, group string) string {
	n := 0
	if read != nil {
		for _, f := range read.files {
			if f.Group == group && !f.Reviewed {
				n++
			}
		}
	}
	return kit.Plural(n, "file", "files")
}

func shipNotReadWords(notRead []string) string {
	switch n := len(notRead); {
	case n == 0:
		return ""
	case n <= 3:
		return "Not read: " + strings.Join(notRead, ", ")
	default:
		first := notRead[0]
		if _, after, ok := strings.Cut(first, " in "); ok {
			first = after
		}
		return "Not read: " + kit.Plural(n, "step", "steps") + ", from " + first
	}
}

func (r *shipReadState) commitGroup(oid string) string {
	if r == nil {
		return "ship:commit:" + oid
	}
	if r.commitGroups == nil {
		r.commitGroups = map[string]string{}
	}
	g, ok := r.commitGroups[oid]
	if !ok {
		g = "ship:commit:" + oid
		r.commitGroups[oid] = g
	}
	return g
}
