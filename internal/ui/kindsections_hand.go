package ui

import (
	"strconv"
	"strings"
	"time"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

var (
	handWhereSection = rowSection{name: "where", lines: func(_ *UI, x *uiview.RowView) []uiview.MergeLine {
		name := "Where"
		if x.It.Kind == core.KindRestore {
			name = "Then"
		}
		return []uiview.MergeLine{uiview.FactLine("where", name, x.It.Param(core.HandParamWhere))}
	}, shows: func(_ *UI, _ core.ApprovalCard, it core.ApprovalItem) bool {
		return it.Param(core.HandParamWhere) != "" && !core.IsCommand(it)
	}}
	handCommandSection = rowSection{name: "command", field: core.TabParamCommand, whole: true, shows: func(_ *UI, _ core.ApprovalCard, it core.ApprovalItem) bool {
		return strings.TrimSpace(it.Param(core.TabParamCommand)) != ""
	}, full: func(u *UI, gtx layout.Context, x *uiview.RowView) layout.Dimensions {
		return u.rowField(gtx, x, uiview.ParamField{Key: core.TabParamCommand, Label: "Typed"})
	}}
	handWhySection = rowSection{name: "why", lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine {
		return []uiview.MergeLine{uiview.FactLine("why", "For", u.CardCallee(x.Card)+": “"+strings.TrimSpace(x.It.Param(core.HandParamWhy))+"”")}
	}, shows: func(_ *UI, _ core.ApprovalCard, it core.ApprovalItem) bool {
		return strings.TrimSpace(it.Param(core.HandParamWhy)) != ""
	}}

	markHidesSection = rowSection{name: "hides", lines: func(_ *UI, x *uiview.RowView) []uiview.MergeLine {
		return []uiview.MergeLine{uiview.FactLine("hides", "Then", x.It.Param(core.MarkParamHides))}
	}}

	runCommandSection = rowSection{name: "command", field: core.RunParamCommand, whole: true, full: func(u *UI, gtx layout.Context, x *uiview.RowView) layout.Dimensions {
		return u.rowField(gtx, x, uiview.ParamField{Key: core.RunParamCommand, Label: "Runs"})
	}}

	promptNotesSection = rowSection{name: "notes", whole: true, shows: func(_ *UI, _ core.ApprovalCard, it core.ApprovalItem) bool {
		return len(core.PromptNotes(it)) > 0
	}, full: func(u *UI, gtx layout.Context, x *uiview.RowView) layout.Dimensions {
		notes := core.PromptNotes(x.It)
		children := make([]layout.FlexChild, 0, len(notes))
		for i, n := range notes {
			where := n.Path + ":" + strconv.Itoa(n.Start)
			if n.End > n.Start {
				where += "-" + strconv.Itoa(n.End)
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if x.KindW > 0 {
					return layout.Inset{Top: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(u.Label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, where).Layout),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.rowField(gtx, x, uiview.ParamField{Key: core.PromptNoteKey(i), Label: where, Multi: true})
							}),
						)
					})
				}
				return u.rowField(gtx, x, uiview.ParamField{Key: core.PromptNoteKey(i), Label: where, Multi: true})
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	}}

	commandAlsoSection = rowSection{name: "also", whole: true, lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine {
		return []uiview.MergeLine{uiview.WarnLine("also", "Also", x.It.Param(core.RunParamAlso)+" · "+u.CardCallee(x.Card)+" says")}
	}, shows: func(_ *UI, _ core.ApprovalCard, it core.ApprovalItem) bool {
		return core.IsCommand(it) && it.Param(core.RunParamAlso) != ""
	}}
	commandDangerSection = rowSection{name: "danger", lines: func(_ *UI, x *uiview.RowView) []uiview.MergeLine {
		var out []uiview.MergeLine
		for i, d := range core.CommandDangers(x.It) {
			kind, rest := dangerWords(d)
			out = append(out, uiview.MergeLine{Id: "danger-" + strconv.Itoa(i), Name: kind, Text: rest, State: forge.StepFailed, Ink: theme.Danger, Max: 3})
		}
		return out
	}, shows: func(_ *UI, _ core.ApprovalCard, it core.ApprovalItem) bool {
		return len(core.CommandDangers(it)) > 0
	}}
	commandWhereSection = rowSection{name: "in", whole: true, lines: func(_ *UI, x *uiview.RowView) []uiview.MergeLine {
		where := x.It.Param(core.HandParamWhere)
		if x.KindW > 0 {
			where = strings.TrimPrefix(where, "in "+x.It.Param(core.RunParamIn)+" · ")
		}
		return []uiview.MergeLine{uiview.FactLine("where", "Where", where)}
	}, shows: func(_ *UI, _ core.ApprovalCard, it core.ApprovalItem) bool {
		return core.IsCommand(it)
	}}

	commitRowSection = rowSection{name: "commit", whole: true, lines: func(u *UI, x *uiview.RowView) []uiview.MergeLine {
		it := x.It
		out := []uiview.MergeLine{uiview.FactLine("subject", "Commit", it.Param(core.CommitParamSubject))}
		by := it.Param(core.CommitParamAuthor)
		if when, err := time.Parse(time.RFC3339, it.Param(core.CommitParamWhen)); err == nil {
			by = joinLine(by, commitWhen(u.now, when))
		}
		if by != "" {
			out = append(out, uiview.FactLine("by", "By", by))
		}
		if stat := it.Param(core.CommitParamStat); stat != "" {
			out = append(out, uiview.FactLine("stat", "Changes", stat))
		}
		if why := it.Param(core.ShowParamAsks); why != "" {
			out = append(out, uiview.FactLine("asks", "Asks", why))
		}
		return out
	}, shows: func(_ *UI, _ core.ApprovalCard, it core.ApprovalItem) bool { return core.ShowsCommit(it) }}
	showPRSection = rowSection{name: "pr", whole: true, lines: func(_ *UI, x *uiview.RowView) []uiview.MergeLine {
		return []uiview.MergeLine{uiview.FactLine("pr", "Pull request", joinLine(x.It.Param(core.ShowParamPRTitle), x.It.Param(core.ShowParamPRState)))}
	}, shows: func(_ *UI, _ core.ApprovalCard, it core.ApprovalItem) bool {
		return it.Param(core.TabParamShows) == core.ShowPR && it.Param(core.ShowParamPRTitle) != ""
	}}

	runSections     = []rowSection{runCommandSection, commandAlsoSection, commandDangerSection, handWhereSection, commandWhereSection, handWhySection, gitFactsSection}
	openTabSections = []rowSection{handWhereSection, commitRowSection, showPRSection, handCommandSection, handWhySection, gitFactsSection}
	markSections    = []rowSection{markHidesSection, handWhySection, gitFactsSection}
	handSections    = []rowSection{handWhereSection, handWhySection, gitFactsSection}

	starSection = rowSection{name: "star", whole: true, lines: func(_ *UI, x *uiview.RowView) []uiview.MergeLine {
		return []uiview.MergeLine{
			uiview.FactLine("repo", "Repository", core.StarRepo),
			uiview.FactLine("as", "As", "@"+x.It.Param(core.StarParamLogin)+", your GitHub account"),
			uiview.FactLine("public", "Seen by", "everyone: a star shows on your profile and the repository's page"),
		}
	}, shows: func(_ *UI, _ core.ApprovalCard, it core.ApprovalItem) bool { return it.Kind == core.KindStarBento }}
	starSections = []rowSection{starSection, handWhySection, gitFactsSection}
)

func dangerWords(line string) (kind, rest string) {
	kind, rest, _ = strings.Cut(line, " ")
	return kind, rest
}

func (u *UI) runLook(x *uiview.RowView) lookParts {
	if !core.IsCommand(x.It) {
		return u.factsLook(x)
	}
	p := lookParts{prefix: "in ", value: x.It.Param(core.RunParamIn)}
	if why := x.It.Param(core.HandParamWhy); why != x.Card.Reason() {
		p.sub = why
	}
	for i, d := range core.CommandDangers(x.It) {
		kind, rest := dangerWords(d)
		p.lost = append(p.lost, lost("danger-"+strconv.Itoa(i), kind, rest))
	}
	return p
}

func (u *UI) openTabLook(x *uiview.RowView) lookParts {
	p := u.factsLook(x)
	switch it := x.It; {
	case core.ShowsCommit(it) && it.Param(core.CommitParamSubject) != "":
		p.sub = it.Param(core.CommitParamSubject)
	case it.Param(core.TabParamShows) == core.ShowPR && it.Param(core.ShowParamPRTitle) != "":
		p.sub = joinLine(it.Param(core.ShowParamPRTitle), it.Param(core.ShowParamPRState))
	}
	return p
}
