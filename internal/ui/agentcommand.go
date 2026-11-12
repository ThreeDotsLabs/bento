package ui

import (
	"slices"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type commandView struct {
	copy   widget.Clickable
	copied time.Time
	list   widget.List
	links  map[string]*widget.Clickable
}

const envHeading = "Environment bento sets"

func (u *UI) commandViewOf(key string) *commandView {
	if u.cmdViews == nil {
		u.cmdViews = map[string]*commandView{}
	}
	v := u.cmdViews[key]
	if v == nil {
		v = &commandView{links: map[string]*widget.Clickable{}}
		u.cmdViews[key] = v
	}
	return v
}

func (u *UI) openCommandSetting(sp core.Space, setting string) {
	switch setting {
	case core.CommandFromAgents, core.CommandFromEffort:
		u.openSpaceSettingsOn(sp, spaceTabAgent)
	case core.CommandFromSandboxing:
		u.openSpaceSettingsOn(sp, spaceTabSandbox)
	case core.CommandFromMCP:
		u.openSpaceMCP(sp)
	case core.CommandFromAccounts:
		u.openSettingsAt(pageAccounts)
	}
}

func (u *UI) commandHeader(gtx layout.Context, key, title string, lines []core.CommandLine) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, u.area("command-title:"+key, u.label(theme.FontUIMedium, theme.TextSize, theme.Text, title).Layout)),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.copyCommand(gtx, key, lines)
		}),
	)
}

func (u *UI) copyCommand(gtx layout.Context, key string, lines []core.CommandLine) layout.Dimensions {
	v := u.commandViewOf(key)
	if v.copy.Clicked(gtx) {
		copyText(gtx, core.CommandText(lines))
		v.copied = gtx.Now
	}
	label := "Copy"
	if !v.copied.IsZero() && gtx.Now.Sub(v.copied) < 2*time.Second {
		label = "Copied"
		u.wakeAt(v.copied.Add(2 * time.Second))
	}
	return u.smallButton(gtx, &v.copy, "btn:command-copy:"+key, label, false)
}

func (u *UI) commandLines(gtx layout.Context, key string, sp core.Space, lines []core.CommandLine, maxHeight unit.Dp) layout.Dimensions {
	v := u.commandViewOf(key)
	for setting, c := range v.links {
		if c.Clicked(gtx) {
			u.openCommandSetting(sp, setting)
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
			rows = append(rows, row{head: envHeading})
		}
		rows = append(rows, row{line: l})
	}
	if maxHeight > 0 {
		gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(maxHeight))
	}
	return u.lines(gtx, &v.list, len(rows), func(gtx layout.Context, i int) layout.Dimensions {
		r := rows[i]
		if r.head != "" {
			return layout.Inset{Top: 8, Bottom: 2}.Layout(gtx, u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, r.head).Layout)
		}
		return u.commandRow(gtx, key, sp, v, r.line, linksAt(lines, r.line, i))
	})
}

func linksAt(lines []core.CommandLine, l core.CommandLine, i int) bool {
	if l.Setting == "" || l.Setting == core.CommandFromTask {
		return false
	}
	at := slices.IndexFunc(lines, func(x core.CommandLine) bool { return x == l })
	if at < 0 {
		at = i
	}
	return at == 0 || lines[at-1].Setting != l.Setting
}

func (u *UI) commandRow(gtx layout.Context, key string, sp core.Space, v *commandView, l core.CommandLine, link bool) layout.Dimensions {
	indent := unit.Dp(16 * l.Depth)
	textInk := theme.Text
	if l.Depth > 0 || l.Env {
		textInk = theme.TextDim
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			w := gtx.Dp(300) - gtx.Dp(indent)
			gtx.Constraints.Min.X = min(w, gtx.Constraints.Max.X)
			gtx.Constraints.Max.X = gtx.Constraints.Min.X
			lb := u.label(theme.FontMono, theme.TextSizeSmall, textInk, l.Text)
			lb.MaxLines = 1
			return u.area("command-line:"+key+":"+l.Text, lb.Layout)(gtx)
		}),
		hspace(theme.Pad),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if !link {
				lb := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, l.Why)
				lb.MaxLines = 1
				return lb.Layout(gtx)
			}
			c := v.links[l.Setting]
			if c == nil {
				c = &widget.Clickable{}
				v.links[l.Setting] = c
			}
			words := core.CommandSettingWords(l.Setting)
			room := gtx.Constraints.Max.X - u.textWidth(gtx, theme.FontUI, theme.TextSizeSmall, words) - gtx.Dp(theme.Pad)
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Max.X = max(0, room)
					lb := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, l.Why)
					lb.MaxLines = 1
					return lb.Layout(gtx)
				}),
				hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.quietLink(gtx, c, "command-setting:"+key+":"+l.Setting, words)
				}),
			)
		}),
	}
	return layout.Inset{Left: indent, Top: 1, Bottom: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, children...)
	})
}

type CommandSource interface {
	AgentCommand(space core.ID, kind core.AgentKind, staged core.CommandInputs) ([]core.CommandLine, bool)
}

func (u *UI) SetCommandSource(s CommandSource) { u.cmdSrc = s }

func (u *UI) newAgentCommand(space core.ID, kind core.AgentKind, staged core.CommandInputs) ([]core.CommandLine, bool) {
	if u.cmdSrc == nil {
		return nil, false
	}
	return u.cmdSrc.AgentCommand(space, kind, staged)
}

func (u *UI) agentGets(space core.ID, kind core.AgentKind, setting string, staged core.CommandInputs, from string, keep func(core.CommandLine) bool) layout.Widget {
	narrow := func(lines []core.CommandLine) []core.CommandLine {
		if keep == nil {
			return lines
		}
		return slices.DeleteFunc(slices.Clone(lines), func(l core.CommandLine) bool { return l.Setting == setting && !keep(l) })
	}
	return func(gtx layout.Context) layout.Dimensions {
		sp, ok := u.state.Space(space)
		if !ok {
			return layout.Dimensions{}
		}
		now, ok := u.newAgentCommand(space, kind, core.CommandInputs{})
		if !ok {
			return layout.Dimensions{}
		}
		now = narrow(now)
		id := "agent-gets:" + setting
		tag := func(text string, ink colour) layout.FlexChild {
			return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: theme.Pad}.Layout(gtx, u.label(theme.FontUIMedium, theme.TextSizeSmall, ink, text).Layout)
			})
		}
		mono := func(text string, ink colour) layout.FlexChild {
			return layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontMono, theme.TextSizeSmall, ink, text)
				l.MaxLines = 2
				return u.area(id+":lines", l.Layout)(gtx)
			})
		}
		running := u.runningAgents(sp)
		if !staged.Zero() {
			want, ok := u.newAgentCommand(space, kind, staged)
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
					text := strings.Join(parts, " · ")
					if n := len(running); n > 0 {
						text += " · " + plural(n, "running agent keeps", "running agents keep") + " the old until a restart"
					}
					return u.area(id, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, tag(afterOK, sbAmber()), mono(text, sbAmber()))
					})(gtx)
				}
			}
		}
		mine := core.CommandOf(now, setting)
		text := "nothing"
		if len(mine) > 0 {
			var parts []string
			for _, l := range mine {
				parts = append(parts, l.Text)
			}
			text = strings.Join(parts, " · ")
			have := 0
			for _, p := range running {
				if slices.EqualFunc(core.CommandOf(narrow(p.Started), setting), mine, func(a, b core.CommandLine) bool { return core.CommandLineKey(a) == core.CommandLineKey(b) }) {
					have++
				}
			}
			if have > 0 {
				text += " · " + plural(have, "running agent has it", "running agents have it")
			}
		}
		if from != "" {
			text += " · from " + from
		}
		return u.area(id, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx, tag(agentGetsWord, theme.TextDim), mono(text, theme.TextDim))
		})(gtx)
	}
}

func (u *UI) runningAgents(sp core.Space) []core.Pane {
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
