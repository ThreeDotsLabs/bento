package settingsview

import (
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const (
	startCardMost  unit.Dp = 688
	startCardShown         = 3
)

type startWay struct {
	c         *widget.Clickable
	id, label string
	primary   bool
	rare      bool
	draw      layout.Widget
}

type startMore struct {
	menu  menus.Menu
	click widget.Clickable
}

func (u *SettingsView) startWaysRow(gtx layout.Context, pane core.ID, ways []startWay) layout.Dimensions {
	var shown []layout.Widget
	var more []startWay
	button := func(w startWay) layout.Widget {
		if w.draw != nil {
			return w.draw
		}
		return func(gtx layout.Context) layout.Dimensions { return u.Button(gtx, w.c, w.id, w.label, w.primary) }
	}
	for _, w := range ways {
		if w.primary {
			shown = append(shown, button(w))
		}
	}
	for _, w := range ways {
		switch {
		case w.primary:
		case w.rare || len(shown) >= startCardShown:
			more = append(more, w)
		default:
			shown = append(shown, button(w))
		}
	}
	if len(more) > 0 {
		if u.startMores == nil {
			u.startMores = map[core.ID]*startMore{}
		}
		m := u.startMores[pane]
		if m == nil {
			m = &startMore{}
			u.startMores[pane] = m
		}
		shown = append(shown, func(gtx layout.Context) layout.Dimensions {
			return m.menu.MoreButton(u.MenusOf(), gtx, &m.click, "btn:start-more:"+string(pane), kit.ButtonRegular, func() []menus.MenuItem {
				items := make([]menus.MenuItem, len(more))
				for i, w := range more {
					if w.draw != nil {
						items[i] = menus.MenuItem{Id: "start-move", Label: "Move to…", Sub: u.MoveOutItems(pane)}
						continue
					}
					items[i] = menus.MenuItem{Id: strings.TrimPrefix(w.id, "btn:"), Label: w.label, Action: w.c.Click}
				}
				return items
			})
		})
	}
	return uiview.FlowRowMiddle(gtx, 8, 8, shown...)
}

func (u *SettingsView) startLogLink(st *uiview.SandboxTab, id string) layout.FlexChild {
	label := "Show the Whole Log"
	if st.LogOpen {
		label = "Hide the Log"
	}
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 28, Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return u.Link(gtx, &st.ShowLog, id, label)
		})
	})
}

func (u *SettingsView) startLogLinkOf(st *uiview.SandboxTab, on bool) layout.FlexChild {
	if !on {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{} })
	}
	return u.startLogLink(st, "btn:sandbox-log")
}

type startMark int

const (
	startRuns startMark = iota
	startFailed
	startCancelled
	startWaits
)

func startMarkOf(blocked, cancelled, waits bool) startMark {
	switch {
	case cancelled:
		return startCancelled
	case blocked:
		return startFailed
	case waits:
		return startWaits
	}
	return startRuns
}

func startStepsBox(rows []layout.FlexChild, onToast bool) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		if len(rows) == 0 {
			return layout.Dimensions{}
		}
		list := func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		}
		if onToast {
			return list(gtx)
		}
		return kit.Group(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 12, Right: 16, Top: 8, Bottom: 8}.Layout(gtx, list)
		})
	})
}

func (u *SettingsView) startLogBox(st *uiview.SandboxTab, id, log string) layout.FlexChild {
	lines := strings.Split(log, "\n")
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.logTerm(gtx, "start-log:"+id, log, &st.LogCopy, &st.LogCopied, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.Y = gtx.Dp(300)
			return u.Lines(gtx, &st.LogList, len(lines), func(gtx layout.Context, i int) layout.Dimensions {
				l := u.TermLabel(lines[i])
				l.Color = theme.TextDim
				return l.Layout(gtx)
			})
		})
	})
}

const logCopiedFor = 2 * time.Second

func (u *SettingsView) logTerm(gtx layout.Context, id, log string, copyLog *widget.Clickable, copiedAt *time.Time, lines layout.Widget) layout.Dimensions {
	if copyLog.Clicked(gtx) {
		u.SetPendingCopy(said.Scrub(log))
		*copiedAt = gtx.Now
	}
	copied := !copiedAt.IsZero() && gtx.Now.Sub(*copiedAt) < logCopiedFor
	if copied {
		u.WakeAt(copiedAt.Add(logCopiedFor))
	}
	return u.TermBlock(gtx, kit.Term{ID: id + ":block", Copy: copyLog, CopyID: id + ":copy", Copied: copied, Lines: u.Area(id, lines)})
}
