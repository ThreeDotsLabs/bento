package settingsview

import (
	"image"
	"slices"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/said"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type CreateListState struct {
	Cancel, Retry, Close, Quiet widget.Clickable
	Actions                     []widget.Clickable
}

const narrowHead unit.Dp = 380

func CreateHeadTitle(s *core.State, start *core.CreateStart) string {
	if start == nil {
		return "Starting claude"
	}
	title := "Starting " + start.Agent
	if start.Shell || start.Agent == "" {
		title = "Starting a shell"
	}
	if start.Sandbox != core.SandboxNone {
		title += " in " + start.Sandbox.Name()
	}
	if pl := s.PlaceIn(start.RemEnv); pl.ReachedThroughItsServer() {
		title += " on " + s.PlaceName(start.RemEnv)
	}
	return title
}

func CreationRows(p *core.NoticeProgress) []core.StartStep {
	if p == nil {
		return nil
	}
	out := make([]core.StartStep, 0, len(p.Steps))
	for _, s := range p.Steps {
		st := core.StartStep{Name: s.Name, State: s.State, Began: s.Start, Typical: s.Typical, Forecast: s.Forecast, Detail: s.Sub}
		switch s.State {
		case core.StepDone, core.StepFailed:
			if !s.End.IsZero() {
				st.Took = s.End.Sub(s.Start)
			}
		case core.StepNow:
			if line := strings.TrimSpace(s.Line); line != s.Name {
				st.Output = line
			}
			if s.Who != "" {
				st.Waits = []core.StepWait{{What: "git fetches from " + s.Who, Who: s.Who, Since: s.Start, Typical: s.Typical, Forecast: s.Forecast}}
			}
		}
		if s.State == core.StepFailed {
			st.Output = said.Tail(p.Output, startStepOutputLines)
		}
		out = append(out, st)
	}
	return out
}

func (u *SettingsView) CreateList(gtx layout.Context, f core.CreateFront, n core.Notice, typed string) layout.Dimensions {
	st := &u.CreateListSt
	p := n.Progress
	if p == nil {
		p = &core.NoticeProgress{}
	}
	running := p.Running
	failed := p.Failed()
	u.createPresses(gtx, st, n, p)

	steps := CreationRows(p)
	began := p.Started
	agentName := "claude"
	if n.Start != nil && n.Start.Agent != "" {
		agentName = n.Start.Agent
	}
	title, colour := CreateHeadTitle(u.State(), n.Start), theme.Text
	if !running {
		title = n.Title
		if failed {
			colour = SbRed()
		}
	}
	right, rightInk := "", theme.Text
	if running && !began.IsZero() {
		when := core.StartWhenOf(steps, began, gtx.Now)
		right = ClockText(gtx.Now.Sub(began))
		if when.Right != "" {
			right = when.Right
			if when.Held {
				rightInk = uiview.SbAmber()
			}
		}
		u.WakeAt(gtx.Now.Add(time.Second - gtx.Now.Sub(began)%time.Second))
	}
	id := string(n.ID)
	sub := ""
	if sp, ok := u.State().Space(f.SpaceID); ok {
		sub = sp.Name + " · " + f.Branch
	}
	narrow := gtx.Constraints.Max.X < gtx.Dp(narrowHead)
	children := []layout.FlexChild{
		layout.Rigid(u.startHeadRow("create-head:"+id, startMarkOf(!running && failed, false, false), title, colour, func(gtx layout.Context) layout.Dimensions {
			if right == "" || narrow {
				return layout.Dimensions{}
			}
			return kit.LabelledBox("create-when:"+id, u.Label(theme.Digits(theme.FontUI), theme.TextSize, rightInk, right).Layout)(gtx)
		})),
	}
	if say := strings.TrimSpace(n.Body); !running && say != "" {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: 28, Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSize, theme.Text, say)
				l.MaxLines = 0
				return u.Area("create-say:"+id, l.Layout)(gtx)
			})
		}))
	}
	children = append(children, kit.Vspace(4), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Left: 28}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			if narrow && right != "" {
				return kit.LabelledBox("create-when:"+id, u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, rightInk, right).Layout)(gtx)
			}
			return u.cutSubLine(gtx, "create-sub:"+id, sub)
		})
	}), kit.Vspace(10))
	for _, step := range steps {
		children = append(children, layout.Rigid(u.startStepRow(step, agentName, nil, "", startHold{steps: steps, began: began})))
		if step.State == core.StepNow {
			children = append(children, layout.Rigid(u.createQuiet(gtx, st, p, id)))
		}
	}
	if strings.TrimSpace(typed) != "" {
		children = append(children, kit.Vspace(8), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "typed: "+typed+" · "+agentName+" gets it once it's up")
			l.MaxLines = 2
			return layout.Inset{Left: 28}.Layout(gtx, kit.LabelledBox("create-typed:"+id, l.Layout))
		}))
	}
	children = append(children, kit.Vspace(14), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = 0
		return layout.Inset{Left: 28}.Layout(gtx, u.createButtons(st, n, p, running))
	}))
	return listAnchor(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(24).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return u.Area("create-list:"+id, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			})(gtx)
		})
	})
}

func listAnchor(gtx layout.Context, w layout.Widget) layout.Dimensions {
	size := gtx.Constraints.Max
	return layout.Inset{Top: unit.Dp(float32(size.Y/5) / gtx.Metric.PxPerDp)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.N.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, gtx.Dp(760))
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return w(gtx)
		})
	})
}

func (u *SettingsView) createPresses(gtx layout.Context, st *CreateListState, n core.Notice, p *core.NoticeProgress) {
	if st.Cancel.Clicked(gtx) && p.Running && p.Cancel != nil {
		u.Sink().Push(p.Cancel)
	}
	if st.Retry.Clicked(gtx) && !p.Running && n.Retry != nil {
		u.Sink().Push(core.DismissNotice{ID: n.ID})
		u.Sink().Push(n.Retry)
	}
	if st.Close.Clicked(gtx) && !p.Running {
		u.Sink().Push(core.DismissNotice{ID: n.ID})
	}
	for len(st.Actions) < len(n.Actions) {
		st.Actions = append(st.Actions, widget.Clickable{})
	}
	for i, a := range n.Actions {
		if st.Actions[i].Clicked(gtx) && a.Cmd != nil && a.Off == "" && !p.Running {
			u.Sink().Push(core.DismissNotice{ID: n.ID})
			u.RunCommand(a.Cmd)
		}
	}
	if st.Quiet.Clicked(gtx) {
		for _, s := range p.Steps {
			if s.QuietAction != nil && s.QuietAction.Off == "" && s.Quiet(gtx.Now) {
				u.RunCommand(s.QuietAction.Cmd)
			}
		}
	}
}

func (u *SettingsView) createQuiet(gtx layout.Context, st *CreateListState, p *core.NoticeProgress, id string) layout.Widget {
	var quiet *core.ProgressStep
	for i := range p.Steps {
		s := &p.Steps[i]
		if s.State != core.StepNow || s.QuietAfter <= 0 {
			continue
		}
		if s.Quiet(gtx.Now) {
			quiet = s
			break
		}
		since := s.Start
		if s.Spoke.After(since) {
			since = s.Spoke
		}
		u.WakeAt(since.Add(s.QuietAfter))
	}
	return func(gtx layout.Context) layout.Dimensions {
		if quiet == nil {
			return layout.Dimensions{}
		}
		return layout.Inset{Left: 28, Top: 2, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUI, theme.TextSizeSmall, uiview.SbAmber(), quiet.QuietText)
					l.MaxLines = 0
					return kit.LabelledBox("create-quiet:"+id, l.Layout)(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					a := quiet.QuietAction
					if a == nil {
						return layout.Dimensions{}
					}
					return layout.Inset{Top: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X = 0
						if a.Off != "" {
							l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextFaint, a.Label+" · "+a.Off)
							l.MaxLines = 0
							return kit.LabelledBox("btn:create-quiet:off", l.Layout)(gtx)
						}
						return u.Button(gtx, &st.Quiet, "btn:create-quiet", a.Label, false)
					})
				}),
			)
		})
	}
}

func (u *SettingsView) createButtons(st *CreateListState, n core.Notice, p *core.NoticeProgress, running bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		var row []layout.FlexChild
		add := func(c *widget.Clickable, id, label string, primary bool) {
			row = append(row, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, c, id, label, primary)
				})
			}))
		}
		if running {
			if p.Cancel != nil {
				add(&st.Cancel, "btn:create-cancel", "Cancel", false)
			}
		} else {
			lead := slices.IndexFunc(n.Actions, func(a core.NoticeAction) bool { return !a.Plain && !a.Quiet && a.Off == "" })
			if lead >= 0 {
				add(&st.Actions[lead], "btn:create-action:"+n.Actions[lead].Label, n.Actions[lead].Label, true)
			}
			if n.Retry != nil {
				add(&st.Retry, "btn:create-retry", "Try Again", lead < 0)
			}
			for i, a := range n.Actions {
				if a.Off != "" || i == lead {
					continue
				}
				add(&st.Actions[i], "btn:create-action:"+a.Label, a.Label, lead < 0 && n.Retry == nil && i == 0)
			}
			add(&st.Close, "btn:create-close", "Close", false)
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, row...)
	}
}

func (u *SettingsView) startHeadRow(id string, mark startMark, title string, colour kit.Colour, right layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				side := gtx.Dp(18)
				gtx.Constraints = layout.Exact(image.Pt(side, side))
				return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					switch mark {
					case startFailed:
						return kit.FailMark(gtx, gtx.Dp(18))
					case startCancelled:
						return kit.SmallIconColour(gtx, u.Icons().Held, 18, theme.TextDim)
					case startWaits:
						return kit.WaitsDot(gtx)
					}
					return u.Spinner(theme.Accent)(gtx)
				})
			}),
			kit.Hspace(10),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUIBold, theme.TextSizeTitle, colour, title)
				l.MaxLines = 0
				return u.Area(id, l.Layout)(gtx)
			}),
			layout.Rigid(right),
		)
	}
}

func (u *SettingsView) cutSubLine(gtx layout.Context, id, sub string) layout.Dimensions {
	l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, sub)
	l.MaxLines = 1
	if fitsOneLine(gtx, l) {
		return kit.LabelledBox(id, l.Layout)(gtx)
	}
	gtx.Constraints.Min = image.Point{}
	return u.Tipped(gtx, "tooltip:"+id, sub, kit.LabelledBox(id, l.Layout))
}
