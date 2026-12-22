package ui

import (
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

func (u *UI) continueCaller(card core.ApprovalCard) (agent, from string, ag core.Agent, ok bool) {
	agent, from = string(core.AgentClaude), "its worktree"
	if _, wt, _, found := u.state.Pane(card.Caller); found {
		from = wt.DisplayName()
	}
	ag, ok = u.state.AgentForPane(card.Caller)
	if ok && ag.Name != "" {
		agent = ag.Name
	}
	return agent, from, ag, ok
}

func (u *UI) continueWords(card core.ApprovalCard, it core.ApprovalItem) uiview.ContinueRowWords {
	agent, from, ag, found := u.continueCaller(card)
	goes := core.ContinueGoes(it)
	var w uiview.ContinueRowWords
	if goes {
		w.Who, w.WhoRest = agent+" continues there", " with this conversation · this tab closes once it runs"
		if found && ag.Shells > 0 {
			w.Shells = shellsStopWords(agent, ag.Shells)
			w.ShellCmds = strings.Join(slices.DeleteFunc(slices.Clone(ag.ShellCommands), func(c string) bool { return strings.TrimSpace(c) == "" }), " · ")
		}
	} else {
		w.Who, w.WhoRest = "A copy of "+agent+" continues there", " with this conversation · "+agent+" stays here"
	}
	goesTo := ""
	if !goes {
		goesTo = core.ContinueGoesTo(card, it.ID)
	}
	if goesTo != "" {
		w.WhoRest = " with this conversation · " + agent + " goes on in " + goesTo
	}
	w.WhoRest += u.continueOriginWords(card.Caller, it.Param("place"))
	w.Files = continueFilesWords(agent, from, goes || goesTo != "", core.ContinueUncommitted(it), core.ContinueFiles(it))
	w.FilesWhy = callerSaid(agent, it.Param(core.ParamFilesWhy))
	w.Open = it.Param(core.ParamOpen) == "true"
	w.OpenWhy = callerSaid(agent, it.Param(core.ParamOpenWhy))
	if core.OpenFlipped(it) {
		w.OpenWhy = "You changed it."
	}
	w.Grants = "this tab's grants don't come along"
	return w
}

func callerSaid(agent, why string) string {
	why = strings.TrimSpace(why)
	if why == "" {
		return ""
	}
	return agent + ": “" + why + "”"
}

func shellsStopWords(agent string, n int) string {
	if n == 1 {
		return "1 background shell runs: it stops when " + agent + " goes"
	}
	return kit.Plural(n, "background shell", "background shells") + " run: they stop when " + agent + " goes"
}

func continueFilesWords(agent, from string, goes bool, all []core.UncommittedFile, chosen []string) string {
	if len(all) == 0 {
		return from + " has no uncommitted files"
	}
	var brings, leaves []string
	for _, f := range all {
		if slices.Contains(chosen, f.Path) {
			brings = append(brings, f.Words())
		} else {
			leaves = append(leaves, f.Path)
		}
	}
	stays := "with " + agent + " here"
	if goes {
		stays = "in " + from
	}
	switch {
	case len(leaves) == 0:
		return "Brings its " + kit.Plural(len(brings), "uncommitted file", "uncommitted files") + ": " + fileNames(brings)
	case len(brings) == 0:
		return "Leaves its " + kit.Plural(len(leaves), "uncommitted file", "uncommitted files") + " " + stays + ": " + fileNames(leaves)
	}
	return "Brings " + fileNames(brings) + " · leaves " + fileNames(leaves) + " " + stays
}

func fileNames(names []string) string {
	const listed = 10
	if len(names) <= listed {
		return strings.Join(names, ", ")
	}
	return strings.Join(names[:listed], ", ") + " and " + kit.Plural(len(names)-listed, "more file", "more files")
}

func (u *UI) ContinueHead(card core.ApprovalCard, it core.ApprovalItem) (title, detail string) {
	agent, from, _, _ := u.continueCaller(card)
	runs := agent + " · its own mode"
	if e := u.continueEffort(card, it); e != "" {
		runs += " · effort " + e
	}
	if core.InWorktree(it) {
		return core.InWorktreeHead(agent, it.Param("branch")), core.KeepsWords(len(core.KeptFiles(it))) + " · " + runs
	}
	at := "at its last commit"
	if sha := it.Param(core.ParamAt); sha != "" {
		at += " (" + sha + ")"
	}
	return "Create worktree " + it.Param("branch"), "from " + from + ", " + at + " · " + runs
}

func (u *UI) continueEffort(card core.ApprovalCard, it core.ApprovalItem) string {
	if e := it.Param("effort"); e != "" {
		return e
	}
	sp, _, p, ok := u.state.Pane(card.Caller)
	if !ok {
		return ""
	}
	return kit.CmpOr(p.Effort, u.SpaceConfigOf(sp, u.now).Agent.Effort)
}

func (u *UI) continueTitle(card core.ApprovalCard, it core.ApprovalItem) string {
	title, _ := u.ContinueHead(card, it)
	return title
}

func (u *UI) continueMessageWords(card core.ApprovalCard, it core.ApprovalItem) string {
	agent, _, _, _ := u.continueCaller(card)
	w := core.ContinueWords{Agent: agent, Goes: core.ContinueGoes(it), Branch: it.Param("branch"), Worktree: it.Param("branch"),
		Existing: core.InWorktree(it), At: it.Param(core.ParamAt), Facts: it.Param(core.ParamFacts)}
	if !w.Goes {
		w.GoesTo = core.ContinueGoesTo(card, it.ID)
	}
	if _, own, _, ok := u.state.Pane(card.Caller); ok {
		w.From, w.FromFolder, w.FromBranch = own.DisplayName(), uiview.ExpandHomeUI(u.Home(), own.Path), own.Branch
	}
	if sp, ok := u.state.Space(core.ID(it.Param("space"))); ok {
		w.Folder = continueFolder(u.Home(), sp, it)
	}
	if w.Existing {
		w.Folder = uiview.ExpandHomeUI(u.Home(), it.Param(core.ParamInWorktree))
	}
	chosen := core.ContinueFiles(it)
	for _, f := range core.ContinueUncommitted(it) {
		if slices.Contains(chosen, f.Path) {
			w.Brought = append(w.Brought, f.Path)
		} else {
			w.Stayed = append(w.Stayed, f.Path)
		}
	}
	return core.ContinueMessage(w)
}

func continueFolder(home string, sp core.Space, it core.ApprovalItem) string {
	place, err := worktree.Place(home, filepath.Clean(uiview.ExpandHomeUI(home, sp.Path)), it.Param(core.ParamWorktreePath), it.Param("branch"))
	if err != nil {
		return ""
	}
	return place
}

func (u *UI) continueWaits(card core.ApprovalCard, now time.Time) (string, bool) {
	return u.ContinueWaitsSaid(card, now, true)
}

func (u *UI) ContinueWaitsSaid(card core.ApprovalCard, now time.Time, withClock bool) (string, bool) {
	pc, ok := u.state.ContinueWaitsOn(card)
	if !ok {
		return "", false
	}
	agent, _, ag, found := u.continueCaller(card)
	answer := false
	if found {
		k := u.state.WaitKindOf(&ag)
		answer = k != core.WaitNone && k != core.WaitPR
	}
	return continueWaitWords(agent, answer, now.Sub(pc.Since), withClock), true
}

func continueWaitWords(agent string, answer bool, waited time.Duration, withClock bool) string {
	words := "Waits for " + agent + "'s turn to end"
	if withClock {
		words += " · " + settingsview.Clock(waited)
	}
	if answer {
		words += " · " + agent + " waits for your answer"
	}
	return words
}

func (u *UI) ContinueOpenOf(it core.ApprovalItem) (core.ID, core.ID, bool) {
	if !core.Continues(it) || it.Result != core.ResultDone {
		return "", "", false
	}
	if ag, ok := u.state.Agent(core.ID(it.Out["agent"])); ok {
		return ag.ID, "", true
	}
	if wt, ok := u.state.Worktree(core.ID(it.Out["worktree"])); ok {
		return "", wt.ID, true
	}
	return "", "", false
}

func (u *UI) OpenContinued(it core.ApprovalItem) {
	ag, wt, ok := u.ContinueOpenOf(it)
	switch {
	case !ok:
	case ag != "":
		u.GoToAgent(ag)
	default:
		u.sink.Push(core.OpenWorktree{ID: wt})
	}
}

func (u *UI) continueWordsOf(x *uiview.RowView) uiview.ContinueRowWords {
	if x.Words == nil {
		w := u.continueWords(x.Card, x.It)
		x.Words = &w
	}
	return *x.Words
}

const continueGap = theme.PadSmall

func continueShows(_ *UI, _ core.ApprovalCard, it core.ApprovalItem) bool { return core.Continues(it) }

func continueNotShows(_ *UI, _ core.ApprovalCard, it core.ApprovalItem) bool {
	return !core.Continues(it)
}

func (u *UI) continueWho(gtx layout.Context, x *uiview.RowView) layout.Dimensions {
	w := u.continueWordsOf(x)
	who := func(gtx layout.Context) layout.Dimensions {
		return u.BoxPadded(gtx, theme.BorderLight, theme.Surface, theme.PadSmall, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.Area(x.SecID("who", "who"), u.Label(theme.FontUIBold, theme.TextSizeNote, theme.Text, w.Who).Layout)),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, w.WhoRest)
					l.MaxLines = 2
					return u.Area(x.SecID("who", "rest"), l.Layout)(gtx)
				}),
			)
		})
	}
	shells := func(gtx layout.Context) layout.Dimensions {
		if w.Shells == "" {
			return layout.Dimensions{}
		}
		return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.Area(x.SecID("who", "shells"), u.Label(theme.FontUI, theme.TextSizeNote, theme.Batch, w.Shells).Layout)),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					if w.ShellCmds == "" {
						return layout.Dimensions{}
					}
					l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, w.ShellCmds)
					l.MaxLines = 1
					return layout.Inset{Left: theme.Pad}.Layout(gtx, u.Area(x.SecID("who", "commands"), l.Layout))
				}),
			)
		})
	}
	return layout.Inset{Bottom: continueGap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(who), layout.Rigid(shells))
	})
}

func (u *UI) continueFiles(gtx layout.Context, x *uiview.RowView) layout.Dimensions {
	w := u.continueWordsOf(x)
	return layout.Inset{Bottom: continueGap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, w.Files)
				l.MaxLines = 0
				return u.Area(x.SecID("files", "files"), l.Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if w.FilesWhy == "" {
					return layout.Dimensions{}
				}
				l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, w.FilesWhy)
				l.MaxLines = 3
				return layout.Inset{Top: 2}.Layout(gtx, u.Area(x.SecID("files", "why"), l.Layout))
			}),
		)
	})
}

func (u *UI) continueOpen(gtx layout.Context, x *uiview.RowView) layout.Dimensions {
	w := u.continueWordsOf(x)
	return u.rowTickLine(gtx, x, "open", w.Open, "Open it when it starts", w.OpenWhy)
}

func (u *UI) rowTickLine(gtx layout.Context, x *uiview.RowView, sec string, on bool, words, why string) layout.Dimensions {
	open := x.Card.Open() && x.R != nil
	size := theme.IconInline
	tick := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				over := false
				if open {
					held := u.Held(&x.R.OpenTick, x.Id+":"+sec)
					over = held || x.R.OpenTick.Hovered()
				}
				return u.CheckFace(gtx, u.icons.Tick, on, over, !open)
			}),
			kit.Hspace(theme.PadSmall),
			layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, words).Layout),
		)
	}
	state := "off"
	if on {
		state = "on"
	}
	return layout.Inset{Bottom: continueGap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !open {
					return u.Area(x.SecID(sec, "tick-"+state), tick)(gtx)
				}
				return x.R.OpenTick.Layout(gtx, kit.Labelled(x.Id+":"+sec+":"+state, tick))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if why == "" {
					return layout.Dimensions{}
				}
				l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, why)
				l.MaxLines = 3
				return layout.Inset{Top: 2, Left: size + theme.PadSmall}.Layout(gtx, u.Area(x.SecID(sec, "why"), l.Layout))
			}),
		)
	})
}

func (u *UI) continueGrants(gtx layout.Context, x *uiview.RowView) layout.Dimensions {
	w := u.continueWordsOf(x)
	return layout.Inset{Bottom: continueGap}.Layout(gtx, u.Area(x.SecID("grants", "grants"), u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, w.Grants).Layout))
}

func (u *UI) FlipOpen(card core.ApprovalCard, it core.ApprovalItem) {
	value := "true"
	if it.Param(core.ParamOpen) == "true" {
		value = "false"
	}
	u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.ParamOpen, Value: value})
}

func (u *UI) continueLive(card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow, id string) layout.Widget {
	x := &uiview.RowView{Card: card, It: it, R: r, Id: id, Wide: true}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.continueWho(gtx, x) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.continueFiles(gtx, x) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.continueOpen(gtx, x) }),
		)
	}
}

func (u *UI) continueOriginWords(caller core.ID, place string) string {
	_, own, _, ok := u.state.Pane(caller)
	if !ok || own.RemEnv == "" {
		return ""
	}
	from := "its remote environment"
	if h, ok := u.state.RemEnv(own.RemEnv); ok {
		from = h.Name
	}
	to := strings.TrimSpace(place)
	if to == "" {
		to = "This Mac"
	}
	return " · its conversation and files were written on " + from + "; it runs on " + to + " now"
}

func (u *UI) spaceAgentLink(it core.ApprovalItem) (string, func()) {
	if it.Result != core.ResultDone || !u.state.NoAgentFor(it) {
		return "", nil
	}
	sp, ok := u.state.Space(core.ID(it.Out["space"]))
	if !ok {
		return "", nil
	}
	for _, ag := range u.state.Agents {
		if s, _, p, found := u.state.Pane(ag.PaneID); found && s.ID == sp.ID && p.Kind == core.PaneAgent {
			id := ag.ID
			return "Show Tab", func() { u.GoToAgent(id) }
		}
	}
	wt, ok := sp.MainCheckout()
	if !ok {
		return "", nil
	}
	return "Open Agent", func() { u.sink.Push(core.NewTab{WorktreeID: wt.ID, Kind: core.PaneAgent}) }
}
