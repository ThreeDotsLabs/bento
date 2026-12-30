package settingsview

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
	"github.com/ThreeDotsLabs/bento/internal/secureinput"
	"github.com/ThreeDotsLabs/bento/internal/term"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *SettingsView) terminalPage(gtx layout.Context) layout.Dimensions {
	b := u.NewRows(uiview.PageTerminal)
	u.terminalRows(b)
	return u.LayoutRows(gtx, b)
}

func (u *SettingsView) terminalRows(b *PageRows) {
	s := &u.Settings
	b.Group("text", "Text", nil)
	var fonts, fontIDs []string
	for _, tf := range theme.MonoFamilies {
		fonts = append(fonts, string(tf))
		fontIDs = append(fontIDs, strings.ToLower(strings.ReplaceAll(string(tf), " ", "-")))
	}
	font := func(gtx layout.Context) layout.Dimensions {
		on := -1
		for i, f := range fonts {
			if s.termFont.Value == f {
				on = i
			}
		}
		return u.LookTrack(gtx, "settings:font", fontIDs, fonts, on, kit.ArrowChooses, func(i int) { s.termFont.Value = fonts[i] })
	}
	b.Row(u.macRow("terminal.font", LookRow{ID: "settings:font", Label: "Font", Control: font}),
		"The typeface used by terminal tabs, the editor and the diff. Both are bundled.")
	size := func(gtx layout.Context) layout.Dimensions {
		def := strconv.FormatFloat(float64(u.TerminalFontSize()), 'f', -1, 64)
		return u.Stepper(gtx, "settings:font-size", &s.termSize, def, 1, core.MinTerminalFontSize, core.MaxTerminalFontSize, "points")
	}
	sizeLine := ""
	if in, out := u.Hint(keymap.TerminalZoomIn), u.Hint(keymap.TerminalZoomOut); in != "" && out != "" {
		sizeLine = in + " and " + out + " change it while a terminal has the keyboard."
	}
	b.Row(u.macRow("terminal.font_size", LookRow{ID: "settings:font-size", Label: "Size", Named: "Size (points)", Control: size, Line: sizeLine, Problem: s.bad["settings:font-size"]}),
		fmt.Sprintf("%d to %d points. Empty for the default.", core.MinTerminalFontSize, core.MaxTerminalFontSize))
	var weights, weightIDs []string
	for _, w := range theme.MonoWeights {
		weights = append(weights, w.Name)
		weightIDs = append(weightIDs, strings.ToLower(w.Name))
	}
	weight := func(gtx layout.Context) layout.Dimensions {
		on := -1
		for i, w := range weights {
			if s.termWeight.Value == w {
				on = i
			}
		}
		return u.LookTrack(gtx, "settings:weight", weightIDs, weights, on, kit.ArrowChooses, func(i int) { s.termWeight.Value = weights[i] })
	}
	b.Row(u.macRow("terminal.weight", LookRow{ID: "settings:weight", Label: "Weight", Control: weight}),
		"How heavy plain and bold text are. Regular draws bold cells in Bold.")
	var thIDs, thWords []string
	for th := theme.MinThickness; th <= theme.MaxThickness; th++ {
		thIDs = append(thIDs, strconv.Itoa(th))
		thWords = append(thWords, thicknessLabel(th))
	}
	b.Row(u.macRow("terminal.thickness", LookRow{ID: "settings:thickness", Label: "Thickness", Control: u.enumTrack("settings:thickness", &s.termThickness, thIDs, thWords), Line: "The editor and the diff follow it."}),
		"Each step makes the strokes a tenth heavier or lighter. 0 is the default.")
	b.InGroup(func(gtx layout.Context) layout.Dimensions {
		return u.LookRowView(gtx, LookRow{ID: "settings:font-preview", Label: "Sample", Grey: " ", LineW: func(layout.Context) layout.Dimensions { return layout.Dimensions{} },
			Control: func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(560))
				return u.Area("settings:font-preview", u.terminalSample)(gtx)
			}})
	})

	b.Group("colours", "", nil)
	b.Row(u.macRow("terminal.colours", LookRow{ID: "settings:term-colours", Label: "Colours",
		Control: u.enumTrack("settings:term-colours", &s.TermColours, []string{core.TerminalColoursMatch, core.TerminalColoursDark}, []string{"Match appearance", "Always dark"})}),
		"Reported to programs that query the terminal background. Claude Code follows this only with /theme auto.")

	b.Group("keys", "Keys and selection", nil)
	b.Row(u.macRow("terminal.block_agent_escape", LookRow{ID: "settings:block-agent-escape", Label: "Block Esc in agent terminals", Control: u.boolSwitch("settings:block-agent-escape", &s.blockAgentEscape)}),
		"Prevents accidental Esc presses from interrupting an agent.")
	b.Row(u.macRow("terminal.copy_on_select", LookRow{ID: "settings:copy-on-select", Label: "Copy what I select", Control: u.boolSwitch("settings:copy-on-select", &s.copyOnSelect)}),
		fmt.Sprintf("Copies mouse selections to the clipboard automatically (otherwise press %s).", u.Hint(keymap.TerminalCopy)))

	b.Group("secure", "Secure input", nil)
	supported := u.SecureInputHere()
	grey := ""
	if !supported {
		grey = secureinput.Why
	}
	held := ""
	if h := u.State().SecureInput.Holder; h != "" {
		held = "Secure input is on now, held by " + h + "."
	}
	prompts, entry := secureHelp(supported, u.Hint(keymap.SecureKeyboardEntry))
	b.Row(u.macRow("terminal.secure_prompts", LookRow{ID: "settings:secure-prompts", Label: "Turn on secure input at password prompts", Grey: grey, Line: held, Control: u.boolSwitch("settings:secure-prompts", &s.securePrompts)}),
		prompts)
	b.Row(u.macRow("terminal.secure_keyboard_entry", LookRow{ID: "settings:secure-keyboard-entry", Label: "Secure Keyboard Entry", Grey: grey, Control: u.boolSwitch("settings:secure-keyboard-entry", &s.secureKeyboardEntry)}),
		entry)

	b.Group("shells", "Shell tabs", nil)
	b.Row(u.macRow("terminal.shell_integration", LookRow{ID: "settings:shell-integration", Label: "Say how a long shell command ended", Control: u.boolSwitch("settings:shell-integration", &s.shellIntegration)}),
		"Starts zsh, bash, and fish with bento's shell integration (loading your startup file first) to report exit codes on commands that run 10 s or more. Commands inside ssh, tmux, or screen aren't tracked individually. When off, notifications don't include the exit code. Applies to new shells.")
	b.Row(u.macRow("terminal.typed_agents", LookRow{ID: "settings:typed-agents", Label: "claude, codex and opencode you type in a shell tab",
		Control: u.enumTrack("settings:typed-agents", &s.typedAgents, []string{core.TypedAgentsStart, core.TypedAgentsPlain}, []string{"Start as bento's agents", "Start as typed"})}),
		"When on, typing claude, codex, or opencode in a shell tab launches it with bento's hooks, tools, account, and session resume. Non-interactive commands (such as claude -p, scripts, and tmux) always run as typed.")
	b.Row(u.macRow("terminal.offer_rerun", LookRow{ID: "settings:shell-rerun", Label: "Offer to run again what a shell tab was running", Control: u.boolSwitch("settings:shell-rerun", &s.shellRerun)}),
		fmt.Sprintf("After a restart, shows a bar in reopened tabs to edit and rerun (%s) the previous command.", u.Hint(keymap.TerminalRerun)))
}

func radioRow(radios []layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, 2*len(radios))
		for i, r := range radios {
			if i > 0 {
				children = append(children, kit.Hspace(18))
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
		return "0"
	case th > 0:
		return fmt.Sprintf("+%d", th)
	}
	return fmt.Sprintf("−%d", -th)
}

func (s *SettingsState) thickness() int {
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

func (u *SettingsView) terminalSample(gtx layout.Context) layout.Dimensions {
	s := &u.Settings
	size := u.TerminalFontSize()
	if v, err := strconv.ParseFloat(strings.TrimSpace(s.termSize.Text()), 64); err == nil && v > 0 {
		size = unit.Sp(min(max(v, core.MinTerminalFontSize), core.MaxTerminalFontSize))
	}
	sc := theme.TerminalOf(u.TerminalModeNow())
	plain := uiview.Blended(gtx, theme.MonoFont(s.termFont.Value, s.termWeight.Value, false), size, sc.Dark, s.thickness())
	bold := uiview.Blended(gtx, theme.MonoFont(s.termFont.Value, s.termWeight.Value, true), size, sc.Dark, s.thickness())
	cellW := u.CellWidth(gtx, plain, size)
	cellH, ascent := u.CellHeight(gtx, plain, size)
	pad := gtx.Dp(10)
	w := gtx.Constraints.Max.X
	h := 2*pad + len(sampleLines)*cellH
	rect := image.Rect(0, 0, w, h)
	defer clip.UniformRRect(rect, gtx.Dp(theme.Radius)).Push(gtx.Ops).Pop()
	paint.FillShape(gtx.Ops, sc.BG, clip.Rect(rect).Op())
	run := uiview.CellRun{Ligatures: true}
	for i, line := range sampleLines {
		f := plain
		if line.bold {
			f = bold
		}
		fg, _ := uiview.CellColours(term.Cell{Bold: line.bold, Faint: line.faint}, sc)
		run.Draw(gtx, u.Th.Shaper, f, size, fg, line.text, uiview.AppendRuneCols(nil, line.text), cellW, w-2*pad, u.StemTable(gtx, f, size), image.Pt(pad, pad+i*cellH+ascent))
	}
	return layout.Dimensions{Size: rect.Max}
}

func (u *SettingsView) diffPage(gtx layout.Context) layout.Dimensions {
	b := u.NewRows(uiview.PageDiff)
	u.diffRows(b)
	return u.LayoutRows(gtx, b)
}

func (u *SettingsView) diffRows(b *PageRows) {
	s := &u.Settings
	b.Group("text", "Text", nil)
	size := func(gtx layout.Context) layout.Dimensions {
		def := strconv.FormatFloat(float64(u.TerminalFontSize()), 'f', -1, 64)
		return u.Stepper(gtx, "settings:diff-font-size", &s.diffSize, def, 1, core.MinTerminalFontSize, core.MaxTerminalFontSize, "points")
	}
	sizeLine := "Empty follows the terminal's size."
	if in, out := u.Hint(keymap.DiffZoomIn), u.Hint(keymap.DiffZoomOut); in != "" && out != "" {
		sizeLine = in + " and " + out + " change it while a diff has the keyboard."
	}
	b.Row(u.macRow("diff.font_size", LookRow{ID: "settings:diff-font-size", Label: "Font size", Named: "Font size (points)", Control: size, Line: sizeLine, Problem: s.bad["settings:diff-font-size"]}),
		fmt.Sprintf("%d to %d points. Empty matches the terminal size (%g); %s resets to it.",
			core.MinTerminalFontSize, core.MaxTerminalFontSize, float64(u.TerminalFontSize()), u.Hint(keymap.DiffZoomReset)))
	b.Row(u.macRow("diff.soft_wrap", LookRow{ID: "settings:diff-wrap", Label: "Soft-wrap long lines", Control: u.boolSwitch("settings:diff-wrap", &s.diffWrap)}),
		"Applies to every diff, including pull request files. Also available in the diff toolbar and right-click menu.")

	live := []string{core.LiveAnimated, core.LiveStatic, core.LiveOff}
	liveLine := map[string]string{
		core.LiveAnimated: "Lines an agent adds while the file is open light up, then fade, and leave a bar in the gutter.",
		core.LiveStatic:   "Lines an agent adds stay highlighted with a gutter bar, without fading.",
		core.LiveOff:      "Lines an agent adds show as any other line.",
	}[s.liveMode.Value]
	hint := ""
	if u.ReduceMotion() {
		hint = "macOS asks for reduced motion, so the default is Static."
	}
	b.Row(u.macRow("diff.live_changes", LookRow{ID: "settings:live", Label: "Highlight live changes",
		Control: u.enumTrack("settings:live", &s.liveMode, live, []string{"Animated", "Static", "Off"}), Line: liveLine}), hint)
}

func secureHelp(supported bool, key string) (prompts, entry string) {
	if !supported {
		return "Prevents other apps from reading what you type at terminal password prompts (sudo, ssh, passphrase). " + secureinput.Why,
			"Prevents other apps from reading anything you type while bento is active. " + secureinput.Why
	}
	return "Prevents other apps on this Mac from reading what you type at terminal password prompts (sudo, ssh, passphrase). Ends when the prompt finishes or when you leave the pane or bento.",
		fmt.Sprintf("Prevents other apps on this Mac from reading anything you type while bento is active (bento › Secure Keyboard Entry, %s). Tools that read keystrokes (text expanders, some password managers) won't work in bento while this is on.", key)
}
