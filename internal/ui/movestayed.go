package ui

import (
	"slices"
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) lineStart(s string, names ...string) string {
	for _, h := range u.state.Settings.RemEnvs {
		names = append(names, h.Name)
	}
	for _, k := range core.BuiltInAgents {
		names = append(names, k.Name())
	}
	return uiview.NameFirst(s, names...)
}

func (u *UI) stayedLine(st core.StayedFacts, s string) string {
	return u.lineStart(s, st.From, st.To, st.Name, st.Agent)
}

func (u *UI) tabStayedLines(tab core.Tab) []string {
	var out []string
	for _, p := range tab.Panes {
		if p.Stayed == nil {
			continue
		}
		if st, ok := u.state.Stayed(p.ID); ok {
			out = append(out, st.Hover())
		}
	}
	return out
}

func (u *UI) tabStayedMark(gtx layout.Context, tab core.Tab) layout.Dimensions {
	if len(u.tabStayedLines(tab)) == 0 {
		return layout.Dimensions{}
	}
	label := "tab-stayed:" + string(tab.ID)
	return layout.Inset{Right: theme.PadSmall}.Layout(gtx, kit.LabelledBox(label, func(gtx layout.Context) layout.Dimensions {
		return kit.SmallIconColour(gtx, u.icons.Compare, theme.IconInline, kit.Colour(theme.TextDim))
	}))
}

func (u *UI) stayedJoinItem(pane core.ID) (menus.MenuItem, bool) {
	st, ok := u.state.Stayed(pane)
	if !ok {
		return menus.MenuItem{}, false
	}
	item := menus.MenuItem{Id: "agent-move-join", Label: st.JoinLabel() + "…", Line: st.JoinLine(),
		Action: func() { u.OpenMoveSheet(pane, st.ToRemEnv) }}
	if _, wt, _, ok := u.state.Pane(pane); ok {
		f := u.moveFacts(pane, st.ToRemEnv)
		switch line, keeps := f.StayedCommitsLine(st, wt.Branch); {
		case keeps:
			item.Line = u.stayedLine(st, line+core.IgnoredStayToo(joinStays(f)))
		case line != "":
			item.Line = u.stayedLine(st, line)
		}
	}
	if why := u.state.StayedJoinWhy(pane, u.now); why != "" {
		item.Disabled, item.Action, item.Line = true, nil, u.stayedLine(st, why)
	}
	return item, true
}

func (u *UI) stayedSheet(spec *uiview.ConfirmSpec, pane, remEnv core.ID, f core.MoveFacts, branch, from string, ticks sheetTicks,
	cmdOf func(on []bool, pick string, now bool) core.Command,
) func(on []bool, pick string, now bool) core.Command {
	st, ok := u.state.Stayed(pane)
	if !ok || st.ToRemEnv != remEnv {
		return cmdOf
	}
	asideWhat := "once the last agent in it moved; " + core.AsideKept(st.From)
	if stays := joinStays(f); len(stays) > 0 {
		asideWhat = core.AsideWithWords(stays, st.From)
		if i := slices.IndexFunc(spec.Rows, func(r uiview.ConfirmRow) bool { return r.Id == "move-remove" }); i >= 0 {
			spec.Rows[i].On = false
		}
	}
	join := uiview.ConfirmChoice{Id: "join", Name: st.JoinLabel(), What: st.JoinLine(), Action: "Move",
		Leaves: stayedJoinLeaves(spec.Rows, st.Mark.Shells),
		Rewords: map[string]uiview.RowWords{
			"move-branch": {Name: branch, What: "in " + st.Name + " on " + st.To + " already"},
			"move-remove": {Name: "Then set the folder on " + from + " aside", What: asideWhat},
		}}
	switch line, keeps := f.StayedCommitsLine(st, branch); {
	case keeps:
		line += core.IgnoredStayToo(joinStays(f))
		join.What = line
		greyed := line
		if f.StayedErr == "" {
			greyed = core.StayedTickKeeps(f.StayedCommits) + core.IgnoredStayToo(joinStays(f))
		}
		w := join.Rewords["move-remove"]
		w.Greyed = u.stayedLine(st, greyed)
		join.Rewords["move-remove"] = w
	case line != "":
		join.What = line
	}
	bname, bwhat := core.MoveBesideOldWorktree(branch, from)
	beside := uiview.ConfirmChoice{Id: "beside", Name: besideChoiceName(f, branch), Action: "Move",
		What: st.Name + " on " + st.To + " stays as it is" + besideTriedWords(f, branch, st.To), Leaves: besideLeaves,
		Rewords: map[string]uiview.RowWords{"move-remove": {Name: bname, What: bwhat}}}
	if i := slices.IndexFunc(spec.Rows, func(r uiview.ConfirmRow) bool { return r.Id == "move-branch" }); i >= 0 {
		beside.Rewords["move-branch"] = uiview.RowWords{Name: spec.Rows[i].Name, What: spec.Rows[i].What}
		spec.Rows[i].Warn = false
	}
	spec.Choices = []uiview.ConfirmChoice{join, beside}
	spec.ChoicesAfter = "move-branch"
	return func(on []bool, pick string, now bool) core.Command {
		if pick == "join" {
			return core.JoinStayed{PaneID: pane, Now: now, RemoveThere: ticks.on(on, "move-remove")}
		}
		return cmdOf(on, pick, now)
	}
}

func joinStays(f core.MoveFacts) []string {
	var out []string
	for _, ig := range f.Ignored {
		out = append(out, ig.Path)
	}
	return out
}

func stayedJoinLeaves(rows []uiview.ConfirmRow, shells bool) []string {
	var out []string
	for _, r := range rows {
		switch {
		case strings.HasPrefix(r.Id, "move-ignored"), r.Id == "move-there", r.Id == "move-taken", r.Id == "move-held", r.Id == "move-secrets",
			r.Id == "move-copy", r.Id == "move-room", strings.HasPrefix(r.Id, "move-end-typed"):
			out = append(out, r.Id)
		case !shells && (r.Id == "move-tabs" || strings.HasPrefix(r.Id, "move-shells-run")):
			out = append(out, r.Id)
		}
	}
	return out
}
