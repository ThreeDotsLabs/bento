package ui

import (
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type notePlace struct {
	card, agent core.ID
	ref, field  string
}

func (p notePlace) takesNotes() bool { return p.card != "" && p.agent != "" }

func (f *prForm) notePlace() notePlace {
	if f.ship == nil {
		return notePlace{}
	}
	return notePlace{card: f.ship.card, ref: core.RefOpenPR, field: "body", agent: f.ship.agent}
}

type previewSelection struct {
	place notePlace
	id    string
	text  string
}

func (u *UI) githubPreview(gtx layout.Context, place notePlace, id, text string) layout.Dimensions {
	st := u.md.fold("select:" + id)
	sel := ""
	if st.selecting {
		sel = strings.TrimSpace(st.sel.SelectedText())
	}
	if sel != "" && place.takesNotes() {
		u.ghSelection = previewSelection{place: place, id: id, text: sel}
	}
	note := u.md.fold("note:" + id)
	if note.click.Clicked(gtx) && sel != "" && place.takesNotes() {
		u.noteOnSelection(gtx, place, sel)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					if !place.takesNotes() || !st.selecting {
						return layout.Dimensions{Size: gtx.Constraints.Min}
					}
					hint := "Select what the note is about, then Note on Selection… or ⇧⌘M"
					if sel != "" {
						return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return u.linkSized(gtx, &note.click, id+":note-on-selection", "Note on Selection…", theme.TextSizeSmall)
						})
					}
					l := u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, hint)
					l.MaxLines = 1
					return u.area(id+":select-hint", l.Layout)(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.selectToggle(gtx, id) }),
			)
		}),
		vspace(theme.PadSmall),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.markdown(gtx, id, text, nil)
		}),
	)
}

func (u *UI) noteOnSelection(gtx layout.Context, place notePlace, sel string) {
	quote := strings.Split(strings.TrimSpace(sel), "\n")
	c, ok := u.placeComposer(composerState{ctx: core.ThreadContext{Kind: core.ContextCard, Ref: place.ref, Field: place.field}, quote: quote, card: place.card, agent: place.agent})
	if !ok {
		return
	}
	c.suggesting = true
	setEditorText(&c.suggestion, suggestionFrom(quote))
	gtx.Execute(key.FocusCmd{Tag: &c.editor})
	gtx.Execute(op.InvalidateCmd{})
}

func (u *UI) noteOnPreviewSelection(gtx layout.Context) bool {
	s := u.ghSelectionPrev
	if s.text == "" {
		return false
	}
	u.noteOnSelection(gtx, s.place, s.text)
	return true
}

func (u *UI) githubTextField(gtx layout.Context, id string, place notePlace, wp *writePreview, ed *widget.Editor, editable bool, maxH unit.Dp) layout.Dimensions {
	return u.writeOrPreviewAt(gtx, id, place, wp, ed.Text(), func(gtx layout.Context) layout.Dimensions {
		return u.proseField(gtx, id, ed, editable, maxH)
	})
}

func (u *UI) githubRowField(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, r *approvalRow, id string, f paramField, ed *widget.Editor, editable bool) layout.Dimensions {
	wp := r.preview(f.key)
	place := notePlace{card: card.ID, agent: u.callerOf(card), ref: it.RefOf(), field: f.key}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Dp(58)
			return layout.Inset{Top: 1}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, f.label).Layout)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			ed.ReadOnly = !editable
			return u.githubTextField(gtx, id, place, wp, ed, editable, 200)
		}),
	)
}

func (r *approvalRow) preview(key string) *writePreview {
	if r.previews == nil {
		r.previews = map[string]*writePreview{}
	}
	wp, ok := r.previews[key]
	if !ok {
		wp = &writePreview{preview: true}
		r.previews[key] = wp
	}
	return wp
}
