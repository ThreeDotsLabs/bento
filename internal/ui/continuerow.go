package ui

import (
	"image"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/worktree"
)

type continueRowWords struct {
	who, whoRest      string
	shells, shellCmds string
	files, filesWhy   string
	open              bool
	openWhy           string
	grants            string
}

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

func (u *UI) continueWords(card core.ApprovalCard, it core.ApprovalItem) continueRowWords {
	agent, from, ag, found := u.continueCaller(card)
	goes := core.ContinueGoes(it)
	var w continueRowWords
	if goes {
		w.who, w.whoRest = agent+" continues there", " with this conversation · this tab closes once it runs"
		if found && ag.Shells > 0 {
			w.shells = shellsStopWords(agent, ag.Shells)
			w.shellCmds = strings.Join(slices.DeleteFunc(slices.Clone(ag.ShellCommands), func(c string) bool { return strings.TrimSpace(c) == "" }), " · ")
		}
	} else {
		w.who, w.whoRest = "A copy of "+agent+" continues there", " with this conversation · "+agent+" stays here"
	}
	goesTo := ""
	if !goes {
		goesTo = core.ContinueGoesTo(card, it.ID)
	}
	if goesTo != "" {
		w.whoRest = " with this conversation · " + agent + " goes on in " + goesTo
	}
	w.files = continueFilesWords(agent, from, goes || goesTo != "", core.ContinueUncommitted(it), core.ContinueFiles(it))
	w.filesWhy = callerSaid(agent, it.Param(core.ParamFilesWhy))
	w.open = it.Param(core.ParamOpen) == "true"
	w.openWhy = callerSaid(agent, it.Param(core.ParamOpenWhy))
	if core.OpenFlipped(it) {
		w.openWhy = "You changed it."
	}
	w.grants = "this tab's grants don't come along"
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
	return plural(n, "background shell", "background shells") + " run: they stop when " + agent + " goes"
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
		return "Brings its " + plural(len(brings), "uncommitted file", "uncommitted files") + ": " + fileNames(brings)
	case len(brings) == 0:
		return "Leaves its " + plural(len(leaves), "uncommitted file", "uncommitted files") + " " + stays + ": " + fileNames(leaves)
	}
	return "Brings " + fileNames(brings) + " · leaves " + fileNames(leaves) + " " + stays
}

func fileNames(names []string) string {
	const listed = 10
	if len(names) <= listed {
		return strings.Join(names, ", ")
	}
	return strings.Join(names[:listed], ", ") + " and " + plural(len(names)-listed, "more file", "more files")
}

func (u *UI) continueHead(card core.ApprovalCard, it core.ApprovalItem) (title, detail string) {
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
	return cmpOr(p.Effort, u.spaceConfigOf(sp, u.now).Agent.Effort)
}

func (u *UI) continueTitle(card core.ApprovalCard, it core.ApprovalItem) string {
	title, _ := u.continueHead(card, it)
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
		w.From, w.FromFolder, w.FromBranch = own.DisplayName(), expandHomeUI(u.home(), own.Path), own.Branch
	}
	if sp, ok := u.state.Space(core.ID(it.Param("space"))); ok {
		w.Folder = continueFolder(u.home(), sp, it)
	}
	if w.Existing {
		w.Folder = expandHomeUI(u.home(), it.Param(core.ParamInWorktree))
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
	place, err := worktree.Place(home, filepath.Clean(expandHomeUI(home, sp.Path)), it.Param(core.ParamWorktreePath), it.Param("branch"))
	if err != nil {
		return ""
	}
	return place
}

func (u *UI) continueWaits(card core.ApprovalCard, now time.Time) (string, bool) {
	pc, ok := u.state.ContinueWaitsOn(card)
	if !ok {
		return "", false
	}
	agent, _, ag, found := u.continueCaller(card)
	words := "Waits for " + agent + "'s turn to end · " + clock(now.Sub(pc.Since))
	if found {
		if k := u.state.WaitKindOf(&ag); k != core.WaitNone && k != core.WaitPR {
			words += " · " + agent + " waits for your answer"
		}
	}
	return words, true
}

func (u *UI) continueOpenOf(it core.ApprovalItem) (core.ID, core.ID, bool) {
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

func (u *UI) openContinued(it core.ApprovalItem) {
	ag, wt, ok := u.continueOpenOf(it)
	switch {
	case !ok:
	case ag != "":
		u.goToAgent(ag)
	default:
		u.sink.Push(core.OpenWorktree{ID: wt})
	}
}

func (u *UI) continueWordsOf(x *rowView) continueRowWords {
	if x.words == nil {
		w := u.continueWords(x.card, x.it)
		x.words = &w
	}
	return *x.words
}

const continueGap = theme.PadSmall

func continueShows(_ *UI, _ core.ApprovalCard, it core.ApprovalItem) bool { return core.Continues(it) }

func continueNotShows(_ *UI, _ core.ApprovalCard, it core.ApprovalItem) bool {
	return !core.Continues(it)
}

func (u *UI) continueWho(gtx layout.Context, x *rowView) layout.Dimensions {
	w := u.continueWordsOf(x)
	who := func(gtx layout.Context) layout.Dimensions {
		return u.boxPadded(gtx, theme.BorderLight, theme.Surface, theme.PadSmall, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.area(x.secID("who", "who"), u.label(theme.FontUIBold, theme.TextSizeNote, theme.Text, w.who).Layout)),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.label(theme.FontUI, theme.TextSizeNote, theme.Text, w.whoRest)
					l.MaxLines = 2
					return u.area(x.secID("who", "rest"), l.Layout)(gtx)
				}),
			)
		})
	}
	shells := func(gtx layout.Context) layout.Dimensions {
		if w.shells == "" {
			return layout.Dimensions{}
		}
		return layout.Inset{Top: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.area(x.secID("who", "shells"), u.label(theme.FontUI, theme.TextSizeNote, theme.Batch, w.shells).Layout)),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					if w.shellCmds == "" {
						return layout.Dimensions{}
					}
					l := u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, w.shellCmds)
					l.MaxLines = 1
					return layout.Inset{Left: theme.Pad}.Layout(gtx, u.area(x.secID("who", "commands"), l.Layout))
				}),
			)
		})
	}
	return layout.Inset{Bottom: continueGap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(who), layout.Rigid(shells))
	})
}

func (u *UI) continueFiles(gtx layout.Context, x *rowView) layout.Dimensions {
	w := u.continueWordsOf(x)
	return layout.Inset{Bottom: continueGap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeNote, theme.Text, w.files)
				l.MaxLines = 0
				return u.area(x.secID("files", "files"), l.Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if w.filesWhy == "" {
					return layout.Dimensions{}
				}
				l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, w.filesWhy)
				l.MaxLines = 3
				return layout.Inset{Top: 2}.Layout(gtx, u.area(x.secID("files", "why"), l.Layout))
			}),
		)
	})
}

func (u *UI) continueOpen(gtx layout.Context, x *rowView) layout.Dimensions {
	w := u.continueWordsOf(x)
	return u.rowTickLine(gtx, x, "open", w.open, "Open it when it starts", w.openWhy)
}

func (u *UI) rowTickLine(gtx layout.Context, x *rowView, sec string, on bool, words, why string) layout.Dimensions {
	open := x.card.Open() && x.r != nil
	ic, ink := u.icons.unchecked, theme.TextDim
	if on {
		ic, ink = u.icons.checked, theme.Accent
	}
	size := theme.IconInline
	tick := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if open {
					if held := u.held(&x.r.openTick, x.id+":"+sec); held || x.r.openTick.Hovered() {
						fillRoundRect(gtx, image.Pt(gtx.Dp(size), gtx.Dp(size)), stateFill(theme.Hover, theme.Hover, theme.Pressed, held, true), gtx.Dp(theme.Radius))
					}
				}
				return smallIconColour(gtx, ic, size, ink)
			}),
			hspace(theme.PadSmall),
			layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.Text, words).Layout),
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
					return u.area(x.secID(sec, "tick-"+state), tick)(gtx)
				}
				return x.r.openTick.Layout(gtx, labelled(x.id+":"+sec+":"+state, func(gtx layout.Context) layout.Dimensions {
					pointer.CursorPointer.Add(gtx.Ops)
					return tick(gtx)
				}))
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if why == "" {
					return layout.Dimensions{}
				}
				l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, why)
				l.MaxLines = 3
				return layout.Inset{Top: 2, Left: size + theme.PadSmall}.Layout(gtx, u.area(x.secID(sec, "why"), l.Layout))
			}),
		)
	})
}

func (u *UI) continueGrants(gtx layout.Context, x *rowView) layout.Dimensions {
	w := u.continueWordsOf(x)
	return layout.Inset{Bottom: continueGap}.Layout(gtx, u.area(x.secID("grants", "grants"), u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, w.grants).Layout))
}

func (u *UI) flipOpen(card core.ApprovalCard, it core.ApprovalItem) {
	value := "true"
	if it.Param(core.ParamOpen) == "true" {
		value = "false"
	}
	u.sink.Push(core.EditApprovalItem{CardID: card.ID, ItemID: it.ID, Key: core.ParamOpen, Value: value})
}

func (u *UI) continueLive(card core.ApprovalCard, it core.ApprovalItem, r *approvalRow, id string) layout.Widget {
	x := &rowView{card: card, it: it, r: r, id: id, wide: true}
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.continueWho(gtx, x) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.continueFiles(gtx, x) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.continueOpen(gtx, x) }),
		)
	}
}
