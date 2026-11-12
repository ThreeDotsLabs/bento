package ui

import (
	"image"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	noticeWidth       unit.Dp = 340
	noticeWideWidth   unit.Dp = 460
	noticeWidestWidth unit.Dp = 540
	noticeGap         unit.Dp = 8
	noticeEdge        unit.Dp = 12
	noticeSlide       unit.Dp = 24
	noticeOutputLines         = 8
)

type noticeButtons struct {
	open                   widget.Clickable
	close, retry, settings widget.Clickable
	output, cancel         widget.Clickable
	actions                map[int]*widget.Clickable
	outputOpen             *bool
	sel                    widget.Selectable
	quiet                  widget.Clickable
	total                  tooltip
	over                   widget.Clickable
	hovered                bool
	forUntil               time.Time
	forTime                time.Duration
	held                   bool
	arr                    arrival
	shape                  string
	shapeAt                time.Time
	dropped                bool
}

const noticeSwapGuard = 400 * time.Millisecond

func timed(n core.Notice) bool {
	if n.Until.IsZero() || n.Progress != nil && n.Progress.Running {
		return false
	}
	return len(n.Actions) > 0 || n.Open != nil
}

func (b *noticeButtons) timeFor(n core.Notice, now time.Time) time.Duration {
	if n.Held {
		b.held = true
	}
	if b.forUntil.IsZero() || n.Until != b.forUntil && !b.held {
		b.forUntil = n.Until
		b.forTime = max(n.Until.Sub(now), 0)
	}
	return b.forTime
}

func wayBack(n core.Notice) (string, bool) {
	for _, a := range n.Actions {
		if strings.HasPrefix(a.Label, "Undo") || a.Label == "Move Back" || a.Label == "Restore" || strings.HasPrefix(a.Label, "Go Back to ") {
			return a.Label, true
		}
	}
	return "", false
}

func noticeShape(n core.Notice) string {
	var b strings.Builder
	if n.Progress != nil && n.Progress.Running && n.Progress.Cancel != nil {
		b.WriteString("cancel|")
	}
	for _, a := range n.Actions {
		b.WriteString(a.Label)
		b.WriteByte('|')
	}
	return b.String()
}

func (b *noticeButtons) guarded(u *UI, gtx layout.Context, n core.Notice) bool {
	if s := noticeShape(n); s != b.shape {
		if b.shape != "" {
			b.shapeAt = gtx.Now
		}
		b.shape = s
	}
	left := noticeSwapGuard - gtx.Now.Sub(b.shapeAt)
	if b.shapeAt.IsZero() || left <= 0 {
		return false
	}
	u.wakeAt(gtx.Now.Add(left))
	return true
}

func (b *noticeButtons) action(i int) *widget.Clickable {
	if b.actions == nil {
		b.actions = map[int]*widget.Clickable{}
	}
	c, ok := b.actions[i]
	if !ok {
		c = &widget.Clickable{}
		b.actions[i] = c
	}
	return c
}

func (u *UI) noticeButtons(id core.ID) *noticeButtons {
	if u.notices == nil {
		u.notices = map[core.ID]*noticeButtons{}
	}
	b, ok := u.notices[id]
	if !ok {
		b = &noticeButtons{}
		u.notices[id] = b
	}
	return b
}

func (u *UI) noticeSpace(n core.Notice) (core.Space, bool) {
	if n.SpacePath == "" {
		return core.Space{}, false
	}
	for _, sp := range u.state.Spaces {
		if sp.Path == n.SpacePath {
			return sp, true
		}
	}
	return core.Space{}, false
}

func (b *noticeButtons) outputShown(n core.Notice) bool {
	if b.outputOpen != nil {
		return *b.outputOpen
	}
	return n.Progress != nil && n.Progress.Opened
}

func (u *UI) layoutNotices(gtx layout.Context) {
	for id := range u.notices {
		if !u.hasNotice(id) {
			delete(u.notices, id)
		}
	}
	u.noticesHeight = 0
	if len(u.state.Notices) == 0 || u.quiet {
		return
	}
	for _, n := range u.state.Notices {
		b := u.noticeButtons(n.ID)
		if b.close.Clicked(gtx) {
			if n.Progress != nil && n.Progress.Running {
				u.sink.Push(core.SetNoticeHidden{ID: n.ID, Hidden: true})
			} else {
				u.sink.Push(core.DismissNotice{ID: n.ID})
			}
		}
		if b.retry.Clicked(gtx) && n.Retry != nil {
			u.sink.Push(core.DismissNotice{ID: n.ID})
			u.sink.Push(n.Retry)
		}
		if b.settings.Clicked(gtx) {
			if n.Kind == core.MarkdownSmartNoticeKind {
				u.sink.Push(core.DismissNotice{ID: n.ID})
				u.openSettingsOn(pageEditor, "md-keys")
			}
			if sp, ok := u.noticeSpace(n); ok {
				u.sink.Push(core.DismissNotice{ID: n.ID})
				switch n.Kind {
				case core.ReviewNoticeKind:
					u.openSpaceSettingsOn(sp, spaceTabReview)
				case core.TeamNoticeKind:
					u.openSpaceSettingsOn(sp, spaceTabOverview)
				default:
					u.openSpaceSettings(sp)
				}
			}
		}
		if b.open.Clicked(gtx) && n.Open != nil {
			u.sink.Push(core.DismissNotice{ID: n.ID})
			if rt, ok := n.Open.(core.RevealThread); ok {
				if wt, t, ok := u.state.Thread(rt.ThreadID); ok {
					u.revealThread(wt, t)
				}
			} else {
				u.runCommand(n.Open)
			}
			if n.Kind == core.ReviewNoticeKind {
				u.forgetSpaceConfig()
			}
		}
		if b.output.Clicked(gtx) {
			shown := !b.outputShown(n)
			b.outputOpen = &shown
		}
		if b.cancel.Clicked(gtx) && n.Progress != nil && n.Progress.Cancel != nil {
			u.sink.Push(n.Progress.Cancel)
		}
		if b.quiet.Clicked(gtx) {
			if a, ok := quietAction(n, gtx.Now); ok && a.Cmd != nil {
				u.runCommand(a.Cmd)
			}
		}
		guarded := b.guarded(u, gtx, n)
		for i, a := range n.Actions {
			if b.action(i).Clicked(gtx) && a.Cmd != nil && !guarded {
				if ask, ok := a.Cmd.(core.AskForcePush); ok {
					u.askForcePush(ask, core.DismissNotice{ID: n.ID})
					continue
				}
				if _, ok := a.Cmd.(core.SignInAgain); ok {
					u.runCommand(a.Cmd)
					continue
				}
				u.sink.Push(core.DismissNotice{ID: n.ID})
				u.runCommand(a.Cmd)
			}
		}
	}
	size := gtx.Constraints.Max
	base := size.Y - gtx.Dp(theme.StatusBarHeight) - gtx.Dp(noticeEdge)
	if u.overviewOpen() {
		base -= gtx.Dp(ovHintH)
	}
	if sw := &u.settings.win; u.settingsOpen() && !sw.shownAt.Empty() {
		base = min(base, sw.shownAt.Max.Y-sw.footH-gtx.Dp(noticeEdge))
	}
	bottom := base
	over := op.Record(gtx.Ops)
	defer func() { op.Defer(gtx.Ops, over.Stop()) }()
	for i := len(u.state.Notices) - 1; i >= 0; i-- {
		n := u.state.Notices[i]
		if n.Hidden {
			continue
		}
		b := u.noticeButtons(n.ID)
		if card, _, ok := u.state.NoticeRow(n); ok && u.cardOnScreen(card.ID) {
			if (n.Progress == nil || !n.Progress.Running) && !b.dropped {
				b.dropped = true
				u.sink.Push(core.DismissNotice{ID: n.ID})
			}
			continue
		}
		w := gtx.Dp(noticeWidth)
		if n.Progress != nil && b.outputShown(n) || len(n.Actions) > 1 {
			w = gtx.Dp(noticeWideWidth)
		}
		if showsSteps(n) {
			w = max(w, gtx.Dp(noticeStepsWidth))
		}
		if len(n.Actions) > 2 || n.ActionsFirst && len(n.Actions) > 1 {
			w = gtx.Dp(noticeWidestWidth)
		}
		m := op.Record(gtx.Ops)
		cgtx := gtx
		cgtx.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, size.Y)}
		dims := b.over.Layout(cgtx, func(gtx layout.Context) layout.Dimensions {
			return u.surface(gtx, 6, u.area("notice:"+string(n.ID), func(gtx layout.Context) layout.Dimensions {
				return u.notice(gtx, n)
			}))
		})
		call := m.Stop()
		if over := b.over.Hovered(); over != b.hovered && timed(n) && n.Kind != core.CloseNoticeKind {
			b.hovered = over
			u.sink.Push(core.HoverNotice{ID: n.ID, Hover: over, At: gtx.Now})
		}
		bottom -= dims.Size.Y
		p, _ := u.progress(gtx, &b.arr)
		slide := 0
		if !u.reduceMotion {
			slide = int((1 - p) * float32(gtx.Dp(noticeSlide)))
		}
		st := op.Offset(image.Pt(size.X-w-gtx.Dp(noticeEdge)+slide, bottom)).Push(gtx.Ops)
		fade := paint.PushOpacity(gtx.Ops, p)
		call.Add(gtx.Ops)
		fade.Pop()
		st.Pop()
		bottom -= gtx.Dp(noticeGap)
	}
	u.noticesHeight = base - bottom - gtx.Dp(noticeGap)
}

func (u *UI) hasNotice(id core.ID) bool {
	for _, n := range u.state.Notices {
		if n.ID == id {
			return true
		}
	}
	return false
}

func (u *UI) notice(gtx layout.Context, n core.Notice) layout.Dimensions {
	b := u.noticeButtons(n.ID)
	_, hasSpace := u.noticeSpace(n)
	indent := unit.Dp(22)
	running := n.Progress != nil && n.Progress.Running
	steps := showsSteps(n)
	return layout.Inset{Top: 12, Bottom: 12, Left: 14, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						switch {
						case running:
							return labelledBox("notice-spinner:"+string(n.ID), u.loader(theme.StatusColor(core.Working), loaderRegular))(gtx)
						case n.Kind == core.InterruptedNoticeKind:
							return u.dotSized(gtx, core.Interrupted, false, theme.Dot)
						case n.Kind == core.TypedNoticeKind && len(n.Actions) > 0:
							return smallIconColour(gtx, u.icons.bolt, theme.IconInline, theme.Accent)
						case n.Info:
							return u.dotSized(gtx, core.Done, false, theme.Dot)
						}
						return u.warningTriangle(gtx, gtx.Dp(14))
					}),
					hspace(8),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUIBold, theme.TextSize, theme.Text, n.Title)
						l.MaxLines = 2
						if n.Kind == core.AtOnceNoticeKind {
							l.MaxLines = 3
						}
						return l.Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.noticeTotal(gtx, n, b)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.textButton(gtx, &b.close, "notice-close:"+string(n.ID), "×")
					}),
				)
			}),
			vspace(2),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if n.Code == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: indent, Right: 6, Top: 2, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.codeBox(gtx, labelledBox("notice-code:"+string(n.ID), func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontMono, theme.TextSizeNote, theme.Text, n.Code)
						l.MaxLines = 8
						return l.Layout(gtx)
					}))
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				body := n.Body
				switch {
				case running && steps:
					body = ""
				case running:
					body = n.Progress.Line
				case undoable(n):
					body = closeBody(n, b.timeFor(n, gtx.Now))
				case timed(n):
					if back, ok := wayBack(n); ok {
						if body != "" {
							body += " · "
						}
						body += back + " for " + forWords(b.timeFor(n, gtx.Now))
					}
				}
				if body == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: indent, Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					if n.OpenInBody && n.Open != nil && !running {
						return labelledBox("notice-body:"+string(n.ID), func(gtx layout.Context) layout.Dimensions {
							return u.linkedText(gtx, "notice-text:"+string(n.ID), body, n.OpenLabel, &b.open, "notice-open:"+string(n.ID), theme.TextSizeNote, theme.TextDim)
						})(gtx)
					}
					f := theme.FontUI
					if running {
						f = theme.FontMono
					}
					l := u.label(f, theme.TextSizeNote, theme.TextDim, body)
					l.MaxLines = 0
					if running {
						l.MaxLines = 1
					}
					return labelledBox("notice-body:"+string(n.ID), l.Layout)(gtx)
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				switch {
				case steps:
					return layout.Inset{Left: indent - 20, Right: 6, Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.noticeSteps(gtx, n, b)
					})
				case running:
					return layout.Inset{Left: indent, Right: 6, Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.noticeBar(gtx, n.Progress.Percent)
					})
				}
				return layout.Dimensions{}
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if n.Progress == nil || !b.outputShown(n) || n.Progress.Output == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: indent, Right: 6, Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.noticeOutput(gtx, n)
				})
			}),
			vspace(8),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: indent}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					if n.ActionsFirst {
						gtx.Constraints.Max.X = max(gtx.Constraints.Max.X-u.noticeCancelSlot(gtx), 0)
						gtx.Constraints.Min.X = min(gtx.Constraints.Min.X, gtx.Constraints.Max.X)
					}
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if n.Progress == nil || n.Progress.Output == "" {
								return layout.Dimensions{}
							}
							label := "▸ Show output"
							if b.outputShown(n) {
								label = "▾ Hide output"
							}
							return layout.Inset{Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.link(gtx, &b.output, "notice-output:"+string(n.ID), label)
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if n.Retry == nil {
								return layout.Dimensions{}
							}
							return layout.Inset{Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.link(gtx, &b.retry, "notice-retry:"+string(n.ID), "Retry")
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !hasSpace || n.Kind == core.ReviewNoticeKind {
								return layout.Dimensions{}
							}
							if n.Kind == core.TeamNoticeKind {
								return u.link(gtx, &b.settings, "notice-settings:"+string(n.ID), "Show")
							}
							return u.link(gtx, &b.settings, "notice-settings:"+string(n.ID), "Space Settings…")
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if n.Kind != core.MarkdownSmartNoticeKind {
								return layout.Dimensions{}
							}
							return u.link(gtx, &b.settings, "notice-settings:"+string(n.ID), "Editor Settings…")
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if n.Open == nil || n.OpenInBody {
								return layout.Dimensions{}
							}
							label := n.OpenLabel
							if label == "" {
								label = "Open"
							}
							return layout.Inset{Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.link(gtx, &b.open, "notice-open:"+string(n.ID), label)
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !hasSpace || n.Kind != core.ReviewNoticeKind {
								return layout.Dimensions{}
							}
							return u.link(gtx, &b.settings, "notice-settings:"+string(n.ID), "Edit Pattern…")
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !n.ActionsFirst {
								return layout.Dimensions{}
							}
							return u.noticeActions(gtx, n, b)
						}),
						layout.Flexed(1, layout.Spacer{}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !running || n.Progress.Cancel == nil {
								return layout.Dimensions{}
							}
							return layout.Inset{Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.link(gtx, &b.cancel, "notice-cancel:"+string(n.ID), "Cancel")
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if n.ActionsFirst {
								return layout.Dimensions{}
							}
							return u.noticeActions(gtx, n, b)
						}),
					)
				})
			}),
		)
	})
}

func (u *UI) noticeActions(gtx layout.Context, n core.Notice, b *noticeButtons) layout.Dimensions {
	if len(n.Actions) == 0 {
		return layout.Dimensions{}
	}
	children := make([]layout.FlexChild, 0, 2*len(n.Actions))
	var under []layout.FlexChild
	for i, a := range n.Actions {
		if a.Quiet && n.Kind == core.ScriptAskKind {
			id := "notice-action:" + string(n.ID) + ":" + a.Label
			under = append(under, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.link(gtx, b.action(i), id, a.Label)
			}))
			continue
		}
		if i > 0 {
			children = append(children, hspace(6))
		}
		id := "notice-action:" + string(n.ID) + ":" + a.Label
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if n.Kind == core.CloseNoticeKind {
				return u.closeNoticeAction(gtx, n, i, a, b.action(i), id)
			}
			switch {
			case a.Danger:
				return u.dangerButton(gtx, b.action(i), id, a.Label)
			case a.Quiet:
				return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.link(gtx, b.action(i), id, a.Label)
				})
			}
			return u.button(gtx, b.action(i), id, a.Label, !a.Plain)
		}))
	}
	row := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	}
	if len(under) > 0 {
		return layout.Inset{Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical, Alignment: layout.End}.Layout(gtx,
				layout.Rigid(row),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, under...)
					})
				}),
			)
		})
	}
	return layout.Inset{Right: 6}.Layout(gtx, row)
}

func (u *UI) noticeCancelSlot(gtx layout.Context) int {
	gtx.Constraints = layout.Constraints{Max: image.Pt(1<<20, gtx.Constraints.Max.Y)}
	rec := op.Record(gtx.Ops)
	dims := u.label(theme.FontUI, theme.TextSizeSmall, theme.Accent, "Cancel").Layout(gtx)
	rec.Stop()
	return dims.Size.X + gtx.Dp(6)
}

func (u *UI) noticeBar(gtx layout.Context, percent int) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(3))
	fillRect(gtx, size, theme.Surface)
	if percent > 0 {
		fillRect(gtx, image.Pt(size.X*min(percent, 100)/100, size.Y), theme.Accent)
	}
	return labelledBox("notice-bar", func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: size} })(gtx)
}

func (u *UI) noticeOutput(gtx layout.Context, n core.Notice) layout.Dimensions {
	return u.outputBox(gtx, "notice-output-text:"+string(n.ID), n.Progress.Output, &u.noticeButtons(n.ID).sel)
}

func (u *UI) outputBox(gtx layout.Context, label, output string, sel *widget.Selectable) layout.Dimensions {
	text := lastLines(output, noticeOutputLines)
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			fillRect(gtx, gtx.Constraints.Min, theme.Surface)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6, Bottom: 6, Left: 8, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				u.textField(sel, u.focusArea)
				if sel.Text() != text {
					sel.SetText(text)
				}
				return labelledBox(label, func(gtx layout.Context) layout.Dimensions {
					return sel.Layout(gtx, u.th.Shaper, theme.FontMono, theme.TextSizeSmall, colourMaterial(gtx, theme.TextDim), colourMaterial(gtx, theme.TextSelection))
				})(gtx)
			})
		})
}

func lastLines(s string, n int) string {
	s = strings.TrimRight(s, "\n")
	end := len(s)
	for range n {
		j := strings.LastIndexByte(s[:end], '\n')
		if j < 0 {
			return s
		}
		end = j
	}
	return s[end+1:]
}

func (u *UI) noticeSelectedText(gtx layout.Context) string {
	for _, b := range u.notices {
		if gtx.Source.Focused(&b.sel) {
			return b.sel.SelectedText()
		}
	}
	if sel := &u.commit.run.btns.sel; gtx.Source.Focused(sel) {
		return sel.SelectedText()
	}
	return ""
}
