package ui

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type tabGlyph struct {
	icon   *widget.Icon
	colour color.NRGBA
	name   string
}

func (u *UI) changesGlyph() tabGlyph { return tabGlyph{u.icons.commit, theme.TextDim, "changes"} }

func (u *UI) branchGlyph() tabGlyph { return tabGlyph{u.icons.branch, theme.TextDim, "branch"} }

func (u *UI) prGlyph(wt core.ID, number int) tabGlyph {
	pr, _ := u.knownPR(wt, number)
	return tabGlyph{u.icons.pr, prColour(pr), "pr-" + prStateWord(pr)}
}

func (u *UI) knownPR(wt core.ID, number int) (github.PR, bool) {
	if u.pulls == nil || number == 0 {
		return github.PR{}, false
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
	return github.PR{}, false
}

func (u *UI) diffGlyph(wt core.Worktree) tabGlyph {
	switch {
	case wt.PR.Branch.InDiff && wt.PR.Branch.Open:
		return u.branchGlyph()
	case wt.PR.InDiff && wt.PR.Number > 0:
		return u.prGlyph(wt.ID, wt.PR.Number)
	}
	return u.changesGlyph()
}

func (u *UI) tabGlyphFor(wt core.Worktree, tab core.Tab) (tabGlyph, bool) {
	if len(tab.Panes) == 0 {
		return tabGlyph{}, false
	}
	switch p := tab.Active(); p.Kind {
	case core.PanePR:
		return u.prGlyph(wt.ID, p.PR), true
	case core.PaneDiff:
		return u.diffGlyph(wt), true
	case core.PanePerf:
		return tabGlyph{name: "perf", icon: u.icons.perf(), colour: theme.TextDim}, true
	case core.PanePushed:
		return tabGlyph{name: "pushed", icon: u.icons.up, colour: theme.StatusColor(core.Done)}, true
	case core.PaneShip:
		return tabGlyph{name: "ship", icon: u.icons.send, colour: theme.TextDim}, true
	case core.PaneSandboxes:
		return tabGlyph{name: "sandboxes", icon: u.sbIcons.shield, colour: theme.TextDim}, true
	case core.PaneEditor:
		return tabGlyph{name: "editor", icon: u.icons.file, colour: theme.TextDim}, true
	case core.PaneLogs:
		return tabGlyph{name: "logs", icon: u.icons.logs, colour: theme.TextDim}, true
	case core.PaneRun:
		return tabGlyph{name: "run", icon: u.icons.play, colour: theme.TextDim}, true
	case core.PaneSignIn:
		return tabGlyph{name: "sign-in", icon: u.icons.lock, colour: theme.TextDim}, true
	}
	return tabGlyph{}, false
}

func glyphWidget(label string, g tabGlyph, size int) layout.Widget {
	return labelledBox(label+":"+g.name, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints = layout.Exact(image.Pt(size, size))
		return drawIcon(gtx, g.icon, g.colour)
	})
}
