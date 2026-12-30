package shipview

import (
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

func (f *PrForm) notePlace() uiview.NotePlace {
	if f.Ship == nil {
		return uiview.NotePlace{}
	}
	return uiview.NotePlace{Card: f.Ship.card, Ref: core.RefOpenPR, Field: "body", Agent: f.Ship.agent}
}

type PreviewSelection struct {
	place uiview.NotePlace
	id    string
	text  string
}

func (u *ShipView) GithubPreview(gtx layout.Context, place uiview.NotePlace, id, text string, open func(link string)) layout.Dimensions {
	if sel := u.MdSelection(id); sel != "" && place.TakesNotes() {
		u.GhSelection = PreviewSelection{place: place, id: id, text: sel}
	}
	return u.Markdown(gtx, id, text, open)
}

func (u *ShipView) LinksIn(wt core.Worktree) func(link string) {
	return func(link string) { u.OpenLink(wt, link) }
}

func (u *ShipView) linksOf(id core.ID) func(link string) {
	wt, _ := u.State().Worktree(id)
	return u.LinksIn(wt)
}

func (u *ShipView) cardLinks(card core.ApprovalCard) func(link string) {
	_, wt, _, _ := u.State().Pane(card.Caller)
	return u.LinksIn(wt)
}

func (u *ShipView) formLinks(f *PrForm) func(link string) {
	if f.Ship == nil {
		return u.LinksIn(core.Worktree{})
	}
	return u.linksOf(f.Ship.wt)
}

func (u *ShipView) NoteOnSelectionLink(gtx layout.Context, place uiview.NotePlace, id string) layout.Dimensions {
	sel := u.MdSelection(id)
	if sel == "" || !place.TakesNotes() {
		return layout.Dimensions{}
	}
	note := u.ShipMdFold("note:" + id)
	if note.Click.Clicked(gtx) {
		u.NoteOnSelection(gtx, place, sel)
	}
	return layout.Inset{Right: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.LinkSized(gtx, &note.Click, id+":note-on-selection", "Note on Selection…", theme.TextSizeSmall)
	})
}

func (s PreviewSelection) Any() bool { return s.text != "" }

func (u *ShipView) NoteOnPreviewSelection(gtx layout.Context) bool {
	s := u.GhSelectionPrev
	if s.text == "" {
		return false
	}
	u.NoteOnSelection(gtx, s.place, s.text)
	return true
}

func (u *ShipView) githubTextField(gtx layout.Context, id string, place uiview.NotePlace, wp *uiview.WritePreview, ed *widget.Editor, editable bool, maxH unit.Dp, open func(link string)) layout.Dimensions {
	return u.WriteOrPreviewAt(gtx, id, place, wp, ed.Text(), func(gtx layout.Context) layout.Dimensions {
		return u.proseField(gtx, id, ed, editable, maxH)
	}, open)
}

func (u *ShipView) GithubRowField(gtx layout.Context, card core.ApprovalCard, it core.ApprovalItem, r *uiview.ApprovalRow, id string, f uiview.ParamField, ed *widget.Editor, editable bool) layout.Dimensions {
	wp := r.Preview(f.Key)
	place := uiview.NotePlace{Card: card.ID, Agent: u.CallerOf(card), Ref: it.RefOf(), Field: f.Key}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Start}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Dp(58)
			return layout.Inset{Top: 1}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, f.Label).Layout)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			ed.ReadOnly = !editable
			rf, has := postRowFilesOf(card, it, f.Key, editable && !it.Off)
			if !has {
				return u.githubTextField(gtx, id, place, wp, ed, editable, 200, u.cardLinks(card))
			}
			defer u.withRowFiles(id, rf, has)()
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.githubTextField(gtx, id, place, wp, ed, editable, 200, u.cardLinks(card))
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.filesLine(gtx, id, rf, u.filesRepo(it))
				}),
			)
		}),
	)
}

func (u *ShipView) filesRepo(it core.ApprovalItem) string {
	if r := it.Param(core.CommentParamRepo); r != "" {
		return core.RepoRefName(r)
	}
	if it.Step != nil && u.Pulls() != nil {
		if list, ok := u.Pulls().PullRequests(it.Step.Worktree); ok && list.Repo.Name != "" {
			return list.Repo.String()
		}
	}
	return ""
}
