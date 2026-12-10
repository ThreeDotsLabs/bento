package shipview

import (
	"fmt"
	"strings"

	"gioui.org/layout"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *ShipView) ShipPullBody(gtx layout.Context, c *ShipCtx, it core.ApprovalItem, _ *uiview.ApprovalRow) layout.Dimensions {
	s := it.Step
	if s == nil || s.Pull == nil {
		return layout.Dimensions{}
	}
	t := s.Target.Remote + "/" + s.Target.Branch
	children := make([]layout.FlexChild, 0, len(s.Overwrites)+6)
	say := func(id, text string, ink kit.Colour) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeNote, ink, text)
				l.MaxLines = 4
				return u.Area(id, l.Layout)(gtx)
			})
		})
	}
	if s.Pull.ByBento && c.Card.Open() {
		added := "Added by bento: " + t + " has commits the branch lacks, and a plain push would be refused."
		if s.Pull.DuringRun {
			added = "Added by bento: " + t + " moved during the run."
		}
		children = append(children, say("ship:pull:added", added, theme.TextDim))
	}
	if c.Card.Open() && it.Result == core.ResultPending {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.shipPullVerdict(gtx, c, it) })
		}))
	}
	children = append(children, say("ship:pull:incoming-head", "What comes in, newest first", theme.TextDim))
	for _, o := range s.Overwrites {
		o := o
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(64)
						return u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, o.Short).Layout(gtx)
					}),
					layout.Flexed(1, u.Area("ship:pull:in:"+o.Short, u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, o.Subject+shipBy(o.Author)).Layout)),
				)
			})
		}))
		if len(o.Brings) > 0 {
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 64, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, core.BringsWords(o.Brings))
					l.MaxLines = 2
					return u.Area("ship:pull:brings:"+o.Short, l.Layout)(gtx)
				})
			}))
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *ShipView) shipPullVerdict(gtx layout.Context, c *ShipCtx, it core.ApprovalItem) layout.Dimensions {
	p := it.Step.Pull
	quiet := func(text string) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, text)
		l.MaxLines = 3
		return u.Area("ship:pull:verdict", l.Layout)(gtx)
	}
	if p.InTab != "" {
		return quiet("Pulling in a tab: finish or abort the rebase in the tab “" + p.InTab + "”; bento reads the branch and the card again when it ends.")
	}
	switch p.Verdict {
	case core.PullClean:
		if p.DuringRun {
			return quiet("git expects no conflicts: bento rebased the branch onto them in memory.")
		}
		return quiet("git expects no conflicts: bento rebased the branch and the commit to be onto them in memory.")
	case core.PullChecking:
		who, place := "git", c.Wt.RemEnv
		if place != "" {
			who = "git on its remote environment"
			if h, ok := u.LiveState().RemEnv(place); ok {
				who = "git on " + h.Name
			}
		}
		onto := "the new commits"
		if p.Onto != "" {
			onto = p.Onto
		}
		load := kit.Load{What: who + " is rebasing the commit to be onto " + onto + " in memory", Op: "ship/pull-check", Place: string(place), Since: p.Since}
		return u.UnderLoad(gtx, "ship:pull:checking-wait", load, layout.Inset{}, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.Loader(theme.Accent, uiview.LoaderRegular)),
				kit.Hspace(theme.PadSmall),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return quiet("Checking whether the pull is clean: bento rebases the commit to be onto them in memory.")
				}),
			)
		})
	case core.PullUnchecked, core.PullFailed:
		why := strings.TrimSuffix(p.Why, ".")
		if p.Verdict == core.PullFailed {
			why = "the check failed: " + why
		}
		return quiet("Not checked before the pull: " + why + ". If it stops on conflicts, the list stops there and " + c.Callee + " hears the files.")
	}
	files := strings.Join(p.Files, ", ")
	if p.Told {
		return u.shipAmber(gtx, "ship:pull:resolving", fmt.Sprintf("%s is resolving %s before you approve: %s. Nothing was committed or pushed.", c.Callee, kit.Plural(len(p.Files), "conflict", "conflicts"), files), nil, "", "")
	}
	st := c.St
	if st.pullAsk.Clicked(gtx) {
		if _, ok := u.State().AgentForPane(c.Card.Caller); ok {
			u.Sink().Push(core.AskPullResolve{CardID: c.Card.ID})
		} else {
			word, _ := u.SpaceAgent(u.SpaceOfWorktree(c.Wt.ID))
			u.Sink().Push(core.NewTab{WorktreeID: c.Wt.ID, Kind: core.PaneAgent, Prompt: core.PullResolvePrompt(it, word)})
		}
	}
	if st.pullMine.Clicked(gtx) {
		u.Sink().Push(core.PullInTerminal{CardID: c.Card.ID})
	}
	ask := pullAskLabel(c.Callee, true)
	if _, ok := u.State().AgentForPane(c.Card.Caller); !ok {
		word, _ := u.SpaceAgent(u.SpaceOfWorktree(c.Wt.ID))
		ask = pullAskLabel(word, false)
	}
	return u.Box(gtx, theme.Batch, theme.WarnTint, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSize, theme.Text, fmt.Sprintf("git expects conflicts in %s: %s.", kit.Plural(len(p.Files), "file", "files"), files))
				l.MaxLines = 3
				return u.Area("ship:pull:conflicts", l.Layout)(gtx)
			}),
			kit.Vspace(theme.PadSmall),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Button(gtx, &st.pullAsk, "ship:pull:ask", ask, true)
					}),
					kit.Hspace(theme.PadSmall),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Button(gtx, &st.pullMine, "ship:pull:mine", "Pull Myself", false)
					}),
				)
			}),
		)
	})
}

func shipPullTag(it core.ApprovalItem, callee string) (string, bool) {
	p := it.Step.Pull
	if p.InTab != "" {
		return "pulling in a tab", false
	}
	word, warn := "", false
	switch p.Verdict {
	case core.PullClean:
		word = "no conflicts"
	case core.PullChecking:
		word = "checking…"
	case core.PullUnchecked, core.PullFailed:
		word = "not checked"
	case core.PullConflicts:
		word, warn = "conflicts · needs you", true
		if p.Told {
			word = callee + " is resolving"
		}
	}
	if p.ByBento {
		word = "new · " + word
	}
	return word, warn
}

func hasPullStep(card core.ApprovalCard) bool {
	_, ok := card.ItemByRef(core.RefPull)
	return ok
}

func pullChecking(card core.ApprovalCard) bool {
	it, ok := card.ItemByRef(core.RefPull)
	return ok && it.Step != nil && it.Step.Pull != nil && it.Step.Pull.Verdict == core.PullChecking
}

func pullLeftOut(card core.ApprovalCard) []core.ApprovalItem {
	pull, ok := card.ItemByRef(core.RefPull)
	if !ok || !pull.Off || !card.Open() {
		return nil
	}
	gone := map[string]bool{pull.Title: true}
	var out []core.ApprovalItem
	for _, it := range card.Items {
		if !it.Off || it.ID == pull.ID {
			continue
		}
		for title := range gone {
			if strings.HasPrefix(it.OffWhy, "Needs "+title) {
				gone[it.Title] = true
				out = append(out, it)
				break
			}
		}
	}
	return out
}

func pullLeftOutWords(left []core.ApprovalItem) string {
	names := make([]string, len(left))
	for i, it := range left {
		names[i] = core.StepWord(it)
		if it.Kind == core.KindMergeOn && core.MergeWhen(it.Param("when")) != core.MergeNow {
			names[i] = "Auto-merge"
		}
	}
	list := names[0]
	if n := len(names); n > 1 {
		list = strings.Join(names[:n-1], ", ") + " and " + names[n-1]
	}
	return "Unticking Pull left out " + list
}

func pullUndo(card core.ApprovalCard, left []core.ApprovalItem) []core.Command {
	pull, _ := card.ItemByRef(core.RefPull)
	cmds := []core.Command{core.ToggleApprovalItem{CardID: card.ID, ItemID: pull.ID}}
	for _, it := range left {
		cmds = append(cmds, core.ToggleApprovalItem{CardID: card.ID, ItemID: it.ID})
	}
	return cmds
}

func shipWaitsForCallerWhy(c *ShipCtx) string {
	if p, ok := c.Card.ItemByRef(core.RefPull); ok && c.Card.PullResolving() {
		return fmt.Sprintf("%s is resolving %s git found", c.Callee, kit.Plural(len(p.Step.Pull.Files), "conflict", "conflicts"))
	}
	return uiview.UpperFirst(core.RevisingBlocked)
}

func pullAskLabel(agent string, there bool) string {
	if there {
		return "Ask " + agent + " to Resolve…"
	}
	return "Resolve in a New " + agent + " Tab…"
}

func pullInTab(card core.ApprovalCard) bool {
	_, ok := card.PullInTab()
	return ok
}
