package windowview

import (
	"image"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type CommandView struct {
	copy   widget.Clickable
	copied time.Time
	list   widget.List
	Links  map[string]*widget.Clickable
}

const EnvHeading = "Environment bento sets"

func (u *WindowView) CommandViewOf(key string) *CommandView {
	if u.CmdViews == nil {
		u.CmdViews = map[string]*CommandView{}
	}
	v := u.CmdViews[key]
	if v == nil {
		v = &CommandView{Links: map[string]*widget.Clickable{}}
		u.CmdViews[key] = v
	}
	return v
}

func (u *WindowView) OpenCommandSetting(sp core.Space, setting string) {
	switch setting {
	case core.CommandFromAgents, core.CommandFromEffort:
		u.OpenSpaceSettingsOn(sp, uiview.SpaceTabAgent)
	case core.CommandFromSandboxing:
		u.OpenSpaceSettingsOn(sp, uiview.SpaceTabSandbox)
	case core.CommandFromMCP:
		u.OpenSpaceMCP(sp)
	case core.CommandFromAccounts:
		u.OpenSettingsAt(uiview.PageAccounts)
	case core.CommandFromAnalytics:
		u.OpenSettingsAt(uiview.PageAnalytics)
	}
}

func (u *WindowView) CommandHeader(gtx layout.Context, key, title string, lines []core.CommandLine) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, u.Area("command-title:"+key, u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, title).Layout)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.CopyCommand(gtx, key, lines)
		}),
	)
}

func (u *WindowView) CopyCommand(gtx layout.Context, key string, lines []core.CommandLine) layout.Dimensions {
	v := u.CommandViewOf(key)
	if v.copy.Clicked(gtx) {
		uiview.CopyText(gtx, core.CommandText(lines))
		v.copied = gtx.Now
	}
	label := "Copy"
	if !v.copied.IsZero() && gtx.Now.Sub(v.copied) < 2*time.Second {
		label = "Copied"
		u.WakeAt(v.copied.Add(2 * time.Second))
	}
	return u.SmallButton(gtx, &v.copy, "btn:command-copy:"+key, label, false)
}

func (u *WindowView) CommandLines(gtx layout.Context, key string, sp core.Space, lines []core.CommandLine, maxHeight unit.Dp) layout.Dimensions {
	v := u.CommandViewOf(key)
	for setting, c := range v.Links {
		if c.Clicked(gtx) {
			u.OpenCommandSetting(sp, setting)
		}
	}
	type row struct {
		head string
		line core.CommandLine
	}
	rows := make([]row, 0, len(lines)+1)
	envHead := false
	for _, l := range lines {
		if l.Env && !envHead {
			envHead = true
			rows = append(rows, row{head: EnvHeading})
		}
		rows = append(rows, row{line: l})
	}
	if maxHeight > 0 {
		gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(maxHeight))
	}
	return u.Lines(gtx, &v.list, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		r := rows[i]
		if r.head != "" {
			return layout.Inset{Top: 8, Bottom: 2}.Layout(gtx, u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, r.head).Layout)
		}
		return u.CommandRow(gtx, key, sp, v, r.line, LinksAt(lines, r.line, i))
	})
}

func LinksAt(lines []core.CommandLine, l core.CommandLine, i int) bool {
	if l.Setting == "" || l.Setting == core.CommandFromTask {
		return false
	}
	at := slices.IndexFunc(lines, func(x core.CommandLine) bool { return x == l })
	if at < 0 {
		at = i
	}
	return at == 0 || lines[at-1].Setting != l.Setting
}

func (u *WindowView) CommandRow(gtx layout.Context, key string, sp core.Space, v *CommandView, l core.CommandLine, link bool) layout.Dimensions {
	indent := unit.Dp(16 * l.Depth)
	textInk := theme.Text
	if l.Depth > 0 || l.Env {
		textInk = theme.TextDim
	}
	stacked := gtx.Constraints.Max.X < gtx.Dp(560)
	typed := func(gtx layout.Context) layout.Dimensions {
		w := gtx.Dp(300) - gtx.Dp(indent)
		if stacked {
			w = gtx.Constraints.Max.X
		}
		gtx.Constraints.Min.X = min(w, gtx.Constraints.Max.X)
		gtx.Constraints.Max.X = gtx.Constraints.Min.X
		lb := u.Label(theme.FontMono, theme.TextSizeSmall, textInk, l.Text)
		lb.MaxLines = 1
		return u.Area("command-line:"+key+":"+l.Text, lb.Layout)(gtx)
	}
	why := func(gtx layout.Context) layout.Dimensions {
		if !link {
			return u.NoteColour(l.Why, theme.TextDim)(gtx)
		}
		c := v.Links[l.Setting]
		if c == nil {
			c = &widget.Clickable{}
			v.Links[l.Setting] = c
		}
		words := core.CommandSettingWords(l.Setting)
		room := gtx.Constraints.Max.X - u.TextWidth(gtx, theme.FontUI, theme.TextSizeSmall, words) - gtx.Dp(theme.Pad)
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = max(0, room)
				return u.NoteColour(l.Why, theme.TextDim)(gtx)
			}),
			kit.Hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.QuietLink(gtx, c, "command-setting:"+key+":"+l.Setting, words)
			}),
		)
	}
	pad := unit.Dp(1)
	if stacked {
		pad = 4
	}
	return layout.Inset{Left: indent, Top: pad, Bottom: pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		if stacked {
			if l.Why == "" && !link {
				return typed(gtx)
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(typed), layout.Rigid(why))
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, layout.Rigid(typed), kit.Hspace(theme.Pad), layout.Flexed(1, why))
	})
}

type CommandSource interface {
	AgentCommand(space core.ID, kind core.AgentKind, staged core.CommandInputs) ([]core.CommandLine, bool)
}

func (u *WindowView) SetCommandSource(s CommandSource) { u.CmdSrc = s }

func (u *WindowView) NewAgentCommand(space core.ID, kind core.AgentKind, staged core.CommandInputs) ([]core.CommandLine, bool) {
	if u.CmdSrc == nil {
		return nil, false
	}
	return u.CmdSrc.AgentCommand(space, kind, staged)
}

func (u *WindowView) AgentGets(space core.ID, kind core.AgentKind, setting string, staged core.CommandInputs, from string, keep func(core.CommandLine) bool) layout.Widget {
	narrow := func(lines []core.CommandLine) []core.CommandLine {
		if keep == nil {
			return lines
		}
		return slices.DeleteFunc(slices.Clone(lines), func(l core.CommandLine) bool { return l.Setting == setting && !keep(l) })
	}
	return func(gtx layout.Context) layout.Dimensions {
		sp, ok := u.State().Space(space)
		if !ok {
			return layout.Dimensions{}
		}
		now, ok := u.NewAgentCommand(space, kind, core.CommandInputs{})
		if !ok {
			return layout.Dimensions{}
		}
		now = narrow(now)
		id := "agent-gets:" + setting
		tag := func(text string, ink kit.Colour) layout.FlexChild {
			return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: theme.Pad}.Layout(gtx, u.Label(theme.FontUIMedium, theme.TextSizeSmall, ink, text).Layout)
			})
		}
		gets := func(command []string, says []string, ink kit.Colour) layout.FlexChild {
			return layout.Flexed(1, u.Area(id+":lines", u.commandSays(strings.Join(command, " · "), strings.Join(says, " · "), ink)))
		}
		running := u.runningAgents(sp)
		if !staged.Zero() {
			want, ok := u.NewAgentCommand(space, kind, staged)
			want = narrow(want)
			if ok {
				added, removed := core.CommandDiff(now, want, setting)
				if len(added) > 0 || len(removed) > 0 {
					var parts []string
					for _, l := range added {
						parts = append(parts, "+ "+l.Text)
					}
					for _, l := range removed {
						parts = append(parts, "− "+l.Text)
					}
					var says []string
					if n := len(running); n > 0 {
						says = append(says, kit.Plural(n, "running agent keeps", "running agents keep")+" the old until a restart")
					}
					return u.Area(id, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, tag(uiview.AfterOK, uiview.SbAmber()), gets(parts, says, uiview.SbAmber()))
					})(gtx)
				}
			}
		}
		mine := core.CommandOf(now, setting)
		var parts, says []string
		if len(mine) == 0 {
			says = append(says, "nothing")
		} else {
			for _, l := range mine {
				parts = append(parts, l.Text)
			}
			have := 0
			for _, p := range running {
				if slices.EqualFunc(core.CommandOf(narrow(p.Started), setting), mine, func(a, b core.CommandLine) bool { return core.CommandLineKey(a) == core.CommandLineKey(b) }) {
					have++
				}
			}
			if have > 0 {
				says = append(says, kit.Plural(have, "running agent has it", "running agents have it"))
			}
		}
		if from != "" {
			says = append(says, "from "+from)
		}
		return u.Area(id, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, tag(uiview.AgentGetsWord, theme.TextDim), gets(parts, says, theme.TextDim))
		})(gtx)
	}
}

func (u *WindowView) commandSays(command, says string, ink kit.Colour) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = image.Point{}
		code, words := u.Label(theme.FontMono, theme.TextSizeSmall, ink, command), u.Label(theme.FontUI, theme.TextSizeSmall, ink, says)
		code.MaxLines, words.MaxLines = 2, 2
		if command == "" {
			return words.Layout(gtx)
		}
		m := op.Record(gtx.Ops)
		top := code.Layout(gtx)
		call := m.Stop()
		if says == "" {
			call.Add(gtx.Ops)
			return top
		}
		after := words
		after.Text = " · " + says
		wide := gtx
		wide.Constraints.Max.X = 1 << 20
		m = op.Record(gtx.Ops)
		d := after.Layout(wide)
		m.Stop()
		if top.Size.X+d.Size.X <= gtx.Constraints.Max.X {
			return kit.OneLine(code, after)(gtx)
		}
		call.Add(gtx.Ops)
		off := op.Offset(image.Pt(0, top.Size.Y)).Push(gtx.Ops)
		d = words.Layout(gtx)
		off.Pop()
		return layout.Dimensions{Size: image.Pt(max(top.Size.X, d.Size.X), top.Size.Y+d.Size.Y), Baseline: top.Baseline + d.Size.Y}
	}
}

func (u *WindowView) runningAgents(sp core.Space) []core.Pane {
	var out []core.Pane
	for _, wt := range sp.Worktrees {
		for _, t := range wt.Tabs {
			for _, p := range t.Panes {
				if p.Kind == core.PaneAgent && p.Started != nil {
					out = append(out, p)
				}
			}
		}
	}
	return out
}
