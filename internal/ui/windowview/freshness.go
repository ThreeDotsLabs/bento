package windowview

import (
	"cmp"

	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
)

type FreshLinks struct {
	Update, FixConflicts, Merge, Remove, Fetch widget.Clickable
}

func LabelUpdateFrom(ref string) string { return "Update from " + ref }

func (u *WindowView) UpdateRow(sp core.Space, wt core.Worktree) core.UpdateRow {
	f, _ := u.FreshnessOf(wt.ID)
	word, _ := u.SpaceAgent(sp)
	w, works := u.State().WorkingIn(wt.ID, "")
	return core.UpdateRowOf(core.UpdateRowIn{
		Fresh: f, Branch: cmp.Or(wt.Branch, wt.DisplayName()), Agent: word,
		Working: w, Works: works, Now: u.Now(),
	})
}

func SandboxCommits(sb core.Sandbox) bool {
	return !sb.On() || sb.Git == core.GitCommit
}

type SpaceRollup struct {
	Merged, Behind bool
	Sentence       string
}

func (r SpaceRollup) Shown() bool { return r.Merged || r.Behind }
