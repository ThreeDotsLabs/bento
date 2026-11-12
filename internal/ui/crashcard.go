package ui

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/crash"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type CrashInfo struct {
	Version string
	ShowLog func()
	Restart func()
}

func (u *UI) SetCrashInfo(c CrashInfo) { u.crash = c }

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

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

func (u *UI) layoutCrashCard(gtx layout.Context, name string, c *crashCard) layout.Dimensions {
	size := gtx.Constraints.Max
	if c.try.Clicked(gtx) {
		u.wakeAt(gtx.Now)
	}
	if c.copy.Clicked(gtx) {
		u.pendingCopy = u.reportText(c.rep)
		u.wakeAt(gtx.Now)
	}
	if c.show.Clicked(gtx) && u.crash.ShowLog != nil {
		u.crash.ShowLog()
	}
	if c.details.Clicked(gtx) {
		c.open = !c.open
	}
	if name == partTab && c.closeTab.Clicked(gtx) {
		if tab, ok := u.state.ActiveTab(); ok {
			u.closeTab(tab)
		}
	}
	narrow := size.X < gtx.Dp(480)
	width := min(gtx.Dp(560), size.X-gtx.Dp(2*theme.Pad))
	sentence := "bento hit an error while drawing it. The rest of the window works, and your agents keep running."
	if narrow {
		sentence = "The rest of the window works."
	}
	title := upperFirst(name) + " couldn't be drawn"
	if narrow {
		title = upperFirst(strings.TrimSuffix(strings.TrimPrefix(name, "the "), " window")) + " couldn't be drawn"
	}
	body := func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.crashTitle(gtx, title, theme.TextSizeTitle)
			}),
			vspace(6),
			layout.Rigid(u.wrapped(theme.TextDim, sentence)),
			vspace(12),
		}
		if narrow {
			children = append(children, layout.Rigid(u.monoWrapped(c.rep.Origin)))
		} else {
			children = append(children,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.crashFacts(gtx, c.rep.Origin, u.Screen(), c.when())
				}),
				vspace(10),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.crashDetails(gtx, name, c)
				}),
			)
		}
		children = append(children, vspace(14), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			buttons := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &c.try, "crash-try:"+name, "Try Again", true)
				}),
				hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &c.copy, "crash-copy:"+name, "Copy Report", false)
				}),
			}
			if !narrow && u.crash.ShowLog != nil {
				buttons = append(buttons, hspace(theme.Pad), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &c.show, "crash-show:"+name, "Show crash.log", false)
				}))
			}
			if !narrow && name == partTab {
				buttons = append(buttons,
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.link(gtx, &c.closeTab, "crash-close:"+name, "Close Tab")
					}),
				)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, buttons...)
		}))
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
	return u.area("broken:"+name, func(gtx layout.Context) layout.Dimensions {
		layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints = layout.Constraints{Min: image.Pt(width, 0), Max: image.Pt(width, size.Y)}
			return u.surface(gtx, 8, func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(unit.Dp(18)).Layout(gtx, body)
			})
		})
		return layout.Dimensions{Size: size}
	})(gtx)
}

func (u *UI) crashTitle(gtx layout.Context, title string, size unit.Sp) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.warningTriangle(gtx, gtx.Dp(16)) }),
		hspace(theme.Pad),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			l := u.label(theme.FontUIBold, size, theme.Text, title)
			l.MaxLines = 2
			return l.Layout(gtx)
		}),
	)
}

func (u *UI) wrapped(c color.NRGBA, s string) layout.Widget {
	l := u.label(theme.FontUI, theme.TextSize, c, s)
	l.MaxLines = 0
	return l.Layout
}

func (u *UI) monoWrapped(s string) layout.Widget {
	l := u.label(theme.FontMono, theme.TextSizeNote, theme.Text, s)
	l.MaxLines = 0
	return l.Layout
}

func (u *UI) crashFacts(gtx layout.Context, origin, screen, when string) layout.Dimensions {
	fact := func(k, v string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if v == "" {
				return layout.Dimensions{}
			}
			return layout.Inset{Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Dp(84)
						return u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, k).Layout(gtx)
					}),
					layout.Flexed(1, labelledBox("crash-fact:"+k, u.monoWrapped(v))),
				)
			})
		})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		fact("Started in", origin),
		fact("On screen", screen),
		fact("When", when),
		fact("Version", u.crash.Version),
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
		return u.link(gtx, &c.details, "crash-details:"+name, label)
	})}
	if c.open {
		children = append(children, vspace(6))
		for i, f := range frames {
			if i == crashFramesShown {
				more := fmt.Sprintf("… %d more in the report", len(frames)-i)
				children = append(children, layout.Rigid(u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, more).Layout))
				break
			}
			colour := theme.TextDim
			if i == 0 {
				colour = theme.Text
			}
			children = append(children, layout.Rigid(labelledBox(fmt.Sprintf("crash-frame:%d", i), u.label(theme.FontMono, theme.TextSizeSmall, colour, f.Func+"  "+f.File).Layout)))
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) recoveredNotice(name string, rep crash.Report) core.AddNotice {
	body := upperFirst(name) + " failed once and was drawn again at once; nothing was lost."
	if rep.Origin != "" {
		body += " It started in " + rep.Origin + "."
	}
	return core.AddNotice{Notice: core.Notice{
		Title:   "bento recovered from an error",
		Body:    body,
		Actions: CrashActions(u.reportText(rep)),
	}}
}

func CrashActions(report string) []core.NoticeAction {
	return []core.NoticeAction{
		{Label: "Copy Report", Cmd: core.CopyText{Text: report}, Plain: true},
		{Label: "Show crash.log", Cmd: core.ShowCrashLog{}, Quiet: true},
	}
}
