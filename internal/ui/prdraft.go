package ui

import (
	"fmt"
	"image"
	"path"
	"strings"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type prWriter struct {
	useCommits          widget.Clickable
	taken               time.Time
	written             bool
	setTitle, setBody   string
	gaveTitle, gaveBody string
	keptAt              time.Time
	offer               *core.PRDraft
	aside               bool
	useIt               widget.Clickable
	compare             widget.Clickable
	dismiss             widget.Clickable
	comparing           bool
	attachments         []string
	remove              map[string]*widget.Clickable
}

func prUntouched(text, fromCommits, set string) bool {
	t := strings.TrimSpace(text)
	return t == "" || t == strings.TrimSpace(fromCommits) || (set != "" && t == strings.TrimSpace(set))
}

func (u *UI) takePRDraft(f *prForm, wt core.Worktree) {
	dr := wt.PR.Draft
	w := &f.writer
	if dr == nil || dr.At.Equal(w.taken) {
		return
	}
	w.taken = dr.At
	if prUntouched(f.title.Text(), f.info.Title, w.setTitle) && prUntouched(f.body.Text(), f.info.Body, w.setBody) {
		u.usePRDraft(f, *dr)
		return
	}
	cp := *dr
	w.offer, w.aside = &cp, false
}

func (u *UI) usePRDraft(f *prForm, dr core.PRDraft) {
	w := &f.writer
	f.title.SetText(dr.Title)
	f.body.SetText(dr.Body)
	w.setTitle, w.setBody, w.written, w.offer, w.comparing = dr.Title, dr.Body, true, nil, false
	w.gaveTitle, w.gaveBody, w.aside, w.keptAt = dr.Gave("title"), dr.Gave("body"), false, time.Time{}
	f.showAgentsText()
	w.attachments = append([]string(nil), dr.Attachments...)
	f.by = dr.By
	f.filled = map[string]bool{"title": true, "body": dr.Body != ""}
	if dr.Base != "" && !f.baseTyped() {
		f.base.setText(dr.Base)
	}
	if len(dr.Reviewers) > 0 && len(f.reviewerLogins()) == 0 {
		f.setReviewers(dr.Reviewers)
		f.filled["reviewers"] = true
	}
	if dr.Draft {
		f.draft.Value = true
		f.filled["draft"] = true
	}
}

func (u *UI) prDraftEvents(gtx layout.Context, f *prForm, wt core.Worktree) {
	w := &f.writer
	if f.ship == nil {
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
			w.attachments = removeString(w.attachments, p)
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

func (u *UI) prAttachments(gtx layout.Context, f *prForm, wt core.Worktree) layout.Dimensions {
	w := &f.writer
	if len(w.attachments) == 0 || u.pulls == nil {
		return layout.Dimensions{}
	}
	if w.remove == nil {
		w.remove = map[string]*widget.Clickable{}
	}
	files, _ := u.pulls.Attachments(wt.ID, w.attachments)
	sizes := map[string]string{}
	errs := map[string]string{}
	for _, f := range files {
		sizes[f.Path], errs[f.Path] = byteCount(f.Size), f.Err
	}
	chips := []layout.Widget{func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: theme.PadSmall + 1, Right: 2}.Layout(gtx, u.area("create-pr:attachments", u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Uploaded to GitHub on Create:").Layout))
	}}
	for _, p := range w.attachments {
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
					fillRoundRectAt(gtx, r, theme.Bg, gtx.Dp(theme.Radius))
					u.strokes.rrect(gtx, r, gtx.Dp(theme.Radius), 1, border)
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Left: theme.Pad, Right: 2, Top: 1, Bottom: 1}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Rigid(u.area("create-pr:attachment:"+p, u.label(theme.FontMono, theme.TextSizeSmall, theme.Text, path.Base(p)).Layout)),
							hspace(theme.PadSmall+2),
							layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, ink, note).Layout),
							hspace(2),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.tipped(gtx, "tooltip:create-pr:attachment-remove:"+p, "Leave It Out", func(gtx layout.Context) layout.Dimensions {
									return u.iconButton(gtx, c, "create-pr:attachment-remove:"+p, u.icons.close, false, 22)
								})
							}),
						)
					})
				},
			)
		})
	}
	return layout.Inset{Top: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return flowRow(gtx, theme.PadSmall+2, theme.PadSmall+2, chips...)
	})
}

func byteCount(n int64) string {
	switch {
	case n <= 0:
		return ""
	case n < 1<<20:
		return fmt.Sprintf("%d KB", max(n>>10, 1))
	}
	return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
}
