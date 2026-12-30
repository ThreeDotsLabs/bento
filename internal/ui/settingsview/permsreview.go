package settingsview

import (
	"slices"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type PermsReview struct {
	Name, Hash   string
	Scope        kit.RadioGroup
	Task         core.ID
	SignIn       widget.Clickable
	Fold         widget.Clickable
	Open, Folded bool
	Was          core.MCPScope
	WasTask      core.ID
	Loaded       bool
}

func (f *SpaceMCPForm) ReviewOf(id string) *PermsReview {
	if f.reviews == nil {
		f.reviews = map[string]*PermsReview{}
	}
	r := f.reviews[id]
	if r == nil {
		r = &PermsReview{}
		f.reviews[id] = r
	}
	return r
}

func WaitsForWord(x mcp.Use) bool {
	return x.Route == mcp.Off && x.Source == mcp.FromProject && !mcp.Refused(x.Why)
}

func (f *SpaceMCPForm) reviewCommands(sp core.Space) []core.Command {
	var out []core.Command
	ids := make([]string, 0, len(f.reviews))
	for id := range f.reviews {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		r := f.reviews[id]
		scope := core.MCPScope(r.Scope.Value)
		if !r.Loaded || scope == "" || scope == r.Was && (scope != core.MCPForTask || r.Task == r.WasTask) {
			continue
		}
		cmd := core.DecideMCPServer{SpaceID: sp.ID, Name: r.Name, Hash: r.Hash, Scope: scope, At: time.Now()}
		if scope == core.MCPForTask {
			cmd.WorktreeID = r.Task
		}
		out = append(out, cmd)
	}
	return out
}

func waitingOutsidePlan(waiting []uiview.WaitingUse, plan mcp.SpacePlan) []uiview.WaitingUse {
	var out []uiview.WaitingUse
	for _, w := range waiting {
		inPlan := slices.ContainsFunc(plan.Uses, func(y mcp.Use) bool { return y.Name == w.Use.Name })
		seen := slices.ContainsFunc(out, func(o uiview.WaitingUse) bool { return o.Use.Name == w.Use.Name })
		if !inPlan && !seen {
			out = append(out, w)
		}
	}
	return out
}

func waitingBeside(waiting []uiview.WaitingUse, s uiview.PermServer) []uiview.WaitingUse {
	var out []uiview.WaitingUse
	for _, w := range waiting {
		if w.Use.Name != s.Use.Name || w.Use.Hash == s.Hash {
			continue
		}
		if !slices.ContainsFunc(out, func(o uiview.WaitingUse) bool { return o.Where == w.Where }) {
			out = append(out, w)
		}
	}
	return out
}

func BesideWords(s uiview.PermServer) (line, head string) {
	w := s.Waits[0]
	line = "new in " + w.Where + "'s .mcp.json"
	if len(s.Waits) > 1 {
		line = "new in " + uiview.Itoa(len(s.Waits)) + " worktrees' .mcp.json"
	}
	return line, "Another " + s.Use.Name + " in " + w.Where + "'s .mcp.json"
}

func reviewLine(st uiview.McpStatus, file string) string {
	switch {
	case !strings.HasPrefix(st.Words, "Off · new in"):
		return strings.ReplaceAll(st.Words, " · ", ", ") + "."
	case strings.HasPrefix(st.Detail, "You said Not Now"):
		return "New in " + file + ". You said Not Now. No agent uses it until you answer."
	}
	return "New in " + file + ". No agent uses it until you answer."
}

func (u *SettingsView) permsReviewPane(gtx layout.Context, f *SpaceMCPForm, sp core.Space, s *uiview.PermServer) layout.Dimensions {
	id := "perms-review:" + s.Key
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return inWell(gtx, wellLast, false, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: lookRowPadX + thingTile + thingGap, Right: lookRowPadX, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.reviewFacts(gtx, f, sp, s, id)
				})
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.PermsReviewBlock(gtx, f, sp, s, id) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.permsBeside(gtx, f, sp, s) }),
	)
}

func (u *SettingsView) permsBeside(gtx layout.Context, f *SpaceMCPForm, sp core.Space, s *uiview.PermServer) layout.Dimensions {
	if len(s.Waits) == 0 {
		return layout.Dimensions{}
	}
	return u.PermsBesideBlocks(gtx, f, sp, s)
}

func (u *SettingsView) reviewFacts(gtx layout.Context, f *SpaceMCPForm, sp core.Space, s *uiview.PermServer, id string) layout.Dimensions {
	facts, known := u.ServerFactsOf(sp.ID, s.Worktree, s.Started)
	prefix := "perms-review"
	if at := strings.Index(id, "@"); at >= 0 {
		prefix += id[at:]
	}
	return u.ServerFacts(gtx, s.Started, s.Worktree, &f.ReviewOf(id).SignIn, prefix, facts, known)
}

const (
	reviewFoldMark unit.Dp = 14
	reviewFoldGap  unit.Dp = 6
)

func (u *SettingsView) definitionDiffers(was, now core.MCPServerUse) layout.Widget {
	said := func(verb, code string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
				layout.Rigid(u.NoteColour(verb, theme.TextDim)),
				kit.Hspace(4),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, code)
					l.MaxLines, l.LineHeightScale = 0, theme.Leading
					return l.Layout(gtx)
				}),
			)
		}
	}
	switch compared := was.Hash != ""; {
	case now.URL != "" && (!compared || was.URL != now.URL):
		return said("Connects to", mcp.ShownAddress(mcp.Source(now.Source), now.URL))
	case now.Command != "" && (!compared || was.Command != now.Command):
		return said("Runs", now.Command)
	case compared && was.Sends != now.Sends && now.Sends == "":
		return u.NoteColour("Sends nothing its file names.", theme.TextDim)
	case compared && was.Sends != now.Sends:
		return said("Sends", now.Sends)
	}
	return u.NoteColour("Connects to and sends the same. Something else in its file changed.", theme.TextDim)
}

func (u *SettingsView) PermsBeside(gtx layout.Context, f *SpaceMCPForm, sp core.Space, was core.MCPServerUse, o *uiview.PermServer, id string, open bool) layout.Dimensions {
	r := f.ReviewOf(id)
	if r.Fold.Clicked(gtx) {
		if r.Open {
			r.Open, r.Folded = false, true
		} else {
			r.Open = true
		}
	}
	r.Open = r.Open || open && !r.Folded
	_, head := BesideWords(*o)
	fold := func(gtx layout.Context) layout.Dimensions {
		icon := u.Icons().Collapsed
		if r.Open {
			icon = u.Icons().Expanded
		}
		m := op.Record(gtx.Ops)
		dims := layout.Inset{Left: lookRowPadX, Right: lookRowPadX, Top: 10, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 1, Right: reviewFoldGap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return kit.SmallIconColour(gtx, icon, reviewFoldMark, theme.TextDim)
					})
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					l := u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, head)
					l.MaxLines = 2
					title := u.Area(id+":head", l.Layout)
					if r.Open {
						return title(gtx)
					}
					return stacked(2, title, u.Area(id+":differs", u.definitionDiffers(was, o.Started)))(gtx)
				}),
			)
		})
		call := m.Stop()
		return u.ringedPressRow(gtx, id, &r.Fold, dims, call)
	}
	if !r.Open {
		return inWell(gtx, wellAlone, false, fold)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return inWell(gtx, wellFirst, false, fold) }),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return inWell(gtx, wellLast, true, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: lookRowPadX + reviewFoldMark + reviewFoldGap, Right: lookRowPadX, Top: 6, Bottom: 10}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.reviewFacts(gtx, f, sp, o, id)
				})
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.PermsReviewBlock(gtx, f, sp, o, id) }),
	)
}

func PlanUseOf(x core.MCPServerUse) mcp.Use {
	s := mcp.Server{Name: x.Name, URL: x.URL, Source: mcp.FromProject, File: x.File}
	if x.URL != "" {
		s.Transport = mcp.HTTP
	} else if fields := strings.Fields(x.Command); len(fields) > 0 {
		s.Command, s.Args = fields[0], fields[1:]
	}
	return mcp.Use{Server: s, Route: mcp.Off, Why: x.Why}
}
