package ui

import (
	"image"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/shipview"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (u *UI) changesGlyph() uiview.TabGlyph {
	return uiview.TabGlyph{Icon: u.icons.Commit, Colour: theme.TextDim, Name: "changes"}
}

func (u *UI) branchGlyph() uiview.TabGlyph {
	return uiview.TabGlyph{Icon: u.icons.Branch, Colour: theme.TextDim, Name: "branch"}
}

func (u *UI) trashGlyph() *uiview.TabGlyph {
	return &uiview.TabGlyph{Icon: u.icons.Trash, Colour: theme.TextDim, Name: "removed"}
}

func (u *UI) prGlyph(wt core.ID, number int) uiview.TabGlyph {
	pr, _ := u.KnownPR(wt, number)
	return uiview.TabGlyph{Icon: u.icons.Pr, Colour: shipview.PrColour(pr), Name: "pr-" + shipview.PrStateWord(pr)}
}

func (u *UI) KnownPR(wt core.ID, number int) (forge.PR, bool) {
	if u.pulls == nil || number == 0 {
		return forge.PR{}, false
	}
	if list, ok := u.pulls.PullRequests(wt); ok {
		for _, pr := range list.PRs {
			if pr.Number == number {
				return pr, true
			}
		}
	}
	if d, ok := u.pulls.PRDetail(wt, number); ok {
		return d.PR, true
	}
	return forge.PR{}, false
}

func (u *UI) diffGlyph(wt core.Worktree) uiview.TabGlyph {
	switch {
	case wt.PR.Branch.InDiff:
		return u.branchGlyph()
	case wt.PR.InDiff && wt.PR.Number > 0:
		return u.prGlyph(wt.ID, wt.PR.Number)
	}
	return u.changesGlyph()
}

func (u *UI) tabGlyphFor(wt core.Worktree, tab core.Tab) (uiview.TabGlyph, bool) {
	if len(tab.Panes) == 0 {
		return uiview.TabGlyph{}, false
	}
	switch p := tab.Active(); p.Kind {
	case core.PanePR:
		return u.prGlyph(wt.ID, p.PR), true
	case core.PaneGitHub:
		ic := u.icons.Comment
		if p.PR > 0 {
			ic = u.icons.Pr
		}
		return uiview.TabGlyph{Name: "github", Icon: ic, Colour: theme.TextDim}, true
	case core.PaneDiff:
		return u.diffGlyph(wt), true
	case core.PaneCommit:
		return uiview.TabGlyph{Name: "commit", Icon: u.icons.Commit, Colour: theme.TextDim}, true
	case core.PanePerf:
		return uiview.TabGlyph{Name: "perf", Icon: u.icons.Perf(), Colour: theme.TextDim}, true
	case core.PaneUsage:
		return uiview.TabGlyph{Name: "usage", Icon: u.icons.Trend, Colour: theme.TextDim}, true
	case core.PaneWhatsNew:
		return uiview.TabGlyph{Name: "whats-new", Icon: u.icons.Up, Colour: theme.TextDim}, true
	case core.PaneFeedback:
		return uiview.TabGlyph{Name: "feedback", Icon: u.icons.Feedback, Colour: theme.TextDim}, true
	case core.PanePushed:
		return uiview.TabGlyph{Name: "pushed", Icon: u.icons.Up, Colour: theme.StatusColor(core.Done)}, true
	case core.PaneShip:
		return uiview.TabGlyph{Name: "ship", Icon: u.icons.Send, Colour: theme.TextDim}, true
	case core.PaneSandboxes:
		return uiview.TabGlyph{Name: "sandboxes", Icon: u.sbIcons.Shield, Colour: theme.TextDim}, true
	case core.PaneRemEnv:
		return uiview.TabGlyph{Name: "host", Icon: u.icons.Server, Colour: theme.TextDim}, true
	case core.PaneEditor:
		return uiview.TabGlyph{Name: "editor", Icon: u.icons.File, Colour: theme.TextDim}, true
	case core.PaneLogs:
		return uiview.TabGlyph{Name: "logs", Icon: u.icons.Logs, Colour: theme.TextDim}, true
	case core.PaneRun:
		return uiview.TabGlyph{Name: "run", Icon: u.icons.Play, Colour: theme.TextDim}, true
	}
	return uiview.TabGlyph{}, false
}

func glyphWidget(label string, g uiview.TabGlyph, size int) layout.Widget {
	return kit.LabelledBox(label+":"+g.Name, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(image.Pt(size, size))
		return kit.DrawIcon(gtx, g.Icon, g.Colour)
	})
}
