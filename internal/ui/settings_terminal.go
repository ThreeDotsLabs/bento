package ui

import (
	"fmt"
	"image"
	"strconv"
	"strings"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/term"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (u *UI) terminalPage(gtx layout.Context) layout.Dimensions {
	b := u.newRows(pageTerminal)
	u.terminalRows(b)
	return u.layoutRows(gtx, b)
}

func (u *UI) terminalRows(b *pageRows) {
	s := &u.settings
	b.section("escape", "Escape")
	b.check("settings:block-agent-escape", &s.blockAgentEscape, "Block Esc in agent terminals")

	b.section("font", "Font")
	b.note("The typeface every terminal tab draws with. Both are bundled, nothing needs installing.")
	for _, tf := range theme.MonoFamilies {
		name := string(tf)
		b.radio("settings:font:"+strings.ToLower(strings.ReplaceAll(name, " ", "-")), &s.termFont, name, name)
	}
	b.field("settings:font-size", "Size (points)", &s.termSize, "default")
	b.note(fmt.Sprintf("%d to %d. Leave empty for the default; %s and %s also change it while a terminal has the keyboard.", core.MinTerminalFontSize, core.MaxTerminalFontSize, u.hint(keymap.TerminalZoomIn), u.hint(keymap.TerminalZoomOut)))
	b.widget(12, u.area("settings:font-preview", u.terminalSample))
	b.sub("Weight")
	b.note("How heavy plain and bold text are. Regular is Ghostty's: bold cells in Bold.")
	weights := make([]layout.Widget, len(theme.MonoWeights))
	for i, w := range theme.MonoWeights {
		weights[i] = u.radio("settings:weight:"+strings.ToLower(w.Name), &s.termWeight, w.Name, w.Name)
		b.entry("settings:weight:"+strings.ToLower(w.Name), w.Name)
	}
	b.widget(6, radioRow(weights))
	b.sub("Thickness")
	b.note("How much ink letters carry, a tenth a step. Ghostty draws the same font this way; the editor and the diff follow.")
	var steps []layout.Widget
	for th := theme.MinThickness; th <= theme.MaxThickness; th++ {
		steps = append(steps, u.radio(thicknessID(th), &s.termThickness, strconv.Itoa(th), thicknessLabel(th)))
	}
	b.widget(6, radioRow(steps))
	b.entry(thicknessID(0), "Thickness")

	b.section("colours", "Colours")
	b.note("Programs that ask the terminal for its background get this answer. Claude Code follows it only on /theme auto; its other themes draw their own colours.")
	b.widget(8, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{}.Layout(gtx,
			layout.Rigid(u.radio("settings:term-colours:match", &s.termColours, core.TerminalColoursMatch, "Match appearance")),
			hspace(18),
			layout.Rigid(u.radio("settings:term-colours:dark", &s.termColours, core.TerminalColoursDark, "Always dark")),
		)
	})
	b.entry("settings:term-colours:match", "Match appearance or Always dark")

	b.section("selection", "Selection")
	b.check("settings:copy-on-select", &s.copyOnSelect, "Copy what I select")
	b.note(fmt.Sprintf("Text selected with the mouse replaces what is on the clipboard when the button is let go, as in Ghostty. Off, a selection is only a selection and %s copies it.", u.hint(keymap.TerminalCopy)))

	b.section("integration", "Shell integration")
	b.check("settings:shell-integration", &s.shellIntegration, "Tell me how a long command in a shell tab ended")
	b.note("zsh, bash and fish start with bento's startup file, which reads yours first, then reports where each command starts and its exit code, as Ghostty's does. A command of 10 s or more that ends while you could have missed it brings a notice. Inside ssh, tmux or screen only that command is seen, not the ones you run in it. Off, or in another shell, a long command still says it ended, without its exit code. Shells opened after the change follow it.")
	b.section("restart", "Shell tabs after a restart")
	b.check("settings:shell-rerun", &s.shellRerun, "Offer to run again what a shell tab was running")
	b.note(fmt.Sprintf("A bar in the reopened tab shows the command in full, where you can edit it, with Run (%s) and Dismiss. Nothing runs by itself.", u.hint(keymap.TerminalRerun)))
	b.widget(12, layout.Spacer{}.Layout)
}

func radioRow(radios []layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, 2*len(radios))
		for i, r := range radios {
			if i > 0 {
				children = append(children, hspace(18))
			}
			children = append(children, layout.Rigid(r))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	}
}

func thicknessID(th int) string { return fmt.Sprintf("settings:thickness:%d", th) }

func thicknessLabel(th int) string {
	switch {
	case th == 0:
		return "Ghostty"
	case th > 0:
		return fmt.Sprintf("+%d", th)
	}
	return fmt.Sprintf("−%d", -th)
}

func (s *settingsState) thickness() int {
	th, err := strconv.Atoi(s.termThickness.Value)
	if err != nil {
		return 0
	}
	return min(max(th, theme.MinThickness), theme.MaxThickness)
}

var sampleLines = []struct {
	text        string
	bold, faint bool
}{
	{text: "0O 1lI| {} [] () => -> != ~ the quick brown fox"},
	{text: "● Bold: the quick brown fox", bold: true},
	{text: "~/src/project · dim, as Codex writes its hints", faint: true},
}

func (u *UI) terminalSample(gtx layout.Context) layout.Dimensions {
	s := &u.settings
	size := u.terminalFontSize()
	if v, err := strconv.ParseFloat(strings.TrimSpace(s.termSize.Text()), 64); err == nil && v > 0 {
		size = unit.Sp(min(max(v, core.MinTerminalFontSize), core.MaxTerminalFontSize))
	}
	sc := theme.TerminalOf(u.terminalMode())
	plain := blended(gtx, theme.MonoFont(s.termFont.Value, s.termWeight.Value, false), size, sc.Dark, s.thickness())
	bold := blended(gtx, theme.MonoFont(s.termFont.Value, s.termWeight.Value, true), size, sc.Dark, s.thickness())
	cellW := u.cellWidth(gtx, plain, size)
	cellH, ascent := u.cellHeight(gtx, plain, size)
	pad := gtx.Dp(10)
	w := gtx.Constraints.Max.X
	h := 2*pad + len(sampleLines)*cellH
	rect := image.Rect(0, 0, w, h)
	defer clip.UniformRRect(rect, gtx.Dp(theme.Radius)).Push(gtx.Ops).Pop()
	paint.FillShape(gtx.Ops, sc.BG, clip.Rect(rect).Op())
	var run cellRun
	for i, line := range sampleLines {
		f := plain
		if line.bold {
			f = bold
		}
		fg, _ := cellColours(term.Cell{Bold: line.bold, Faint: line.faint}, sc)
		run.draw(gtx, u.th.Shaper, f, size, fg, line.text, appendRuneCols(nil, line.text), cellW, w-2*pad, u.stemTable(gtx, f, size), image.Pt(pad, pad+i*cellH+ascent))
	}
	return layout.Dimensions{Size: rect.Max}
}

func (u *UI) diffPage(gtx layout.Context) layout.Dimensions {
	b := u.newRows(pageDiff)
	u.diffRows(b)
	return u.layoutRows(gtx, b)
}

func (u *UI) diffRows(b *pageRows) {
	s := &u.settings
	b.section("text", "Text")
	b.field("settings:diff-font-size", "Font size (points)", &s.diffSize, "same as the terminal")
	b.note(fmt.Sprintf("%d to %d. Leave empty to read the diff at the terminal's size (%g). %s and %s change it while a diff has the keyboard, %s goes back to following the terminal.",
		core.MinTerminalFontSize, core.MaxTerminalFontSize, float64(u.terminalFontSize()),
		u.hint(keymap.DiffZoomIn), u.hint(keymap.DiffZoomOut), u.hint(keymap.DiffZoomReset)))
	b.widget(14, u.checkbox("settings:diff-wrap", &s.diffWrap, "Soft-wrap long lines"))
	b.entry("settings:diff-wrap", "Soft-wrap long lines")
	b.note("Every diff, including a pull request's files. The diff's toolbar and its right-click menu switch it too.")

	hint := "Lines an agent adds while the file is open light up, then fade, and leave a bar in the gutter."
	if u.reduceMotion {
		hint += " macOS asks for reduced motion, so the default is Static."
	}
	b.section("live", "Highlight live changes")
	b.note(hint)
	b.radio("settings:live:animated", &s.liveMode, core.LiveAnimated, "Animated")
	b.radio("settings:live:static", &s.liveMode, core.LiveStatic, "Static: lit, then a bar, without fading")
	b.radio("settings:live:off", &s.liveMode, core.LiveOff, "Off")
}
