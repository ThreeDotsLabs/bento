package ui

import (
	"cmp"
	"image"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/codeview"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
	"github.com/ThreeDotsLabs/bento/internal/ui/windowview"
)

func timed(n core.Notice) bool {
	if n.Until.IsZero() || n.Progress != nil && n.Progress.Running {
		return false
	}
	return len(n.Actions) > 0 || n.Open != nil
}

func wayBack(n core.Notice) (string, bool) {
	for _, a := range n.Actions {
		if strings.HasPrefix(a.Label, "Undo") || a.Label == "Move Back" || a.Label == "Restore" || strings.HasPrefix(a.Label, "Go Back to ") {
			return a.Label, true
		}
	}
	return "", false
}

func (u *UI) noticeButtons(id core.ID) *shipview.NoticeButtons {
	if u.notices == nil {
		u.notices = map[core.ID]*shipview.NoticeButtons{}
	}
	b, ok := u.notices[id]
	if !ok {
		b = &shipview.NoticeButtons{}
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

func (u *UI) layoutNotices(gtx layout.Context) {
	for id := range u.notices {
		if !u.hasNotice(id) {
			delete(u.notices, id)
		}
	}
	u.noticesHeight = 0
	if len(u.state.Notices) == 0 || u.Quiet {
		return
	}
	for _, n := range u.state.Notices {
		b := u.noticeButtons(n.ID)
		if b.Close.Clicked(gtx) {
			if n.Progress != nil && n.Progress.Running {
				u.sink.Push(core.SetNoticeHidden{ID: n.ID, Hidden: true})
			} else {
				u.sink.Push(core.DismissNotice{ID: n.ID})
			}
		}
		if b.Retry.Clicked(gtx) && n.Retry != nil {
			u.sink.Push(core.DismissNotice{ID: n.ID})
			u.sink.Push(n.Retry)
		}
		if b.Settings.Clicked(gtx) {
			if n.Kind == core.MarkdownSmartNoticeKind {
				u.sink.Push(core.DismissNotice{ID: n.ID})
				u.OpenSettingsOn(uiview.PageEditor, "md-keys")
			}
			if sp, ok := u.noticeSpace(n); ok {
				u.sink.Push(core.DismissNotice{ID: n.ID})
				switch n.Kind {
				case core.ReviewNoticeKind:
					u.OpenSpaceSettingsOn(sp, uiview.SpaceTabReview)
				case core.TeamNoticeKind:
					u.OpenSpaceSettingsOn(sp, uiview.SpaceTabOverview)
				default:
					u.OpenSpaceSettings(sp)
				}
			}
		}
		if b.Open.Clicked(gtx) && n.Open != nil {
			u.sink.Push(core.DismissNotice{ID: n.ID})
			if rt, ok := n.Open.(core.RevealThread); ok {
				if wt, t, ok := u.state.Thread(rt.ThreadID); ok {
					u.revealThread(wt, t)
				}
			} else {
				u.RunCommand(n.Open)
			}
			if n.Kind == core.ReviewNoticeKind {
				u.forgetSpaceConfig()
			}
		}
		if b.Output.Clicked(gtx) {
			shown := !b.OutputShown(n)
			b.OutputOpen = &shown
		}
		if b.Cancel.Clicked(gtx) && n.Progress != nil && n.Progress.Cancel != nil {
			u.sink.Push(n.Progress.Cancel)
		}
		if b.Quiet.Clicked(gtx) {
			if a, ok := quietAction(n, gtx.Now); ok && a.Cmd != nil {
				u.RunCommand(a.Cmd)
			}
		}
		guarded := b.Guarded(&u.ShipView, gtx, n)
		for i, a := range n.Actions {
			if b.Action(i).Clicked(gtx) && a.Cmd != nil && !guarded {
				if ask, ok := a.Cmd.(core.AskForcePush); ok {
					u.AskForcePush(ask, core.DismissNotice{ID: n.ID})
					continue
				}
				if _, ok := a.Cmd.(core.SignInAgain); ok {
					u.RunCommand(a.Cmd)
					continue
				}
				u.sink.Push(core.DismissNotice{ID: n.ID})
				u.RunCommand(a.Cmd)
			}
		}
	}
	size := gtx.Constraints.Max
	base := size.Y - gtx.Dp(theme.StatusBarHeight) - gtx.Dp(windowview.NoticeEdge)
	if u.OverviewOpen() {
		base -= gtx.Dp(windowview.OvHintH)
	}
	if u.rowTop > 0 {
		row := u.rowTop - gtx.Dp(windowview.NoticeEdge)
		if u.OverviewOpen() {
			row -= gtx.Dp(windowview.OvHintH)
		}
		base = min(base, row)
	}
	if sw := &u.Settings.Win; u.SettingsOpen() && !sw.ShownAt.Empty() {
		base = min(base, sw.ShownAt.Max.Y-sw.FootH-gtx.Dp(windowview.NoticeEdge))
	}
	bottom := base
	over := op.Record(gtx.Ops)
	defer func() { kit.Defer(gtx, over.Stop()) }()
	for i := len(u.state.Notices) - 1; i >= 0; i-- {
		n := u.state.Notices[i]
		if n.Hidden || u.scriptAskAtTabFoot(n) || u.atOnceInColumn(n) {
			continue
		}
		b := u.noticeButtons(n.ID)
		if card, _, ok := u.state.NoticeRow(n); ok && u.cardOnScreen(card.ID) {
			if (n.Progress == nil || !n.Progress.Running) && !b.Dropped {
				b.Dropped = true
				u.sink.Push(core.DismissNotice{ID: n.ID})
			}
			continue
		}
		if n.Kind == core.AccountKeyNotice {
			u.pingsDrawn = append(u.pingsDrawn, n.ID)
		}
		w := gtx.Dp(windowview.NoticeWidth)
		if n.Progress != nil && b.OutputShown(n) || len(n.Actions) > 1 {
			w = gtx.Dp(windowview.NoticeWideWidth)
		}
		if showsSteps(n) {
			w = max(w, gtx.Dp(noticeStepsWidth))
		}
		if len(n.Actions) > 2 || n.ActionsFirst && len(n.Actions) > 1 {
			w = gtx.Dp(windowview.NoticeWidestWidth)
		}
		w = min(noticeLookWidth(gtx, n, w), max(size.X-2*gtx.Dp(windowview.NoticeEdge), 0))
		cgtx := gtx
		cgtx.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, size.Y)}
		draw := func() (layout.Dimensions, op.CallOp) {
			m := op.Record(gtx.Ops)
			dims := b.Over.Layout(cgtx, func(gtx layout.Context) layout.Dimensions {
				return u.noticeLookDraw(gtx, n)
			})
			return dims, m.Stop()
		}
		u.noticeBoxMax = size.Y / 2
		dims, call := draw()
		if room := bottom - gtx.Dp(windowview.NoticeEdge); b.WordsOpen && dims.Size.Y > room {
			u.noticeBoxMax = max(b.WordsBoxH-(dims.Size.Y-room), gtx.Dp(windowview.NoticeWordsMinH))
			dims, call = draw()
		}
		if over := b.Over.Hovered() || b.WordsOpen; over != b.Hovered && timed(n) {
			b.Hovered = over
			u.sink.Push(core.HoverNotice{ID: n.ID, Hover: over, At: gtx.Now})
		}
		bottom -= dims.Size.Y
		x := size.X - w - gtx.Dp(windowview.NoticeEdge)
		for range u.footAsks {
			lifted := false
			for _, a := range u.footAsks {
				if image.Rect(x, bottom, x+w, bottom+dims.Size.Y).Overlaps(a) {
					bottom, lifted = a.Min.Y-gtx.Dp(windowview.NoticeGap)-dims.Size.Y, true
				}
			}
			if !lifted {
				break
			}
		}
		p, _ := u.Progress(gtx, &b.Arr)
		slide := 0
		if !u.reduceMotion {
			slide = int((1 - p) * float32(gtx.Dp(windowview.NoticeSlide)))
		}
		st := op.Offset(image.Pt(x+slide, bottom)).Push(gtx.Ops)
		fade := paint.PushOpacity(gtx.Ops, p)
		call.Add(gtx.Ops)
		fade.Pop()
		st.Pop()
		bottom -= gtx.Dp(windowview.NoticeGap)
	}
	u.noticesHeight = base - bottom - gtx.Dp(windowview.NoticeGap)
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
							return kit.LabelledBox("notice-spinner:"+string(n.ID), u.Loader(theme.StatusColor(core.Working), uiview.LoaderRegular))(gtx)
						case n.Kind == core.InterruptedNoticeKind:
							return u.DotSized(gtx, core.Interrupted, false, theme.Dot)
						case n.Kind == core.TypedNoticeKind && len(n.Actions) > 0:
							return kit.SmallIconColour(gtx, u.icons.Bolt, theme.IconInline, theme.Accent)
						case n.Info:
							return u.DotSized(gtx, core.Done, false, theme.Dot)
						}
						return u.WarningTriangle(gtx, gtx.Dp(14))
					}),
					kit.Hspace(8),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUIBold, theme.TextSize, theme.Text, n.Title)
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
						return u.TextButton(gtx, &b.Close, "notice-close:"+string(n.ID), "×")
					}),
				)
			}),
			kit.Vspace(2),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if n.Code == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: indent, Right: 6, Top: 2, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.CodeBox(gtx, kit.LabelledBox("notice-code:"+string(n.ID), func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontMono, theme.TextSizeNote, theme.Text, n.Code)
						l.MaxLines = 8
						return l.Layout(gtx)
					}))
				})
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				body, _ := noticeFoot(n)
				switch {
				case running && steps:
					body = ""
				case running:
					body = n.Progress.Line
				case timed(n):
					if back, ok := wayBack(n); ok {
						if body != "" {
							body += " · "
						}
						body += back + " for " + uiview.ForWords(b.TimeFor(n, gtx.Now))
					}
				}
				if body == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: indent, Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					if n.OpenInBody && n.Open != nil && !running {
						return kit.LabelledBox("notice-body:"+string(n.ID), func(gtx layout.Context) layout.Dimensions {
							return u.LinkedText(gtx, "notice-text:"+string(n.ID), body, n.OpenLabel, &b.Open, "notice-open:"+string(n.ID), theme.TextSizeNote, theme.TextDim)
						})(gtx)
					}
					if !running {
						return u.noticeWords(n, "notice-body:"+string(n.ID), body, cmp.Or(n.Body, body), theme.FontUI, theme.TextSizeNote)(gtx)
					}
					l := u.Label(theme.FontMono, theme.TextSizeNote, theme.TextDim, body)
					l.MaxLines = 1
					return kit.LabelledBox("notice-body:"+string(n.ID), l.Layout)(gtx)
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
				if n.Progress == nil || !b.OutputShown(n) || n.Progress.Output == "" {
					return layout.Dimensions{}
				}
				return layout.Inset{Left: indent, Right: 6, Top: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.noticeOutput(gtx, n)
				})
			}),
			kit.Vspace(8),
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
							if b.OutputShown(n) {
								label = "▾ Hide output"
							}
							return layout.Inset{Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.Link(gtx, &b.Output, "notice-output:"+string(n.ID), label)
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if n.Retry == nil {
								return layout.Dimensions{}
							}
							return layout.Inset{Right: 14}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.Link(gtx, &b.Retry, "notice-retry:"+string(n.ID), "Retry")
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !hasSpace || n.Kind == core.ReviewNoticeKind {
								return layout.Dimensions{}
							}
							if n.Kind == core.TeamNoticeKind {
								return u.Link(gtx, &b.Settings, "notice-settings:"+string(n.ID), "Show")
							}
							return u.Link(gtx, &b.Settings, "notice-settings:"+string(n.ID), "Space Settings…")
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if n.Kind != core.MarkdownSmartNoticeKind {
								return layout.Dimensions{}
							}
							return u.Link(gtx, &b.Settings, "notice-settings:"+string(n.ID), "Editor Settings…")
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
								return u.Link(gtx, &b.Open, "notice-open:"+string(n.ID), label)
							})
						}),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if !hasSpace || n.Kind != core.ReviewNoticeKind {
								return layout.Dimensions{}
							}
							return u.Link(gtx, &b.Settings, "notice-settings:"+string(n.ID), "Edit Pattern…")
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
								return u.Link(gtx, &b.Cancel, "notice-cancel:"+string(n.ID), "Cancel")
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
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.noticeFootLine(gtx, n, indent)
			}),
		)
	})
}

func (u *UI) noticeActions(gtx layout.Context, n core.Notice, b *shipview.NoticeButtons) layout.Dimensions {
	if len(n.Actions) == 0 {
		return layout.Dimensions{}
	}
	children := make([]layout.FlexChild, 0, 2*len(n.Actions))
	var under []layout.FlexChild
	for i, a := range n.Actions {
		if a.Quiet && n.Kind == core.ScriptAskKind {
			id := "notice-action:" + string(n.ID) + ":" + a.Label
			under = append(under, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.Link(gtx, b.Action(i), id, a.Label)
			}))
			continue
		}
		if i > 0 {
			children = append(children, kit.Hspace(6))
		}
		id := "notice-action:" + string(n.ID) + ":" + a.Label
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			switch {
			case a.Danger:
				return u.DangerButton(gtx, b.Action(i), id, a.Label)
			case a.Quiet:
				return layout.Inset{Left: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.Link(gtx, b.Action(i), id, a.Label)
				})
			}
			return u.Button(gtx, b.Action(i), id, a.Label, !a.Plain)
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
	dims := u.Label(theme.FontUI, theme.TextSizeSmall, theme.Accent, "Cancel").Layout(gtx)
	rec.Stop()
	return dims.Size.X + gtx.Dp(6)
}

func (u *UI) noticeBar(gtx layout.Context, percent int) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(3))
	kit.FillRect(gtx, size, theme.Surface)
	if percent > 0 {
		kit.FillRect(gtx, image.Pt(size.X*min(percent, 100)/100, size.Y), theme.Accent)
	}
	return kit.LabelledBox("notice-bar", func(layout.Context) layout.Dimensions { return layout.Dimensions{Size: size} })(gtx)
}

func (u *UI) noticeOutput(gtx layout.Context, n core.Notice) layout.Dimensions {
	return u.OutputBox(gtx, "notice-output-text:"+string(n.ID), n.Progress.Output, &u.noticeButtons(n.ID).Sel)
}

func (u *UI) OutputBox(gtx layout.Context, label, output string, sel *widget.Selectable) layout.Dimensions {
	text := lastLines(output, windowview.NoticeOutputLines)
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			kit.FillRect(gtx, gtx.Constraints.Min, theme.Surface)
			return layout.Dimensions{Size: gtx.Constraints.Min}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6, Bottom: 6, Left: 8, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				u.TextField(sel, u.focusArea)
				if sel.Text() != text {
					sel.SetText(text)
				}
				return kit.LabelledBox(label, func(gtx layout.Context) layout.Dimensions {
					return sel.Layout(gtx, u.Th.Shaper, theme.FontMono, theme.TextSizeSmall, codeview.ColourMaterial(gtx, theme.TextDim), codeview.ColourMaterial(gtx, theme.TextSelection))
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
		if gtx.Source.Focused(&b.Sel) {
			return b.Sel.SelectedText()
		}
	}
	for _, b := range u.notices {
		if gtx.Source.Focused(&b.WordsSel) {
			return b.WordsSel.SelectedText()
		}
	}
	if sel := &u.Commit.Run.Btns.Sel; gtx.Source.Focused(sel) {
		return sel.SelectedText()
	}
	return ""
}

func (u *UI) scriptAskAtTabFoot(n core.Notice) bool {
	if n.Kind != core.ScriptAskKind {
		return false
	}
	for _, a := range u.state.ScriptAsks {
		if a.Notice == n.ID {
			return u.ScriptAskShown(a.ID)
		}
	}
	return false
}
