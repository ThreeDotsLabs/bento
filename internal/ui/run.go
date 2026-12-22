package ui

import (
	"cmp"
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type runView struct {
	click    widget.Clickable
	stopping map[core.ID]time.Time
	was      string
	swapped  time.Time
}

func (u *UI) runOf(wt core.Worktree) (pane core.Pane, running bool) {
	t := core.RunTabOf(&wt)
	if t == nil {
		return core.Pane{}, false
	}
	pane = t.Active()
	term := u.shells(pane.ID)
	if term == nil {
		return pane, false
	}
	_, exited := term.ExitCode()
	return pane, !exited
}

func (u *UI) runShown(sp core.Space, wt core.Worktree) bool {
	if sp.Run != "" {
		return true
	}
	_, running := u.runOf(wt)
	return running
}

func (u *UI) toggleRun(wt core.Worktree) {
	if pane, running := u.runOf(wt); running {
		u.stopRun(wt, pane)
		return
	}
	u.sink.Push(core.Run{WorktreeID: wt.ID})
}

func (u *UI) stopRun(wt core.Worktree, pane core.Pane) {
	v := &u.run
	if v.stopping == nil {
		v.stopping = map[core.ID]time.Time{}
	}
	v.stopping[pane.ID] = time.Now()
	u.sink.Push(core.StopRun{WorktreeID: wt.ID})
}

func (u *UI) runMenuItem(sp core.Space, wt core.Worktree) menus.MenuItem {
	if sp.Run == "" {
		return menus.MenuItem{Id: "run", Label: "Run", Disabled: true, Hint: "no run command: Space Settings › Agent"}
	}
	label := "Run " + sp.Run
	if sp.RunName != "" {
		label = sp.RunName
	}
	if _, running := u.runOf(wt); running {
		label = "Stop " + cmp.Or(sp.RunName, sp.Run)
	}
	return menus.MenuItem{Id: "run", Label: label, Hint: u.Hint(keymap.RunToggle), Of: keymap.RunToggle, Action: func() { u.toggleRun(wt) }}
}

func (u *UI) runSpaceItems(sp core.Space) []menus.MenuItem {
	if sp.Run == "" || len(sp.Worktrees) == 0 {
		return nil
	}
	wt := sp.Worktrees[0]
	active := false
	for i := range sp.Worktrees {
		if w := &sp.Worktrees[i]; w.ID == u.state.ActiveWorktreeID && !w.Removing && !w.Gone {
			wt, active = *w, true
		}
	}
	item := u.runMenuItem(sp, wt)
	item.Id = "space-run"
	if sp.RunName == "" {
		item.Label = strings.TrimPrefix(item.Label, "Run ")
	}
	if !active {
		item.Hint = ""
	}
	return []menus.MenuItem{item, menus.Separator()}
}

func (v *runView) deaf(now time.Time, does string) bool {
	if does != v.was {
		if v.was != "" {
			v.swapped = now
		}
		v.was = does
	}
	return !v.swapped.IsZero() && now.Sub(v.swapped) < uiview.NoticeSwapGuard
}

func (u *UI) runButton(gtx layout.Context, sp core.Space, wt core.Worktree) layout.Dimensions {
	v := &u.run
	pane, running := u.runOf(wt)
	stopAt, stopping := v.stopping[pane.ID]
	switch {
	case !running:
		delete(v.stopping, pane.ID)
		stopping = false
	case stopping && time.Since(stopAt) > runStopWait:
		delete(v.stopping, pane.ID)
		stopping = false
	}
	does, id, tip, icon, colour := "run", "btn:run", "Run "+sp.Run, u.icons.Play, theme.TextDim
	if sp.RunName != "" {
		tip = sp.RunName + " · " + sp.Run
	}
	if running {
		does, id, tip, icon, colour = "stop", "btn:run-stop", "Stop "+sp.Run, u.icons.Stop, theme.Danger
	}
	if sp.Run == "" {
		tip = "Stop " + pane.Command
	}
	deaf := v.deaf(gtx.Now, does)
	if v.click.Clicked(gtx) && !deaf && !stopping {
		if running {
			u.stopRun(wt, pane)
		} else if sp.Run != "" {
			u.sink.Push(core.Run{WorktreeID: wt.ID})
		}
	}
	var load kit.Load
	if stopping {
		load = kit.Load{What: kit.CmpOr(sp.Run, pane.Command) + " is ending", Op: "run/stop", Place: string(wt.RemEnv), Since: stopAt}
	}
	said := u.ShortLoad(gtx, "run-stop-wait:"+string(pane.ID), load)
	if stopping {
		u.WakeAt(gtx.Now.Add(runStopWait))
		spin := func(gtx layout.Context) layout.Dimensions {
			return v.click.Layout(gtx, kit.Labelled(id+":busy", func(gtx layout.Context) layout.Dimensions {
				px := gtx.Dp(28)
				gtx.Constraints = layout.Exact(image.Pt(px, px))
				return layout.Center.Layout(gtx, u.Loader(theme.TextDim, uiview.LoaderSmall))
			}))
		}
		if said == "" {
			return spin(gtx)
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(kit.LabelledBox("run-stop-wait:"+said, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, said).Layout)),
			kit.Hspace(4),
			layout.Rigid(spin),
		)
	}
	button := func(gtx layout.Context) layout.Dimensions {
		return u.GlyphButton(gtx, &v.click, id, func(gtx layout.Context, _ color.NRGBA) layout.Dimensions {
			return kit.DrawIcon(gtx, icon, colour)
		}, false, 28)
	}
	return u.TipWith(gtx, id, tip, u.Hint(keymap.RunToggle), kit.TipBelowEnd, button)
}

const runStopWait = 6 * time.Second
