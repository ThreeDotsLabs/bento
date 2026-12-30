package ui

import (
	"fmt"
	"image"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/remenv"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/settingsview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type remEnvLinesState struct {
	docs, other, ask, askStart, askCancel widget.Clickable
	foldPaste                             widget.Clickable
	pasteOpen                             bool
	paste                                 widget.Editor
	askOpen                               bool
}

func (u *UI) liveOf(h core.RemEnv) remenv.SetupLive {
	if u.remEnvSrc == nil {
		return remenv.SetupLive{}
	}
	live, _ := u.remEnvSrc.RemEnvSetupLive(h.ID)
	return live
}

func (u *UI) lineMark(m remenv.LineMark) layout.Widget {
	mark := kit.StepToCome
	switch m.State {
	case remenv.LineDone:
		mark = kit.StepDone
	case remenv.LineFailed:
		mark = kit.StepFailed
	case remenv.LineUnseen:
		return u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "·").Layout
	}
	return u.StepMarkOn(theme.TextSizeNote, mark)
}

func markInk(m remenv.LineMark) kit.Colour {
	switch m.State {
	case remenv.LineDone:
		return uiview.SbGreen()
	case remenv.LineFailed:
		return settingsview.SbRed()
	}
	return theme.TextDim
}

func (u *UI) checkedLine(w remenv.LinesWait) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		next := ""
		if !w.Next.IsZero() {
			secs := int(w.Next.Sub(u.now).Round(time.Second) / time.Second)
			next = fmt.Sprintf("Next look in %d s", max(secs, 1))
			u.WakeAt(gtx.Now.Add(time.Second))
		}
		var text string
		failed := false
		switch {
		case w.Looking:
			text, next = "Checking…", ""
		case w.LookErr != "":
			text, failed = "Couldn't look at "+u.now.Format("15:04")+": "+w.LookErr, true
		case !w.Checked.IsZero():
			text = remenv.CheckedWords(w.Checked, w.Marks)
		}
		if text == "" && next == "" {
			return layout.Dimensions{}
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if text == "" {
					return layout.Dimensions{}
				}
				if failed {
					return u.failedPara("remenv:checked", text)(gtx)
				}
				return u.para("remenv:checked", text, theme.Text)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if next == "" {
					return layout.Dimensions{}
				}
				return u.dimPara("remenv:next-look", next)(gtx)
			}),
		)
	}
}

func otherDocker(p remenv.Plan, host string) (answer remenv.DockerAnswer, label, beside string, ok bool) {
	for _, a := range p.Docker.Answers {
		if a.ID == p.Docker.Picked || a.Grey != "" {
			continue
		}
		if a.ID == remenv.AnswerMachine {
			return a.ID, "Use the Machine's Docker…", "Installed by root for the whole machine; bento joins its docker group, which can act as root on " + host, true
		}
		return a.ID, "Use Docker in This Account", "bento's own Docker in ~/bin: a sandbox that breaks out of it is this account, not root", true
	}
	return "", "", "", false
}

func (u *UI) askSpace() (core.Space, core.Worktree, bool) {
	for _, sp := range u.state.Spaces {
		for _, wt := range sp.Worktrees {
			if wt.Path == sp.Path {
				return sp, wt, true
			}
		}
	}
	return core.Space{}, core.Worktree{}, false
}

func (u *UI) waysOut(h core.RemEnv, p remenv.Plan, l remenv.RootLines, w remenv.LinesWait, ls *remEnvLinesState) layout.Widget {
	rootless := p.Docker.Picked == remenv.AnswerAccount
	guide := "Docker's install guide ↗"
	if rootless {
		guide = "Docker's rootless guide ↗"
	}
	return func(gtx layout.Context) layout.Dimensions {
		if ls.docs.Clicked(gtx) {
			u.pulls.OpenURL(remenv.DocsURL(h.Facts, rootless))
		}
		answer, otherLabel, otherBeside, hasOther := otherDocker(p, h.Name)
		if ls.other.Clicked(gtx) && hasOther && u.remEnvSrc != nil {
			src := u.remEnvSrc
			if answer == remenv.AnswerMachine {
				u.askRemEnv(remEnvAsk{Title: "Use the machine's Docker on " + h.Name + "?",
					Message: h.Facts.Account + " joins its docker group. Whoever is in that group can start containers that act as root on " + h.Name + ": a sandbox that breaks out of one is root there, not " + h.Facts.Account + ".",
					Action:  "Use the Machine's Docker", Do: func() { src.RemEnvUseDocker(h.ID, answer) }})
			} else {
				src.RemEnvUseDocker(h.ID, answer)
			}
		}
		sp, wt, hasSpace := u.askSpace()
		if ls.ask.Clicked(gtx) && hasSpace {
			ls.askOpen = !ls.askOpen
		}
		if ls.askCancel.Clicked(gtx) {
			ls.askOpen = false
		}
		task := remenv.AgentTask(h.Name, h.Facts, p.Docker.Picked, &l, w.Marks, ls.paste.Text())
		if ls.askStart.Clicked(gtx) && hasSpace {
			ls.askOpen = false
			u.sink.Push(core.NewTab{WorktreeID: wt.ID, Kind: core.PaneAgent, Prompt: task})
		}
		if ls.foldPaste.Clicked(gtx) {
			ls.pasteOpen = !ls.pasteOpen
		}

		way := func(id string, button layout.Widget, beside string) layout.FlexChild {
			return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							w := gtx.Dp(230)
							gtx.Constraints.Min.X = 0
							d := button(gtx)
							d.Size.X = max(d.Size.X, w)
							return d
						}),
						kit.Hspace(12),
						layout.Flexed(1, u.dimPara(id+":beside", beside)),
					)
				})
			})
		}
		children := []layout.FlexChild{
			layout.Rigid(kit.Hline(theme.BorderLight)), kit.Vspace(10),
			layout.Rigid(u.groupHead("remenv:ways-head", "If these lines don't work")),
			way("remenv:ways-docs", func(gtx layout.Context) layout.Dimensions {
				return u.LinkSized(gtx, &ls.docs, "remenv:ways-docs", guide, theme.TextSizeNote)
			}, "docs.docker.com, for "+firstWord(h.Facts.OS, "this system")+": Docker's own steps, in your browser"),
		}
		if hasOther {
			children = append(children, way("remenv:ways-other", func(gtx layout.Context) layout.Dimensions {
				return u.Button(gtx, &ls.other, "btn:remenv-other-docker", otherLabel, false)
			}, otherBeside))
		}
		askBeside := "An agent on this Mac in " + sp.Name + " gets what bento read of " + h.Name + " and what root saw, and proposes lines; nothing runs there"
		if !hasSpace {
			askBeside = "No space on this Mac to open an agent in yet"
		}
		children = append(children, way("remenv:ways-ask", func(gtx layout.Context) layout.Dimensions {
			if !hasSpace {
				return u.Area("btn:remenv-agent-ask", func(gtx layout.Context) layout.Dimensions {
					return u.Label(theme.FontUI, theme.TextSizeNote, theme.TextFaint, "Ask an Agent…").Layout(gtx)
				})(gtx)
			}
			return u.Button(gtx, &ls.ask, "btn:remenv-agent-ask", "Ask an Agent…", false)
		}, askBeside))
		if ls.askOpen && hasSpace {
			children = append(children, kit.Vspace(8), layout.Rigid(u.askAgentPanel(sp, wt, task, ls)))
		}
		children = append(children, kit.Vspace(10), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.disclosure(gtx, &ls.foldPaste, "remenv:paste-fold", "Paste what root saw", ls.pasteOpen)
		}))
		if ls.pasteOpen {
			children = append(children, kit.Vspace(6), layout.Rigid(u.pasteRootSaw(h, ls)))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}
}

func firstWord(s, or string) string {
	for i, r := range s {
		if r == ' ' {
			return s[:i]
		}
	}
	if s == "" {
		return or
	}
	return s
}

func (u *UI) askAgentPanel(sp core.Space, wt core.Worktree, task string, ls *remEnvLinesState) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return u.Box(gtx, theme.BorderLight, theme.SurfaceRaised, func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(u.dimPara("remenv:agent-where", "bento opens a new agent tab in "+wt.DisplayName()+" of "+sp.Name+" with this task. It reads and proposes lines; nothing runs on the remote environment.")),
					kit.Vspace(8),
					layout.Rigid(u.Area("remenv:agent-task", u.wrapText(theme.FontUI, theme.TextSizeNote, theme.Text, task))),
					kit.Vspace(10),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.Button(gtx, &ls.askStart, "btn:remenv-agent-start", "Start", true)
							}),
							kit.Hspace(8),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.Button(gtx, &ls.askCancel, "btn:remenv-agent-cancel", "Cancel", false)
							}),
						)
					}),
				)
			})
		})
	}
}

func (u *UI) pasteRootSaw(h core.RemEnv, ls *remEnvLinesState) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		text := ls.paste.Text()
		var reading layout.Widget
		switch r := remenv.ReadRootSaw(text); {
		case text == "":
			reading = u.dimPara("remenv:paste-note", "What root's terminal said, pasted here, stays on this Mac. bento reads the errors it knows.")
		case r.Known:
			reading = u.failedPara("remenv:paste-reading", r.Sentence())
		default:
			reading = u.dimPara("remenv:paste-reading", "bento doesn't recognize this error. Ask an Agent… sends what bento read of "+h.Name+".")
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.FieldFor("remenv:paste", "", &ls.paste, "Paste the output of the block here", kit.FieldCodeAsked)),
			kit.Vspace(6),
			layout.Rigid(reading),
		)
	}
}

func (u *UI) rootRan(h core.RemEnv, w remenv.LinesWait, s *remEnvTabState) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if s.rootCopy.Clicked(gtx) {
			u.pendingCopy = said.Scrub(w.RootOut)
		}
		if !w.RootRunning && w.RootOut == "" && w.RootErr == "" {
			return layout.Dimensions{}
		}
		head := "As " + h.Target.AsRoot().Dest + ", once"
		if w.RootRunning {
			head += " · running"
			u.WakeAt(gtx.Now.Add(time.Second))
		}
		out := kit.Term{ID: "remenv:root-term", CopyID: "remenv:root-copy", Lines: u.Area("remenv:root-out", u.TermLabel(said.Tail(w.RootOut, 12)).Layout)}
		if !w.RootRunning && w.RootOut != "" {
			out.Copy = &s.rootCopy
		}
		children := []layout.FlexChild{
			layout.Rigid(u.dimPara("remenv:root-head", head)),
			kit.Vspace(6),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.TermBlock(gtx, out)
			}),
		}
		if r := remenv.ReadRootSaw(w.RootOut); r.Known {
			children = append(children, kit.Vspace(6), layout.Rigid(u.failedPara("remenv:root-reading", r.Sentence())))
		} else if w.RootErr != "" {
			children = append(children, kit.Vspace(6), layout.Rigid(u.failedPara("remenv:root-err", w.RootErr)))
		}
		return layout.Inset{Top: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	}
}

func (u *UI) linesBlock(h core.RemEnv) remenv.LinesBlock {
	if u.remEnvSrc == nil {
		return remenv.LinesBlock{}
	}
	return u.remEnvSrc.RemEnvLinesBlock(h.ID)
}

func terminalShown(s *remEnvTabState, b remenv.LinesBlock) bool {
	return s.termShown || b.Terminal || b.Running
}

func theseLines(n int) string {
	if n == 1 {
		return "this line"
	}
	return fmt.Sprintf("these %d lines", n)
}

func sudoWords(h core.RemEnv, shown bool) string {
	switch {
	case h.Facts.Sudo == remenv.SudoNoPassword:
		return "sudo asks for no password on " + h.Name
	case shown:
		return "sudo asks for your password here, once"
	}
	return "sudo asks for your password there, once"
}

func linesSentence(h core.RemEnv, n int, running, shown bool) string {
	switch {
	case running && n == 1:
		return "The line runs in the terminal below."
	case running:
		return "The lines run in the terminal below."
	case shown:
		return "Nothing runs before you press Run. Run types " + theseLines(n) + " into the terminal below as one command; " + sudoWords(h, true) + "."
	}
	return "Nothing runs before you press Run. It opens a terminal on " + h.Name + " here and types " + theseLines(n) + " as one command; " + sudoWords(h, false) + "."
}

func blockAt(l remenv.RootLines, b remenv.LinesBlock, marks []remenv.LineMark, runs int) (n, of int, password bool) {
	switch {
	case runs >= 0:
		return runs + 1, len(l.Lines), false
	case b.N > 0:
		return b.N, b.Of, false
	}
	n = 1
	for i, m := range marks {
		if m.State != remenv.LineDone {
			n = i + 1
			break
		}
	}
	return n, len(l.Lines), b.Password
}

func runFace(l remenv.RootLines, b remenv.LinesBlock, marks []remenv.LineMark, runs int, now time.Time) (string, bool) {
	if b.Running {
		n, of, password := blockAt(l, b, marks, runs)
		label := fmt.Sprintf("Running line %d of %d", n, of)
		if password {
			label = "Waiting for your password"
		}
		if d := now.Sub(b.Since); d >= 3*time.Second {
			label += " · " + settingsview.ClockText(d)
		}
		return label, true
	}
	if n := b.Again(marks); n > 0 {
		return fmt.Sprintf("Run Again from Line %d", n), false
	}
	return "Run", false
}

func (u *UI) runningLines(h core.RemEnv, live remenv.SetupLive) (n, of int, ok bool) {
	if h.Setup.State != core.SetupWaits {
		return 0, 0, false
	}
	l := waitingLines(h, u.remEnvPlanOf(h), live)
	if l == nil || l.ForAdmin {
		return 0, 0, false
	}
	b := u.linesBlock(h)
	if !b.Running {
		return 0, 0, false
	}
	marks, runs := b.Marks(*l, live.Waiting.Marks)
	n, of, password := blockAt(*l, b, marks, runs)
	return n, of, !password
}

func (u *UI) RemEnvTabRunning(id core.ID) string {
	h, ok := u.state.RemEnv(id)
	if !ok {
		return ""
	}
	if n, of, ok := u.runningLines(h, u.liveOf(h)); ok {
		return fmt.Sprintf("Running %d of %d", n, of)
	}
	return ""
}

func (u *UI) pressRun(gtx layout.Context, h core.RemEnv, s *remEnvTabState, c *widget.Clickable, b remenv.LinesBlock, left remenv.RootLines) {
	if b.Running {
		u.revealTerminal(gtx, s, c)
		return
	}
	if len(left.Lines) == 0 || u.remEnvSrc == nil {
		return
	}
	u.remEnvSrc.RunRemEnvLines(h.ID, left)
	s.termShown, s.restartRan = true, left.Restarts()
}

func (u *UI) revealTerminal(gtx layout.Context, s *remEnvTabState, c *widget.Clickable) {
	s.termShown = true
	in := 0
	if presses := c.History(); len(presses) > 0 {
		in = presses[len(presses)-1].Position.Y
	}
	foot := s.pressAt - in + s.runH + gtx.Dp(linesTermGap) + gtx.Dp(linesTermHeight) + gtx.Dp(16)
	pos := &s.list.Position
	if pos.First == 0 && s.pageView > 0 && foot > pos.Offset+s.pageView {
		pos.Offset = foot - s.pageView
	}
	u.WakeAt(gtx.Now)
}

const (
	linesTermHeight unit.Dp = 180
	linesTermGap    unit.Dp = 10
)

type linesBoxProps struct {
	id                 string
	head               string
	lines              remenv.RootLines
	look               []remenv.LineMark
	block              remenv.LinesBlock
	say                string
	buttons            []layout.FlexChild
	terminal, showTerm bool
}

func (u *UI) rootLinesBox(h core.RemEnv, p linesBoxProps, s *remEnvTabState) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		marks, runs := p.block.Marks(p.lines, p.look)
		if p.block.Running {
			u.WakeAt(gtx.Now.Add(time.Second))
		}
		return u.Box(gtx, theme.BorderLight, theme.SurfaceRaised, func(gtx layout.Context) layout.Dimensions {
			var rows []layout.FlexChild
			if p.head != "" {
				rows = append(rows, layout.Rigid(u.dimPara(p.id+":head", p.head)), kit.Vspace(10))
			}
			if p.lines.Why != "" {
				rows = append(rows, layout.Rigid(u.para(p.id+":why", p.lines.Why, theme.Text)), kit.Vspace(10))
			}
			rows = append(rows,
				layout.Rigid(u.Area(p.id+":script", u.rootLinesTableAt(p.id+":line", p.lines, marks, runs))),
				kit.Vspace(10),
				layout.Rigid(u.para(p.id+":say", p.say, theme.Text)),
				kit.Vspace(10),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					row := append([]layout.FlexChild(nil), p.buttons...)
					row = append(row, layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						return layout.Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)}
					}))
					if p.showTerm {
						row = append(row, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.QuietLink(gtx, &s.showTerm, "btn:remenv-show-terminal", "Show Terminal")
						}))
					}
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, row...)
				}),
			)
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.UniformInset(12).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
					})
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !p.terminal || !terminalShown(s, p.block) {
						return layout.Dimensions{}
					}
					return u.remEnvTerminalView(gtx, h)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !p.terminal || !terminalShown(s, p.block) {
						return layout.Dimensions{}
					}
					return u.restartEnded(gtx, h, p.block, s)
				}),
			)
		})
	}
}

func (u *UI) linesRunButton(s *remEnvTabState, c *widget.Clickable, id string, l remenv.RootLines, b remenv.LinesBlock, look []remenv.LineMark) layout.FlexChild {
	return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		marks, runs := b.Marks(l, look)
		label, busy := runFace(l, b, marks, runs, gtx.Now)
		d := u.BusyButton(gtx, c, id, label, !busy, busy)
		s.runH = d.Size.Y
		return d
	})
}

func (u *UI) sudoLinesBox(h core.RemEnv, l remenv.RootLines, look []remenv.LineMark, s *remEnvTabState) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		b := u.linesBlock(h)
		marks, _ := b.Marks(l, look)
		shown := terminalShown(s, b)
		return u.rootLinesBox(h, linesBoxProps{
			id: "remenv:sudo-lines", lines: l, look: look, block: b,
			say: linesSentence(h, len(l.Left(marks).Lines), b.Running, shown),
			buttons: []layout.FlexChild{
				u.linesRunButton(s, &s.run, "btn:remenv-run", l, b, look),
				kit.Hspace(8),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &s.copy, "btn:remenv-copy", u.copiedWords(s.copied, gtx.Now), false)
				}),
			},
			terminal: true, showTerm: !shown,
		}, s)(gtx)
	}
}

func (u *UI) adminLinesBox(h core.RemEnv, l remenv.RootLines, look []remenv.LineMark, w remenv.LinesWait, docker bool, s *remEnvTabState) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		root := ""
		say := "Send these to whoever runs " + h.Name + ". Copy copies one block that stops at the first failure. bento checks again while this tab is open, or use Check Again."
		why := remenv.AdminWhy(h.Facts)
		head := "For an admin of " + h.Name + ", as root · " + why
		if docker && w.RootKey {
			root = h.Target.AsRoot().Dest
			head = "As root on " + h.Name + ", once · " + why
			say = "This Mac's key logs in as " + root + ". Run as " + root + " runs these lines there once, after you allow it. Copy gives them as one block that stops at the first line that fails, for an admin elsewhere."
		}
		var b remenv.LinesBlock
		if docker {
			b = remenv.RootBlock(w)
		}
		buttons := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Button(gtx, &s.copy, "btn:remenv-copy", u.copiedWords(s.copied, gtx.Now), true)
		})}
		if root != "" {
			buttons = append(buttons, kit.Hspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.BusyButton(gtx, &s.runRoot, "btn:remenv-run-as-root", "Run as "+root, false, w.RootRunning)
			}))
		}
		return u.rootLinesBox(h, linesBoxProps{id: "remenv:admin-lines", head: head, lines: l, look: look, block: b, say: say, buttons: buttons}, s)(gtx)
	}
}

func notePagePresses(gtx layout.Context, s *remEnvTabState) {
	for {
		ev, ok := gtx.Event(pointer.Filter{Target: &s.pressAt, Kinds: pointer.Press})
		if !ok {
			break
		}
		if e, ok := ev.(pointer.Event); ok {
			s.pressAt = int(e.Position.Y)
		}
	}
}

func remEnvPagePresses(gtx layout.Context, s *remEnvTabState, page layout.Widget) layout.Dimensions {
	dims := page(gtx)
	pass := pointer.PassOp{}.Push(gtx.Ops)
	area := clip.Rect{Max: dims.Size}.Push(gtx.Ops)
	event.Op(gtx.Ops, &s.pressAt)
	area.Pop()
	pass.Pop()
	return dims
}
