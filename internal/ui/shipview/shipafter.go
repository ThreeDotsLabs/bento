package shipview

import (
	"fmt"
	"strings"

	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *ShipView) PrAfterOf(wt core.ID) (uiview.PrAfter, bool) {
	if f, ok := u.FreshnessOf(wt); ok && !f.IsBase && f.State() == core.FreshMerged && f.PR != nil {
		return uiview.PrAfter{Merged: f.PR, Base: f.Base}, true
	}
	n, ok := u.State().PRNeedAsIs(wt)
	if !ok {
		if ps, open := u.PrSends()[wt]; open && ps.Open && !ps.From.One && ps.From.Text == "" && ps.From.Number > 0 {
			from := ps.From
			return uiview.PrAfter{Kept: true, Gone: u.prNowOf(wt, from.Number).state,
				Need: core.PRNeed{Worktree: wt, Number: from.Number, Title: from.Title, Failed: from.Failed, Weak: from.Weak, News: from.News, ChecksUnread: from.Unread}}, true
		}
		return uiview.PrAfter{}, false
	}
	p := uiview.PrAfter{Need: n}
	if _, open := u.State().PRNeedOf(wt); !open {
		p.Answered = true
		p.Handled = u.State().PRHandled[wt]
		p.Sent = p.Handled.Sent
	}
	return p, true
}

func (u *ShipView) PrAfterBar(pane core.Pane, ag core.Agent, p uiview.PrAfter) uiview.SlotView {
	id := "pr-after:" + string(pane.ID)
	v := uiview.SlotView{Strip: id, TextID: id, Ink: theme.Text, Icon: u.Icons().Pr, Text: p.Words()}
	wt := ag.WorktreeID
	if p.Merged != nil {
		v.Accent, v.IconInk = theme.PRMerged, theme.PRMerged
		if p.Merged.Title != "" {
			v.Note = p.Merged.Title
		}
		v.Actions = []uiview.StripAction{{Id: id + ":remove", Label: "Remove Worktree…", Of: keymap.RemoveWorktree, Do: func() {
			sp := u.SpaceOfWorktree(wt)
			if w, ok := u.WorktreeByID(wt); ok {
				u.RemoveWorktree(sp, w)
			}
		}}}
		return v
	}
	v.Accent, v.IconInk = theme.Danger, theme.Danger
	switch {
	case p.Gone == "merged":
		v.Accent, v.IconInk = theme.PRMerged, theme.PRMerged
	case p.Gone != "":
		v.Accent, v.IconInk = theme.PRClosed, theme.PRClosed
	case p.Kept:
		v.Accent, v.IconInk = theme.TextDim, theme.TextDim
	}
	v.Note = p.Need.Title
	number, title := p.Need.Number, p.Need.Title
	if u.Pulls() != nil && len(p.Need.Failed) > 0 && !p.Kept {
		if d, ok := u.Pulls().PRDetail(wt, number); ok && d.PR.Number == number && d.AutoMerge != nil {
			v.Text += " · auto-merge waits on it"
		}
	}
	v.Actions = []uiview.StripAction{{Id: id + ":show", Label: "Show " + u.WordsOf(wt).PRTitle, Do: func() {
		u.Sink().Push(core.OpenPR{WorktreeID: wt, Number: number, Title: title, As: core.TabBranch})
	}}}
	switch {
	case p.Answered && p.Sent:
		v.Tag, v.TagID = u.prSentTag(ag, p.Handled), id+":sent"
		return v
	case p.Answered:
		v.Tag, v.TagID = "dismissed", id+":sent"
		return v
	}
	if !p.Kept {
		v.Actions = append(v.Actions, uiview.StripAction{Id: id + ":dismiss", Label: "Dismiss", Do: func() {
			u.Sink().Push(core.HandlePR{WorktreeID: wt})
		}})
	}
	open := u.PrSendShown(wt, ag.ID)
	need := p.Need
	label := u.PrSendWords(wt, uiview.PrSendFromNeed(need), false)
	primary := !open
	if need.Approved {
		label, primary = u.approvedCard(&v, wt, need)
		primary = primary && !open
	}
	v.Actions = append(v.Actions, uiview.StripAction{Id: id + ":send", Label: label, Primary: primary, Do: func() {
		if u.PrSendShown(wt, ag.ID) {
			u.PrSendOf(wt).Open = false
			return
		}
		if ps := u.OpenPRSend(wt, ag.ID, uiview.PrSendFromNeed(need)); ps.Bar != ag.ID {
			u.Sink().Push(core.FocusAgent{ID: ps.Bar})
		}
	}})
	if need.Approved {
		v.Actions[len(v.Actions)-1].Off = fixOff(need)
		merge := u.approvedMerge(id, wt, need)
		merge.Primary = !primary
		v.Actions = append(v.Actions, merge)
	}
	return v
}

const fixItLabel = "Fix It…"

func (u *ShipView) approvedCard(v *uiview.SlotView, wt core.ID, need core.PRNeed) (string, bool) {
	v.Icon, v.Accent, v.IconInk = u.Icons().CheckOK, theme.PROpen, theme.PROpen
	failed := len(need.Failed) > 0
	if failed {
		v.Icon, v.Accent, v.IconInk = u.Icons().CheckFail, theme.Danger, theme.Danger
	}
	if d, ok := u.approvedDetail(wt, need.Number); ok {
		v.Body = approvedBody(d)
	} else if err := u.approvedDetailErr(wt, need.Number); err != "" {
		v.Body = err
	} else {
		w := u.WordsOf(wt)
		v.Body = fmt.Sprintf("Reading %s's checks from %s…", w.Ref(need.Number), w.Site)
	}
	return fixItLabel, failed
}

func (u *ShipView) ApprovedPRPreparing(wt core.ID, p uiview.PrAfter) bool {
	if !p.Need.Approved || p.Merged != nil || p.Gone != "" || p.Answered || u.Pulls() == nil {
		return false
	}
	if _, ok := u.approvedDetail(wt, p.Need.Number); ok {
		return false
	}
	if u.approvedDetailErr(wt, p.Need.Number) != "" {
		return false
	}
	return u.Pulls().PRDetailRead(wt, p.Need.Number).Reading
}

func (u *ShipView) approvedDetailErr(wt core.ID, number int) string {
	if u.Pulls() == nil {
		return ""
	}
	return kit.CmpOr(u.Pulls().PRDetailRead(wt, number).Err, u.Pulls().PRDetailError(wt, number))
}

func (u *ShipView) approvedDetail(wt core.ID, number int) (forge.Detail, bool) {
	if u.Pulls() == nil {
		return forge.Detail{}, false
	}
	d, ok := u.Pulls().PRDetail(wt, number)
	return d, ok && d.PR.Number == number
}

func approvedBody(d forge.Detail) string {
	var failed, running []string
	t := forge.TallyOf(d.Checks)
	for _, c := range d.Checks {
		switch forge.CheckOutcome(c) {
		case "FAILURE":
			failed = append(failed, c.Name)
		case "PENDING":
			running = append(running, c.Name)
		}
	}
	var parts []string
	if t.Failed > 0 {
		parts = append(parts, kit.Plural(t.Failed, "check", "checks")+" failed ("+nameList(failed)+")")
	}
	if t.Passed > 0 {
		noun := kit.Plural(t.Passed, "check", "checks")
		if len(parts) > 0 {
			noun = fmt.Sprint(t.Passed)
		}
		parts = append(parts, noun+" passed")
	}
	if t.Running > 0 {
		noun := kit.Plural(t.Running, "check", "checks")
		if len(parts) > 0 {
			noun = fmt.Sprint(t.Running)
		}
		parts = append(parts, noun+" running ("+nameList(running)+")")
	}
	checks := "No checks"
	if len(parts) > 0 {
		checks = strings.Join(parts, ", ")
	}
	return checks + ". " + strings.TrimSuffix(forge.StandingOf(d).Line, ".") + "."
}

func nameList(names []string) string {
	if len(names) > 3 {
		return strings.Join(names[:3], ", ") + fmt.Sprintf(" and %d more", len(names)-3)
	}
	return strings.Join(names, ", ")
}

func fixOff(need core.PRNeed) string {
	if need.ToFix() {
		return ""
	}
	return "Nothing to fix: no check failed and nobody asked for changes"
}

func (u *ShipView) approvedMerge(id string, wt core.ID, need core.PRNeed) uiview.StripAction {
	h := u.HostOf(wt)
	a := uiview.StripAction{Id: id + ":merge", Label: mergeLabel(h.Words)}
	d, ok := u.approvedDetail(wt, need.Number)
	if !ok {
		if err := u.approvedDetailErr(wt, need.Number); err != "" {
			a.Off = err
		} else {
			a.Off = fmt.Sprintf("Reading %s from %s", h.Words.Ref(need.Number), h.Words.Site)
		}
		return a
	}
	var info forge.RepoInfo
	if list, ok := u.Pulls().PullRequests(wt); ok {
		info = list.Info
	}
	act := core.PRAction{WorktreeID: wt, Number: need.Number, Kind: core.PRMerge, Method: mergeMethodOf(info, ""), Head: d.PR.HeadOID}
	st := forge.StandingWith(d, h.Words)
	switch {
	case st.CanMerge:
		if n := StackBelow(d); n > 0 {
			a.Label = "Merge Stack up to Here"
			if ok, why := h.Can(forge.CanStackWrites); !ok {
				a.Off = why
				return a
			}
		}
	case d.AutoMerge != nil:
		a.Label, a.Off = "Auto-Merge Is On", "It merges by itself once it can"
		return a
	case d.CanAutoMerge && st.Unsettled && len(st.Blocked) == 0 && len(need.Failed) == 0:
		a.Label, a.Tip = "Merge When Ready", "Turns on "+h.Words.Site+"'s auto-merge: it merges by itself once the checks pass"
		act.Kind = core.PRAutoMerge
	default:
		a.Off = strings.TrimSuffix(st.Line, ".")
		return a
	}
	a.Busy = u.CommandBusy(act)
	a.Do = func() { u.Sink().Push(act) }
	return a
}

func (u *ShipView) PrSendShown(wt, agent core.ID) bool {
	ps, ok := u.PrSends()[wt]
	if !ok || !ps.Open || ps.From.One {
		return false
	}
	u.prSendTo(wt, ps)
	return ps.Bar == agent
}

func (u *ShipView) PrSendUnder(gtx layout.Context, ag core.Agent) layout.Dimensions {
	if !u.PrSendShown(ag.WorktreeID, ag.ID) {
		return layout.Dimensions{}
	}
	wt, ok := u.WorktreeByID(ag.WorktreeID)
	if !ok {
		return layout.Dimensions{}
	}
	ps := u.PrSendOf(wt.ID)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					kit.FillRect(gtx, gtx.Constraints.Min, theme.SurfaceRaised)
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return layout.Inset{Left: theme.Pad + 4, Right: theme.Pad, Top: theme.Pad, Bottom: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.PrSendBody(gtx, wt, ps, true)
					})
				})
		}),
		layout.Rigid(kit.Hline(theme.Border)),
	)
}

func (u *ShipView) prSentTag(bar core.Agent, h core.PRHandled) string {
	name := bar.Name
	if ag, ok := u.State().Agent(h.To); ok {
		name = ag.Name
	}
	tag := "sent to " + name
	if s := u.AgoLive(h.At); s != "" {
		tag += " " + s
	}
	return tag
}
