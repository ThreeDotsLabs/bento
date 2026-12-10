package shipview

import (
	"image"
	"image/color"
	"strings"

	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
)

type prPageEdit struct {
	title, body                              bool
	editTitle, titleDone, editBody, bodyDone widget.Clickable
	conversation, files                      widget.Clickable
	lines                                    ChangedLines
	in                                       LinesIn
}

const prPageBaseWidth unit.Dp = 140

const prPageNarrow unit.Dp = 680

func (u *ShipView) prPageClicks(gtx layout.Context, f *PrForm, c *ShipCtx, editable bool) {
	e := &f.Ship.page
	if !editable {
		e.title, e.body = false, false
	}
	if e.editTitle.Clicked(gtx) && editable {
		e.title = true
		gtx.Execute(key.FocusCmd{Tag: &f.Title})
	}
	if e.titleDone.Clicked(gtx) {
		e.title = false
	}
	if e.editBody.Clicked(gtx) && editable {
		e.body, f.Preview.Preview = true, false
		gtx.Execute(key.FocusCmd{Tag: &f.Body})
	}
	if e.bodyDone.Clicked(gtx) {
		e.body = false
	}
	e.conversation.Clicked(gtx)
	if e.files.Clicked(gtx) {
		k := uiview.HomeShip
		if c.Tab == "" {
			k = uiview.HomeOverviewShip
		}
		if sc := u.ShipChangesOf(k); sc.Card == c.Card.ID {
			sc.StepSel = ""
		}
	}
}

func (u *ShipView) shipPRPage(gtx layout.Context, live input.Source, f *PrForm, c *ShipCtx, it core.ApprovalItem, editable bool, note string) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	lines := u.shipLinesIn(f, c)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.prPageTitle(gtx, f, editable) }),
		kit.Vspace(theme.Pad),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.prPageNav(gtx, f, c) }),
		kit.Vspace(theme.Pad),
		layout.Rigid(u.Area(uiview.StepSecID(it.RefOf(), "route"), func(gtx layout.Context) layout.Dimensions {
			return u.prPageState(gtx, live, f, c, it, note, lines)
		})),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !lines {
				return layout.Dimensions{}
			}
			gtx.Source = live
			return f.Ship.page.lines.under(u, gtx, linesAbove, f.Ship.page.in)
		}),
		kit.Vspace(theme.Pad*2),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.prPageColumns(gtx, f, c, editable) }),
	)
}

func (u *ShipView) prPageTitle(gtx layout.Context, f *PrForm, editable bool) layout.Dimensions {
	e := &f.Ship.page
	title := strings.TrimSpace(f.Title.Text())
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if e.title {
				border := theme.BorderLight
				if gtx.Source.Focused(&f.Title) {
					border = theme.Accent
				}
				return u.InputBox(gtx, border, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					u.TextField(&f.Title, uiview.AreaPane)
					es := u.Editor(&f.Title, "Title")
					es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUIBold, theme.TextSizeDisplay, theme.Text, theme.TextFaint, theme.TextSelection
					return u.Area("field:pr-title", es.Layout)(gtx)
				})
			}
			ink := theme.Text
			if title == "" {
				title, ink = "No title yet", theme.TextDim
			}
			l := u.Label(theme.FontUIBold, theme.TextSizeDisplay, ink, title)
			l.MaxLines = 0
			return u.Area("ship:pr:title", l.Layout)(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !editable {
				return layout.Dimensions{}
			}
			return layout.Inset{Left: theme.Pad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				if e.title {
					return u.Button(gtx, &e.titleDone, "btn:ship-pr-title-done", "Done", false)
				}
				return u.Button(gtx, &e.editTitle, "btn:ship-pr-edit-title", "Edit", false)
			})
		}),
	)
}

func (u *ShipView) prPageNav(gtx layout.Context, f *PrForm, c *ShipCtx) layout.Dimensions {
	e := &f.Ship.page
	sum := u.shipSummaryOf(c)
	btns := []*widget.Clickable{&e.conversation, &e.files}
	labels := []string{"Conversation", "Files " + uiview.Itoa(sum.Files)}
	ids := []string{"conversation", "files"}
	tips := []string{"The pull request as it will open", kit.Plural(sum.Files, "file", "files") + " the ship carries, in the list of steps"}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.SegmentedTips(gtx, kit.ButtonSmall, "ship:pr:nav", btns, labels, ids, tips, 0)
		}),
		kit.Hspace(theme.Pad),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return u.Tipped(gtx, "tooltip:ship:pr:summary", sum.Sentence(), func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, sum.Line())
				l.MaxLines = 1
				return u.Area("ship:pr:summary", l.Layout)(gtx)
			})
		}),
	)
}

func prPageStateWord(card core.ApprovalCard, it core.ApprovalItem, draft bool) (string, bool) {
	switch {
	case it.Result == core.ResultRunning:
		return "Opening", false
	case it.Result == core.ResultDone:
		return "Opened", true
	case it.Result.Ended() || it.Off:
		return "Not opened", false
	case !card.Open():
		return "Not opened", false
	case draft:
		return "Opens as a draft when you approve", false
	}
	return "Opens when you approve", false
}

func (u *ShipView) prPageState(gtx layout.Context, live input.Source, f *PrForm, c *ShipCtx, it core.ApprovalItem, note string, lines bool) layout.Dimensions {
	word, opened := prPageStateWord(c.Card, it, f.Draft.Value)
	fill := theme.PRDraft
	if opened {
		fill = theme.PROpen
	}
	by := c.Card.CallerName
	if core.IsShipCaller(c.Card.Caller) || by == "" {
		by = "You"
	}
	commits := len(c.Card.ShipCommits())
	if st, ok := c.Card.ItemByRef(core.RefCommit); ok && !st.Off && st.Step != nil && len(st.Step.Files) > 0 {
		commits++
	}
	words := strings.TrimSuffix(PrMergeWords(by, "", commits), " ")
	pill := func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = 0
		return u.Area("ship:pr:state", func(gtx layout.Context) layout.Dimensions {
			return u.Pill(gtx, fill, theme.TextOnAccent, word)
		})(gtx)
	}
	branch := func(gtx layout.Context) layout.Dimensions {
		l := u.Label(theme.FontMono, theme.TextSizeSmall, theme.Accent, c.Wt.Branch)
		l.MaxLines = 1
		return u.Area("create-pr:branch", l.Layout)(gtx)
	}
	route := []layout.FlexChild{
		layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.TextDim, words).Layout),
		kit.Hspace(theme.PadSmall),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			w := gtx.Dp(prPageBaseWidth)
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
			return u.ComboBox("create-pr-base", &f.Base, "main")(gtx)
		}),
		kit.Hspace(theme.PadSmall),
		layout.Rigid(u.Label(theme.FontUI, theme.TextSize, theme.TextDim, "from").Layout),
		kit.Hspace(theme.PadSmall),
		layout.Flexed(1, branch),
	}
	m := op.Record(gtx.Ops)
	mgtx := gtx
	mgtx.Constraints = layout.Constraints{Max: image.Pt(1<<20, gtx.Constraints.Max.Y)}
	need := pill(mgtx).Size.X + gtx.Dp(theme.Pad) + u.Label(theme.FontUI, theme.TextSize, theme.TextDim, words+" from ").Layout(mgtx).Size.X +
		gtx.Dp(prPageBaseWidth+3*theme.PadSmall) + u.Label(theme.FontMono, theme.TextSizeSmall, theme.Accent, c.Wt.Branch).Layout(mgtx).Size.X
	m.Stop()
	var size op.CallOp
	var sized layout.Dimensions
	if lines {
		m := op.Record(gtx.Ops)
		bgtx := gtx
		bgtx.Source = live
		bgtx.Constraints.Min = image.Point{}
		sized = f.Ship.page.lines.Head(u, bgtx, f.Ship.page.in)
		size = m.Stop()
	}
	sizeAt := func(gtx layout.Context) layout.Dimensions {
		size.Add(gtx.Ops)
		return sized
	}
	gap, under := gtx.Dp(theme.Pad), sized.Size.X > 0
	var rows []layout.FlexChild
	switch {
	case under && need+gap+sized.Size.X <= gtx.Constraints.Max.X:
		route[len(route)-1] = layout.Rigid(branch)
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				append(append([]layout.FlexChild{layout.Rigid(pill), kit.Hspace(theme.Pad)}, route...), kit.Hspace(theme.Pad), layout.Rigid(sizeAt))...)
		}))
		under = false
	case need <= gtx.Constraints.Max.X:
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				append([]layout.FlexChild{layout.Rigid(pill), kit.Hspace(theme.Pad)}, route...)...)
		}))
	default:
		rows = append(rows, layout.Rigid(pill), kit.Vspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, route...)
		}))
	}
	if under {
		rows = append(rows, kit.Vspace(linesButtonUnder), layout.Rigid(sizeAt))
	}
	if note != "" {
		rows = append(rows, kit.Vspace(theme.PadSmall), layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			l := u.Label(theme.FontUI, theme.TextSizeNote, theme.TextDim, note)
			l.MaxLines = 1
			return u.Area("create-pr:not-pushed", l.Layout)(gtx)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (u *ShipView) prPageColumns(gtx layout.Context, f *PrForm, c *ShipCtx, editable bool) layout.Dimensions {
	conversation := func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(u.Area(uiview.StepSecID(core.RefOpenPR, "text"), func(gtx layout.Context) layout.Dimensions {
				return u.prPageText(gtx, f, c, editable)
			})),
			kit.Vspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.prPageCommits(gtx, f, c) }),
		)
	}
	sections := u.prPageSide(f, c)
	side := func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, 2*len(sections))
		for i, s := range sections {
			if i > 0 {
				children = append(children, kit.Vspace(18))
			}
			children = append(children, layout.Rigid(s))
		}
		return u.Area(uiview.StepSecID(core.RefOpenPR, "holds"), func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		})(gtx)
	}
	if gtx.Constraints.Max.X < gtx.Dp(prPageNarrow) {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(conversation),
			kit.Vspace(theme.Pad*2),
			layout.Rigid(side),
		)
	}
	w := gtx.Dp(prSideWidth)
	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
		layout.Flexed(1, conversation),
		kit.Hspace(theme.Pad*3),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X, gtx.Constraints.Max.X = w, w
			return side(gtx)
		}),
	)
}

func (u *ShipView) prPageSide(f *PrForm, c *ShipCtx) []layout.Widget {
	sections := []layout.Widget{
		func(gtx layout.Context) layout.Dimensions { return u.prReviewers(gtx, f) },
		func(gtx layout.Context) layout.Dimensions {
			f.stackOK = u.prStackable(c.Wt.ID, strings.TrimSpace(f.Base.Ed.Text()))
			return u.prSection(gtx, "Opens as", func(gtx layout.Context) layout.Dimensions { return u.prOptions(gtx, f, c.Wt) })
		},
	}
	if closes := prCloses(f.Body.Text()); len(closes) > 0 {
		sections = append(sections, func(gtx layout.Context) layout.Dimensions { return u.prShipCloses(gtx, c.Wt, closes) })
	}
	if then := prPageThen(c.Card); then != "" {
		sections = append(sections, func(gtx layout.Context) layout.Dimensions {
			return u.prSection(gtx, "Then", func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUI, theme.TextSizeNote, theme.Text, then)
				l.MaxLines = 0
				return u.Area("ship:pr:then", l.Layout)(gtx)
			})
		})
	}
	return sections
}

func prPageThen(card core.ApprovalCard) string {
	after := false
	for _, st := range shipListSteps(card) {
		if st.it == nil || !st.row {
			continue
		}
		if st.it.Ref == core.RefOpenPR {
			after = true
			continue
		}
		if after && !st.it.Off {
			if title := strings.TrimSpace(st.it.Title); title != "" {
				return "Step " + uiview.Itoa(st.n) + ": " + title
			}
			return ""
		}
	}
	return ""
}

func (u *ShipView) prPageCommits(gtx layout.Context, f *PrForm, c *ShipCtx) layout.Dimensions {
	var subjects []string
	commits := c.Card.ShipCommits()
	for i := len(commits) - 1; i >= 0; i-- {
		subjects = append(subjects, commits[i].Subject)
	}
	if it, ok := c.Card.ItemByRef(core.RefCommit); ok && !it.Off && it.Step != nil && len(it.Step.Files) > 0 {
		msg := uiview.FirstLineOf(c.Wt.Changes.Message)
		if msg == "" {
			msg = uiview.FirstLineOf(it.Step.Message)
		}
		subjects = append(subjects, kit.CmpOr(msg, "the commit the Commit step makes"))
	}
	if len(subjects) == 0 {
		return layout.Dimensions{}
	}
	return layout.Inset{Left: prCardPad}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				l := u.Label(theme.FontUIMedium, theme.TextSizeNote, theme.TextDim, kit.Plural(len(subjects), "commit", "commits"))
				return u.Area("ship:pr:commits", l.Layout)(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.prCommits(gtx, f, subjects) }),
		)
	})
}

func (u *ShipView) prPageText(gtx layout.Context, f *PrForm, c *ShipCtx, editable bool) layout.Dimensions {
	if f.Ship.comparing {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.prShipSourceLine(gtx, f, c.Wt) }),
			kit.Vspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.prShipCompareStacked(gtx, f) }),
		)
	}
	mine := func(gtx layout.Context) layout.Dimensions { return u.prPageCard(gtx, f, c, editable) }
	offer := f.Writer.offer
	if offer == nil || !f.Writer.comparing {
		return mine(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(mine),
		kit.Vspace(theme.Pad),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.prOfferText(gtx, f, *offer, c.Wt) }),
	)
}

func (u *ShipView) prPageCard(gtx layout.Context, f *PrForm, c *ShipCtx, editable bool) layout.Dimensions {
	const id = "create-pr-body"
	e := &f.Ship.page
	editing := e.body && editable
	wp := &f.Preview
	if !editing {
		wp.Preview = true
	}
	if wp.Tabs[0].Clicked(gtx) {
		wp.Preview = false
	}
	if wp.Tabs[1].Clicked(gtx) {
		wp.Preview = true
	}
	f.typing = editing && !wp.Preview && gtx.Source.Focused(&f.Body)
	border := theme.BorderLight
	if editing {
		border = theme.Accent
	}
	head := func(gtx layout.Context) layout.Dimensions {
		var right []layout.FlexChild
		if editing {
			right = append(right,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.prPageTab(gtx, &wp.Tabs[0], id+":write", "Write", !wp.Preview)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.prPageTab(gtx, &wp.Tabs[1], id+":preview", "Preview", wp.Preview)
				}),
			)
		}
		if wp.Preview {
			right = append(right, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.NoteOnSelectionLink(gtx, f.notePlace(), id+":preview")
			}))
		}
		if editable {
			right = append(right, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					if editing {
						return u.Button(gtx, &e.bodyDone, "btn:ship-pr-body-done", "Done", false)
					}
					return u.Button(gtx, &e.editBody, "btn:ship-pr-edit-body", "Edit", false)
				})
			}))
		}
		children := append([]layout.FlexChild{layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return u.prShipSourceLine(gtx, f, c.Wt)
		})}, right...)
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	}
	text := func(gtx layout.Context) layout.Dimensions {
		if editing && !wp.Preview {
			return u.fitFrame(gtx, theme.BorderLight, func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Left: 10, Right: 10, Top: 8, Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					gtx.Constraints.Min.Y = gtx.Dp(prPageFieldLeast)
					u.TextField(&f.Body, uiview.AreaPane)
					es := u.Editor(&f.Body, "What changed and why")
					es.Font, es.TextSize, es.Color, es.HintColor, es.SelectionColor = theme.FontUI, theme.TextSize, theme.Text, theme.TextFaint, theme.TextSelection
					return u.Area("field:pr-body", es.Layout)(gtx)
				})
			})
		}
		body := f.Body.Text()
		if strings.TrimSpace(body) == "" {
			return u.Area("ship:pr:no-description", u.Label(theme.FontUI, theme.TextSize, theme.TextDim, "No description provided.").Layout)(gtx)
		}
		return u.GithubPreview(gtx, f.notePlace(), id+":preview", body, u.LinksIn(c.Wt))
	}
	return u.BoxPadded(gtx, border, theme.Surface, prCardPad, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(head),
			kit.Vspace(theme.Pad),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				if !u.ShipFieldNoteOpen(f.Ship.ctx, core.RefOpenPR, "body") {
					return layout.Dimensions{}
				}
				return layout.Inset{Bottom: 12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return u.ShipFieldNote(gtx, f.Ship.ctx, core.RefOpenPR, "body")
				})
			}),
			layout.Rigid(text),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.prAttachments(gtx, f, c.Wt) }),
		)
	})
}

const prPageFieldLeast unit.Dp = 140

func (u *ShipView) fitFrame(gtx layout.Context, border color.NRGBA, w layout.Widget) layout.Dimensions {
	return layout.Stack{}.Layout(gtx,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			r := image.Rectangle{Max: gtx.Constraints.Min}
			u.AreaFace(gtx, r.Max, border)
			return layout.Dimensions{Size: r.Max}
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return layout.UniformInset(1).Layout(gtx, w)
		}),
	)
}

func (u *ShipView) prPageTab(gtx layout.Context, cl *widget.Clickable, id, label string, on bool) layout.Dimensions {
	return cl.Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
		c, font := theme.TextDim, theme.FontUI
		if on {
			c, font = theme.Text, theme.FontUIMedium
		}
		dims := layout.Inset{Left: theme.Pad, Right: theme.Pad, Bottom: 3}.Layout(gtx, u.Label(font, theme.TextSizeSmall, c, label).Layout)
		if on {
			kit.FillRectAt(gtx, image.Rect(gtx.Dp(theme.Pad), dims.Size.Y-2, dims.Size.X-gtx.Dp(theme.Pad), dims.Size.Y), theme.Accent)
		}
		return dims
	}))
}
