package ui

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const (
	prWindowHeight unit.Dp = 900
	prWindowMargin unit.Dp = 24
	prTextInset    unit.Dp = 20
	prFactsWidth   unit.Dp = 288
	prOneColumn    unit.Dp = 760
	prDescHeight   unit.Dp = 300
	prBaseWidth    unit.Dp = 180
)

func prWindowWidth(gtx layout.Context) int {
	return gtx.Dp(prColumn) + 2*gtx.Dp(prTextInset) + 1 + gtx.Dp(prFactsWidth)
}

type prWindow struct {
	desc, offer, side, body widget.List
	hide                    widget.Clickable
	moreCommits             widget.Clickable
	allCommits              bool
}

func (d *dialogState) prWindowed() bool {
	return d.kind == dialogCreatePR && d.pr.info.Existing == 0
}

func (u *UI) pollPRDefaults() {
	d := u.dialog
	if d.kind != dialogCreatePR || u.pulls == nil {
		return
	}
	wt, ok := u.worktreeByID(d.target)
	if !ok {
		return
	}
	info, ok := u.pulls.CreatePRDefaults(wt.ID)
	if !ok {
		return
	}
	if !d.pr.loaded {
		u.fillCreatePR(&d.pr.prForm, wt, info)
	}
	d.pr.info.Reviewers, d.pr.info.Pushed, d.pr.info.Commits = info.Reviewers, info.Pushed, info.Commits
}

func (u *UI) pollShipPR() {
	d := u.dialog
	if d.kind != dialogCreatePR || d.pr.ship == nil {
		return
	}
	card, it, ok := u.shipPRRow(&d.pr.prForm)
	if !ok || !card.Open() {
		d.pr.ship = nil
		return
	}
	u.prShipRead(&d.pr.prForm, it)
}

func (u *UI) writeShipPR() {
	d := u.dialog
	if d.kind != dialogCreatePR || d.pr.ship == nil {
		return
	}
	if card, it, ok := u.shipPRRow(&d.pr.prForm); ok {
		u.prShipWrite(&d.pr.prForm, card, it)
	}
}

func (u *UI) createPRWindow(gtx layout.Context) layout.Dimensions {
	d := u.dialog
	margin := gtx.Dp(prWindowMargin)
	size := image.Pt(
		min(prWindowWidth(gtx), gtx.Constraints.Max.X-2*margin),
		min(gtx.Dp(prWindowHeight), gtx.Constraints.Max.Y-2*margin),
	)
	gtx.Constraints = layout.Exact(size)
	return u.surface(gtx, 6, u.area("dialog:"+d.id(), func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, &d.tag)
		wt, _ := u.worktreeByID(d.target)
		if u.prWindowEvents(gtx, wt) {
			return layout.Dimensions{Size: size}
		}
		defer u.writeShipPR()
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.prHeader(gtx, wt) }),
			layout.Rigid(prRule),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min = gtx.Constraints.Max
				if size.X < gtx.Dp(prOneColumn) {
					return u.prStacked(gtx, &d.pr.prForm, wt)
				}
				return u.prColumns(gtx, &d.pr.prForm, wt)
			}),
			layout.Rigid(prRule),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.prFooter(gtx, wt) }),
		)
	}))
}

func (u *UI) prWindowEvents(gtx layout.Context, wt core.Worktree) bool {
	d := u.dialog
	if _, done, ok := d.pr.run.poll(u, gtx); done && ok {
		d.pr.created = true
		u.closeDialog()
		return true
	}
	if d.pr.suggest == nil {
		d.pr.suggest = map[string]*widget.Clickable{}
	}
	for _, r := range d.pr.suggestions() {
		c, ok := d.pr.suggest[r]
		if !ok {
			c = &widget.Clickable{}
			d.pr.suggest[r] = c
		}
		if c.Clicked(gtx) {
			d.pr.addReviewers(r)
			delete(d.pr.filled, "reviewers")
		}
	}
	u.prDraftEvents(gtx, &d.pr.prForm, wt)
	going := d.pr.run.running()
	if d.pr.win.hide.Clicked(gtx) && !going {
		u.stashPRDialog(false)
		return true
	}
	if d.pr.reviewFiles.Clicked(gtx) && !going {
		u.stashPRDialog(false)
		u.sink.Push(core.OpenWorktree{ID: wt.ID})
		u.sink.Push(core.OpenBranchReview{WorktreeID: wt.ID})
		u.showToolWindow(twPulls)
		return true
	}
	if d.pr.commit.Clicked(gtx) && !going {
		u.stashPRDialog(true)
		u.sink.Push(core.OpenWorktree{ID: wt.ID})
		u.showToolWindow(twCommit)
		return true
	}
	return false
}

func (f *prForm) suggestions() []string {
	left := f.collaboratorsLeft()
	return left[:min(len(left), 6)]
}

func filled(w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		width := gtx.Constraints.Max.X
		gtx.Constraints.Min.X = 0
		dims := w(gtx)
		dims.Size.X = width
		return dims
	}
}

func prRule(gtx layout.Context) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, 1)
	fillRectAt(gtx, image.Rectangle{Max: size}, theme.Border)
	return layout.Dimensions{Size: size}
}

func (u *UI) prHeader(gtx layout.Context, wt core.Worktree) layout.Dimensions {
	d := u.dialog
	f := &d.pr.prForm
	return layout.Inset{Top: 16, Left: 20, Right: 16, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, filled(u.label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, d.title()).Layout)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.tipped(gtx, "tooltip:create-pr:hide", "Hide: everything typed is kept", func(gtx layout.Context) layout.Dimensions {
							return u.iconButton(gtx, &d.pr.win.hide, "btn:create-pr-hide", u.icons.hide, false, 22)
						})
					}),
				)
			}),
			vspace(6),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				note := ""
				if f.loaded && !f.info.Pushed {
					note = "Not on origin yet, it is pushed first."
				}
				return u.prRoute(gtx, f, wt, note)
			}),
		)
	})
}

func (u *UI) prRoute(gtx layout.Context, f *prForm, wt core.Worktree, note string) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return smallIcon(gtx, u.icons.branch, theme.IconInline) }),
		hspace(theme.PadSmall+2),
		layout.Rigid(u.area("create-pr:branch", u.label(theme.FontMono, theme.TextSize, theme.Text, wt.Branch).Layout)),
		hspace(theme.Pad),
		layout.Rigid(u.label(theme.FontUI, theme.TextSize, theme.TextFaint, "→").Layout),
		hspace(theme.Pad),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			w := gtx.Dp(prBaseWidth)
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
			return u.comboBox("create-pr-base", &f.base, "main")(gtx)
		}),
		hspace(theme.Pad+theme.PadSmall),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if note == "" {
				return layout.Dimensions{}
			}
			l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, note)
			l.MaxLines = 1
			return u.area("create-pr:not-pushed", l.Layout)(gtx)
		}),
	)
}

func (u *UI) prColumns(gtx layout.Context, f *prForm, wt core.Worktree) layout.Dimensions {
	side := gtx.Dp(prFactsWidth)
	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min = gtx.Constraints.Max
			return layout.Inset{Left: prTextInset, Right: prTextInset, Top: 12, Bottom: 16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.prText(gtx, f, wt, 0)
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			size := image.Pt(1, gtx.Constraints.Max.Y)
			fillRectAt(gtx, image.Rectangle{Max: size}, theme.Border)
			return layout.Dimensions{Size: size}
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = side, side
			w := &f.win
			w.side.Axis = layout.Vertical
			sections := u.prSections(f, wt)
			return layout.Inset{Left: 20, Right: 20}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layoutList(gtx, &w.side.List, len(sections), func(gtx layout.Context, i int) layout.Dimensions {
					in := layout.Inset{Top: 18}
					if i == 0 {
						in.Top = 16
					}
					if i == len(sections)-1 {
						in.Bottom = 16
					}
					return in.Layout(gtx, sections[i])
				})
			})
		}),
	)
}

func (u *UI) prStacked(gtx layout.Context, f *prForm, wt core.Worktree) layout.Dimensions {
	w := &f.win
	w.body.Axis = layout.Vertical
	sections := append([]layout.Widget{func(gtx layout.Context) layout.Dimensions {
		return u.prText(gtx, f, wt, gtx.Dp(prDescHeight))
	}}, u.prSections(f, wt)...)
	return u.materialList(gtx, &w.body, len(sections), func(gtx layout.Context, i int) layout.Dimensions {
		in := layout.Inset{Left: prTextInset, Right: prTextInset, Top: 18}
		if i == 0 {
			in.Top = 12
		}
		if i == len(sections)-1 {
			in.Bottom = 16
		}
		return in.Layout(gtx, sections[i])
	})
}

func (u *UI) prSections(f *prForm, wt core.Worktree) []layout.Widget {
	if f.ship != nil && f.ship.inTab {
		return u.prShipSections(f, wt)
	}
	return []layout.Widget{
		func(gtx layout.Context) layout.Dimensions { return u.prChanges(gtx, f, wt) },
		func(gtx layout.Context) layout.Dimensions { return u.prReviewers(gtx, f) },
		func(gtx layout.Context) layout.Dimensions { return u.prOptions(gtx, f, wt) },
	}
}

func (u *UI) prSection(gtx layout.Context, name string, content layout.Widget) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.label(theme.FontUIMedium, theme.TextSizeNote, theme.TextDim, name).Layout),
		vspace(theme.Pad),
		layout.Rigid(content),
	)
}

func (u *UI) prText(gtx layout.Context, f *prForm, wt core.Worktree, descH int) layout.Dimensions {
	caption := func(text string) layout.FlexChild {
		return layout.Rigid(u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, text).Layout)
	}
	desc := func(gtx layout.Context) layout.Dimensions { return u.prDescription(gtx, f) }
	descChild := layout.Flexed(1, desc)
	if descH > 0 {
		descChild = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y, gtx.Constraints.Max.Y = descH, descH
			return desc(gtx)
		})
	}
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.prSourceLine(gtx, f, wt) }),
		vspace(10),
		caption("Title"),
		vspace(4),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.prTitleField(gtx, f) }),
		vspace(12),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if f.ship == nil || !u.shipFieldNoteOpen(f.ship.ctx, core.RefOpenPR, "body") {
				return layout.Dimensions{}
			}
			return layout.Inset{Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.shipFieldNote(gtx, f.ship.ctx, core.RefOpenPR, "body")
			})
		}),
		descChild,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.prAttachments(gtx, f, wt) }),
	)
}

func (u *UI) prTitleField(gtx layout.Context, f *prForm) layout.Dimensions {
	border := theme.BorderLight
	if gtx.Source.Focused(&f.title) {
		border = theme.Accent
	}
	return u.inputBox(gtx, border, theme.Bg, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		if f.ship != nil {
			u.textField(&f.title, areaPane)
		}
		es := u.editor(&f.title, "Title")
		es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSize, theme.Text, theme.TextFaint, theme.TextSelection
		return u.area("field:pr-title", es.Layout)(gtx)
	})
}

func (u *UI) prDescription(gtx layout.Context, f *prForm) layout.Dimensions {
	const id = "create-pr-body"
	wp := &f.preview
	if wp.tabs[0].Clicked(gtx) {
		wp.preview = false
	}
	if wp.tabs[1].Clicked(gtx) {
		wp.preview = true
	}
	tab := func(i int, label string, on bool) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return wp.tabs[i].Layout(gtx, labelled(fmt.Sprintf("%s:%s", id, strings.ToLower(label)), func(gtx layout.Context) layout.Dimensions {
				c, f := theme.TextDim, theme.FontUI
				if on {
					c, f = theme.Text, theme.FontUIMedium
				}
				dims := layout.Inset{Right: theme.Pad + theme.PadSmall, Bottom: 3}.Layout(gtx, u.label(f, theme.TextSizeSmall, c, label).Layout)
				if on {
					fillRectAt(gtx, image.Rect(0, dims.Size.Y-2, dims.Size.X-gtx.Dp(theme.Pad+theme.PadSmall), dims.Size.Y), theme.Accent)
				}
				return dims
			}))
		})
	}
	f.typing = !wp.preview && gtx.Source.Focused(&f.body)
	mine := func(gtx layout.Context) layout.Dimensions {
		border := theme.BorderLight
		if f.typing {
			border = theme.Accent
		}
		return u.fieldFrame(gtx, border, func(gtx layout.Context) layout.Dimensions {
			if !wp.preview {
				return layout.Inset{Left: 10, Right: 10, Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min = gtx.Constraints.Max
					if f.ship != nil {
						u.textField(&f.body, areaPane)
					}
					es := u.editor(&f.body, "What changed and why")
					es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSize, theme.Text, theme.TextFaint, theme.TextSelection
					return u.area("field:pr-body", es.Layout)(gtx)
				})
			}
			text := f.body.Text()
			if strings.TrimSpace(text) == "" {
				return layout.UniformInset(theme.Pad+theme.PadSmall).Layout(gtx, u.label(theme.FontUI, theme.TextSize, theme.TextDim, "Nothing to preview").Layout)
			}
			list := &f.win.desc
			list.Axis = layout.Vertical
			in := layout.UniformInset(prCardPad - 1)
			in.Right -= material.Scrollbar(u.th.Theme, &list.Scrollbar).Width()
			return u.materialList(gtx, list, 1, func(gtx layout.Context, _ int) layout.Dimensions {
				return in.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.githubPreview(gtx, f.notePlace(), id+":preview", text)
				})
			})
		})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = 0
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Right: theme.Pad + theme.PadSmall + 2, Bottom: 3}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Description").Layout)
				}),
				tab(0, "Write", !wp.preview),
				tab(1, "Preview", wp.preview),
				layout.Flexed(1, layout.Spacer{}.Layout),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Markdown").Layout),
			)
		}),
		vspace(theme.PadSmall),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if f.ship != nil && f.ship.comparing {
				return u.prShipCompare(gtx, f)
			}
			offer := f.writer.offer
			if offer == nil || !f.writer.comparing {
				return mine(gtx)
			}
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Flexed(1, mine),
				hspace(theme.Pad),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return u.prOfferText(gtx, f, *offer) }),
			)
		}),
	)
}

func (u *UI) prOfferText(gtx layout.Context, f *prForm, offer core.PRDraft) layout.Dimensions {
	whose := "Yours, set aside"
	if offer.By != "" {
		whose = offer.By
	}
	list := &f.win.offer
	list.Axis = layout.Vertical
	return u.fieldFrame(gtx, theme.BorderLight, func(gtx layout.Context) layout.Dimensions {
		return u.area("create-pr:offer-text", func(gtx layout.Context) layout.Dimensions {
			return u.materialList(gtx, list, 1, func(gtx layout.Context, _ int) layout.Dimensions {
				return layout.UniformInset(prCardPad-1).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := u.label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, whose)
							l.MaxLines = 1
							return l.Layout(gtx)
						}),
						vspace(theme.PadSmall+2),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := u.label(theme.FontUIMedium, theme.TextSize, theme.Text, offer.Title)
							l.MaxLines = 0
							return l.Layout(gtx)
						}),
						vspace(theme.Pad),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if strings.TrimSpace(offer.Body) == "" {
								return layout.Dimensions{}
							}
							return u.markdown(gtx, "create-pr-offer:preview", offer.Body, nil)
						}),
					)
				})
			})
		})(gtx)
	})
}

func (u *UI) fieldFrame(gtx layout.Context, border color.NRGBA, w layout.Widget) layout.Dimensions {
	size := gtx.Constraints.Max
	gtx.Constraints.Min = size
	r := image.Rectangle{Max: size}
	fillRoundRectAt(gtx, r, theme.Bg, gtx.Dp(theme.Radius))
	u.strokes.rrect(gtx, r, gtx.Dp(theme.Radius), 1, border)
	defer clip.Rect(r.Inset(1)).Push(gtx.Ops).Pop()
	return layout.UniformInset(1).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = gtx.Constraints.Max
		w(gtx)
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})
}

func (u *UI) prChanges(gtx layout.Context, f *prForm, wt core.Worktree) layout.Dimensions {
	return u.prSection(gtx, "Changes", func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.prCounts(gtx, f, wt) })}
		if n := u.uncommitted(wt.ID); n > 0 {
			children = append(children, vspace(10), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.prWarning(gtx, "create-pr:uncommitted",
					plural(n, "uncommitted file stays", "uncommitted files stay")+" out of this pull request.",
					func(gtx layout.Context) layout.Dimensions {
						return u.button(gtx, &f.commit, "btn:create-pr-commit", "Commit…", false)
					})
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *UI) prCounts(gtx layout.Context, f *prForm, wt core.Worktree) layout.Dimensions {
	if u.branches == nil {
		return layout.Dimensions{}
	}
	bi, ok := u.branches.BranchInfo(wt.ID)
	switch {
	case !ok:
		return u.area("create-pr:reading", u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Reading the branch…").Layout)(gtx)
	case bi.IsBase:
		l := u.label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Nothing to compare: "+wt.Branch+" is the base itself.")
		l.MaxLines = 0
		return u.area("create-pr:nothing", l.Layout)(gtx)
	}
	summary := fmt.Sprintf("%s · %s", plural(bi.Commits, "commit", "commits"), plural(bi.Files, "file", "files"))
	reviewedText, reviewedColour := "Not reviewed yet", theme.TextDim
	if reviewed, total, ok := u.branchReviewed(wt); ok && reviewed > 0 {
		reviewedText, reviewedColour = fmt.Sprintf("%d of %d files reviewed", reviewed, total), theme.PROpen
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, filled(u.area("create-pr:files", u.label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, summary).Layout))),
				layout.Rigid(u.stats(bi.Added, bi.Deleted)),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.prCommits(gtx, f, f.info.Commits) }),
		vspace(10),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, filled(u.area("create-pr:reviewed", u.label(theme.FontUI, theme.TextSizeNote, reviewedColour, reviewedText).Layout))),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.button(gtx, &f.reviewFiles, "btn:create-pr-review", "Review Files…", false)
				}),
			)
		}),
	)
}

const prCommitsShown = 4

func (u *UI) prCommits(gtx layout.Context, f *prForm, subjects []string) layout.Dimensions {
	w := &f.win
	if len(subjects) == 0 {
		return layout.Dimensions{}
	}
	if w.moreCommits.Clicked(gtx) {
		w.allCommits = true
	}
	shown := len(subjects)
	if !w.allCommits {
		shown = min(shown, prCommitsShown)
	}
	children := []layout.FlexChild{vspace(theme.PadSmall + 2)}
	for i := range shown {
		subject := subjects[len(subjects)-1-i]
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return smallIconColour(gtx, u.icons.todo, theme.IconChevron, theme.TextFaint)
					}),
					hspace(theme.PadSmall+2),
					layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSizeNote, theme.Text, subject)
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
				)
			})
		}))
	}
	if rest := len(subjects) - shown; rest > 0 {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 2, Left: theme.Pad*2 + 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.link(gtx, &w.moreCommits, "create-pr:more-commits", fmt.Sprintf("and %d more", rest))
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *UI) prWarning(gtx layout.Context, id, text string, action layout.Widget) layout.Dimensions {
	return u.box(gtx, theme.Batch, theme.WarnTint, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.label(theme.FontUI, theme.TextSizeNote, theme.Text, text)
				l.MaxLines = 0
				return u.area(id, l.Layout)(gtx)
			}),
			vspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = 0
				return action(gtx)
			}),
		)
	})
}

func (u *UI) prOptions(gtx layout.Context, f *prForm, wt core.Worktree) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.checkbox("checkbox:pr-draft", &f.draft, "Create as draft")),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.stackRow(gtx, f, wt.ID) }),
	)
}

func (d *dialogState) prCreateLabel() string { return d.pr.createLabel() }

func (u *UI) prBlocked() string { return u.dialog.pr.blocked() }

func (f *prForm) titleReturn(gtx layout.Context) {
	if !f.preview.preview {
		gtx.Execute(key.FocusCmd{Tag: &f.body})
	}
}

func (u *UI) prCreateChord(gtx layout.Context) bool {
	d := u.dialog
	var filters []event.Filter
	for _, t := range append(d.focusTargets(), event.Tag(&d.tag)) {
		filters = append(filters, key.Filter{Focus: t, Name: key.NameReturn, Required: key.ModShortcut})
	}
	pressed := false
	for {
		ev, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			pressed = true
		}
	}
	return pressed
}

func (u *UI) prStopCreate() bool {
	d := u.dialog
	if !d.prWindowed() || !d.pr.run.running() || u.pulls == nil || !u.pulls.CreatePRStoppable(d.target) {
		return false
	}
	u.sink.Push(core.CancelCreatePR{WorktreeID: d.target})
	return true
}

func (u *UI) prSteps(gtx layout.Context, steps []core.ProgressStep) layout.Dimensions {
	children := make([]layout.FlexChild, 0, 2*len(steps))
	for i, s := range steps {
		if i > 0 {
			children = append(children, hspace(theme.Pad*2))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.area("create-pr:step:"+s.Kind+":"+stepStateName(s.State), func(gtx layout.Context) layout.Dimensions {
				mark, ink := "○", theme.TextFaint
				switch s.State {
				case core.StepNow:
					ink = theme.Text
					u.wakeAt(u.now.Add(time.Second))
				case core.StepDone:
					mark, ink = "✓", theme.Text
				case core.StepFailed:
					mark, ink = "✕", theme.Danger
				}
				markInk := ink
				switch s.State {
				case core.StepNow:
					markInk = theme.StatusColor(core.Working)
				case core.StepDone:
					markInk = theme.StatusColor(core.Done)
				}
				markW := func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(loaderSmall.box)
					if s.State == core.StepNow {
						return u.loader(markInk, loaderSmall)(gtx)
					}
					return u.label(theme.FontUI, theme.TextSizeSmall, markInk, mark).Layout(gtx)
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(markW),
					hspace(theme.PadSmall+2),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.label(theme.FontUI, theme.TextSizeNote, ink, s.Name)
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if s.Start.IsZero() {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: theme.PadSmall + 2}.Layout(gtx, u.label(theme.FontMono, theme.TextSizeSmall, theme.TextDim, stepTime(s.Took(gtx.Now))).Layout)
					}),
				)
			})(gtx)
		}))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

func (u *UI) prFooterNote(gtx layout.Context, wt core.Worktree) layout.Dimensions {
	d := u.dialog
	say := func(id string, ink color.NRGBA, s string) layout.Dimensions {
		l := u.label(theme.FontUI, theme.TextSizeNote, ink, s)
		l.MaxLines = 2
		return u.area(id, l.Layout)(gtx)
	}
	switch {
	case d.pr.run.running():
		if u.pulls == nil {
			return layout.Dimensions{}
		}
		return u.prSteps(gtx, u.pulls.CreatePRSteps(wt.ID))
	case d.pr.run.refused:
		switch reason := strings.TrimSpace(d.pr.run.reason); reason {
		case core.PRCreateCancelled:
			return say("create-pr:refused", theme.TextDim, "Not created: you stopped it.")
		case "":
			return say("create-pr:refused", theme.Danger, "Not created.")
		default:
			return say("create-pr:refused", theme.Danger, "Not created: "+strings.TrimRight(reason, ".")+".")
		}
	}
	if why := u.prBlocked(); why != "" {
		return say("create-pr:why", theme.TextDim, why)
	}
	chord := keymap.Chord{Mods: key.ModShortcut, Name: key.NameReturn}.String()
	return u.area("create-pr:keys", u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, chord+" "+d.prCreateLabel()).Layout)(gtx)
}

func (u *UI) prFooter(gtx layout.Context, wt core.Worktree) layout.Dimensions {
	d := u.dialog
	label := d.prCreateLabel()
	running := d.pr.run.running()
	return layout.Inset{Left: 20, Right: 16, Top: 10, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, filled(func(gtx layout.Context) layout.Dimensions { return u.prFooterNote(gtx, wt) })),
			hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if running && (u.pulls == nil || !u.pulls.CreatePRStoppable(wt.ID)) {
					return u.disabledButton(gtx, "btn:cancel", "Cancel", "Sent to GitHub already: nothing is left to stop")
				}
				return u.button(gtx, &d.cancel, "btn:cancel", "Cancel", false)
			}),
			hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				switch {
				case running:
					return u.busyButton(gtx, &d.ok, "btn:ok", label, true, true)
				case u.prBlocked() != "":
					return u.disabledButton(gtx, "btn:ok", label, upperFirst(u.prBlocked()))
				}
				return u.button(gtx, &d.ok, "btn:ok", label, true)
			}),
		)
	})
}
