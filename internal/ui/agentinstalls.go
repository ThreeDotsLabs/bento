package ui

import (
	"image/color"
	"strings"

	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/oswords"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type agentInstalls struct {
	install, copyLine, copyOutput map[string]*widget.Clickable
	check                         widget.Clickable
}

func (v *agentInstalls) of(word string) (install, copyLine *widget.Clickable) {
	if v.install == nil {
		v.install, v.copyLine, v.copyOutput = map[string]*widget.Clickable{}, map[string]*widget.Clickable{}, map[string]*widget.Clickable{}
	}
	if v.install[word] == nil {
		v.install[word], v.copyLine[word], v.copyOutput[word] = &widget.Clickable{}, &widget.Clickable{}, &widget.Clickable{}
	}
	return v.install[word], v.copyLine[word]
}

func (u *UI) agentInstallsInput(gtx layout.Context, v *agentInstalls) {
	for w, c := range v.install {
		if c.Clicked(gtx) {
			u.startInstall(w)
		}
	}
	if v.check.Clicked(gtx) {
		u.checkAgents(true)
	}
}

func installWords() []string {
	var out []string
	for _, k := range core.BuiltInAgents {
		if startSuggestsInstall(k) {
			out = append(out, string(k))
		}
	}
	return out
}

func (u *UI) agentInstallsList(gtx layout.Context, v *agentInstalls, chord string) layout.Dimensions {
	first := u.firstInstallable()
	running, busy := u.state.AgentInstallRunning()
	var kids []layout.FlexChild
	hair := kit.GroupHairOn(gtx)
	for _, word := range installWords() {
		v.of(word)
		if len(kids) > 0 {
			kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 16, Right: 16}.Layout(gtx, kit.Hline(hair))
			}))
		}
		kids = append(kids, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 16, Right: 12, Top: 10, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.firstAgentInstall(gtx, v, word, chord, word == first, busy && running.Word != word)
			})
		}))
	}
	return u.Area("first-agent-installs", func(gtx layout.Context) layout.Dimensions {
		return kit.Group(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
		})
	})(gtx)
}

func (u *UI) agentInstallTags(v *agentInstalls) []event.Tag {
	running, busy := u.state.AgentInstallRunning()
	var out []event.Tag
	for _, word := range installWords() {
		install, copyLine := v.of(word)
		if !busy {
			out = append(out, install)
		}
		if in, ran := u.state.AgentInstallOf(word); ran {
			switch {
			case in.Running, in.End == core.AgentInstallFailed && strings.TrimSpace(in.Output) != "":
				out = append(out, v.copyOutput[word])
			case in.End == core.AgentInstallNotFound:
				out = append(out, &v.check)
			}
		}
		if !(busy && running.Word == word) {
			out = append(out, copyLine)
		}
	}
	return out
}

func (u *UI) taskNeedsAgent(f *taskField) bool {
	sp, ok := u.state.Space(f.space)
	if !ok || f.cont != nil || !u.noAgentProgram() || u.taskPlace(f) != "" || u.taskSandboxShown(f).BringsAgent() {
		return false
	}
	word, _ := u.taskPickedAgent(f, sp)
	own, known := u.state.FoundAgentOf(word)
	return !known || !own.Installed()
}

func (u *UI) taskAgentLanded(f *taskField) {
	if u.taskNeedsAgent(f) {
		f.first.noAgent = true
		return
	}
	sp, ok := u.state.Space(f.space)
	if ok && f.first.noAgent && f.agent == "" && f.kind != u.SpaceConfigKind(sp) {
		u.taskPickAgent(f, sp, "")
	}
}

func (u *UI) taskInstalls(f *taskField) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if !u.taskNeedsAgent(f) {
			return layout.Dimensions{}
		}
		return layout.Inset{Top: asksheet.Gap, Bottom: asksheet.Gap / 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, oswords.Say(firstAgentLine))
					l.MaxLines = 0
					return u.Area("task-no-agent", l.Layout)(gtx)
				}),
				kit.Vspace(12),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.agentInstallsList(gtx, &f.first.installs, "")
				}),
			)
		})
	}
}

func (u *UI) startInstall(word string) {
	if _, busy := u.state.AgentInstallRunning(); busy {
		return
	}
	u.sink.Push(core.InstallAgent{Word: word, From: core.AgentInstallFromStartScreen})
}

func (u *UI) firstInstallable() string {
	if words := installWords(); len(words) > 0 {
		return words[0]
	}
	return ""
}

func (u *UI) tryInstallAgain(gtx layout.Context, c *widget.Clickable, id, label, chord string, first bool, ran layout.Widget) layout.Dimensions {
	unseen := op.Record(gtx.Ops)
	in := kit.ButtonInset(kit.ButtonRegular)
	wide := ran(gtx).Size.X - gtx.Dp(in.Left) - gtx.Dp(in.Right)
	unseen.Stop()
	kind, content := kit.ButtonPlain, u.ButtonLabel(kit.ButtonRegular, label)
	if first {
		kind = kit.ButtonPrimary
		if chord != "" {
			content = u.ChordContent(label, chord, kind, kit.ButtonRegular)
		}
	}
	return u.ButtonWith(gtx, c, id, kind, kit.ButtonRegular, func(ink color.NRGBA) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = wide
			return layout.Center.Layout(gtx, content(ink))
		}
	})
}

func (u *UI) firstAgentInstall(gtx layout.Context, v *agentInstalls, word, chord string, first, held bool) layout.Dimensions {
	s := u.state
	u.NoteAgentInstallDrawn(word)
	name := s.AgentWordName(word)
	in, ran := s.AgentInstallOf(word)
	label := "Install " + name
	if ran && in.End == core.AgentInstallFailed {
		label = "Try Again"
	}
	id := "btn:first-agent-install:" + word
	button := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = 0
		installing := func(gtx layout.Context) layout.Dimensions {
			return u.DisabledButton(gtx, id, core.InstallingAgent(name), core.InstallWaits(name))
		}
		switch {
		case ran && in.Running:
			return installing(gtx)
		case held:
			running, _ := s.AgentInstallRunning()
			return u.DisabledButton(gtx, id, label, core.InstallWaits(s.AgentWordName(running.Word)))
		case ran && in.End == core.AgentInstallFailed:
			return u.tryInstallAgain(gtx, v.install[word], id, label, chord, first, installing)
		case first:
			if chord == "" {
				return u.Button(gtx, v.install[word], id, label, true)
			}
			return u.ChordButton(gtx, v.install[word], id, label, chord, true)
		}
		return u.Button(gtx, v.install[word], id, label, false)
	}
	about := func(gtx layout.Context) layout.Dimensions {
		text, id := core.AgentNeeds(word), "first-agent-runs-on:"+word
		if held {
			running, _ := s.AgentInstallRunning()
			text, id = core.InstallWaits(s.AgentWordName(running.Word)), "btn:first-agent-install:"+word+":why"
		}
		return u.Area(id, u.NoteColour(text, theme.TextDim))(gtx)
	}
	kids := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return agentTile(gtx, agentMarkOf(core.AgentKind(word), name), gtx.Dp(28))
			}),
			kit.Hspace(12),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUIBold, theme.TextSize, theme.Text, name).Layout),
					layout.Rigid(about),
				)
			}),
			kit.Hspace(12),
			layout.Rigid(button),
		)
	})}
	note := func(text string, ink kit.Colour) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeNote, ink, text)
			l.MaxLines = 0
			return u.Area("first-agent-why:"+word, l.Layout)(gtx)
		})
	}
	switch {
	case ran && in.Running:
		kids = append(kids, kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.InstallOutput(gtx, v.copyOutput[word], "first-agent-output:"+word, in.Output)
		}), kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, " ").Layout(gtx)
		}))
	case ran && in.End == core.AgentInstallFailed:
		if strings.TrimSpace(in.Output) != "" {
			kids = append(kids, kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.InstallOutput(gtx, v.copyOutput[word], "first-agent-output:"+word, in.Output)
			}))
		}
		kids = append(kids, kit.Vspace(6), note(in.Why, theme.Danger))
	case ran && in.End == core.AgentInstallNotFound:
		kids = append(kids, kit.Vspace(6), note(in.Why, uiview.SbAmber()), kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return u.SmallButton(gtx, &v.check, "btn:first-agent-check", "Check Again", false)
		}))
	}
	kids = append(kids, kit.Vspace(6), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = 0
		return u.InstallLine(gtx, v.copyLine[word], "first-agent-line:"+word, core.AgentInstallLine(word))
	}))
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, kids...)
}
