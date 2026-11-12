package ui

import (
	"image"
	"image/color"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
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

func (u *UI) runMenuItem(sp core.Space, wt core.Worktree) menuItem {
	if sp.Run == "" {
		return menuItem{id: "run", label: "Run", disabled: true, hint: "no run command: Space Settings › Agent"}
	}
	label := "Run"
	if _, running := u.runOf(wt); running {
		label = "Stop"
	}
	return menuItem{id: "run", label: label + " " + sp.Run, hint: u.hint(keymap.RunToggle), action: func() { u.toggleRun(wt) }}
}

func (v *runView) deaf(now time.Time, does string) bool {
	if does != v.was {
		if v.was != "" {
			v.swapped = now
		}
		v.was = does
	}
	return !v.swapped.IsZero() && now.Sub(v.swapped) < noticeSwapGuard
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
	does, id, tip, icon, colour := "run", "btn:run", "Run "+sp.Run, u.icons.play, theme.TextDim
	if running {
		does, id, tip, icon, colour = "stop", "btn:run-stop", "Stop "+sp.Run, u.icons.stop, theme.Danger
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
	if stopping {
		u.wakeAt(gtx.Now.Add(runStopWait))
		return v.click.Layout(gtx, labelled(id+":busy", func(gtx layout.Context) layout.Dimensions {
			px := gtx.Dp(28)
			gtx.Constraints = layout.Exact(image.Pt(px, px))
			return layout.Center.Layout(gtx, u.loader(theme.TextDim, loaderSmall))
		}))
	}
	button := func(gtx layout.Context) layout.Dimensions {
		return u.glyphButton(gtx, &v.click, id, func(gtx layout.Context, _ color.NRGBA) layout.Dimensions {
			return drawIcon(gtx, icon, colour)
		}, false, 28)
	}
	return u.tipWith(gtx, id, tip, u.hint(keymap.RunToggle), tipBelowEnd, button)
}

const runStopWait = 6 * time.Second
