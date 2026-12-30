package settingsview

import (
	"image"
	"io"
	"strconv"
	"strings"
	"time"

	"gioui.org/io/clipboard"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type planMem struct {
	copies   map[string]*widget.Clickable
	copied   map[string]time.Time
	folds    map[string]*widget.Clickable
	all      map[string]bool
	worktree core.ID
}

const (
	planSeesFirst           = 8
	planSeesSpare           = 2
	planCopied              = 2 * time.Second
	planBar         unit.Dp = 12
	planCommandWide         = 90
)

func (u *SettingsView) planMemOf(key core.ID) *planMem {
	if u.plans == nil {
		u.plans = map[core.ID]*planMem{}
	}
	m := u.plans[key]
	if m == nil {
		m = &planMem{copies: map[string]*widget.Clickable{}, copied: map[string]time.Time{},
			folds: map[string]*widget.Clickable{}, all: map[string]bool{}}
		u.plans[key] = m
	}
	return m
}

func (u *SettingsView) OpenSandboxPlan(spaceID, worktreeID core.ID) {
	delete(u.plans, "")
	u.planMemOf("").worktree = worktreeID
	u.SetDialog(u.NewDialog(uiview.DialogSandboxPlan, spaceID))
	u.ShownDialog().SetPlanText(u.sandboxPlanText(spaceID, worktreeID))
}

func (u *SettingsView) sandboxPlanText(spaceID, worktreeID core.ID) string {
	var h core.RemEnv
	remote := false
	if wt, ok := u.State().Worktree(worktreeID); ok {
		h, remote = u.State().RemEnv(wt.RemEnv)
	}
	if sp, ok := u.State().Space(spaceID); ok && !remote && sp.Sandbox.Type == core.SandboxMac {
		return "macOS holds this sandbox itself, so there is no container. What it lets agents reach is in " + sp.Name + " › Sandbox."
	}
	text := ""
	if u.Sandbox() != nil {
		text = u.Sandbox().SandboxPlanText(spaceID, worktreeID)
	}
	if _, isPlan := readPlan(text); remote && !isPlan {
		return "bento's server on " + h.Name + " starts this sandbox. It doesn't tell this Mac what it asked Docker for."
	}
	return kit.CmpOr(text, "Start an agent in this worktree to see the exact container bento asks for.")
}

func (u *SettingsView) SandboxPlanTitle(space core.ID) string {
	if sp, ok := u.State().Space(space); ok {
		return "What starts " + sp.Name + "'s sandbox"
	}
	return "What starts the sandbox"
}

func (u *SettingsView) SandboxPlanSays(space core.ID) string {
	sp, ok := u.State().Space(space)
	if _, isPlan := readPlan(u.ShownDialog().PlanText()); !ok || !isPlan {
		return ""
	}
	who := "Docker"
	if sp.Sandbox.Type == core.SandboxVM {
		who = "the Docker in its VM"
	}
	for i := range sp.Worktrees {
		wt := &sp.Worktrees[i]
		if wt.ID != u.planMemOf("").worktree {
			continue
		}
		if h, remote := u.State().RemEnv(wt.RemEnv); remote {
			who = h.Name + "'s Docker"
		}
		return "The container bento asks " + who + " for when an agent starts in " + wt.DisplayName() + "."
	}
	return "The container bento asks " + who + " for."
}

func (u *SettingsView) planCopy(gtx layout.Context, m *planMem, name, text string) (c *widget.Clickable, copied bool) {
	c = m.copies[name]
	if c == nil {
		c = new(widget.Clickable)
		m.copies[name] = c
	}
	if c.Clicked(gtx) {
		m.copied[name] = gtx.Now
		gtx.Execute(clipboard.WriteCmd{Type: "text/plain", Data: io.NopCloser(strings.NewReader(text))})
	}
	at, was := m.copied[name]
	if copied = was && gtx.Now.Sub(at) < planCopied; copied {
		u.WakeAt(at.Add(planCopied))
	}
	return c, copied
}

func (u *SettingsView) SandboxPlanBody(gtx layout.Context) layout.Dimensions {
	d := u.ShownDialog()
	gtx.Constraints.Max.Y = min(gtx.Constraints.Max.Y, gtx.Dp(620))
	machine := "your Mac"
	m := u.planMemOf("")
	if sp, ok := u.State().Space(d.Target()); ok {
		machine = u.planMachine(sp, m.worktree)
	}
	blocks := u.planBlocks("sandbox-plan", d.PlanText(), machine, m)
	l := d.SandboxList()
	l.Axis = layout.Vertical
	bar := gtx.Dp(planBar)
	gtx.Constraints.Max.X += bar
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	dims := u.OverlayList(gtx, l, len(blocks), func(gtx layout.Context, i int) layout.Dimensions {
		gtx.Constraints.Max.X -= bar
		gtx.Constraints.Min.X = min(gtx.Constraints.Min.X, gtx.Constraints.Max.X)
		return blocks[i](gtx)
	})
	dims.Size.X -= bar
	return dims
}

func (u *SettingsView) planMachine(sp core.Space, worktree core.ID) string {
	for i := range sp.Worktrees {
		wt := &sp.Worktrees[i]
		if h, ok := u.State().RemEnv(wt.RemEnv); ok && wt.ID == worktree {
			return h.Name
		}
	}
	return "your Mac"
}

func (u *SettingsView) planBlocks(id, text, machine string, m *planMem) []layout.Widget {
	p, ok := readPlan(text)
	if !ok {
		return []layout.Widget{func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSize, theme.TextDim, strings.TrimSpace(text))
			l.MaxLines, l.LineHeightScale = 0, theme.Leading
			return u.Area(id, l.Layout)(gtx)
		}}
	}
	blocks := []layout.Widget{u.Area(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.planFigures(gtx, id, p.Figures) }),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.planFacts(gtx, id, p.Facts) }),
		)
	})}
	if len(p.Sees) > 0 {
		blocks = append(blocks,
			u.planHead("What it sees of "+machine, func(gtx layout.Context) layout.Dimensions {
				c, copied := u.planCopy(gtx, m, "mounts", strings.Join(p.SeesText, "\n"))
				words := "Copy"
				if copied {
					words = "Copied"
				}
				return u.SmallButton(gtx, c, "btn:"+id+"-copy:mounts", words, false)
			}),
		)
		at := 0
		for i, g := range planGroups(p.Sees) {
			first := at
			blocks = append(blocks, func(gtx layout.Context) layout.Dimensions { return u.planSees(gtx, id, g, first, i == 0, m) })
			at += len(g.Sees)
		}
	}
	if len(p.Env) > 0 {
		blocks = append(blocks, u.planHead("Environment", nil), func(gtx layout.Context) layout.Dimensions {
			all := strings.Join(p.Env, "\n")
			c, copied := u.planCopy(gtx, m, "environment", all)
			return u.TermBlock(gtx, kit.Term{ID: id + ":Environment", Copy: c, CopyID: "btn:" + id + "-copy:environment", Copied: copied, Lines: u.TermLabel(all).Layout})
		})
	}
	if len(p.Secrets) > 0 {
		blocks = append(blocks, u.planHead("Secrets", nil), func(gtx layout.Context) layout.Dimensions { return u.planSecrets(gtx, id, p.Secrets) })
	}
	if p.Command != "" {
		blocks = append(blocks, u.planHead("Command", nil), func(gtx layout.Context) layout.Dimensions {
			c, copied := u.planCopy(gtx, m, "command", p.Command)
			return u.TermBlock(gtx, kit.Term{ID: id + ":Command", Cmd: planCommandLines(p.Command, planCommandWide), Copy: c, CopyID: "btn:" + id + "-copy:command", Copied: copied})
		})
	}
	for i, n := range p.Notes {
		blocks = append(blocks, func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 12}.Layout(gtx, u.Area(id+":note:"+strconv.Itoa(i), u.NoteColour(uiview.UpperFirst(n), theme.TextDim)))
		})
	}
	return blocks
}

func (u *SettingsView) planHead(text string, end layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 20, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			title := layout.Flexed(1, u.Label(theme.FontUIBold, theme.TextSize, theme.Text, text).Layout)
			if end == nil {
				return layout.Flex{}.Layout(gtx, title)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, title, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = image.Point{}
				return end(gtx)
			}))
		})
	}
}

func (u *SettingsView) planFigures(gtx layout.Context, id string, figs []planFigure) layout.Dimensions {
	if len(figs) == 0 {
		return layout.Dimensions{}
	}
	columns := len(figs)
	if gtx.Constraints.Max.X < gtx.Dp(planNarrow) {
		columns = min(columns, 2)
	}
	gap := gtx.Dp(planFigureGap)
	w := (gtx.Constraints.Max.X - gap*(columns-1)) / columns
	var lines []layout.FlexChild
	for from := 0; from < len(figs); from += columns {
		lines = append(lines, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			var cells []layout.FlexChild
			for i, f := range figs[from:min(from+columns, len(figs))] {
				cells = append(cells, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					in := 0
					if i > 0 {
						in = gap
					}
					defer op.Offset(image.Pt(in, 0)).Push(gtx.Ops).Pop()
					gtx.Constraints = layout.Constraints{Min: image.Pt(w, 0), Max: image.Pt(w, gtx.Constraints.Max.Y)}
					dims := u.Area(id+":figure:"+f.Label, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(u.Label(theme.Digits(theme.FontUIBold), planFigureSize, theme.Text, f.Value).Layout),
							kit.Vspace(3),
							layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, f.Label).Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if f.Line == "" {
									return layout.Dimensions{}
								}
								return layout.Inset{Top: 2}.Layout(gtx, u.NoteColour(f.Line, theme.TextDim))
							}),
						)
					})(gtx)
					dims.Size.X = w + in
					return dims
				}))
			}
			return layout.Inset{Bottom: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, cells...)
			})
		}))
	}
	return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, lines...)
	})
}

func (u *SettingsView) planFacts(gtx layout.Context, id string, facts []planFact) layout.Dimensions {
	if len(facts) == 0 {
		return layout.Dimensions{}
	}
	return asksheet.Group(gtx, func(gtx layout.Context) layout.Dimensions {
		var rows []layout.FlexChild
		for _, f := range facts {
			font, size, value := theme.Digits(theme.FontUI), theme.TextSize, f.Value
			if f.Mono {
				font, size, value = theme.FontMono, theme.TextSizeMono, uiview.TildeUI(u.Home(), f.Value)
			}
			rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: 5, Bottom: 5, Left: lookRowPadX, Right: lookRowPadX}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							w := min(gtx.Dp(planFactName), gtx.Constraints.Max.X*2/5)
							gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
							return u.Label(theme.FontUI, theme.TextSize, theme.TextDim, f.Label).Layout(gtx)
						}),
						kit.Hspace(lookRowGap),
						layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
							l := u.Label(font, size, theme.Text, value)
							l.MaxLines, l.LineHeightScale = 0, theme.Leading
							value := u.Area(id+":"+f.Label, l.Layout)
							if f.Line == "" {
								return value(gtx)
							}
							return stacked(2, value, u.NoteColour(f.Line, theme.TextDim))(gtx)
						}),
					)
				})
			}))
		}
		return layout.Inset{Top: 5, Bottom: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		})
	})
}

func (u *SettingsView) planSees(gtx layout.Context, id string, g planGroup, first int, top bool, m *planMem) layout.Dimensions {
	fold := m.folds[g.Key]
	if fold == nil {
		fold = new(widget.Clickable)
		m.folds[g.Key] = fold
	}
	if fold.Clicked(gtx) {
		m.all[g.Key] = !m.all[g.Key]
	}
	folds, shown := len(g.Sees) > planSeesFirst+planSeesSpare, g.Sees
	if folds && !m.all[g.Key] {
		shown = g.Sees[:planSeesFirst]
	}
	head := func(gtx layout.Context) layout.Dimensions {
		in := layout.Inset{Top: 12, Bottom: 6}
		if top {
			in.Top = 0
		}
		return in.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.TextDim, g.Title).Layout),
				kit.Hspace(6),
				layout.Rigid(u.Label(theme.Digits(theme.FontUI), theme.TextSizeNote, theme.TextFaint, strconv.Itoa(len(g.Sees))).Layout),
			)
		})
	}
	return u.Area(id+":sees-group:"+g.Key, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, layout.Rigid(head), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return asksheet.Group(gtx, func(gtx layout.Context) layout.Dimensions {
				var rows []layout.FlexChild
				for i, s := range shown {
					rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.planRow(gtx, id+":sees:"+strconv.Itoa(first+i), s)
					}))
				}
				if folds {
					rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						words := "Show All " + strconv.Itoa(len(g.Sees))
						if m.all[g.Key] {
							words = "Show Fewer"
						}
						return layout.Inset{Top: 5, Bottom: 5, Left: lookRowPadX + planIcon + planIconGap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.LinkSized(gtx, fold, "btn:"+id+":sees-all:"+g.Key, words, theme.TextSize)
						})
					}))
				}
				return layout.Inset{Top: 5, Bottom: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
				})
			})
		}))
	})(gtx)
}

func (u *SettingsView) planSecrets(gtx layout.Context, id string, secrets []planSecret) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return asksheet.Group(gtx, func(gtx layout.Context) layout.Dimensions {
				var rows []layout.FlexChild
				for _, s := range secrets {
					rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Top: 5, Bottom: 5, Left: lookRowPadX, Right: lookRowPadX}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									w := planFirst(gtx)
									gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
									return layout.Inset{Right: lookRowGap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										return u.planCell(gtx, id+":secret:"+s.Name, true, theme.Text, s.Name)
									})
								}),
								layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
									return u.planCell(gtx, id+":secret:"+s.Name+":goes", false, theme.TextDim, s.Goes)
								}),
							)
						})
					}))
				}
				return layout.Inset{Top: 5, Bottom: 5}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
				})
			})
		}),
		kit.Vspace(6),
		layout.Rigid(u.Area(id+":secrets-line", u.NoteColour("bento-agent fetches them once. The environment above doesn't hold them.", theme.TextDim))),
	)
}

const (
	planNarrow     unit.Dp = 480
	planFactName   unit.Dp = 132
	planFigureSize unit.Sp = 17
	planFigureGap  unit.Dp = 20
	planIcon       unit.Dp = 16
	planIconGap    unit.Dp = 9
)

func planFirst(gtx layout.Context) int {
	return min(gtx.Dp(LookLabelColumn), gtx.Constraints.Max.X*2/5) + gtx.Dp(lookRowGap)
}

func (u *SettingsView) planRow(gtx layout.Context, id string, s planSees) layout.Dimensions {
	name := func(gtx layout.Context) layout.Dimensions {
		return u.planCell(gtx, id+":what", false, theme.Text, s.What)
	}
	where := func(gtx layout.Context) layout.Dimensions {
		if s.Path == "" {
			return u.planCell(gtx, id+":words", false, theme.TextDim, uiview.UpperFirst(s.Words))
		}
		return u.middleCut(gtx, id+":path", theme.FontMono, theme.TextSizeNote, theme.TextDim, uiview.TildeUI(u.Home(), s.Path))
	}
	return u.Tipped(gtx, id, s.Whole, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 5, Bottom: 5, Left: lookRowPadX, Right: lookRowPadX}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 1, Right: planIconGap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions { return u.planMark(gtx, s) })
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					if gtx.Constraints.Max.X < gtx.Dp(planNarrow) {
						return stacked(1, name, where)(gtx)
					}
					w := planFirst(gtx)
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
							return layout.Inset{Right: lookRowGap}.Layout(gtx, name)
						}),
						layout.Flexed(1, where),
					)
				}),
			)
		})
	})
}

func (u *SettingsView) planMark(gtx layout.Context, s planSees) layout.Dimensions {
	if kind, ok := s.program(); ok {
		return u.ProgramMark(gtx, kind, planIcon)
	}
	return kit.SmallIconColour(gtx, kit.NamedIcon(s.icon()), planIcon, theme.TextDim)
}

func (u *SettingsView) planCell(gtx layout.Context, id string, mono bool, ink kit.Colour, words string) layout.Dimensions {
	font, size := theme.FontUI, theme.TextSize
	if mono {
		font, size = theme.FontMono, theme.TextSizeMono
	}
	l := u.Label(font, size, ink, words)
	l.MaxLines = 2
	return u.Area(id, l.Layout)(gtx)
}

func (u *SettingsView) SandboxPlanCopy(gtx layout.Context) layout.Dimensions {
	text := strings.TrimSpace(u.ShownDialog().PlanText())
	if _, isPlan := readPlan(text); !isPlan && !strings.Contains(text, "\n") {
		return layout.Dimensions{}
	}
	c, copied := u.planCopy(gtx, u.planMemOf(""), "", u.ShownDialog().PlanText())
	words := "Copy All"
	if copied {
		words = "Copied"
	}
	return asksheet.FootButton(u.MenusOf(), asksheet.Button{Click: c, ID: "btn:sandbox-plan-copy", Label: words})(gtx)
}
