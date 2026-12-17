package settingsview

import (
	"slices"
	"strings"
	"time"

	"gioui.org/io/pointer"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/mcp"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type PermsReview struct {
	Name, Hash string
	Scope      kit.RadioGroup
	Task       core.ID
	TaskBtn    widget.Clickable
	TaskMenu   menus.Menu
	SignIn     widget.Clickable
	Was        core.MCPScope
	WasTask    core.ID
	Loaded     bool
}

func (f *SpaceMCPForm) ReviewOf(id string) *PermsReview {
	if f.reviews == nil {
		f.reviews = map[string]*PermsReview{}
	}
	r := f.reviews[id]
	if r == nil {
		r = &PermsReview{}
		r.TaskMenu.Area.Activation = pointer.ButtonPrimary
		r.TaskMenu.Area.AbsolutePosition = true
		f.reviews[id] = r
	}
	return r
}

func waitsForWord(x mcp.Use) bool {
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
	return line, "Another " + s.Use.Name + ", in " + w.Where + "'s .mcp.json: agents there have no " + s.Use.Name + " until you say so"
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
