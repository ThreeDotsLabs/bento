package shipview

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
	"github.com/ThreeDotsLabs/bento/internal/forge"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type SubmitReview struct {
	wt     core.ID
	number int
	Kind   core.PRActionKind
	anchor image.Point

	Editor            widget.Editor
	kinds             [3]widget.Clickable
	cancel, submit    widget.Clickable
	Run               uiview.ActionRun
	preview           uiview.WritePreview
	focused, disabled bool
	sent              bool
}

func (u *ShipView) KeepReview(r *SubmitReview) {
	key := u.State().PRKeyOf(r.wt, r.number)
	text := r.Editor.Text()
	kept := u.ShipGithubDrafts()
	if r.sent || strings.TrimSpace(text) == "" {
		delete(kept.Reviews, key)
		return
	}
	if kept.Reviews == nil {
		kept.Reviews = map[core.PRKey]uiview.ReviewDraft{}
	}
	kept.Reviews[key] = uiview.ReviewDraft{Text: text, Kind: r.Kind}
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

const requestChangesFree = "On GitLab Free this doesn't block the merge."

func pendingComments(d forge.Detail) int {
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

func (u *ShipView) SubmitReviewButton(gtx layout.Context, c *widget.Clickable, id string, wt core.ID, d forge.Detail) layout.Dimensions {
	if c.Clicked(gtx) {
		r := &SubmitReview{wt: wt, number: d.PR.Number, Kind: core.PRSubmitComment, anchor: u.LastPress()}
		if kept, ok := u.ShipGithubDrafts().Reviews[u.State().PRKeyOf(wt, d.PR.Number)]; ok {
			r.Kind = kept.Kind
			kit.SetEditorText(&r.Editor, kept.Text)
		}
		u.OpenSubmitReview(r)
	}
	label := "Submit review"
	if n := pendingComments(d); n > 0 {
		label = "Submit review · " + kit.Plural(n, "comment", "comments")
	}
	return u.ButtonWith(gtx, c, id, kit.ButtonGitHub, kit.ButtonRegular, func(ink color.NRGBA) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSize, ink, label).Layout),
				kit.Hspace(theme.PadSmall),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.SmallIconColour(gtx, u.Icons().Dropdown, theme.IconInline, ink)
				}),
			)
		}
	})
}

func (u *ShipView) LayoutSubmitReview(gtx layout.Context) {
	r := u.OpenSubmitReviewOf()
	if r == nil {
		return
	}
	d, _ := u.Pulls().PRDetail(r.wt, r.number)
	w := u.WordsOf(r.wt)
	running, done, ok := r.Run.Poll(u.RunHost(), gtx)
	if done && ok {
		r.sent = true
		u.ClosePopup()
		return
	}
	running = running || r.Run.Running()
	if !r.focused {
		r.focused = true
		gtx.Execute(key.FocusCmd{Tag: &r.Editor})
	}
	body := strings.TrimSpace(r.Editor.Text())
	r.disabled = body == "" && r.Kind != core.PRApprove && pendingComments(d) == 0
	send := func() {
		if running || r.disabled {
			return
		}
		r.Run.Start(u.RunHost(), gtx, core.PRAction{WorktreeID: r.wt, Number: r.number, Kind: r.Kind, Body: body, Files: r.preview.FilesIn(body)})
		running = true
	}
	for {
		ev, ok := gtx.Event(
			key.Filter{Focus: &r.Editor, Name: key.NameReturn, Required: keymap.Shortcut()},
			key.Filter{Focus: &r.Editor, Name: key.NameEscape},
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
				u.ClosePopup()
				return
			}
			continue
		}
		send()
	}
	for i := range r.kinds {
		if r.kinds[i].Clicked(gtx) && !running {
			r.Kind = reviewKinds[i].kind
		}
	}
	chosen := -1
	for i, k := range reviewKinds {
		if k.kind == r.Kind {
			chosen = i
		}
	}
	u.ChoicesIn(gtx, r.kinds[:], chosen, kit.ArrowChooses)
	if r.cancel.Clicked(gtx) && !running {
		u.ClosePopup()
		return
	}
	if r.submit.Clicked(gtx) {
		send()
	}
	r.Editor.ReadOnly = running
	width := 440
	right := max(gtx.Dp(theme.Pad), u.WinSize.X-r.anchor.X-gtx.Dp(60))
	inset := layout.Inset{Top: unit.Dp(float32(r.anchor.Y+gtx.Dp(18)) / gtx.Metric.PxPerDp), Right: unit.Dp(float32(right) / gtx.Metric.PxPerDp)}
	side := layout.NE
	if r.anchor.Y > u.WinSize.Y/2 {
		inset.Top, inset.Bottom = 0, unit.Dp(float32(u.WinSize.Y-r.anchor.Y+gtx.Dp(18))/gtx.Metric.PxPerDp)
		side = layout.SE
	}
	u.OverlayAt(gtx, side, inset, width, uiview.PopupIDs[uiview.PopupSubmitReview], func(gtx layout.Context) layout.Dimensions {
		return layout.UniformInset(theme.Pad*2).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Flexed(1, u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, "Finish your review").Layout),
						layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Esc").Layout),
					)
				}),
				kit.Vspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					u.GithubPaste(gtx, &r.Editor, &r.preview)
					return u.WriteOrPreview(gtx, "submit-review", &r.preview, r.Editor.Text(), func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.Y = gtx.Dp(96)
						gtx.Constraints.Max.Y = gtx.Dp(200)
						border := theme.BorderLight
						if gtx.Source.Focused(&r.Editor) {
							border = theme.Accent
						}
						return u.Box(gtx, border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							es := u.Editor(&r.Editor, "Leave a comment")
							es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSize, theme.Text, theme.TextFaint, theme.TextSelection
							return u.Area("field:submit-review", es.Layout)(gtx)
						})
					}, u.linksOf(r.wt))
				}),
				kit.Vspace(theme.Pad),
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
				if k.kind == core.PRRequestChanges && !uiview.OnGitHub(w) {
					desc += " " + requestChangesFree
				}
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.radioRow(gtx, &r.kinds[i], "review-kind:"+k.id, k.label, desc, r.Kind == k.kind)
				}))
			}
			var load kit.Load
			if running {
				load = kit.Load{What: w.Site + " is submitting your review of " + w.Ref(r.number), Op: "pr/review", Since: r.Run.Since()}
			}
			children = append(children,
				kit.Vspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.UnderLoad(gtx, "submit-review-wait", load, layout.Inset{}, func(gtx layout.Context) layout.Dimensions {
						return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
							layout.Flexed(1, u.FootRoom("submit-review")),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								return u.Button(gtx, &r.cancel, "btn:submit-review-cancel", "Cancel", false)
							}),
							kit.Hspace(theme.Pad),
							layout.Rigid(func(gtx layout.Context) layout.Dimensions {
								if r.disabled {
									return u.DisabledButton(gtx, "btn:submit-review-ok", keymap.Spell("Submit review ⌘↩"), "Write a summary first — "+w.Site+" requires a summary or inline comments for Comment and Request changes")
								}
								return u.BusyButton(gtx, &r.submit, "btn:submit-review-ok", keymap.Spell("Submit review ⌘↩"), true, running)
							}),
						)
					})
				}),
			)
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})
	})
}

func (u *ShipView) radioRow(gtx layout.Context, c *widget.Clickable, id, label, description string, on bool) layout.Dimensions {
	return c.Layout(gtx, u.Area(id, func(gtx layout.Context) layout.Dimensions {
		return layout.Inset{Top: 4, Bottom: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Top: 2, Right: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.Ringed(gtx, c, kit.RingPill, func(gtx layout.Context) layout.Dimensions { return u.RadioDot(gtx, on) })
					})
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(u.Label(theme.FontUIBold, theme.TextSize, theme.Text, label).Layout),
						layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, description).Layout),
					)
				}),
			)
		})
	}))
}
