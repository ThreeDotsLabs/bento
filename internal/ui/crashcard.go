package ui

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) SetCrashInfo(c uiview.CrashInfo) { u.crash = c }

func (u *UI) ContainPanics(rec *crash.Recorder) { u.loud, u.rec = false, rec }

const partTab = "this tab"

type crashCard struct {
	try, copy, show, closeTab, details widget.Clickable
	open                               bool
	rep                                crash.Report
	since                              time.Time
	episodes                           int
}

func (c *crashCard) failed(rep crash.Report, again bool) {
	c.rep = rep
	if !again {
		c.since = rep.At
		c.episodes++
		c.open = false
	}
}

func (c *crashCard) when() string {
	s := c.since.Format("15:04:05")
	if c.episodes > 1 {
		s += fmt.Sprintf(" · %d times since bento started", c.episodes)
	}
	return s
}

func (u *UI) reportText(rep crash.Report) string {
	return rep.Text(u.crash.Version, u.Screen())
}

func (u *UI) layoutCrashCard(gtx layout.Context, name string, c *crashCard) layout.Dimensions {
	size := gtx.Constraints.Max
	if c.try.Clicked(gtx) {
		u.WakeAt(gtx.Now)
	}
	if c.copy.Clicked(gtx) {
		u.pendingCopy = u.reportText(c.rep)
		u.WakeAt(gtx.Now)
	}
	if c.show.Clicked(gtx) && u.crash.ShowLog != nil {
		u.crash.ShowLog()
	}
	if c.details.Clicked(gtx) {
		c.open = !c.open
	}
	if name == partTab && c.closeTab.Clicked(gtx) {
		if tab, ok := u.state.ActiveTab(); ok {
			u.CloseTab(tab)
		}
	}
	narrow := size.X < gtx.Dp(480)
	width := min(gtx.Dp(560), size.X-gtx.Dp(2*theme.Pad))
	sentence := "bento hit an error while drawing it. The rest of the window works, and your agents keep running."
	if narrow {
		sentence = "The rest of the window works."
	}
	title := uiview.UpperFirst(name) + " couldn't be drawn"
	if narrow {
		title = uiview.UpperFirst(strings.TrimSuffix(strings.TrimPrefix(name, "the "), " window")) + " couldn't be drawn"
	}
	body := func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.crashTitle(gtx, title, theme.TextSizeTitle)
			}),
			kit.Vspace(6),
			layout.Rigid(u.wrapped(theme.TextDim, sentence)),
			kit.Vspace(12),
		}
		if narrow {
			children = append(children, layout.Rigid(u.factWrapped(theme.FontMono, c.rep.Origin)))
		} else {
			children = append(children,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.crashFacts(gtx, c.rep.Origin, u.Screen(), c.when())
				}),
				kit.Vspace(10),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.crashDetails(gtx, name, c)
				}),
			)
		}
		children = append(children, kit.Vspace(14), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			buttons := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &c.try, "crash-try:"+name, "Try Again", true)
				}),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &c.copy, "crash-copy:"+name, "Copy Report", false)
				}),
			}
			if !narrow && u.crash.ShowLog != nil {
				buttons = append(buttons, kit.Hspace(theme.Pad), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &c.show, "crash-show:"+name, "Show crash.log", false)
				}))
			}
			if name != partFeedback {
				fl := core.FeedbackFailure{Kind: core.FailurePart, Sentence: title, Crash: u.reportText(c.rep), Crashed: uiview.UpperFirst(name)}
				buttons = append(buttons, kit.Hspace(theme.Pad), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.FeedbackAbout(gtx, "crash:"+name, fl)
				}))
			}
			if !narrow && name == partTab {
				buttons = append(buttons,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Link(gtx, &c.closeTab, "crash-close:"+name, "Close Tab")
					}),
				)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, buttons...)
		}))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
	return u.Area("broken:"+name, func(gtx layout.Context) layout.Dimensions {
		layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, size.Y)}
			return u.Surface(gtx, 8, func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(unit.Dp(18)).Layout(gtx, body)
			})
		})
		return layout.Dimensions{Size: size}
	})(gtx)
}

func (u *UI) crashTitle(gtx layout.Context, title string, size unit.Sp) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.FailMark(gtx, gtx.Dp(16)) }),
		kit.Hspace(theme.Pad),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUIBold, size, theme.Text, title)
			l.MaxLines = 2
			return l.Layout(gtx)
		}),
	)
}

func (u *UI) wrapped(c color.NRGBA, s string) layout.Widget {
	l := u.Label(theme.FontUI, theme.TextSize, c, s)
	l.MaxLines = 0
	return l.Layout
}

func (u *UI) factWrapped(face font.Font, s string) layout.Widget {
	l := u.Label(face, theme.TextSizeNote, theme.Text, s)
	l.MaxLines = 0
	return l.Layout
}

func (u *UI) crashFacts(gtx layout.Context, origin, screen, when string) layout.Dimensions {
	fact := func(k, v string, face font.Font) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if v == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(84)
						return u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, k).Layout(gtx)
					}),
					layout.Flexed(1, kit.LabelledBox("crash-fact:"+k, u.factWrapped(face, v))),
				)
			})
		})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		fact("Started in", origin, theme.FontMono),
		fact("On screen", screen, theme.FontUI),
		fact("When", when, theme.FontUI),
		fact("Version", u.crash.Version, theme.FontMono),
	)
}

const crashFramesShown = 12

func (u *UI) crashDetails(gtx layout.Context, name string, c *crashCard) layout.Dimensions {
	frames := c.rep.Frames()
	label := fmt.Sprintf("▸ Details · %d calls", len(frames))
	if c.open {
		label = "▾ Details"
	}
	children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.Link(gtx, &c.details, "crash-details:"+name, label)
	})}
	if c.open {
		children = append(children, kit.Vspace(6))
		for i, f := range frames {
			if i == crashFramesShown {
				more := fmt.Sprintf("… %d more in the report", len(frames)-i)
				children = append(children, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, more).Layout))
				break
			}
			colour := theme.TextDim
			if i == 0 {
				colour = theme.Text
			}
			children = append(children, layout.Rigid(kit.LabelledBox(fmt.Sprintf("crash-frame:%d", i), u.Label(theme.FontMono, theme.TextSizeSmall, colour, f.Func+"  "+f.File).Layout)))
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) recoveredNotice(name string, rep crash.Report) core.AddNotice {
	body := uiview.UpperFirst(name) + " failed once and was drawn again at once; nothing was lost."
	if rep.Origin != "" {
		body += " It started in " + rep.Origin + "."
	}
	report := u.reportText(rep)
	return core.AddNotice{Notice: core.Notice{
		Title:   "bento recovered from an error",
		Body:    body,
		Actions: CrashActions(report),
		Failure: &core.FeedbackFailure{Kind: core.FailureRecovered, Sentence: "bento recovered from an error", Crash: report, Crashed: uiview.UpperFirst(name)},
	}}
}

func CrashActions(report string) []core.NoticeAction {
	return []core.NoticeAction{
		{Label: "Copy Report", Cmd: core.CopyText{Text: report}, Plain: true},
		{Label: "Show crash.log", Cmd: core.ShowCrashLog{}, Quiet: true},
	}
}
