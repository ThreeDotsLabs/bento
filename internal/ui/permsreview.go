package ui

import (
	"slices"
	"strings"

	"gioui.org/layout"
	"gioui.org/unit"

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
	facts, known := u.ServerFactsOf(sp.ID, s.Worktree, s.Started)
	_, _, written := u.ServerWritten(s.Worktree, s.Started, facts, known)
	if r.Scope.Update(gtx) {
		u.WakeAt(gtx.Now)
	}
	if written && r.Scope.Value == string(core.MCPForSpace) {
		r.Scope.Value = ""
	}
	if written {
		u.RadioChoices(gtx, &r.Scope, kit.ArrowMoves, string(core.MCPForTask), string(core.MCPNever))
	} else {
		u.RadioChoices(gtx, &r.Scope, kit.ArrowMoves, string(core.MCPForSpace), string(core.MCPForTask), string(core.MCPNever))
	}
	question := "Use " + s.Use.Name + " in " + sp.Name + "?"
	if strings.Contains(id, "@") {
		question = "Use this " + s.Use.Name + " in " + sp.Name + "?"
	}
	var rows []layout.Widget
	if !written {
		space := func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.Radio(id+":space", &r.Scope, string(core.MCPForSpace), "In this space")),
				kit.Hspace(6),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Caution(gtx, id+":space", kit.CautionSizeSmall)
				}),
			)
		}
		rows = append(rows, u.permsAnswer(space, id+":space:line", "Every agent in "+sp.Name+", now and later, from its next start, until you change it here.", nil))
	}
	rows = append(rows,
		u.permsAnswer(u.Radio(id+":task", &r.Scope, string(core.MCPForTask), "Only for one worktree"), id+":task:line",
			"Every agent of that worktree, until it goes.", func(gtx layout.Context) layout.Dimensions { return u.permsReviewTask(gtx, r, sp, id) }),
		u.permsAnswer(u.Radio(id+":never", &r.Scope, string(core.MCPNever), "Never"), id+":never:line",
			"Nothing asks about it again, until you change it here.", nil))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		kit.Vspace(18),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUIBold, theme.TextSize, theme.Text, question)
			l.MaxLines = 2
			return u.Area(id+":use", l.Layout)(gtx)
		}),
		kit.Vspace(theme.PadSmall),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.permsAnswers(gtx, rows) }),
		kit.Vspace(theme.PadSmall),
		layout.Rigid(u.Area(id+":note", u.NoteColour("A changed URL or command asks again.", theme.TextDim))),
	)
}

func (u *UI) permsAnswers(gtx layout.Context, rows []layout.Widget) layout.Dimensions {
	return kit.Group(gtx, func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, 2*len(rows))
		for i, w := range rows {
			if i > 0 {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: permsAnswerPad, Right: permsAnswerPad}.Layout(gtx, kit.Hline(kit.GroupHairOn(gtx)))
				}))
			}
			children = append(children, layout.Rigid(w))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

const permsAnswerPad unit.Dp = 16

func (u *UI) permsAnswer(radio layout.Widget, lineID, line string, end layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: permsAnswerPad, Right: permsAnswerPad, Top: 3, Bottom: 9}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(radio),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Top: -5, Left: kit.CheckWords}.Layout(gtx, u.Area(lineID, u.NoteColour(line, theme.TextDim)))
						}),
					)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if end == nil {
						return layout.Dimensions{}
					}
					return layout.Inset{Left: theme.Pad, Top: 6}.Layout(gtx, end)
				}),
			)
		})
	}
}

func (u *UI) permsReviewTask(gtx layout.Context, r *settingsview.PermsReview, sp core.Space, id string) layout.Dimensions {
	name := "a worktree"
	if wt, ok := u.state.Worktree(r.Task); ok {
		name = wt.DisplayName()
	}
	return u.PopUp(gtx, id+":task-pick", name, "", func() []menus.MenuItem {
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
		id := "perms-review:" + s.Key + "@" + w.Where
		alone := len(s.Waits) == 1 && !settingsview.WaitsForWord(s.Use)
		children = append(children,
			kit.Vspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.PermsBeside(gtx, f, sp, s.Started, &o, id, alone || f.Perms.Task == w.Worktree)
			}),
		)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}
