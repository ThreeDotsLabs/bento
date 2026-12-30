package ui

import (
	"slices"
	"strconv"
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

var (
	gitWhereSection = rowSection{name: "where", lines: (*UI).gitWhereLines}
	gitFilesSection = rowSection{name: "files", lines: (*UI).gitFilesLines}
	gitWhySection   = rowSection{name: "why", lines: (*UI).gitWhyLines, shows: func(_ *UI, _ core.ApprovalCard, it core.ApprovalItem) bool {
		return strings.TrimSpace(it.Param(core.GitParamWhy)) != ""
	}}
	gitFactsSection   = rowSection{name: "facts", lines: (*UI).gitFactLines, shows: func(_ *UI, _ core.ApprovalCard, it core.ApprovalItem) bool { return len(it.Facts) > 0 }}
	gitMessageSection = rowSection{name: "message", field: core.GitParamMessage, whole: true, shows: func(_ *UI, _ core.ApprovalCard, it core.ApprovalItem) bool {
		return slices.Contains(it.Editable, core.GitParamMessage)
	}, full: func(u *UI, gtx layout.Context, x *uiview.RowView) layout.Dimensions {
		return u.rowField(gtx, x, uiview.ParamField{Key: core.GitParamMessage, Label: "Message", Multi: true})
	}}
	gitAmendFiles = rowSection{name: "files", lines: (*UI).gitFilesLines, shows: func(_ *UI, _ core.ApprovalCard, it core.ApprovalItem) bool {
		return len(core.GitPaths(it)) > 0
	}}

	prTitleSection = rowSection{name: "title", field: core.GitParamTitle, whole: true, shows: func(_ *UI, _ core.ApprovalCard, it core.ApprovalItem) bool {
		return slices.Contains(it.Editable, core.GitParamTitle)
	}, full: func(u *UI, gtx layout.Context, x *uiview.RowView) layout.Dimensions {
		return u.rowField(gtx, x, uiview.ParamField{Key: core.GitParamTitle, Label: "Title", Words: true})
	}}
	prBodySection = rowSection{name: "description", field: core.GitParamBody, whole: true, shows: func(_ *UI, _ core.ApprovalCard, it core.ApprovalItem) bool {
		return slices.Contains(it.Editable, core.GitParamBody)
	}, full: func(u *UI, gtx layout.Context, x *uiview.RowView) layout.Dimensions {
		return u.rowField(gtx, x, uiview.ParamField{Key: core.GitParamBody, Label: "Description", Multi: true})
	}}

	issueWhereSection = rowSection{name: "where", lines: (*UI).issueWhereLines}
	issueSetSection   = rowSection{name: "sets", lines: (*UI).issueSetLines, shows: func(_ *UI, _ core.ApprovalCard, it core.ApprovalItem) bool {
		return it.Kind == core.KindOpenIssue
	}}
	issueToolSections = []rowSection{issueWhereSection, prTitleSection, prBodySection, issueSetSection, gitWhySection, gitFactsSection}

	filesToolSections   = []rowSection{gitWhereSection, gitFilesSection, gitWhySection, gitFactsSection}
	placeToolSections   = []rowSection{gitWhereSection, gitWhySection, gitFactsSection}
	prToolSections      = []rowSection{gitWhereSection, prTitleSection, prBodySection, gitWhySection, gitFactsSection}
	rewriteToolSections = []rowSection{gitWhereSection, gitAmendFiles, gitMessageSection, gitWhySection, gitFactsSection}
)

func (u *UI) gitWhereLines(x *uiview.RowView) []uiview.MergeLine {
	pw := x.It.PRWords()
	if x.It.Kind == core.KindRunCI {
		where := "CI"
		if n := x.It.Param("number"); n != "" {
			n, _ := strconv.Atoi(n)
			where = pw.Ref(n)
		}
		if sp, ok := u.state.Space(core.ID(x.It.Param("space"))); ok {
			where += " of " + sp.Name
		} else if r := x.It.Param(core.ParamRepo); r != "" {
			where += " of " + core.RepoRefName(r)
		}
		return []uiview.MergeLine{uiview.FactLine("where", "On", where+" · on "+pw.SiteName()+", as you")}
	}
	if x.It.Kind == core.KindUpdatePR {
		n, _ := strconv.Atoi(x.It.Param("number"))
		where := pw.Ref(n)
		if sp, ok := u.state.Space(core.ID(x.It.Param("space"))); ok {
			where += " of " + sp.Name
		} else if r := x.It.Param(core.ParamRepo); r != "" {
			where += " of " + core.RepoRefName(r)
		}
		return []uiview.MergeLine{uiview.FactLine("where", "On", where+" · on "+pw.SiteName()+", as you")}
	}
	wt, ok := u.rowWorktree(x.It)
	if !ok {
		return []uiview.MergeLine{uiview.FactLine("where", "In", "the worktree is gone")}
	}
	where := wt.DisplayName()
	for _, sp := range u.state.Spaces {
		if slices.ContainsFunc(sp.Worktrees, func(w core.Worktree) bool { return w.ID == wt.ID }) {
			where = sp.Name + " / " + where
		}
	}
	return []uiview.MergeLine{uiview.FactLine("where", "In", where+" · on this Mac")}
}

func (u *UI) gitFilesLines(x *uiview.RowView) []uiview.MergeLine {
	var out []uiview.MergeLine
	if paths := core.GitPaths(x.It); len(paths) > 0 {
		out = append(out, uiview.FactLine("files", "Files", strings.Join(paths, ", ")))
	}
	blocks := core.GitBlocks(x.It)
	for _, p := range slices.Sorted(func(yield func(string) bool) {
		for p := range blocks {
			if !yield(p) {
				return
			}
		}
	}) {
		out = append(out, uiview.FactLine("blocks:"+p, "Changes", p+": "+kit.Plural(len(blocks[p]), "change", "changes")))
	}
	return out
}

func (u *UI) gitWhyLines(x *uiview.RowView) []uiview.MergeLine {
	return []uiview.MergeLine{uiview.FactLine("why", "For", u.CardCallee(x.Card)+": “"+strings.TrimSpace(x.It.Param(core.GitParamWhy))+"”")}
}

func (u *UI) gitFactLines(x *uiview.RowView) []uiview.MergeLine {
	var out []uiview.MergeLine
	for i, f := range x.It.Facts {
		name := "Note"
		switch f.Kind {
		case core.FactAgentWorks:
			name = "Working"
		case core.FactHeldBack:
			name = "New"
		case core.FactNotTheirs:
			name = "Yours"
		case core.FactWaits:
			name = "After"
		case core.FactOverwrite:
			name = "Push"
		case core.FactAgents:
			name = "Agents"
		}
		id := "fact:" + string(rune('0'+i%10))
		if f.Warn {
			out = append(out, uiview.WarnLine(id, name, f.Text))
			continue
		}
		out = append(out, uiview.FactLine(id, name, f.Text))
	}
	return out
}

func (u *UI) issueWhereLines(x *uiview.RowView) []uiview.MergeLine {
	repo := core.RepoRefName(x.It.Param(core.IssueParamRepo))
	if x.It.Kind == core.KindOpenIssue {
		return []uiview.MergeLine{uiview.FactLine("where", "In", repo+" · a new issue on "+x.It.PRWords().SiteName()+", as you")}
	}
	where := core.OpenedIssueWords
	if n := x.It.Param("number"); n != "" {
		where = "#" + n
	}
	return []uiview.MergeLine{uiview.FactLine("where", "On", where+" of "+repo+" · on "+x.It.PRWords().SiteName()+", as you")}
}

func (u *UI) issueSetLines(x *uiview.RowView) []uiview.MergeLine {
	or := func(xs []string, none string) string {
		if len(xs) == 0 {
			return none
		}
		return strings.Join(xs, ", ")
	}
	m := x.It.Param(core.IssueParamMilestone)
	if m == "" {
		m = "none"
	}
	return []uiview.MergeLine{
		uiview.FactLine("labels", "Labels", or(core.IssueList(x.It, core.IssueParamLabels), "none")),
		uiview.FactLine("assignees", "Assignees", or(core.IssueList(x.It, core.IssueParamAssignees), "nobody")),
		uiview.FactLine("milestone", "Milestone", m),
	}
}
