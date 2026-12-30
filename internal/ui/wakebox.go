package ui

import (
	"cmp"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type wakeBox struct {
	words                  widget.Editor
	images                 taskImages
	open                   bool
	focusNow               bool
	sent                   string
	close, clear, send     widget.Clickable
	keepWriting, edit, del widget.Clickable
}

func (u *UI) wakeBoxOf(pane core.ID) *wakeBox {
	if u.wakeBoxes == nil {
		u.wakeBoxes = map[core.ID]*wakeBox{}
	}
	b := u.wakeBoxes[pane]
	if b == nil {
		b = &wakeBox{}
		b.words.Submit = true
		u.wakeBoxes[pane] = b
	}
	return b
}

func (u *UI) wakeDraftOf(pane core.ID) (core.Agent, bool) {
	return u.state.AgentForPane(pane)
}

func (u *UI) openWakeBox(pane core.ID, b *wakeBox) {
	if b.open {
		return
	}
	ag, _ := u.wakeDraftOf(pane)
	b.words.SetText(ag.WakeDraft.Text)
	b.images.reset(ag.WakeDraft.Images)
	b.sent = ag.WakeDraft.Text
	n := b.words.Len()
	b.words.SetCaret(n, n)
	b.open, b.focusNow = true, true
}

func (u *UI) WakeBoxType(pane core.ID, text string) {
	if text == "" {
		return
	}
	b := u.wakeBoxOf(pane)
	u.openWakeBox(pane, b)
	if ag, ok := u.wakeDraftOf(pane); ok && ag.Asleep && u.state.WakeRefused(pane) != "" {
		return
	}
	b.words.Insert(text)
	b.focusNow = true
	u.tellWakeDraft(pane, b, false)
	if ag, ok := u.wakeDraftOf(pane); ok && ag.Asleep {
		u.sink.Push(core.WakeAgents{PaneIDs: []core.ID{pane}})
	}
}

func (u *UI) WakeBoxOpen(pane core.ID, auto bool) bool {
	if b := u.wakeBoxes[pane]; b != nil {
		return b.open
	}
	ag, ok := u.wakeDraftOf(pane)
	if !auto || !ok || ag.WakeDraft.Empty() {
		return false
	}
	b := u.wakeBoxOf(pane)
	u.openWakeBox(pane, b)
	b.focusNow = false
	return true
}

func (u *UI) WakeBoxGone(gtx layout.Context, pane core.ID, term event.Tag) {
	b := u.wakeBoxes[pane]
	if b == nil {
		return
	}
	send := false
	for {
		ev, ok := b.words.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			send = true
		}
	}
	if ag, ok := u.wakeDraftOf(pane); ok && !(ag.WakeDraft.Empty() && b.sent != "") {
		u.tellWakeDraft(pane, b, send || wakeSends(ag.WakeDraft))
	}
	if gtx.Focused(&b.words) {
		gtx.Execute(key.FocusCmd{Tag: term})
	}
	delete(u.wakeBoxes, pane)
}

func (u *UI) tellWakeDraft(pane core.ID, b *wakeBox, send bool) {
	text := b.words.Text()
	ag, _ := u.wakeDraftOf(pane)
	if text == b.sent && send == wakeSends(ag.WakeDraft) {
		return
	}
	b.sent = text
	if strings.TrimSpace(text) == "" {
		text, send = "", false
	}
	u.sink.Push(core.SetWakeDraft{PaneID: pane, Text: text, Images: b.images.images, Send: send})
}

func wakeSends(d core.WakeDraft) bool {
	if d.Handing {
		return d.NextSend
	}
	return d.Send
}

func (u *UI) hideWakeBox(gtx layout.Context, pane core.ID, b *wakeBox, term event.Tag) {
	u.tellWakeDraft(pane, b, false)
	b.open = false
	gtx.Execute(key.FocusCmd{Tag: term})
}

func (u *UI) wakeBoxKeys(gtx layout.Context, pane core.ID, b *wakeBox, kind core.AgentKind, term event.Tag) {
	ag, _ := u.wakeDraftOf(pane)
	sending := wakeSends(ag.WakeDraft)
	u.promptPasteKeys(gtx, &b.words, &b.images, kind, func() bool { return u.wakeBoxes[pane] == b && b.open })
	for {
		ev, ok := gtx.Event(key.Filter{Focus: &b.words, Name: key.NameEscape})
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			if sending {
				u.tellWakeDraft(pane, b, false)
				continue
			}
			u.hideWakeBox(gtx, pane, b, term)
			return
		}
	}
	for {
		ev, ok := b.words.Update(gtx)
		if !ok {
			break
		}
		switch ev.(type) {
		case widget.ChangeEvent:
			u.tellWakeDraft(pane, b, false)
		case widget.SubmitEvent:
			u.tellWakeDraft(pane, b, true)
		}
	}
	if b.send.Clicked(gtx) {
		u.tellWakeDraft(pane, b, true)
	}
	if b.keepWriting.Clicked(gtx) {
		u.tellWakeDraft(pane, b, false)
		b.focusNow = true
	}
	if b.clear.Clicked(gtx) {
		b.words.SetText("")
		b.images.reset(nil)
		u.tellWakeDraft(pane, b, false)
		b.focusNow = true
	}
	if b.close.Clicked(gtx) {
		u.hideWakeBox(gtx, pane, b, term)
	}
}

func (u *UI) WakeBox(gtx layout.Context, pane core.Pane, term event.Tag) layout.Dimensions {
	b := u.wakeBoxOf(pane.ID)
	ag, _ := u.wakeDraftOf(pane.ID)
	kind := core.AgentKindOfName(ag.Name)
	u.wakeBoxKeys(gtx, pane.ID, b, kind, term)
	if !b.open {
		return layout.Dimensions{}
	}
	if b.focusNow {
		b.focusNow = false
		gtx.Execute(key.FocusCmd{Tag: &b.words})
	}
	sending := wakeSends(ag.WakeDraft)
	refused := ""
	if ag.Asleep {
		refused = u.state.WakeRefused(pane.ID)
	}
	b.words.ReadOnly = sending || refused != ""
	word := kind.Name()
	id := string(pane.ID)
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return u.Surface(gtx, gtx.Dp(asksheet.Radius), func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.UniformInset(12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.wakeBoxField(gtx, b, id, word, sending || refused != "")
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if b.images.problem == "" {
						return layout.Dimensions{}
					}
					l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, b.images.problem)
					l.MaxLines = 2
					return layout.Inset{Left: 2, Top: 4}.Layout(gtx, l.Layout)
				}),
				kit.Vspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if refused != "" {
						return u.wakeBoxRefused(gtx, b, id, refused)
					}
					return u.wakeBoxFoot(gtx, b, id, word, u.wakeBoxTo(pane), sending)
				}),
			)
		})
	})
}

const wakeBoxMaxHeight = taskFieldMaxHeight

func (u *UI) wakeBoxField(gtx layout.Context, b *wakeBox, id, word string, sending bool) layout.Dimensions {
	border := theme.BorderLight
	if gtx.Source.Focused(&b.words) && !sending {
		border = theme.Accent
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.Y = gtx.Dp(wakeBoxMaxHeight)
			return kit.LabelledBox("field:wake-box:"+id, func(gtx layout.Context) layout.Dimensions {
				return u.Box(gtx, border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
					es := u.Editor(&b.words, "What should "+word+" do?")
					es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = u.promptFont(gtx), u.TerminalFontSize(), theme.Text, theme.TextFaint, theme.TextSelection
					if sending {
						es.Color = theme.TextDim
					}
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Inset{Right: theme.PadSmall}.Layout(gtx, u.Label(es.Font, es.TextSize, theme.TextFaint, "❯").Layout)
						}),
						layout.Flexed(1, u.Area("field:wake:"+id, func(gtx layout.Context) layout.Dimensions {
							return u.promptWords(gtx, &b.words, &b.images, es.Layout)
						})),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if sending || strings.TrimSpace(b.words.Text()) == "" {
								return layout.Dimensions{}
							}
							return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
								return u.Link(gtx, &b.clear, "wake-clear:"+id, "Clear")
							})
						}),
					)
				})
			})(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.IconButton(gtx, &b.close, "wake-close:"+id, u.icons.Close, false, 22)
			})
		}),
	)
}

func (u *UI) wakeBoxFoot(gtx layout.Context, b *wakeBox, id, word, to string, sending bool) layout.Dimensions {
	words := WakeBoxWords(word, to, sending)
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, words)
			l.MaxLines = 1
			return kit.LabelledBox("wake-keys:"+id, l.Layout)(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if sending {
					return u.taskButton(gtx, &b.keepWriting, "btn:wake-keep-writing:"+id, "Keep Writing", "", false, "")
				}
				why := ""
				if strings.TrimSpace(b.words.Text()) == "" {
					why = "Nothing typed yet"
				}
				return u.taskButton(gtx, &b.send, "btn:wake-send:"+id, "Send When It's Up", keymap.Spell("↩"), true, why)
			})
		}),
	)
}

func (u *UI) wakeBoxRefused(gtx layout.Context, b *wakeBox, id, why string) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, why)
			l.MaxLines = 2
			return kit.LabelledBox("wake-refused:"+id, l.Layout)(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.taskButton(gtx, &b.send, "btn:wake-send:"+id, "Send When It's Up", keymap.Spell("↩"), true, why)
			})
		}),
	)
}

func WakeBoxWords(word, to string, sending bool) string {
	on := ""
	if to != "" {
		on = " on " + to
	}
	if sending {
		return "Sends as soon as " + word + " is up" + on + ". " + keymap.Spell("Esc to keep writing.")
	}
	return "Goes into " + word + "'s prompt" + on + " as soon as it's up. " + keymap.Spell("⇧Return adds a line, ⌘V an image, Esc hides the box.")
}

func (u *UI) wakeBoxTo(pane core.Pane) string {
	pc, ok := u.state.ContinueHolds(pane.ID)
	if !ok || !pc.Goes {
		return ""
	}
	return cmp.Or(strings.TrimPrefix(u.continuePlaceWords(pane, &pc), "on "), pc.Name)
}

func (u *UI) WakeBoxWaiting(gtx layout.Context, pane core.Pane) layout.Dimensions {
	b := u.wakeBoxOf(pane.ID)
	ag, _ := u.wakeDraftOf(pane.ID)
	if b.edit.Clicked(gtx) {
		u.openWakeBox(pane.ID, b)
	}
	if b.del.Clicked(gtx) {
		u.sink.Push(core.SetWakeDraft{PaneID: pane.ID})
	}
	id := string(pane.ID)
	word := core.AgentKindOfName(ag.Name).Name()
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return kit.LabelledBox("wake-waits:"+id, func(gtx layout.Context) layout.Dimensions {
		return u.Surface(gtx, gtx.Dp(asksheet.Radius), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Inset{Top: 8, Bottom: 8, Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.Text, WakeWaitsWords(word)).Layout),
					kit.Hspace(12),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.Label(u.promptFont(gtx), theme.TextSizeSmall, theme.TextDim, strings.ReplaceAll(ag.WakeDraft.Text, "\n", " "))
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
					kit.Hspace(12),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Link(gtx, &b.edit, "wake-edit:"+id, "Edit")
					}),
					kit.Hspace(12),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Link(gtx, &b.del, "wake-waits-clear:"+id, "Clear")
					}),
				)
			})
		})
	})(gtx)
}

func WakeWaitsWords(word string) string {
	return "Waits for " + word + "'s prompt · " + word + " asks something first"
}
