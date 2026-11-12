package ui

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/github"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type submitReview struct {
	wt     core.ID
	number int
	kind   core.PRActionKind
	anchor image.Point

	editor            widget.Editor
	kinds             [3]widget.Clickable
	cancel, submit    widget.Clickable
	run               actionRun
	preview           writePreview
	focused, disabled bool
	sent              bool
}

type githubDrafts struct {
	reviews map[core.PRKey]reviewDraft
	prs     map[prTextKey]prText
}

type reviewDraft struct {
	text string
	kind core.PRActionKind
}

func (u *UI) keepReview(r *submitReview) {
	key := u.state.PRKeyOf(r.wt, r.number)
	text := r.editor.Text()
	if r.sent || strings.TrimSpace(text) == "" {
		delete(u.review.kept.reviews, key)
		return
	}
	if u.review.kept.reviews == nil {
		u.review.kept.reviews = map[core.PRKey]reviewDraft{}
	}
	u.review.kept.reviews[key] = reviewDraft{text: text, kind: r.kind}
}

var reviewKinds = []struct {
	kind        core.PRActionKind
	id, label   string
	description string
}{
	{core.PRSubmitComment, "comment", "Comment", "Submit general feedback without explicit approval."},
	{core.PRApprove, "approve", "Approve", "Submit feedback and approve merging these changes into %s."},
	{core.PRRequestChanges, "request-changes", "Request changes", "Submit feedback suggesting changes."},
}

func pendingComments(d github.Detail) int {
	n := 0
	for _, t := range d.Threads {
		for _, c := range t.Comments {
			if c.Pending {
				n++
			}
		}
	}
	return n
}

func (u *UI) submitReviewButton(gtx layout.Context, c *widget.Clickable, id string, wt core.ID, d github.Detail) layout.Dimensions {
	if c.Clicked(gtx) {
		r := &submitReview{wt: wt, number: d.PR.Number, kind: core.PRSubmitComment, anchor: u.lastPress}
		if kept, ok := u.review.kept.reviews[u.state.PRKeyOf(wt, d.PR.Number)]; ok {
			r.kind = kept.kind
			setEditorText(&r.editor, kept.text)
		}
		u.popup = popupState{kind: popupSubmitReview, review: r}
	}
	label := "Submit review"
	if n := pendingComments(d); n > 0 {
		label = "Submit review · " + plural(n, "comment", "comments")
	}
	return u.buttonWith(gtx, c, id, buttonGitHub, buttonRegular, func(ink color.NRGBA) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.label(theme.FontUIMedium, theme.TextSize, ink, label).Layout),
				hspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return smallIconColour(gtx, u.icons.dropdown, theme.IconInline, ink)
				}),
			)
		}
	})
}

func (u *UI) layoutSubmitReview(gtx layout.Context) {
	r := u.popup.review
	if r == nil {
		return
	}
	d, _ := u.pulls.PRDetail(r.wt, r.number)
	running, done, ok := r.run.poll(u, gtx)
	if done && ok {
		r.sent = true
		u.closePopup()
		return
	}
	running = running || r.run.running()
	if !r.focused {
		r.focused = true
		gtx.Execute(key.FocusCmd{Tag: &r.editor})
	}
	body := strings.TrimSpace(r.editor.Text())
	r.disabled = body == "" && r.kind != core.PRApprove && pendingComments(d) == 0
	send := func() {
		if running || r.disabled {
			return
		}
		r.run.start(u, gtx, core.PRAction{WorktreeID: r.wt, Number: r.number, Kind: r.kind, Body: body})
		running = true
	}
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &r.editor, Name: key.NameReturn, Required: key.ModCommand},
			key.Filter{Focus: &r.editor, Name: key.NameEscape},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}
		if e.Name == key.NameEscape {
			if !running {
				u.closePopup()
				return
			}
			continue
		}
		send()
	}
	for i := range r.kinds {
		if r.kinds[i].Clicked(gtx) && !running {
			r.kind = reviewKinds[i].kind
		}
	}
	if r.cancel.Clicked(gtx) && !running {
		u.closePopup()
		return
	}
	if r.submit.Clicked(gtx) {
		send()
	}
	r.editor.ReadOnly = running
	width := 440
	right := max(gtx.Dp(theme.Pad), u.winSize.X-r.anchor.X-gtx.Dp(60))
	inset := layout.Inset{Top: unit.Dp(float32(r.anchor.Y+gtx.Dp(18)) / gtx.Metric.PxPerDp), Right: unit.Dp(float32(right) / gtx.Metric.PxPerDp)}
	u.overlayAt(gtx, layout.NE, inset, width, popupIDs[popupSubmitReview], func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(theme.Pad*2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, u.label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, "Finish your review").Layout),
						layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Esc").Layout),
					)
				}),
				vspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.writeOrPreview(gtx, "submit-review", &r.preview, r.editor.Text(), func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.Y = gtx.Dp(96)
						gtx.Constraints.Max.Y = gtx.Dp(200)
						border := theme.BorderLight
						if gtx.Source.Focused(&r.editor) {
							border = theme.Accent
						}
						return u.box(gtx, border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							es := u.editor(&r.editor, "Leave a comment")
							es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSize, theme.Text, theme.TextFaint, theme.TextSelection
							return u.area("field:submit-review", es.Layout)(gtx)
						})
					})
				}),
				vspace(theme.Pad),
			}
			for i, k := range reviewKinds {
				desc := k.description
				if strings.Contains(desc, "%s") {
					base := d.PR.BaseRef
					if base == "" {
						base = "the base branch"
					}
					desc = fmt.Sprintf(desc, base)
				}
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.radioRow(gtx, &r.kinds[i], "review-kind:"+k.id, k.label, desc, r.kind == k.kind)
				}))
			}
			children = append(children,
				vspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, layout.Spacer{}.Layout),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return u.button(gtx, &r.cancel, "btn:submit-review-cancel", "Cancel", false)
						}),
						hspace(theme.Pad),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if r.disabled {
								return u.disabledButton(gtx, "btn:submit-review-ok", "Submit review ⌘↩", "Write a summary first: GitHub takes Comment and Request changes only with words or pending comments")
							}
							return u.busyButton(gtx, &r.submit, "btn:submit-review-ok", "Submit review ⌘↩", true, running)
						}),
					)
				}),
			)
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	})
}

func (u *UI) radioRow(gtx layout.Context, c *widget.Clickable, id, label, description string, on bool) layout.Dimensions {
	return c.Layout(gtx, u.area(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 2, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.radioDot(gtx, on)
					})
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(u.label(theme.FontUIBold, theme.TextSize, theme.Text, label).Layout),
						layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, description).Layout),
					)
				}),
			)
		})
	}))
}
