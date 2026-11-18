package ui

import (
	"strconv"
	"strings"

	"gioui.org/layout"

	"github.com/ThreeDotsLabs/bento/internal/core"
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
		return it.Param(core.HandParamWhere) != ""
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

	runSections     = []rowSection{runCommandSection, handWhereSection, handWhySection, gitFactsSection}
	openTabSections = []rowSection{handWhereSection, handCommandSection, handWhySection, gitFactsSection}
	markSections    = []rowSection{markHidesSection, handWhySection, gitFactsSection}
	handSections    = []rowSection{handWhereSection, handWhySection, gitFactsSection}
)
