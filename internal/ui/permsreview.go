package ui

import (
	"slices"
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) ReviewServer(pane core.ID, name string) {
	sp, wt, p, ok := u.state.Pane(pane)
	if !ok {
		return
	}
	if name == "" {
		waiting := u.McpWaiting(p)
		if len(waiting) == 0 {
			return
		}
		name = waiting[0].Name
		for _, x := range waiting {
			if u.McpAsked(pane, x.Name) {
				name = x.Name
				break
			}
		}
	}
	u.OpenPermissions(core.OpenPermissions{SpaceID: sp.ID, Server: name, Task: wt.ID})
}

func (u *UI) permsReviewLoad(sp core.Space, s *uiview.PermServer, r *settingsview.PermsReview, task core.ID) {
	if r.Loaded {
		return
	}
	r.Loaded = true
	r.Task = core.ID(kit.CmpOr(string(task), string(s.Worktree)))
	decided, on := u.state.MCPConsented(sp.ID, "", s.Use.Name, s.Hash)
	switch {
	case decided && on:
		r.Was = core.MCPForSpace
	case decided:
		r.Was = core.MCPNever
	default:
		for _, c := range u.state.MCP.Consents {
			if c.SpaceID == sp.ID && c.Name == s.Use.Name && c.Hash == s.Hash && c.WorktreeID != "" && c.Use {
				r.Was, r.WasTask = core.MCPForTask, c.WorktreeID
				if task == "" {
					r.Task = c.WorktreeID
				}
				break
			}
		}
	}
	r.Scope.Value = string(r.Was)
}

func (u *UI) PermsReviewBlock(gtx layout.Context, f *settingsview.SpaceMCPForm, sp core.Space, s *uiview.PermServer, id string) layout.Dimensions {
	r := f.ReviewOf(id)
	r.Name, r.Hash = s.Use.Name, s.Hash
	u.permsReviewLoad(sp, s, r, f.Perms.Task)
	x := s.Started
	facts, known := u.ServerFactsOf(sp.ID, s.Worktree, x)
	_, _, written := u.ServerWritten(s.Worktree, x, facts, known)
	if r.Scope.Update(gtx) {
		u.WakeAt(gtx.Now)
	}
	if written && r.Scope.Value == string(core.MCPForSpace) {
		r.Scope.Value = ""
	}
	prefix := "perms-review"
	if at := strings.Index(id, "@"); at >= 0 {
		prefix += id[at:]
	}
	if written {
		u.RadioChoices(gtx, &r.Scope, kit.ArrowMoves, string(core.MCPForTask), string(core.MCPNever))
	} else {
		u.RadioChoices(gtx, &r.Scope, kit.ArrowMoves, string(core.MCPForSpace), string(core.MCPForTask), string(core.MCPNever))
	}
	children := []layout.FlexChild{
		kit.Vspace(theme.PadSmall),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.ServerFacts(gtx, x, s.Worktree, &r.SignIn, prefix, facts, known)
		}),
		kit.Vspace(theme.Pad),
		layout.Rigid(u.Area(id+":use", u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, "Use it").Layout)),
		kit.Vspace(2),
	}
	if !written {
		children = append(children, layout.Rigid(u.Radio(id+":space", &r.Scope, string(core.MCPForSpace), "This space · every agent in "+sp.Name+", from its next start")))
	}
	children = append(children,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.Radio(id+":task", &r.Scope, string(core.MCPForTask), "Only for a task")),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.permsReviewTask(gtx, r, sp, id) }),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "· until the worktree goes").Layout),
			)
		}),
		layout.Rigid(u.Radio(id+":never", &r.Scope, string(core.MCPNever), "Never here · it stays Off and nothing asks about it again")),
		kit.Vspace(4),
		layout.Rigid(u.Area(id+":note", u.NoteColour("Saved with OK for this exact definition: a changed URL or command asks again. Once it is on, an agent that started without it offers to restart.", theme.TextDim))),
	)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) permsReviewTask(gtx layout.Context, r *settingsview.PermsReview, sp core.Space, id string) layout.Dimensions {
	name := "a worktree"
	if wt, ok := u.state.Worktree(r.Task); ok {
		name = wt.DisplayName()
	}
	return r.TaskMenu.LayoutLazy(&u.Menus, gtx, func(gtx layout.Context) layout.Dimensions {
		return u.DropButton(gtx, &r.TaskBtn, id+":task-pick", nil, name, r.TaskMenu.Area.Active())
	}, func() []menus.MenuItem {
		var items []menus.MenuItem
		for _, wt := range sp.Worktrees {
			wid := wt.ID
			items = append(items, menus.MenuItem{Id: "perms-review-task:" + wt.DisplayName(), Label: wt.DisplayName(), Radio: true, Ticked: wid == r.Task, Action: func() {
				r.Task, r.Scope.Value = wid, string(core.MCPForTask)
			}})
		}
		return items
	})
}

func (u *UI) SpaceWaiting(sp core.Space) []uiview.WaitingUse {
	var out []uiview.WaitingUse
	for _, wt := range sp.Worktrees {
		for _, t := range wt.Tabs {
			for _, p := range t.Panes {
				for _, x := range u.McpWaiting(p) {
					if !slices.ContainsFunc(out, func(w uiview.WaitingUse) bool { return w.Use.Name == x.Name && w.Use.Hash == x.Hash }) {
						out = append(out, uiview.WaitingUse{Use: x, Worktree: wt.ID, Where: wt.DisplayName()})
					}
				}
			}
		}
	}
	return out
}

func (u *UI) PermsBesideBlocks(gtx layout.Context, f *settingsview.SpaceMCPForm, sp core.Space, s *uiview.PermServer) layout.Dimensions {
	children := make([]layout.FlexChild, 0, 2*len(s.Waits))
	for _, w := range s.Waits {
		o := *s
		o.Use, o.Started, o.Worktree, o.Hash = settingsview.PlanUseOf(w.Use), w.Use, w.Worktree, w.Use.Hash
		o.Waits = []uiview.WaitingUse{w}
		_, head := settingsview.BesideWords(o)
		id := "perms-review:" + s.Key + "@" + w.Where
		children = append(children,
			kit.Vspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUIMedium, theme.TextSizeNote, uiview.SbAmber(), head)
				l.MaxLines = 2
				return u.Area(id+":head", l.Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.PermsReviewBlock(gtx, f, sp, &o, id) }),
		)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}
