package ui

import (
	"image"
	"strings"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/spaceconfig"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type firstTaskField struct {
	owedBy         core.ID
	added          core.ID
	changeRuns     widget.Clickable
	installs       agentInstalls
	noAgent        bool
	bar            *firstBar
	short          bool
	starter        string
	filled, branch string
	starters       [len(firstStarters)]widget.Clickable
}

type firstStarter struct{ Title, Words, Branch string }

var firstStarters = [...]firstStarter{
	{"Fix a small bug", "Find one small bug in this project, fix it and add a test for it.", "fix-small-bug"},
	{"Add a missing test", "Find a function with no test, write one for it and run the tests.", "add-missing-test"},
	{"Explain this project", "Read this project and tell me how it is built, how to run its tests and where you would start. Change nothing.", "explain-project"},
}

func (u *UI) firstWindow(f *taskField, sp core.Space) {
	if sp.FirstSheet == "" {
		return
	}
	f.first.owedBy = sp.ID
	if sp.FirstSheet == core.FirstSheetCommand {
		f.first.added = sp.ID
	}
	u.sink.Push(core.FirstSheetDone{SpaceID: sp.ID})
}

func (u *UI) firstSheetLeft(f *taskField) {
	if f.first.owedBy != "" && !f.started {
		u.CountUse(func(c *reportpb.Usage) { c.NewSpace.FirstTask.ClosedWithoutTask++ })
	}
}

func (u *UI) countFirstTask(f *taskField, text string) {
	if !u.state.Settings.FirstTaskLines {
		return
	}
	u.CountUse(func(c *reportpb.Usage) {
		t := c.NewSpace.FirstTask
		switch {
		case text == "":
			t.FromEmpty++
		case f.first.starter != "":
			t.FromStarter++
		default:
			t.FromTyped++
		}
	})
}

type firstBar struct {
	space core.ID
	added string
}

func (u *UI) firstBarOf(f *taskField) *firstBar {
	if f.first.bar == nil || f.first.bar.space != f.space {
		f.first.bar = &firstBar{space: f.space, added: u.firstAddedLine(f)}
	}
	return f.first.bar
}

func (u *UI) firstLinesShown(f *taskField) bool {
	return u.state.Settings.FirstTaskLines && f.cont == nil && f.proposal == nil && f.handOver == nil
}

func (u *UI) firstTimeLine(f *taskField) string {
	sp, ok := u.state.Space(f.space)
	if !ok || !u.firstLinesShown(f) {
		return ""
	}
	var says []string
	if where := u.firstWhereLine(f, sp); where != "" {
		says = append(says, where)
	}
	if !sp.WritesAtOnce() && !sp.NoGit {
		says = append(says, nothingPushed)
	}
	return strings.Join(says, " ")
}

func (u *UI) firstWhereLine(f *taskField, sp core.Space) string {
	who := "The agent"
	if word, _ := u.taskPickedAgent(f, sp); word != "" && !u.taskNeedsAgent(f) {
		who = word
	}
	if h, ok := u.taskPickedRemEnv(f); ok {
		return who + " works on " + h.Name + ", in a new worktree on its own branch."
	}
	if u.taskInFolder(f) {
		return ""
	}
	return who + " works in a new worktree on its own branch, so " + sp.Name + "'s folder stays as it is."
}

func (u *UI) firstAddedLine(f *taskField) string {
	if f.first.added == "" || f.first.added != f.space || f.cont != nil || f.proposal != nil {
		return ""
	}
	sp, ok := u.state.Space(f.space)
	if !ok {
		return ""
	}
	line := sp.Name + " is in bento now. Its agents run " + runsWhere(sp.Sandbox)
	if file, err := u.RepoFile(sp.Path); err == nil && file.HasSandbox && file.Sandbox.On() && file.Sandbox.Type == sp.Sandbox.Type {
		line += ", as " + settingsview.SandboxFileOf(file) + " says"
	}
	return line + "."
}

func (u *UI) firstAgentUnpicked(f *taskField) bool {
	sp, ok := u.state.Space(f.space)
	return ok && sp.Starters && f.cont == nil && f.proposal == nil && f.handOver == nil && u.firstAgentUnknown(sp)
}

func (u *UI) firstAgentUnknown(sp core.Space) bool {
	cfg := u.SpaceConfigOf(sp, u.now)
	given := cfg.CommandFrom == spaceconfig.LayerLocal && cfg.Agent.Command == u.state.AgentForNone(u.agentSignedIn).Word
	if !u.state.AgentsFoundKnown || cfg.CommandFrom != spaceconfig.LayerDefault && !given {
		return false
	}
	installed := 0
	for _, f := range u.state.AgentsFound {
		if f.Installed() {
			installed++
		}
	}
	return installed > 1 && !u.state.ProjectAgent(u.state.RanThere(sp.Path)).Known()
}

func runsWhere(sb core.Sandbox) string {
	if !sb.On() {
		return oswords.Say("on this Mac with no sandbox")
	}
	return "in " + uiview.PresetName(sb.Type)
}

func (u *UI) layoutFirstBar(f *taskField) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		bar := u.firstBarOf(f)
		says := u.firstTimeLine(f)
		if bar.added == "" && says == "" {
			return layout.Dimensions{}
		}
		if f.first.changeRuns.Clicked(gtx) {
			if sp, ok := u.state.Space(f.space); ok {
				u.ClosePopup()
				u.OpenSpaceSettingsOn(sp, uiview.SpaceTabSandbox)
			}
		}
		line := func(id, words string) layout.Widget {
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, words)
			l.MaxLines = 2
			return kit.LabelledBox(id, l.Layout)
		}
		var rows []layout.FlexChild
		if bar.added != "" {
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, line("first-task:added", bar.added)),
					kit.Hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.SmallButton(gtx, &f.first.changeRuns, "btn:first-task-change-runs", "Change…", false)
					}),
				)
			}))
		}
		if says != "" {
			if len(rows) > 0 {
				rows = append(rows, kit.Vspace(3))
			}
			rows = append(rows, layout.Rigid(line("first-task:line", says)))
		}
		return layout.Inset{Bottom: asksheet.Gap / 2}.Layout(gtx, u.Area("first-task:bar", func(gtx layout.Context) layout.Dimensions {
			return u.infoBar(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			})
		}))
	}
}

func (u *UI) infoBar(gtx layout.Context, content layout.Widget) layout.Dimensions {
	return layout.Background{}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			size, r := gtx.Constraints.Min, gtx.Dp(theme.RadiusGroup)
			kit.FillRoundRect(gtx, size, theme.InfoTint, r)
			u.Strokes.Band(gtx, image.Rectangle{Max: size}, r, max(1, gtx.Dp(1)), theme.InfoEdge)
			return layout.Dimensions{Size: size}
		},
		func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 6, Bottom: 6, Left: 12, Right: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				return content(gtx)
			})
		},
	)
}

func (u *UI) startersShown(f *taskField) bool {
	sp, ok := u.state.Space(f.space)
	if !ok || !sp.Starters || f.cont != nil || f.proposal != nil || f.handOver != nil {
		return false
	}
	return !u.taskNeedsAgent(f) && strings.TrimSpace(f.text.Text()) == "" && len(f.images.images) == 0
}

func (u *UI) layoutStarters(f *taskField) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if !u.startersShown(f) {
			return layout.Dimensions{}
		}
		for i := range firstStarters {
			if f.first.starters[i].Clicked(gtx) {
				u.fillStarter(f, firstStarters[i])
				gtx.Execute(op.InvalidateCmd{})
				return layout.Dimensions{}
			}
		}
		pad := unit.Dp(11)
		if f.first.short {
			pad = 6
		}
		rows := make([]layout.FlexChild, 0, 2*len(firstStarters))
		for i, s := range firstStarters {
			if i > 0 {
				rows = append(rows, layout.Rigid(kit.Hline(theme.Hair)))
			}
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.starterRow(gtx, &f.first.starters[i], i, s, pad)
			}))
		}
		return layout.Inset{Top: asksheet.Gap / 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					kit.GroupFace(gtx, gtx.Constraints.Min)
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
				})
		})
	}
}

func (u *UI) starterRow(gtx layout.Context, c *widget.Clickable, i int, s firstStarter, pad unit.Dp) layout.Dimensions {
	id := "btn:starter-" + string(rune('1'+i))
	return u.RingedRow(gtx, c, false, kit.LabelledBox(id, func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					size := gtx.Constraints.Min
					if held := u.Held(c, id); held || c.Hovered() {
						kit.FillRoundRectAt(gtx, kit.GroupRowRect(gtx, size), kit.GroupRowOver(held), gtx.Dp(6))
					}
					return layout.Dimensions{Size: size}
				},
				func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: 14, Right: 14, Top: pad, Bottom: pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = gtx.Constraints.Max.X
						return u.starterWords(gtx, s)
					})
				})
		})
	}))
}

func (u *UI) starterWords(gtx layout.Context, s firstStarter) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Dp(170)
			gtx.Constraints.Max.X = gtx.Constraints.Min.X
			return u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.Text, s.Title).Layout(gtx)
		}),
		kit.Hspace(theme.Pad),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, s.Words)
			l.MaxLines = 2
			return l.Layout(gtx)
		}),
	)
}

func (u *UI) fillStarter(f *taskField, s firstStarter) {
	f.text.SetText(s.Words)
	f.text.SetCaret(f.text.Len(), f.text.Len())
	f.first.starter, f.first.filled, f.first.branch = s.Title, s.Words, s.Branch
	f.focus, f.focusNow = taskFocusText, true
}
