package shipview

import (
	"fmt"
	"strings"

	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *ShipView) prSendable(wt core.Worktree) (uiview.PrSendFrom, string) {
	if p, ok := u.PrAfterOf(wt.ID); ok && p.Merged != nil {
		return uiview.PrSendFrom{Number: p.Merged.Number}, p.Words()
	}
	if need, ok := u.State().PRNeedAsIs(wt.ID); ok {
		return uiview.PrSendFromNeed(need), ""
	}
	number := 0
	if u.Pulls() != nil {
		if pr, ok := u.Pulls().PRForBranch(wt.ID); ok {
			number = pr.Number
			if pr.HasToSend() {
				return uiview.PrSendFrom{Number: pr.Number, Title: pr.Title, Failed: pr.Failed, Weak: pr.FailedWeak}, ""
			}
		}
	}
	if w, ok := u.State().PRWaits[wt.ID]; ok && number == 0 {
		number = w.Number
	}
	if number == 0 {
		return uiview.PrSendFrom{}, NoPRFor(wt)
	}
	return uiview.PrSendFrom{Number: number}, fmt.Sprintf("#%d's checks pass and nobody wrote since you looked", number)
}

func NoPRFor(wt core.Worktree) string { return "No pull request for " + wt.DisplayName() }

func (u *ShipView) SendPRWhy(wt core.Worktree) string {
	_, why := u.prSendable(wt)
	return why
}

func (u *ShipView) PrSendWords(wt core.ID, from uiview.PrSendFrom, numbered bool) string {
	if numbered && from.Number == 0 {
		info, _ := keymap.Lookup(keymap.SendPRToAgent)
		return info.Label
	}
	t := u.prSendTarget(wt, from)
	if t.NewAgent {
		return "Start " + u.prSendWho(wt, t) + " on It…"
	}
	who := strings.TrimSuffix(u.TargetLabel(t, 22), "…")
	if numbered {
		return fmt.Sprintf("Send #%d to %s…", from.Number, who)
	}
	return "Send to " + who + "…"
}

func (u *ShipView) SendPRToAgent(wt core.Worktree) {
	from, why := u.prSendable(wt)
	if why != "" {
		u.Sink().Push(core.AddNotice{Notice: core.Notice{Title: why}})
		return
	}
	bar := core.ID("")
	if ps, ok := u.PrSends()[wt.ID]; ok {
		bar = ps.Bar
	}
	ps := u.OpenPRSend(wt.ID, bar, from)
	if ps.Bar != "" {
		u.GoToAgent(ps.Bar)
		return
	}
	if active, ok := u.State().ActiveWorktree(); !ok || active.ID != wt.ID {
		u.Sink().Push(core.OpenWorktree{ID: wt.ID})
	}
	u.Sink().Push(core.OpenPR{WorktreeID: wt.ID, Number: from.Number, Title: from.Title, As: core.TabBranch})
	u.PrTab.scrollChecks = true
}

func (u *ShipView) sendPRMenuItem(wt core.Worktree) menus.MenuItem {
	from, why := u.prSendable(wt)
	it := menus.MenuItem{Id: "worktree-send-pr", Label: u.PrSendWords(wt.ID, from, true), Hint: u.Hint(keymap.SendPRToAgent), Of: keymap.SendPRToAgent}
	if why != "" {
		it.Disabled, it.Line = true, why
		return it
	}
	it.Action = func() { u.SendPRToAgent(wt) }
	return it
}

func (u *ShipView) prKeyWorktree(k core.PRKey) (core.Worktree, bool) {
	sp, ok := u.State().Space(k.SpaceID)
	if !ok || u.Pulls() == nil {
		return core.Worktree{}, false
	}
	for _, w := range sp.Worktrees {
		if pr, ok := u.Pulls().PRForBranch(w.ID); ok && pr.Number == k.Number {
			return w, true
		}
	}
	return core.Worktree{}, false
}

func (v *PrTabView) sendHead(u *ShipView, gtx layout.Context, wt core.Worktree, d forge.Detail) layout.Dimensions {
	if v.sendWords != "" {
		if v.sendBtn.Clicked(gtx) && v.sendDo != nil {
			v.sendDo()
		}
		return layout.Inset{Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.ButtonWith(gtx, &v.sendBtn, "pr-tab:send", kit.ButtonPlain, kit.ButtonSmall, u.ButtonLabel(kit.ButtonSmall, v.sendWords))
		})
	}
	if d.PR.Number == 0 {
		return layout.Dimensions{}
	}
	if !d.PR.Open() {
		label := "Send to Agent…"
		if w, ok := u.worktreeFor(d.PR.HeadRef); ok {
			from, _ := u.prSendable(w)
			from.Number = d.PR.Number
			label = u.PrSendWords(w.ID, from, false)
		}
		return layout.Inset{Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.DisabledButton(gtx, "pr-tab:send", label, prLeftWords(d.PR))
		})
	}
	to := u.prCheckSendOf(wt, d)
	if !to.ok {
		if v.sendBtn.Clicked(gtx) && d.PR.URL != "" {
			u.StartWorkFrom(d.PR.URL)
		}
		return layout.Inset{Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &v.sendBtn, "pr-tab:start-work", prStartWorkLabel, false)
		})
	}
	w := to.wt
	from, why := u.prSendable(w)
	label := u.PrSendWords(w.ID, from, false)
	return layout.Inset{Right: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if why != "" {
			return u.DisabledButton(gtx, "pr-tab:send", label, why)
		}
		if v.sendBtn.Clicked(gtx) {
			u.SendPRToAgent(w)
		}
		t := u.prSendTarget(w.ID, from)
		v.sendMenu.Width = uiview.SendMenuWidth
		return u.SplitButton(gtx, &v.sendBtn, &v.sendArrow, &v.sendMenu, "pr-tab:send", u.TargetLead(t), label, u.SendNowItems(gtx, w, t, u.ChooseTarget(w)))
	})
}

const prStartWorkLabel = "Start Work on This…"

func prLeftWords(pr forge.PR) string {
	if pr.State == "MERGED" {
		return fmt.Sprintf("#%d is merged", pr.Number)
	}
	return fmt.Sprintf("#%d is closed", pr.Number)
}

func (u *ShipView) prKeyListed(k core.PRKey) (forge.PR, bool) {
	sp, ok := u.State().Space(k.SpaceID)
	if !ok || u.Pulls() == nil || len(sp.Worktrees) == 0 {
		return forge.PR{}, false
	}
	list, _ := u.Pulls().PullRequests(sp.Worktrees[0].ID)
	for _, pr := range list.PRs {
		if pr.Number == k.Number {
			return pr, true
		}
	}
	return forge.PR{}, false
}

func (u *ShipView) PrNoticeSend(p core.Ping) (string, bool) {
	if p.News != core.NewsFailed || p.PR.IsZero() {
		return "", false
	}
	wt, ok := u.prKeyWorktree(p.PR)
	if !ok {
		if pr, listed := u.prKeyListed(p.PR); listed && pr.URL != "" {
			return prStartWorkLabel, true
		}
		return "", false
	}
	from, _ := u.prSendable(wt)
	if from.Number == 0 {
		from.Number = p.PR.Number
	}
	return u.PrSendWords(wt.ID, from, false), true
}

func (u *ShipView) PrNoticeGo(k core.PRKey) {
	if wt, ok := u.prKeyWorktree(k); ok {
		u.SendPRToAgent(wt)
		return
	}
	if pr, ok := u.prKeyListed(k); ok && pr.URL != "" {
		u.StartWorkFrom(pr.URL)
	}
}

func (u *ShipView) PrNoticeActions(gtx layout.Context, b *PingButtons, id, send string) layout.Dimensions {
	return layout.Inset{Left: 22, Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return b.Link(gtx, &b.Show, "show", "Show Pull Request", func(gtx layout.Context) layout.Dimensions {
					return u.LinkSized(gtx, &b.Show, "ping-show-pr:"+id, "Show Pull Request", theme.TextSizeNote)
				})
			}),
			kit.Hspace(14),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return b.Link(gtx, &b.Send, "send", send, func(gtx layout.Context) layout.Dimensions {
					return u.LinkSized(gtx, &b.Send, "ping-send:"+id, send, theme.TextSizeNote)
				})
			}),
		)
	})
}
