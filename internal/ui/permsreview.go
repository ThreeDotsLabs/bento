package ui

import (
	"slices"
	"strings"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) reviewServer(pane core.ID, name string) {
	sp, wt, p, ok := u.state.Pane(pane)
	if !ok {
		return
	}
	if name == "" {
		waiting := u.mcpWaiting(p)
		if len(waiting) == 0 {
			return
		}
		name = waiting[0].Name
		for _, x := range waiting {
			if u.mcpAsked(pane, x.Name) {
				name = x.Name
				break
			}
		}
	}
	u.openPermissions(core.OpenPermissions{SpaceID: sp.ID, Server: name, Task: wt.ID})
}

type permsReview struct {
	name, hash string
	scope      widget.Enum
	task       core.ID
	taskBtn    widget.Clickable
	taskMenu   menu
	signIn     widget.Clickable
	was        core.MCPScope
	wasTask    core.ID
	loaded     bool
}

func (f *spaceMCPForm) reviewOf(id string) *permsReview {
	if f.reviews == nil {
		f.reviews = map[string]*permsReview{}
	}
	r := f.reviews[id]
	if r == nil {
		r = &permsReview{}
		r.taskMenu.area.Activation = pointer.ButtonPrimary
		r.taskMenu.area.AbsolutePosition = true
		f.reviews[id] = r
	}
	return r
}

func waitsForWord(x mcp.Use) bool {
	return x.Route == mcp.Off && x.Source == mcp.FromProject
}

func (u *UI) permsReviewLoad(sp core.Space, s *permServer, r *permsReview, task core.ID) {
	if r.loaded {
		return
	}
	r.loaded = true
	r.task = core.ID(cmpOr(string(task), string(s.worktree)))
	decided, on := u.state.MCPConsented(sp.ID, "", s.use.Name, s.hash)
	switch {
	case decided && on:
		r.was = core.MCPForSpace
	case decided:
		r.was = core.MCPNever
	default:
		for _, c := range u.state.MCP.Consents {
			if c.SpaceID == sp.ID && c.Name == s.use.Name && c.Hash == s.hash && c.WorktreeID != "" && c.Use {
				r.was, r.wasTask = core.MCPForTask, c.WorktreeID
				if task == "" {
					r.task = c.WorktreeID
				}
				break
			}
		}
	}
	r.scope.Value = string(r.was)
}

func (f *spaceMCPForm) reviewCommands(sp core.Space) []core.Command {
	var out []core.Command
	ids := make([]string, 0, len(f.reviews))
	for id := range f.reviews {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		r := f.reviews[id]
		scope := core.MCPScope(r.scope.Value)
		if !r.loaded || scope == "" || scope == r.was && (scope != core.MCPForTask || r.task == r.wasTask) {
			continue
		}
		cmd := core.DecideMCPServer{SpaceID: sp.ID, Name: r.name, Hash: r.hash, Scope: scope, At: time.Now()}
		if scope == core.MCPForTask {
			cmd.WorktreeID = r.task
		}
		out = append(out, cmd)
	}
	return out
}

func (u *UI) permsReviewBlock(gtx layout.Context, f *spaceMCPForm, sp core.Space, s *permServer, id string) layout.Dimensions {
	r := f.reviewOf(id)
	r.name, r.hash = s.use.Name, s.hash
	u.permsReviewLoad(sp, s, r, f.perms.task)
	x := s.started
	facts, known := u.serverFactsOf(sp.ID, s.worktree, x)
	_, _, written := u.serverWritten(s.worktree, x, facts, known)
	if r.scope.Update(gtx) {
		u.wakeAt(gtx.Now)
	}
	if written && r.scope.Value == string(core.MCPForSpace) {
		r.scope.Value = ""
	}
	prefix := "perms-review"
	if at := strings.Index(id, "@"); at >= 0 {
		prefix += id[at:]
	}
	children := []layout.FlexChild{
		vspace(theme.PadSmall),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.serverFacts(gtx, x, s.worktree, &r.signIn, prefix, facts, known)
		}),
		vspace(theme.Pad),
		layout.Rigid(u.area(id+":use", u.label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, "Use it").Layout)),
		vspace(2),
	}
	if !written {
		children = append(children, layout.Rigid(u.radio(id+":space", &r.scope, string(core.MCPForSpace), "This space · every agent in "+sp.Name+", from its next start")))
	}
	children = append(children,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.radio(id+":task", &r.scope, string(core.MCPForTask), "Only for a task")),
				hspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.permsReviewTask(gtx, r, sp, id) }),
				hspace(theme.PadSmall),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "· until the worktree goes").Layout),
			)
		}),
		layout.Rigid(u.radio(id+":never", &r.scope, string(core.MCPNever), "Never here · it stays Off and nothing asks about it again")),
		vspace(4),
		layout.Rigid(u.area(id+":note", u.noteColour("Saved with OK for this exact definition: a changed URL or command asks again. Once it is on, an agent that started without it offers to restart.", theme.TextDim))),
	)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) permsReviewTask(gtx layout.Context, r *permsReview, sp core.Space, id string) layout.Dimensions {
	name := "a worktree"
	if wt, ok := u.state.Worktree(r.task); ok {
		name = wt.DisplayName()
	}
	return r.taskMenu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
		return u.dropButton(gtx, &r.taskBtn, id+":task-pick", nil, name, r.taskMenu.area.Active())
	}, func() []menuItem {
		var items []menuItem
		for _, wt := range sp.Worktrees {
			wid := wt.ID
			items = append(items, menuItem{id: "perms-review-task:" + wt.DisplayName(), label: wt.DisplayName(), ticked: wid == r.task, action: func() {
				r.task, r.scope.Value = wid, string(core.MCPForTask)
			}})
		}
		return items
	})
}

func (u *UI) spaceWaiting(sp core.Space) []waitingUse {
	var out []waitingUse
	for _, wt := range sp.Worktrees {
		for _, t := range wt.Tabs {
			for _, p := range t.Panes {
				for _, x := range u.mcpWaiting(p) {
					if !slices.ContainsFunc(out, func(w waitingUse) bool { return w.use.Name == x.Name && w.use.Hash == x.Hash }) {
						out = append(out, waitingUse{use: x, worktree: wt.ID, where: wt.DisplayName()})
					}
				}
			}
		}
	}
	return out
}

func waitingOutsidePlan(waiting []waitingUse, plan mcp.SpacePlan) []waitingUse {
	var out []waitingUse
	for _, w := range waiting {
		inPlan := slices.ContainsFunc(plan.Uses, func(y mcp.Use) bool { return y.Name == w.use.Name })
		seen := slices.ContainsFunc(out, func(o waitingUse) bool { return o.use.Name == w.use.Name })
		if !inPlan && !seen {
			out = append(out, w)
		}
	}
	return out
}

func waitingBeside(waiting []waitingUse, s permServer) []waitingUse {
	var out []waitingUse
	for _, w := range waiting {
		if w.use.Name != s.use.Name || w.use.Hash == s.hash {
			continue
		}
		if !slices.ContainsFunc(out, func(o waitingUse) bool { return o.where == w.where }) {
			out = append(out, w)
		}
	}
	return out
}

type waitingUse struct {
	use      core.MCPServerUse
	worktree core.ID
	where    string
}

func besideWords(s permServer) (line, head string) {
	w := s.waits[0]
	line = "new in " + w.where + "'s .mcp.json"
	if len(s.waits) > 1 {
		line = "new in " + itoa(len(s.waits)) + " worktrees' .mcp.json"
	}
	return line, "Another " + s.use.Name + ", in " + w.where + "'s .mcp.json: agents there have no " + s.use.Name + " until you say so"
}

func (u *UI) permsBesideBlocks(gtx layout.Context, f *spaceMCPForm, sp core.Space, s *permServer) layout.Dimensions {
	children := make([]layout.FlexChild, 0, 2*len(s.waits))
	for _, w := range s.waits {
		o := *s
		o.use, o.started, o.worktree, o.hash = planUseOf(w.use), w.use, w.worktree, w.use.Hash
		o.waits = []waitingUse{w}
		_, head := besideWords(o)
		id := "perms-review:" + s.key + "@" + w.where
		children = append(children,
			vspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUIMedium, theme.TextSizeNote, sbAmber(), head)
				l.MaxLines = 2
				return u.area(id+":head", l.Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.permsReviewBlock(gtx, f, sp, &o, id) }),
		)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func planUseOf(x core.MCPServerUse) mcp.Use {
	s := mcp.Server{Name: x.Name, URL: x.URL, Source: mcp.FromProject}
	if x.URL != "" {
		s.Transport = mcp.HTTP
	} else if fields := strings.Fields(x.Command); len(fields) > 0 {
		s.Command, s.Args = fields[0], fields[1:]
	}
	return mcp.Use{Server: s, Route: mcp.Off, Why: x.Why}
}
