package shipview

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
	"github.com/ThreeDotsLabs/bento/internal/ui/asksheet"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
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

func (u *ShipView) PollPRDefaults() {
	pr := u.ShipPRDialog()
	if u.ShipDialogKind() != uiview.DialogCreatePR || u.Pulls() == nil {
		return
	}
	wt, ok := u.WorktreeByID(u.ShipDialogTarget())
	if !ok {
		return
	}
	info, ok := u.Pulls().CreatePRDefaults(wt.ID)
	if !ok {
		return
	}
	if !pr.Loaded {
		u.FillCreatePR(&pr.PrForm, wt, info)
	}
	pr.Info.Reviewers, pr.Info.Pushed, pr.Info.Commits = info.Reviewers, info.Pushed, info.Commits
}

func (u *ShipView) PollShipPR() {
	pr := u.ShipPRDialog()
	if u.ShipDialogKind() != uiview.DialogCreatePR || pr.Ship == nil {
		return
	}
	card, it, ok := u.shipPRRow(&pr.PrForm)
	if !ok || !card.Open() {
		pr.Ship = nil
		return
	}
	u.prShipRead(&pr.PrForm, it)
}

func (u *ShipView) writeShipPR() {
	pr := u.ShipPRDialog()
	if u.ShipDialogKind() != uiview.DialogCreatePR || pr.Ship == nil {
		return
	}
	if card, it, ok := u.shipPRRow(&pr.PrForm); ok {
		u.prShipWrite(&pr.PrForm, card, it)
	}
}

func (u *ShipView) CreatePRWindow(gtx layout.Context) layout.Dimensions {
	pr := u.ShipPRDialog()
	id, tag, target := u.ShipDialogID(), u.ShipDialogTag(), u.ShipDialogTarget()
	margin := gtx.Dp(prWindowMargin)
	size := image.Pt(
		min(prWindowWidth(gtx), gtx.Constraints.Max.X-2*margin),
		min(gtx.Dp(prWindowHeight), gtx.Constraints.Max.Y-2*margin),
	)
	gtx.Constraints = layout.Exact(size)
	return u.Surface(gtx, 6, u.Area("dialog:"+id, func(gtx layout.Context) layout.Dimensions {
		defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
		event.Op(gtx.Ops, tag)
		wt, _ := u.WorktreeByID(target)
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
					return u.prStacked(gtx, &pr.PrForm, wt)
				}
				return u.prColumns(gtx, &pr.PrForm, wt)
			}),
			layout.Rigid(prRule),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.prFooter(gtx, wt) }),
		)
	}))
}

func (u *ShipView) prWindowEvents(gtx layout.Context, wt core.Worktree) bool {
	pr := u.ShipPRDialog()
	if _, done, ok := pr.Run.Poll(u.RunHost(), gtx); done && ok {
		pr.Created = true
		u.CloseDialog()
		return true
	}
	if pr.suggest == nil {
		pr.suggest = map[string]*widget.Clickable{}
	}
	for _, r := range pr.suggestions() {
		c, ok := pr.suggest[r]
		if !ok {
			c = &widget.Clickable{}
			pr.suggest[r] = c
		}
		if c.Clicked(gtx) {
			pr.addReviewers(r)
			delete(pr.filled, "reviewers")
		}
	}
	u.prDraftEvents(gtx, &pr.PrForm, wt)
	going := pr.Run.Running()
	if pr.win.hide.Clicked(gtx) && !going {
		u.StashPRDialog(false)
		return true
	}
	if n := u.prThere(wt); pr.OpenPR.Clicked(gtx) && n > 0 {
		u.StashPRDialog(false)
		u.Sink().Push(core.OpenPR{WorktreeID: wt.ID, Number: n})
		return true
	}
	if pr.reviewFiles.Clicked(gtx) && !going {
		u.StashPRDialog(false)
		u.Sink().Push(core.OpenWorktree{ID: wt.ID})
		u.Sink().Push(core.OpenBranchReview{WorktreeID: wt.ID})
		u.ShowToolWindow(uiview.TwBranch)
		return true
	}
	if pr.commit.Clicked(gtx) && !going {
		u.StashPRDialog(true)
		u.Sink().Push(core.OpenWorktree{ID: wt.ID})
		u.ShowToolWindow(uiview.TwCommit)
		return true
	}
	return false
}

func (f *PrForm) suggestions() []string {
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
	kit.FillRectAt(gtx, image.Rectangle{Max: size}, theme.Border)
	return layout.Dimensions{Size: size}
}

func (u *ShipView) prHeader(gtx layout.Context, wt core.Worktree) layout.Dimensions {
	pr := u.ShipPRDialog()
	f := &pr.PrForm
	return layout.Inset{Top: 16, Left: 20, Right: 20, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, filled(u.Label(theme.FontUIBold, theme.TextSizeTitle, theme.Text, u.ShipDialogTitle()).Layout)),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.IconButton(gtx, &pr.win.hide, "btn:create-pr-hide", u.Icons().Hide, false, 22)
					}),
				)
			}),
			kit.Vspace(6),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				note := ""
				if f.Loaded && !f.Info.Pushed {
					note = "Not on origin yet, it is pushed first."
				}
				return u.prRoute(gtx, f, wt, note)
			}),
		)
	})
}

func (u *ShipView) prRoute(gtx layout.Context, f *PrForm, wt core.Worktree, note string) layout.Dimensions {
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return uiview.SmallIcon(gtx, u.Icons().Branch, theme.IconInline)
		}),
		kit.Hspace(theme.PadSmall+2),
		layout.Rigid(u.Area("create-pr:branch", u.Label(theme.FontMono, theme.TextSize, theme.Text, wt.Branch).Layout)),
		kit.Hspace(theme.Pad),
		layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.TextFaint, "→").Layout),
		kit.Hspace(theme.Pad),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			w := gtx.Dp(prBaseWidth)
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
			return u.ComboBox("create-pr-base", &f.Base, "main")(gtx)
		}),
		kit.Hspace(theme.Pad+theme.PadSmall),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if note == "" {
				return layout.Dimensions{}
			}
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, note)
			l.MaxLines = 1
			return u.Area("create-pr:not-pushed", l.Layout)(gtx)
		}),
	)
}

func (u *ShipView) prColumns(gtx layout.Context, f *PrForm, wt core.Worktree) layout.Dimensions {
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
			kit.FillRectAt(gtx, image.Rectangle{Max: size}, theme.Border)
			return layout.Dimensions{Size: size}
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = side, side
			w := &f.win
			w.side.Axis = layout.Vertical
			sections := u.prSections(f, wt)
			return layout.Inset{Left: 20, Right: 20}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return kit.LayoutList(gtx, &w.side.List, len(sections), func(gtx layout.Context, i int) layout.Dimensions {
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

func (u *ShipView) prStacked(gtx layout.Context, f *PrForm, wt core.Worktree) layout.Dimensions {
	w := &f.win
	w.body.Axis = layout.Vertical
	sections := append([]layout.Widget{func(gtx layout.Context) layout.Dimensions {
		return u.prText(gtx, f, wt, gtx.Dp(prDescHeight))
	}}, u.prSections(f, wt)...)
	return u.MaterialList(gtx, &w.body, len(sections), func(gtx layout.Context, i int) layout.Dimensions {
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

func (u *ShipView) prSections(f *PrForm, wt core.Worktree) []layout.Widget {
	if f.Ship != nil && f.Ship.inTab {
		return u.prShipSections(f, wt)
	}
	return []layout.Widget{
		func(gtx layout.Context) layout.Dimensions { return u.prChanges(gtx, f, wt) },
		func(gtx layout.Context) layout.Dimensions { return u.prReviewers(gtx, f) },
		func(gtx layout.Context) layout.Dimensions { return u.prOptions(gtx, f, wt) },
	}
}

func (u *ShipView) prSection(gtx layout.Context, name string, content layout.Widget) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.TextDim, name).Layout),
		kit.Vspace(theme.Pad),
		layout.Rigid(content),
	)
}

func (u *ShipView) prText(gtx layout.Context, f *PrForm, wt core.Worktree, descH int) layout.Dimensions {
	caption := func(text string) layout.FlexChild {
		return layout.Rigid(u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, text).Layout)
	}
	desc := func(gtx layout.Context) layout.Dimensions { return u.prDescription(gtx, f, wt) }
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
		kit.Vspace(10),
		caption("Title"),
		kit.Vspace(4),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.prTitleField(gtx, f) }),
		kit.Vspace(12),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if f.Ship == nil || !u.ShipFieldNoteOpen(f.Ship.ctx, core.RefOpenPR, "body") {
				return layout.Dimensions{}
			}
			return layout.Inset{Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.ShipFieldNote(gtx, f.Ship.ctx, core.RefOpenPR, "body")
			})
		}),
		descChild,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.prAttachments(gtx, f, wt) }),
	)
}

func (u *ShipView) prTitleField(gtx layout.Context, f *PrForm) layout.Dimensions {
	border := theme.BorderLight
	if gtx.Source.Focused(&f.Title) {
		border = theme.Accent
	}
	return u.InputBox(gtx, border, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		if f.Ship != nil {
			u.TextField(&f.Title, uiview.AreaPane)
		}
		es := u.Editor(&f.Title, "Title")
		es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSize, theme.Text, theme.TextFaint, theme.TextSelection
		return u.Area("field:pr-title", es.Layout)(gtx)
	})
}

func (u *ShipView) prDescription(gtx layout.Context, f *PrForm, wt core.Worktree) layout.Dimensions {
	const id = "create-pr-body"
	wp := &f.Preview
	if wp.Tabs[0].Clicked(gtx) {
		wp.Preview = false
	}
	if wp.Tabs[1].Clicked(gtx) {
		wp.Preview = true
	}
	u.ChoicesIn(gtx, wp.Tabs[:], kit.ChosenOf(!wp.Preview, wp.Preview), kit.ArrowChooses)
	tab := func(i int, label string, on bool) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return wp.Tabs[i].Layout(gtx, kit.Labelled(fmt.Sprintf("%s:%s", id, strings.ToLower(label)), func(gtx layout.Context) layout.Dimensions {
				c, f := theme.TextDim, theme.FontUI
				if on {
					c, f = theme.Text, theme.FontUIMedium
				}
				dims := layout.Inset{Right: theme.Pad + theme.PadSmall, Bottom: 3}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.RingedLine(gtx, &wp.Tabs[i], u.Label(f, theme.TextSizeSmall, c, label).Layout)
				})
				if on {
					kit.FillRectAt(gtx, image.Rect(0, dims.Size.Y-2, dims.Size.X-gtx.Dp(theme.Pad+theme.PadSmall), dims.Size.Y), theme.Accent)
				}
				return dims
			}))
		})
	}
	f.typing = !wp.Preview && gtx.Source.Focused(&f.Body)
	mine := func(gtx layout.Context) layout.Dimensions {
		border := theme.BorderLight
		if f.typing {
			border = theme.Accent
		}
		return u.FieldFrame(gtx, border, func(gtx layout.Context) layout.Dimensions {
			if !wp.Preview {
				return layout.Inset{Left: 10, Right: 10, Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min = gtx.Constraints.Max
					if f.Ship != nil {
						u.TextField(&f.Body, uiview.AreaPane)
					}
					es := u.Editor(&f.Body, "What changed and why")
					es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSize, theme.Text, theme.TextFaint, theme.TextSelection
					return u.Area("field:pr-body", es.Layout)(gtx)
				})
			}
			text := f.Body.Text()
			if strings.TrimSpace(text) == "" {
				return layout.UniformInset(theme.Pad+theme.PadSmall).Layout(gtx, u.Label(theme.FontUI, theme.TextSize, theme.TextDim, "Nothing to preview").Layout)
			}
			list := &f.win.desc
			list.Axis = layout.Vertical
			in := layout.UniformInset(prCardPad - 1)
			in.Right -= material.Scrollbar(u.Th.Theme, &list.Scrollbar).Width()
			return u.MaterialList(gtx, list, 1, func(gtx layout.Context, _ int) layout.Dimensions {
				return in.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.GithubPreview(gtx, f.notePlace(), id+":preview", text, u.LinksIn(wt))
				})
			})
		})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = 0
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return layout.Inset{Right: theme.Pad + theme.PadSmall + 2, Bottom: 3}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Description").Layout)
				}),
				tab(0, "Write", !wp.Preview),
				tab(1, "Preview", wp.Preview),
				layout.Flexed(1, layout.Spacer{}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					if !wp.Preview {
						return layout.Dimensions{}
					}
					return u.NoteOnSelectionLink(gtx, f.notePlace(), id+":preview")
				}),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Markdown").Layout),
			)
		}),
		kit.Vspace(theme.PadSmall),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if f.Ship != nil && f.Ship.comparing {
				return u.prShipCompare(gtx, f)
			}
			offer := f.Writer.offer
			if offer == nil || !f.Writer.comparing {
				return mine(gtx)
			}
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Flexed(1, mine),
				kit.Hspace(theme.Pad),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return u.prOfferText(gtx, f, *offer, wt) }),
			)
		}),
	)
}

func (u *ShipView) prOfferText(gtx layout.Context, f *PrForm, offer core.PRDraft, wt core.Worktree) layout.Dimensions {
	whose := "Yours, set aside"
	if offer.By != "" {
		whose = offer.By
	}
	list := &f.win.offer
	list.Axis = layout.Vertical
	return u.FieldFrame(gtx, theme.BorderLight, func(gtx layout.Context) layout.Dimensions {
		return u.Area("create-pr:offer-text", func(gtx layout.Context) layout.Dimensions {
			return u.MaterialList(gtx, list, 1, func(gtx layout.Context, _ int) layout.Dimensions {
				return layout.UniformInset(prCardPad-1).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := u.Label(theme.FontUIMedium, theme.TextSizeSmall, theme.TextDim, whose)
							l.MaxLines = 1
							return l.Layout(gtx)
						}),
						kit.Vspace(theme.PadSmall+2),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							l := u.Label(theme.FontUIMedium, theme.TextSize, theme.Text, offer.Title)
							l.MaxLines = 0
							return l.Layout(gtx)
						}),
						kit.Vspace(theme.Pad),
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							if strings.TrimSpace(offer.Body) == "" {
								return layout.Dimensions{}
							}
							return u.Markdown(gtx, "create-pr-offer:preview", offer.Body, u.LinksIn(wt))
						}),
					)
				})
			})
		})(gtx)
	})
}

func (u *ShipView) FieldFrame(gtx layout.Context, border color.NRGBA, w layout.Widget) layout.Dimensions {
	size := gtx.Constraints.Max
	gtx.Constraints.Min = size
	r := image.Rectangle{Max: size}
	u.AreaFace(gtx, size, border)
	defer clip.Rect(r.Inset(1)).Push(gtx.Ops).Pop()
	return layout.UniformInset(1).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min = gtx.Constraints.Max
		w(gtx)
		return layout.Dimensions{Size: gtx.Constraints.Max}
	})
}

func (u *ShipView) prChanges(gtx layout.Context, f *PrForm, wt core.Worktree) layout.Dimensions {
	return u.prSection(gtx, "Changes", func(gtx layout.Context) layout.Dimensions {
		children := []layout.FlexChild{layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.prCounts(gtx, f, wt) })}
		if n := u.Uncommitted(wt.ID); n > 0 {
			children = append(children, kit.Vspace(10), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.prWarning(gtx, "create-pr:uncommitted",
					kit.Plural(n, "uncommitted file stays", "uncommitted files stay")+" out of this pull request.",
					func(gtx layout.Context) layout.Dimensions {
						return u.Button(gtx, &f.commit, "btn:create-pr-commit", "Commit…", false)
					})
			}))
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (u *ShipView) prCounts(gtx layout.Context, f *PrForm, wt core.Worktree) layout.Dimensions {
	if u.Branches() == nil {
		return layout.Dimensions{}
	}
	bi, ok := u.Branches().BranchInfo(wt.ID)
	switch {
	case !ok:
		return u.Area("create-pr:reading", u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Reading the branch…").Layout)(gtx)
	case bi.IsBase:
		l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, "Nothing to compare: "+wt.Branch+" is the base itself.")
		l.MaxLines = 0
		return u.Area("create-pr:nothing", l.Layout)(gtx)
	}
	summary := fmt.Sprintf("%s · %s", kit.Plural(bi.Commits, "commit", "commits"), kit.Plural(bi.Files, "file", "files"))
	reviewedText, reviewedColour := "Not reviewed yet", theme.TextDim
	if reviewed, total, ok := u.BranchReviewed(wt); ok && reviewed > 0 {
		reviewedText, reviewedColour = fmt.Sprintf("%d of %d files reviewed", reviewed, total), theme.PROpen
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, filled(u.Area("create-pr:files", u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.Text, summary).Layout))),
				layout.Rigid(u.Stats(bi.Added, bi.Deleted)),
			)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.prCommits(gtx, f, f.Info.Commits) }),
		kit.Vspace(10),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, filled(u.Area("create-pr:reviewed", u.Label(theme.FontUI, theme.TextSizeNote, reviewedColour, reviewedText).Layout))),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.Button(gtx, &f.reviewFiles, "btn:create-pr-review", "Review Files…", false)
				}),
			)
		}),
	)
}

const prCommitsShown = 4

func (u *ShipView) prCommits(gtx layout.Context, f *PrForm, subjects []string) layout.Dimensions {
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
	children := []layout.FlexChild{kit.Vspace(theme.PadSmall + 2)}
	for i := range shown {
		subject := subjects[len(subjects)-1-i]
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 2, Bottom: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, subject)
				l.MaxLines = 1
				return l.Layout(gtx)
			})
		}))
	}
	if rest := len(subjects) - shown; rest > 0 {
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: 2}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.Link(gtx, &w.moreCommits, "create-pr:more-commits", fmt.Sprintf("and %d more", rest))
			})
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func (u *ShipView) prWarning(gtx layout.Context, id, text string, action layout.Widget) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.Area(id, u.NoteColour(text, theme.Batch))),
		kit.Vspace(theme.Pad),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = 0
			return action(gtx)
		}),
	)
}

func (u *ShipView) prOptions(gtx layout.Context, f *PrForm, wt core.Worktree) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.Checkbox("checkbox:pr-draft", &f.Draft, "Create as draft")),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.StackRow(gtx, f, wt.ID) }),
	)
}

func (u *ShipView) prBlocked() string { return u.ShipPRDialog().Blocked() }

func (f *PrForm) TitleReturn(gtx layout.Context) {
	if !f.Preview.Preview {
		gtx.Execute(key.FocusCmd{Tag: &f.Body})
	}
}

func (u *ShipView) PrCreateChord(gtx layout.Context) bool {
	var filters []event.Filter
	for _, t := range append(u.ShipDialogFocusTargets(), u.ShipDialogTag()) {
		filters = append(filters, key.Filter{Focus: t, Name: key.NameReturn, Required: keymap.Shortcut()})
	}
	if t := u.FocusedTag(gtx); t != nil {
		filters = append(filters, key.Filter{Focus: t, Name: key.NameReturn, Required: keymap.Shortcut()})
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

func (u *ShipView) PrStopCreate() bool {
	pr := u.ShipPRDialog()
	if !u.ShipPRWindowed() || !pr.Run.Running() || u.Pulls() == nil || !u.Pulls().CreatePRStoppable(u.ShipDialogTarget()) {
		return false
	}
	u.Sink().Push(core.CancelCreatePR{WorktreeID: u.ShipDialogTarget()})
	return true
}

func (u *ShipView) prSteps(gtx layout.Context, steps []core.ProgressStep) layout.Dimensions {
	children := make([]layout.FlexChild, 0, 2*len(steps))
	for i, s := range steps {
		if i > 0 {
			children = append(children, kit.Hspace(theme.Pad*2))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.Area("create-pr:step:"+s.Kind+":"+StepStateName(s.State), func(gtx layout.Context) layout.Dimensions {
				mark, ink := kit.StepToCome, theme.TextFaint
				switch s.State {
				case core.StepNow:
					ink = theme.Text
					u.WakeAt(u.Now().Add(time.Second))
				case core.StepDone:
					mark, ink = kit.StepDone, theme.Text
				case core.StepFailed:
					mark, ink = kit.StepFailed, theme.Danger
				}
				markW := func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Dp(uiview.LoaderSmall.Box)
					if s.State == core.StepNow {
						return u.Loader(theme.StatusColor(core.Working), uiview.LoaderSmall)(gtx)
					}
					return u.StepMarkOn(theme.TextSizeSmall, mark)(gtx)
				}
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Baseline}.Layout(gtx,
					layout.Rigid(markW),
					kit.Hspace(theme.PadSmall+2),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						l := u.Label(theme.FontUI, theme.TextSizeNote, ink, s.Name)
						l.MaxLines = 1
						return l.Layout(gtx)
					}),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						if s.Start.IsZero() {
							return layout.Dimensions{}
						}
						return layout.Inset{Left: theme.PadSmall + 2}.Layout(gtx, u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, theme.TextDim, uiview.StepTime(s.Took(gtx.Now))).Layout)
					}),
				)
			})(gtx)
		}))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

func (u *ShipView) prThere(wt core.Worktree) int {
	pr := u.ShipPRDialog()
	if !pr.Run.Refused || !strings.Contains(pr.Run.Reason, "already exists") || u.Pulls() == nil {
		return 0
	}
	list, ok := u.Pulls().PullRequests(wt.ID)
	if !ok {
		return 0
	}
	for _, p := range list.PRs {
		if p.HeadRef == wt.Branch {
			return p.Number
		}
	}
	return 0
}

func (u *ShipView) prFooterNote(gtx layout.Context, wt core.Worktree) layout.Dimensions {
	pr := u.ShipPRDialog()
	say := func(id string, ink color.NRGBA, s string) layout.Dimensions {
		l := u.Label(theme.FontUI, theme.TextSizeNote, ink, s)
		l.MaxLines = 2
		return u.Area(id, l.Layout)(gtx)
	}
	switch {
	case pr.Run.Running():
		if u.Pulls() == nil {
			return layout.Dimensions{}
		}
		return u.prSteps(gtx, u.Pulls().CreatePRSteps(wt.ID))
	case pr.Run.Refused:
		switch reason := strings.TrimSpace(pr.Run.Reason); reason {
		case core.PRCreateCancelled:
			return say("create-pr:refused", theme.TextDim, "Not created: you stopped it.")
		case "":
			return say("create-pr:refused", theme.Danger, "Not created.")
		default:
			words := "Not created: " + strings.TrimRight(reason, ".") + "."
			n := u.prThere(wt)
			if n == 0 {
				return say("create-pr:refused", theme.Danger, words)
			}
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return say("create-pr:refused", theme.Danger, words) }),
				kit.Hspace(theme.Pad),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min = image.Point{}
					return u.Button(gtx, &pr.OpenPR, "create-pr:open-existing", "Open "+u.WordsOf(wt.ID).Ref(n), false)
				}),
			)
		}
	}
	if why := u.prBlocked(); why != "" {
		return say("create-pr:why", theme.TextDim, why)
	}
	return kit.LabelBox(gtx, "create-pr:keys", func(gtx layout.Context) layout.Dimensions {
		return u.FootKeysOf(gtx, "create-pr", []kit.FootKey{
			kit.FootKeyOf("tab", "Next", key.NameTab),
		})
	})
}

func (u *ShipView) prFooter(gtx layout.Context, wt core.Worktree) layout.Dimensions {
	pr := u.ShipPRDialog()
	okBtn, cancelBtn := u.ShipDialogOK(), u.ShipDialogCancel()
	label := pr.CreateLabel()
	running := pr.Run.Running()
	return layout.Inset{Left: 20, Right: 20, Top: 12, Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Flexed(1, filled(func(gtx layout.Context) layout.Dimensions { return u.prFooterNote(gtx, wt) })),
			kit.Hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if running && (u.Pulls() == nil || !u.Pulls().CreatePRStoppable(wt.ID)) {
					return u.DisabledButton(gtx, "btn:cancel", "Cancel", "Sent to "+u.WordsOf(wt.ID).Site+" already: nothing is left to stop")
				}
				return asksheet.FootButton(u.MenusOf(), asksheet.Button{Click: cancelBtn, ID: "btn:cancel", Label: "Cancel", Chord: keymap.Spell("Esc")})(gtx)
			}),
			kit.Hspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				switch {
				case running:
					return u.BusyButton(gtx, okBtn, "btn:ok", label, true, true)
				case u.prBlocked() != "":
					return u.DisabledButton(gtx, "btn:ok", label, uiview.UpperFirst(u.prBlocked()))
				case u.prThere(wt) > 0:
					w := u.WordsOf(wt.ID)
					return u.DisabledButton(gtx, "btn:ok", label, wt.Branch+" already has "+w.PR+" "+w.Ref(u.prThere(wt))+".")
				}
				return asksheet.FootButton(u.MenusOf(), asksheet.Button{Click: okBtn, ID: "btn:ok", Label: label, Chord: keymap.Spell("⌘↩"), Kind: kit.ButtonPrimary})(gtx)
			}),
		)
	})
}

type PrDialog struct {
	PrForm
	OpenPR   widget.Clickable
	Run      uiview.ActionRun
	CopyCode widget.Clickable
	Created  bool
}

func splitLogins(s string) []string {
	var out []string
	for _, p := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' }) {
		if p = strings.TrimPrefix(strings.TrimSpace(p), "@"); p != "" {
			out = append(out, p)
		}
	}
	return out
}
