package windowview

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/term"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

const pasteAskLines = 5

type pasteAsk struct {
	text          string
	typeText      func()
	cancel, paste widget.Clickable
	asked         time.Time
	keysTag       int
	onCancel      bool
	away          bool
}

func (p *pasteAsk) shown() bool { return p.typeText != nil }

func (st *TermTag) KeepsRun() bool { return st.LineTyped || st.PasteAsk.shown() }

func (v *TermPane) pasteOrAsk(u *WindowView, gtx layout.Context, st *TermTag, t uiview.Terminal, text string, typeText func()) {
	if !term.PasteRuns(text, t.Modes().BracketedPaste) || u.State().PaneAtPrompt(v.paneOf(st)) {
		typeText()
		return
	}
	st.PasteAsk = pasteAsk{text: text, typeText: typeText, asked: gtx.Now}
}

func PasteAskWords(text, tab string) string {
	where := "“" + tab + "”"
	if _, err := strconv.Atoi(tab); err == nil {
		where = "tab " + tab
	}
	n := term.PasteLines(text)
	if n == 1 {
		return fmt.Sprintf("Paste 1 line into %s? It runs as a command", where)
	}
	return fmt.Sprintf("Paste %d lines into %s? Each runs as a command", n, where)
}

func pasteAskShown(text string) (lines []string, more int) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.TrimSuffix(text, "\n")
	all := strings.Split(text, "\n")
	for i, l := range all {
		all[i] = strings.ReplaceAll(l, "\x1b", "␛")
	}
	if len(all) > pasteAskLines {
		return all[:pasteAskLines], len(all) - pasteAskLines
	}
	return all, 0
}

func (v *TermPane) pasteAskKey(u *WindowView, gtx layout.Context, st *TermTag, t uiview.Terminal, e key.Event) bool {
	if !st.PasteAsk.shown() {
		return false
	}
	if e.State != key.Press {
		u.PrefixRelease(e)
		return true
	}
	run := func(a keymap.Action) {
		if pasteAskLets(a) {
			v.runAction(u, gtx, st, t, a)
		}
	}
	if u.Modal() == "" && u.PrefixKey(gtx, e, v.prefixScopes(u, st), run) {
		return true
	}
	switch {
	case e.Name == key.NameEscape && e.Modifiers == 0:
		v.answerPaste(gtx, st, false)
	case u.Km().Chord(keymap.TerminalRerun).Matches(e):
		if !e.Repeat {
			v.answerPaste(gtx, st, true)
		}
	case u.ArmPrefix(gtx, e, v.prefixScopes(u, st)):
	default:
		if a, ok := u.PaneMatch(e, v.keyScopes(u, st)...); ok && !u.Km().LeftToTerminal(a) {
			run(a)
		}
	}
	return true
}

func pasteAskLets(a keymap.Action) bool {
	switch a {
	case keymap.TerminalPaste, keymap.SendPrefix, keymap.Prefix, keymap.TerminalRerun:
		return false
	}
	return true
}

func (v *TermPane) answerPaste(gtx layout.Context, st *TermTag, paste bool) {
	typeText := st.PasteAsk.typeText
	st.PasteAsk = pasteAsk{}
	if paste && typeText != nil {
		typeText()
	}
	gtx.Execute(key.FocusCmd{Tag: &st.Tag})
	gtx.Execute(op.InvalidateCmd{})
}

func (v *TermPane) pasteAskButtons(u *WindowView, gtx layout.Context, st *TermTag, pane core.ID) (keyed, answered bool) {
	p := &st.PasteAsk
	keyed = gtx.Focused(&p.keysTag)
	switch {
	case v.WindowOut && keyed:
		p.away, keyed = true, false
		gtx.Execute(key.FocusCmd{Tag: &st.Tag})
		gtx.Execute(op.InvalidateCmd{})
	case !v.WindowOut && p.away:
		p.away, p.asked = false, gtx.Now
	}
	if !keyed {
		p.onCancel = false
	}
	filters := []event.Filter{
		key.FocusFilter{Target: &p.keysTag},
		key.Filter{Focus: &p.keysTag, Name: key.NameLeftArrow},
		key.Filter{Focus: &p.keysTag, Name: key.NameRightArrow},
		key.Filter{Focus: &p.keysTag, Name: key.NameReturn},
		key.Filter{Focus: &p.keysTag, Name: key.NameEnter},
		key.Filter{Focus: &p.keysTag, Name: key.NameEscape},
	}
	run, on := u.Km().Chord(keymap.TerminalRerun), u.Km().Chord(keymap.PromptKeys)
	for _, c := range []keymap.Chord{run, on} {
		for _, f := range c.Filters() {
			f.Focus = &p.keysTag
			filters = append(filters, f)
		}
	}
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press || !keyed {
			continue
		}
		switch {
		case run.Matches(e):
			if !e.Repeat {
				v.answerPaste(gtx, st, true)
				return false, true
			}
		case on.Matches(e):
			u.askTakeKeys(gtx, pane)
		case e.Modifiers != 0:
		case e.Name == key.NameLeftArrow:
			p.onCancel = true
		case e.Name == key.NameRightArrow:
			p.onCancel = false
		case e.Name == key.NameReturn, e.Name == key.NameEnter:
			if held, _ := uiview.JustCame(p.asked, gtx.Now); e.Repeat || held {
				continue
			}
			u.SetKeyAnswered(e.Name)
			v.answerPaste(gtx, st, !p.onCancel)
			return false, true
		case e.Name == key.NameEscape:
			gtx.Execute(key.FocusCmd{Tag: &st.Tag})
			gtx.Execute(op.InvalidateCmd{})
			return false, false
		}
	}
	return keyed, false
}

func (p *pasteAsk) takeKeys(gtx layout.Context) {
	p.onCancel = false
	gtx.Execute(key.FocusCmd{Tag: &p.keysTag})
	gtx.Execute(op.InvalidateCmd{})
}

func (v *TermPane) pasteAskBar(u *WindowView, gtx layout.Context, pane core.Pane) (layout.Dimensions, bool) {
	st := v.State(pane.ID)
	p := &st.PasteAsk
	if !p.shown() {
		return layout.Dimensions{}, false
	}
	if u.State().PaneAtPrompt(pane.ID) {
		if gtx.Focused(&p.keysTag) {
			gtx.Execute(key.FocusCmd{Tag: &st.Tag})
		}
		*p = pasteAsk{}
		return layout.Dimensions{}, false
	}
	if paste, cancel := p.paste.Clicked(gtx), p.cancel.Clicked(gtx); paste || cancel {
		if held, until := uiview.JustCameForPress(p.asked, gtx.Now); held {
			u.WakeAt(until)
			return v.pasteAskBar(u, gtx, pane)
		}
		v.answerPaste(gtx, st, paste && !cancel)
		return layout.Dimensions{}, false
	}
	keyed, answered := v.pasteAskButtons(u, gtx, st, pane.ID)
	if answered {
		return layout.Dimensions{}, false
	}
	keys := clip.Rect{}.Push(gtx.Ops)
	event.Op(gtx.Ops, &p.keysTag)
	keys.Pop()
	ring := func(gtx layout.Context, id string, on bool, dims layout.Dimensions) layout.Dimensions {
		if keyed && on {
			u.KeyRing(gtx, id, dims)
			u.Area(id+":lit", func(gtx layout.Context) layout.Dimensions { return layout.Dimensions{Size: dims.Size} })(gtx)
		}
		return dims
	}
	id := string(pane.ID)
	tab := ""
	if t, ok := u.State().TabOfPane(pane.ID); ok {
		tab = t.Title
	}
	lines, more := pasteAskShown(p.text)
	text := func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, len(lines)+1)
		for _, l := range lines {
			children = append(children, layout.Rigid(u.Label(theme.FontMono, theme.TextSizeNote, theme.Text, l).Layout))
		}
		if more > 0 {
			children = append(children, layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, moreLines(more)).Layout))
		}
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				u.AreaFace(gtx, gtx.Constraints.Min, theme.BorderLight)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Inset{Left: 8, Right: 8, Top: 6, Bottom: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
				})
			},
		)
	}
	dims := u.Area("paste-ask:"+id, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				kit.GroupFace(gtx, gtx.Constraints.Min)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return layout.Inset{Left: theme.Pad + theme.PadSmall, Right: theme.Pad, Top: 8, Bottom: 9}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return kit.SmallIconColour(gtx, u.Icons().Info, theme.IconInline, theme.StatusColor(core.Working))
								}),
								kit.Hspace(6),
								layout.Flexed(1, u.Label(theme.FontUIBold, theme.TextSizeNote, theme.Text, PasteAskWords(p.text, tab)).Layout),
							)
						}),
						kit.Vspace(6),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.End}.Layout(gtx,
								layout.Flexed(1, text),
								kit.Hspace(theme.Pad),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return ring(gtx, "btn:paste-cancel:"+id, p.onCancel, u.Button(gtx, &p.cancel, "btn:paste-cancel:"+id, "Cancel", false))
								}),
								kit.Hspace(theme.Pad),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return ring(gtx, "btn:paste-run:"+id, !p.onCancel, u.Button(gtx, &p.paste, "btn:paste-run:"+id, "Paste and Run  "+u.Km().Hint(keymap.TerminalRerun), true))
								}),
							)
						}),
					)
				})
			},
		)
	})(gtx)
	return dims, true
}

func moreLines(n int) string {
	if n == 1 {
		return "+1 more line"
	}
	return fmt.Sprintf("+%d more lines", n)
}
