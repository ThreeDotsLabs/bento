package settingsview

import (
	"image/color"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/sandbox"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const netLevelsOff = "The HTTPS choices are off because Docker can't use Linux's network filter here."

const netCheckEvery = time.Minute

func (u *SettingsView) netFilter(f *SandboxForm) sandbox.NetFilterReport {
	src := u.Sandbox()
	if src == nil || f.Sb.Type != core.SandboxDocker {
		return sandbox.NetFilterReport{}
	}
	r := src.NetFilter()
	if _, looked := src.SandboxDetection(); !looked || r.Checking || !r.At.IsZero() {
		return r
	}
	if now := u.Now(); f.netAsked.IsZero() || now.Sub(f.netAsked) >= netCheckEvery {
		f.netAsked = now
		src.CheckNetFilter(false)
	}
	return r
}

func (u *SettingsView) netFaultInRow(gtx layout.Context, f *SandboxForm, r sandbox.NetFilterReport, works bool, now core.NetParts) layout.Dimensions {
	w := &u.Settings.Win.Sp
	again := w.Click("btn:net-check-again")
	if again.Clicked(gtx) && !r.Checking {
		u.Sandbox().CheckNetFilter(true)
	}
	open := !works || w.Toggle(gtx, "btn:net-how-to-fix")
	_, known := r.Fault.FixWords()
	buttons := func(gtx layout.Context) layout.Dimensions {
		var btns []layout.Widget
		if works && known {
			word := "How to Fix"
			if open {
				word = "Hide the Fix"
			}
			btns = append(btns, func(gtx layout.Context) layout.Dimensions {
				return u.SmallButton(gtx, w.Click("btn:net-how-to-fix"), "btn:net-how-to-fix", word, false)
			})
		}
		word := "Check Again"
		if r.Checking {
			word = "Checking…"
		}
		btns = append(btns, func(gtx layout.Context) layout.Dimensions {
			if r.Checking {
				gtx = gtx.Disabled()
			}
			return u.SmallButton(gtx, again, "btn:net-check-again", word, false)
		})
		if r.Again && !r.Checking {
			btns = append(btns, u.Area("net-checked", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "checked "+checkedAgo(u.Now().Sub(r.At))).Layout))
		}
		return uiview.FlowRowMiddle(gtx, 8, 6, btns...)
	}
	fix := u.netFix("net-fix", *r.Fault, "Check Again")
	if works {
		children := []layout.FlexChild{
			layout.Rigid(u.Area("net-levels-off", u.NoteColour(netLevelsOff, theme.TextDim))), kit.Vspace(6), layout.Rigid(buttons),
		}
		if open && known {
			children = append(children, kit.Vspace(6), layout.Rigid(fix))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
	sp, _ := u.State().Space(f.spaceID)
	on := "To go on without the fix, tick a box below."
	if now.MacPorts && now.Local {
		on = "To go on without the fix, choose " + sandbox.LevelName(core.InternetEveryPort) + "."
	}
	return u.rowBox(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.CautionBefore(gtx, "net-doesnt-start", u.Area("net-doesnt-start", u.NoteColour("Agents in "+sp.Name+" don't start with this setting.", theme.Caution)))
			}), kit.Vspace(4),
			layout.Rigid(u.Area("net-why", u.NoteColour("To block addresses, bento needs Linux's network filter, and Docker can't use it on this Mac. Until that's fixed, both HTTPS choices are off, and so is blocking your Mac's ports or the local network.", theme.Text))), kit.Vspace(8),
			layout.Rigid(fix), kit.Vspace(8),
			layout.Rigid(buttons), kit.Vspace(10),
			layout.Rigid(u.Area("net-go-on", u.NoteColour(on, theme.TextDim))),
		)
	})(gtx)
}

func checkedAgo(d time.Duration) string {
	if d < time.Minute {
		return "just now"
	}
	return core.FormatDuration(d) + " ago"
}

func (u *SettingsView) netFix(id string, f core.NetFault, press string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		w, ok := f.FixWords()
		if !ok {
			words := "bento doesn't know a fix for this one."
			if f.Said != "" {
				words += " " + f.Said
			}
			return u.Area(id+":unknown", u.NoteColour(words, theme.TextDim))(gtx)
		}
		children := []layout.FlexChild{
			layout.Rigid(u.Area(id+":title", func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUIBold, theme.TextSizeNote, theme.Text, "To fix it: "+w.Title)
				l.MaxLines = 0
				return l.Layout(gtx)
			})), kit.Vspace(2),
			layout.Rigid(u.Area(id, u.NoteColour(w.Text+" Then press "+press+".", theme.TextDim))),
		}
		if w.Command != "" {
			children = append(children, kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(420))
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return u.InstallLine(gtx, u.Settings.Win.Sp.Click(id+":command:copy"), id+":command", w.Command)
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

func (u *SettingsView) netFaultOnCard(pane core.Pane, f core.NetFault, retry *widget.Clickable) []layout.FlexChild {
	st := u.SandboxTabOf(pane.ID)
	id := string(pane.ID)
	sp, _, _, _ := u.State().Pane(pane.ID)
	in := func(w layout.Widget) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 28}.Layout(gtx, w)
		})
	}
	text := func(label string, ink color.NRGBA, words string) layout.FlexChild {
		return in(u.Area(label, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSize, ink, words)
			l.MaxLines = 0
			return l.Layout(gtx)
		}))
	}
	mode := sandbox.ForPane(sp, pane, u.State().Sandboxing.UsualNetwork).Net()
	out := []layout.FlexChild{kit.Vspace(4), text("start-error-why:"+id, theme.Text, f.Words(sp.Name, mode))}
	if _, known := f.FixWords(); known {
		out = append(out, kit.Vspace(10), in(u.netFix("start-fix-how:"+id, f, "Try Again")))
	} else if f.Said != "" {
		out = append(out, kit.Vspace(4), in(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, f.Said)
			l.MaxLines, l.Truncator = didntStartSaidLines, "…"
			return u.Tipped(gtx, "tooltip:start-error:"+id, f.Said, kit.LabelledBox("start-error-said:"+id, l.Layout))
		}))
	}
	out = append(out, kit.Vspace(12), in(func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = 0
		return u.Button(gtx, retry, "btn:retry:"+id, "Try Again", true)
	}), kit.Vspace(16), in(func(gtx layout.Context) layout.Dimensions {
		size := gtx.Constraints.Max
		size.Y = max(gtx.Dp(1), 1)
		kit.FillRect(gtx, size, theme.Border)
		return layout.Dimensions{Size: size}
	}), kit.Vspace(14), in(u.Label(theme.FontUIBold, theme.TextSize, theme.Text, "Or go on without the limits").Layout), kit.Vspace(4),
		text("start-open-reaches:"+id, theme.TextDim, "Agents can then reach services on your Mac, such as a database, and other devices on your network. They still can't see files outside the project."),
		kit.Vspace(10), in(func(gtx layout.Context) layout.Dimensions {
			if st.OpenOnce.Clicked(gtx) {
				u.CountUse(func(c *reportpb.Usage) { c.Sandboxes.StartStopped.Then.StartedWithoutNetworkLimits++ })
				u.Sink().Push(core.OpenNetwork{PaneID: pane.ID})
			}
			btns := []layout.Widget{func(gtx layout.Context) layout.Dimensions {
				return u.widerButton(gtx, &st.OpenOnce, "btn:start-open-once:"+id, "Start Without Limits, This Once")
			}}
			if pane.SandboxPick == nil && sp.Sandbox.Type.Containers() {
				if st.OpenSpace.Clicked(gtx) {
					u.OpenConfirm(u.openNetworkConfirm(sp, pane.ID))
				}
				btns = append(btns, func(gtx layout.Context) layout.Dimensions {
					return u.widerButton(gtx, &st.OpenSpace, "btn:start-open-space:"+id, "Turn Off Limits in "+sp.Name+"…")
				})
			}
			return uiview.FlowRowMiddle(gtx, 8, 8, btns...)
		}), kit.Vspace(6), text("start-open-once-how-long:"+id, theme.TextDim, "This Once: only this agent, until you close this tab."))
	return out
}

func (u *SettingsView) openNetworkConfirm(sp core.Space, pane core.ID) uiview.ConfirmSpec {
	row := func(id, kind, words string) uiview.ConfirmRow {
		return uiview.ConfirmRow{Id: id, Kind: kind, Prose: true, Name: words}
	}
	return uiview.ConfirmSpec{
		Title: "Turn off network limits in " + sp.Name + "?",
		Rows: []uiview.ConfirmRow{
			row("who", "Who", "Every agent you start in "+sp.Name+", now and later"),
			row("reaches", "Can reach", "Services on this Mac, such as a database, and other devices on your network"),
			row("until", "Until", "You change Network in Settings › "+sp.Name+" › Sandbox"),
			row("saved", "Saved in", ".bento/space.local.yml, only for you"),
		},
		Action: "Turn Off and Start", Widens: true, Wide: true,
		Do: func() {
			u.CountUse(func(c *reportpb.Usage) { c.Sandboxes.StartStopped.Then.NetworkLimitsTurnedOff++ })
		},
		Cmd:  core.LoosenSpaceNetwork{SpaceID: sp.ID},
		Also: []core.Command{core.RestartPane{PaneID: pane}},
	}
}

func (u *SettingsView) widerButton(gtx layout.Context, c *widget.Clickable, id, label string) layout.Dimensions {
	return u.ButtonWith(gtx, c, id, kit.ButtonPlain, kit.ButtonRegular, func(ink color.NRGBA) layout.Widget {
		word := u.ButtonLabel(kit.ButtonRegular, label)(ink)
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.Caution(gtx, id, kit.CautionSizeSmall) }),
				kit.Hspace(6), layout.Rigid(word))
		}
	})
}
