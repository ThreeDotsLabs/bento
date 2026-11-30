package shipview

import (
	"image"
	"path"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type prWriter struct {
	useCommits          widget.Clickable
	taken               time.Time
	written             bool
	SetTitle, SetBody   string
	gaveTitle, gaveBody string
	KeptAt              time.Time
	offer               *core.PRDraft
	aside               bool
	useIt               widget.Clickable
	compare             widget.Clickable
	dismiss             widget.Clickable
	comparing           bool
	Attachments         []string
	remove              map[string]*widget.Clickable
}

func PrUntouched(text, fromCommits, set string) bool {
	t := strings.TrimSpace(text)
	return t == "" || t == strings.TrimSpace(fromCommits) || (set != "" && t == strings.TrimSpace(set))
}

func (u *ShipView) takePRDraft(f *PrForm, wt core.Worktree) {
	dr := wt.PR.Draft
	w := &f.Writer
	if dr == nil || dr.At.Equal(w.taken) {
		return
	}
	w.taken = dr.At
	if PrUntouched(f.Title.Text(), f.Info.Title, w.SetTitle) && PrUntouched(f.Body.Text(), f.Info.Body, w.SetBody) {
		u.usePRDraft(f, *dr)
		return
	}
	cp := *dr
	w.offer, w.aside = &cp, false
}

func (u *ShipView) usePRDraft(f *PrForm, dr core.PRDraft) {
	w := &f.Writer
	f.Title.SetText(dr.Title)
	f.Body.SetText(dr.Body)
	w.SetTitle, w.SetBody, w.written, w.offer, w.comparing = dr.Title, dr.Body, true, nil, false
	w.gaveTitle, w.gaveBody, w.aside, w.KeptAt = dr.Gave("title"), dr.Gave("body"), false, time.Time{}
	f.showAgentsText()
	w.Attachments = append([]string(nil), dr.Attachments...)
	f.by = dr.By
	f.filled = map[string]bool{"title": true, "body": dr.Body != ""}
	if dr.Base != "" && !f.BaseTyped() {
		f.Base.SetText(dr.Base)
	}
	if len(dr.Reviewers) > 0 && len(f.ReviewerLogins()) == 0 {
		f.setReviewers(dr.Reviewers)
		f.filled["reviewers"] = true
	}
	if dr.Draft {
		f.Draft.Value = true
		f.filled["draft"] = true
	}
}

func (u *ShipView) prDraftEvents(gtx layout.Context, f *PrForm, wt core.Worktree) {
	w := &f.Writer
	if f.Ship == nil {
		u.takePRDraft(f, wt)
	}
	if w.useCommits.Clicked(gtx) {
		u.prUseCommits(f)
	}
	if w.useIt.Clicked(gtx) {
		u.prUseOffer(f)
	}
	if w.compare.Clicked(gtx) {
		w.comparing = !w.comparing
	}
	if w.dismiss.Clicked(gtx) {
		w.offer, w.aside, w.comparing = nil, false, false
	}
	for p, c := range w.remove {
		if c.Clicked(gtx) {
			w.Attachments = removeString(w.Attachments, p)
			delete(w.remove, p)
		}
	}
}

func removeString(list []string, s string) []string {
	out := list[:0:0]
	for _, v := range list {
		if v != s {
			out = append(out, v)
		}
	}
	return out
}

func (u *ShipView) prAttachments(gtx layout.Context, f *PrForm, wt core.Worktree) layout.Dimensions {
	w := &f.Writer
	if len(w.Attachments) == 0 || u.Pulls() == nil {
		return layout.Dimensions{}
	}
	if w.remove == nil {
		w.remove = map[string]*widget.Clickable{}
	}
	files, _ := u.Pulls().Attachments(wt.ID, w.Attachments)
	sizes := map[string]string{}
	errs := map[string]string{}
	for _, f := range files {
		sizes[f.Path], errs[f.Path] = uiview.ByteCount(f.Size), f.Err
	}
	chips := []layout.Widget{func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: theme.PadSmall + 1, Right: 2}.Layout(gtx, u.Area("create-pr:attachments", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Uploaded to "+u.WordsOf(wt.ID).Site+" on Create:").Layout))
	}}
	for _, p := range w.Attachments {
		c, ok := w.remove[p]
		if !ok {
			c = &widget.Clickable{}
			w.remove[p] = c
		}
		note, ink, border := sizes[p], theme.TextDim, theme.Border
		if errs[p] != "" {
			note, ink, border = errs[p], theme.Danger, theme.Danger
		}
		chips = append(chips, func(gtx layout.Context) layout.Dimensions {
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					r := image.Rectangle{Max: gtx.Constraints.Min}
					kit.FillRoundRectAt(gtx, r, theme.Bg, gtx.Dp(theme.Radius))
					u.Strokes.Rrect(gtx, r, gtx.Dp(theme.Radius), 1, border)
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: theme.Pad, Right: 2, Top: 1, Bottom: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.Area("create-pr:attachment:"+p, u.Label(theme.FontMono, theme.TextSizeSmall, theme.Text, path.Base(p)).Layout)),
							kit.Hspace(theme.PadSmall+2),
							layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, ink, note).Layout),
							kit.Hspace(2),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.Tipped(gtx, "tooltip:create-pr:attachment-remove:"+p, "Leave It Out", func(gtx layout.Context) layout.Dimensions {
									return u.IconButton(gtx, c, "create-pr:attachment-remove:"+p, u.Icons().Close, false, 22)
								})
							}),
						)
					})
				},
			)
		})
	}
	return layout.Inset{Top: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return uiview.FlowRow(gtx, theme.PadSmall+2, theme.PadSmall+2, chips...)
	})
}
