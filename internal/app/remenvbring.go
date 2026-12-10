package app

import (
	"errors"
	"strings"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/said"
)

func (a *App) BringHostToMacAndRemove(id core.ID, withWorktrees bool) {
	h, ok := a.State.RemEnv(id)
	if !ok {
		return
	}
	type caller struct {
		pane   core.ID
		branch string
		dir    string
		along  []core.ID
	}
	var callers []caller
	for _, sp := range a.State.Spaces {
		for _, wt := range sp.Worktrees {
			if wt.RemEnv != id {
				continue
			}
			c := caller{branch: wt.Branch, dir: wt.Path}
			for _, tab := range wt.Tabs {
				for _, p := range tab.Panes {
					switch {
					case p.Kind != core.PaneAgent:
					case c.pane == "":
						c.pane = p.ID
					default:
						c.along = append(c.along, p.ID)
					}
				}
			}
			if c.pane != "" {
				callers = append(callers, c)
			}
		}
	}
	if len(callers) == 0 {
		a.RemoveRemEnvWith(id, withWorktrees)
		return
	}
	left := len(callers)
	var failed []string
	ended := func(name string, err error) {
		left--
		if err != nil {
			failed = append(failed, name+": "+strings.TrimSuffix(said.Of(err), "."))
		}
		if left > 0 {
			return
		}
		if len(failed) > 0 {
			a.apply(a.now(), core.AddNotice{Notice: core.Notice{Title: h.Name + " stays in bento",
				Body: plural(len(failed), "agent", "agents") + " couldn't come to this Mac, so " + h.Name + " wasn't removed. " + strings.Join(failed, "; ")}})
			return
		}
		a.RemoveRemEnvWith(id, withWorktrees)
	}
	for _, c := range callers {
		begun := a.Dispatch(a.now(), core.BeginMoveByHand{PaneID: c.pane, Branch: c.branch, AskedBy: "Bring to This Mac and Remove"}) == nil
		a.background(func() {
			f := a.readMoveFacts(c.dir)
			a.post(func() {
				name := a.callerAgentName(c.pane) + " in " + c.branch
				if f.Err != "" {
					if begun {
						_ = a.Dispatch(a.now(), core.EndMoveBegun{PaneID: c.pane})
					}
					ended(name, errors.New(f.Err))
					return
				}
				var ignored []string
				for _, ig := range f.Ignored {
					if !ig.Over {
						ignored = append(ignored, ig.Path)
					}
				}
				part := "Go on here, on this Mac: " + h.Name + " is being removed from bento."
				a.moveAgentThen(a.now(), core.MoveAgentRequested{PaneID: c.pane, Branch: c.branch, Ignored: ignored, Part: part, Along: c.along},
					func(err error) { ended(name, err) })
			})
		})
	}
}
