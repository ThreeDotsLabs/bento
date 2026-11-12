package ui

import (
	"image"
	"strconv"

	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

const mdBarHeight unit.Dp = 36

type mdBarFold int

const (
	mdBarWhole mdBarFold = iota
	mdBarWidthMenu
	mdBarMore
	mdBarFaceShort
	mdBarNoFace
	mdBarNoSize
)

type mdToolbar struct {
	views [3]widget.Clickable
	wrap  widget.Clickable

	face             widget.Clickable
	faceMenu         menu
	smaller, larger  widget.Clickable
	auto, outline    widget.Clickable
	widths           [4]widget.Clickable
	width            widget.Clickable
	widthMenu        menu
	more             widget.Clickable
	moreMenu         menu
	widthBtns        [4]*widget.Clickable
	faceTip, moreTip tooltip
	widthTip         tooltip

	said                          mdBarSaid
	faceLabel, sizeID, sizeLabel  string
	autoLabel, autoTitle, faceTag string

	fold    mdBarFold
	foldFor mdBarFit
}

type mdBarSaid struct {
	look string
	ui   font.Typeface
	size int
	auto bool
	step int
}

type mdBarFit struct {
	said         mdBarSaid
	width        int
	perDp, perSp float32
	view, wide   string
	outline      bool
}

func mdFaceFont(look string) string {
	switch look {
	case core.MDFaceBook:
		return string(theme.Serif)
	case core.MDFaceWriter:
		return string(theme.UIAlt)
	}
	return string(theme.CurrentUI())
}

func mdFaceOf(look string) font.Font {
	switch look {
	case core.MDFaceBook:
		return theme.Face(theme.Serif)
	case core.MDFaceWriter:
		return theme.Face(theme.UIAlt)
	}
	return theme.FontUI
}

func (tb *mdToolbar) say(u *UI, e core.EditorSettings) {
	said := mdBarSaid{look: mdLook(e), ui: theme.CurrentUI(), size: int(u.mdBodySize()), auto: e.MDSizeAuto(), step: e.MarkdownSizeStep}
	if tb.said == said && tb.faceLabel != "" {
		return
	}
	tb.said = said
	tb.faceTag = mdFaceNames[said.look]
	tb.faceLabel = tb.faceTag + " · " + mdFaceFont(said.look)
	tb.sizeLabel = strconv.Itoa(said.size)
	tb.sizeID = "editor:md-size:" + tb.sizeLabel
	tb.autoLabel, tb.autoTitle = "Auto", "The display decides the size"
	switch {
	case !said.auto:
		tb.autoTitle = "Let the display decide the size"
	case said.step > 0:
		tb.autoLabel = "Auto +" + strconv.Itoa(said.step)
	case said.step < 0:
		tb.autoLabel = "Auto −" + strconv.Itoa(-said.step)
	}
}

func (u *UI) zoomReading(step int) {
	e := u.state.Settings.Editor
	switch {
	case !e.MDSizeAuto():
		if step == 0 {
			return
		}
		e.MarkdownSizeFixed = float64(min(max(int(e.MarkdownSizeFixed)+step, core.MDSizeMin), core.MDSizeMax))
	case step == 0:
		e.MarkdownSizeStep = 0
	default:
		base := mdAutoSize(mdLook(e), theme.CurrentUI(), u.display)
		e.MarkdownSizeStep = min(max(e.MarkdownSizeStep+step, core.MDSizeMin-base, -core.MDSizeStepMax), core.MDSizeMax-base, core.MDSizeStepMax)
	}
	u.setReading(e)
}

func (u *UI) setReading(e core.EditorSettings) {
	if !sameEditorSettings(e, u.state.Settings.Editor) {
		u.sink.Push(core.SetEditorSettings{Editor: e})
	}
}

func (u *UI) toggleReadingAuto() {
	e := u.state.Settings.Editor
	if e.MDSizeAuto() {
		e.MarkdownSizeFixed, e.MarkdownSizeStep = float64(u.mdBodySize()), 0
	} else {
		e.MarkdownSizeFixed, e.MarkdownSizeStep = 0, 0
	}
	u.setReading(e)
}

func (u *UI) setReadingFace(face string) {
	e := u.state.Settings.Editor
	e.MarkdownFace = face
	if face == core.MDFaceQuiet {
		e.MarkdownFace = ""
	}
	u.setReading(e)
}

func (u *UI) setReadingWidth(width string) {
	e := u.state.Settings.Editor
	e.MarkdownWidth, e.MarkdownFullWidth = width, false
	if width == core.MDWidthMedium {
		e.MarkdownWidth = ""
	}
	u.setReading(e)
}

func (u *UI) toggleReadingOutline() {
	e := u.state.Settings.Editor
	e.MarkdownNoOutline = !e.MarkdownNoOutline
	u.setReading(e)
}

type mdBar struct {
	u       *UI
	st      *editorState
	tb      *mdToolbar
	e       core.EditorSettings
	view    string
	wide    string
	widthOn int
}

func (v *editorPane) layoutMDBar(u *UI, gtx layout.Context, st *editorState) layout.Dimensions {
	if !core.RendersPath(st.path) {
		return layout.Dimensions{}
	}
	tb := &st.toolbar
	b := mdBar{u: u, st: st, tb: tb, e: u.mdReading(), view: u.mdView(st)}
	b.wide = b.e.MDWidth()
	for i, w := range core.MDWidths {
		tb.widthBtns[i] = &tb.widths[i]
		if w == b.wide {
			b.widthOn = i
		}
	}
	tb.say(u, b.e)
	b.clicks(gtx)

	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(mdBarHeight))
	fillRect(gtx, size, theme.Bg)
	fillRectAt(gtx, image.Rect(0, size.Y-1, size.X, size.Y), theme.Border)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	semanticArea(gtx, "editor:md-bar")

	row := image.Pt(size.X, size.Y-1)
	left, right := gtx.Dp(12), gtx.Dp(10)
	m := op.Record(gtx.Ops)
	vgtx := gtx
	vgtx.Constraints = layout.Constraints{Max: row}
	views := b.views(vgtx)
	drawn := m.Stop()
	at := op.Offset(image.Pt(size.X-right-views.Size.X, (row.Y-views.Size.Y)/2)).Push(gtx.Ops)
	drawn.Add(gtx.Ops)
	at.Pop()
	if b.view == core.MDSource {
		return layout.Dimensions{Size: size}
	}

	room := max(size.X-left-right-views.Size.X-gtx.Dp(10), 0)
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(1<<20, row.Y)}
	fit := mdBarFit{said: tb.said, width: room, perDp: gtx.Metric.PxPerDp, perSp: gtx.Metric.PxPerSp, view: b.view, wide: b.wide, outline: b.e.MDOutline()}
	if tb.foldFor != fit {
		tb.fold, tb.foldFor = mdBarNoSize, fit
		for fold := mdBarWhole; fold < mdBarNoSize; fold++ {
			m := op.Record(gtx.Ops)
			d := b.controls(lgtx, fold)
			m.Stop()
			if d.Size.X <= room {
				tb.fold = fold
				break
			}
		}
	}
	cl := clip.Rect{Max: image.Pt(left+room, row.Y)}.Push(gtx.Ops)
	m = op.Record(gtx.Ops)
	controls := b.controls(lgtx, tb.fold)
	drawn = m.Stop()
	off := op.Offset(image.Pt(left, (row.Y-controls.Size.Y)/2)).Push(gtx.Ops)
	drawn.Add(gtx.Ops)
	off.Pop()
	cl.Pop()
	return layout.Dimensions{Size: size}
}

func (b *mdBar) clicks(gtx layout.Context) {
	u, tb := b.u, b.tb
	for i, name := range core.MDViews {
		if tb.views[i].Clicked(gtx) && name != b.view {
			u.setMDView(b.st, name)
		}
	}
	if tb.wrap.Clicked(gtx) {
		u.toggleEditorWrap(b.st)
	}
	if tb.smaller.Clicked(gtx) {
		u.zoomReading(-1)
	}
	if tb.larger.Clicked(gtx) {
		u.zoomReading(1)
	}
	if tb.auto.Clicked(gtx) {
		u.toggleReadingAuto()
	}
	if tb.outline.Clicked(gtx) {
		u.toggleReadingOutline()
	}
	for i, w := range core.MDWidths {
		if tb.widths[i].Clicked(gtx) && w != b.wide {
			u.setReadingWidth(w)
		}
	}
	tb.face.Clicked(gtx)
	tb.width.Clicked(gtx)
	tb.more.Clicked(gtx)
}

func (b *mdBar) controls(gtx layout.Context, fold mdBarFold) layout.Dimensions {
	const gap = 10
	var children [14]layout.FlexChild
	n := 0
	add := func(w layout.Widget) {
		if n > 0 {
			children[n] = hspace(gap)
			n++
		}
		children[n] = layout.Rigid(w)
		n++
	}
	if fold < mdBarNoFace {
		add(func(gtx layout.Context) layout.Dimensions { return b.face(gtx, fold >= mdBarFaceShort) })
	}
	if fold < mdBarNoSize {
		add(b.size)
	}
	if fold >= mdBarMore {
		add(func(gtx layout.Context) layout.Dimensions { return b.more(gtx, fold) })
	} else {
		add(b.auto)
		add(mdBarDivider)
		if fold >= mdBarWidthMenu {
			add(b.widthMenu)
		} else {
			add(b.widthSegments)
		}
		add(mdBarDivider)
		add(b.outline)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children[:n]...)
}

func mdBarDivider(gtx layout.Context) layout.Dimensions {
	size := image.Pt(1, gtx.Dp(16))
	fillRect(gtx, size, theme.Border)
	return layout.Dimensions{Size: size}
}

func (u *UI) barTip(gtx layout.Context, id, title, hint string, place tooltipPlace, quiet bool, w layout.Widget) layout.Dimensions {
	if quiet {
		return u.hoverArea(gtx, u.tip(id), w)
	}
	return u.tipWith(gtx, id, title, hint, place, w)
}

func (u *UI) dropButton(gtx layout.Context, c *widget.Clickable, id string, icon *widget.Icon, label string, open bool) layout.Dimensions {
	return u.ringed(gtx, c, buttonRadius(gtx), func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, labelled(id, func(gtx layout.Context) layout.Dimensions {
			fg := theme.TextDim
			held, over := !open && u.held(c, id), c.Hovered()
			if open || over {
				fg = theme.Text
			}
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					if open || held || over {
						fillRoundRect(gtx, gtx.Constraints.Min, toolFill(open, held), buttonRadius(gtx))
					}
					return layout.Dimensions{Size: gtx.Constraints.Min}
				},
				func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min = image.Pt(0, gtx.Dp(24))
					gtx.Constraints.Max.Y = gtx.Constraints.Min.Y
					return layout.W.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return layout.Inset{Left: 6, Right: 6}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									if icon == nil {
										return layout.Dimensions{}
									}
									return layout.Inset{Right: 4}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										return smallIconColour(gtx, icon, theme.IconToolbar, fg)
									})
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									gtx.Constraints.Min = image.Point{}
									if label == "" {
										return layout.Dimensions{}
									}
									return layout.Inset{Right: 4}.Layout(gtx, u.label(theme.FontUI, theme.TextSizeSmall, fg, label).Layout)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return smallIconColour(gtx, u.icons.dropdown, theme.IconChevron, theme.TextFaint)
								}),
							)
						})
					})
				},
			)
		}))
	})
}

func (b *mdBar) face(gtx layout.Context, short bool) layout.Dimensions {
	u, tb := b.u, b.tb
	tb.faceMenu.area.Activation = pointer.ButtonPrimary
	tb.faceMenu.area.AbsolutePosition = true
	label := tb.faceLabel
	if short {
		label = tb.faceTag
	}
	return tb.faceMenu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
		open := tb.faceMenu.area.Active()
		return u.barTip(gtx, "md-face", "Typeface of rendered Markdown", "", tipBelow, open, func(gtx layout.Context) layout.Dimensions {
			return u.dropButton(gtx, &tb.face, "editor:md-face", nil, label, open)
		})
	}, b.faceItems)
}

func (b *mdBar) faceItems() []menuItem {
	items := make([]menuItem, 0, len(core.MDFaces))
	for _, face := range core.MDFaces {
		items = append(items, menuItem{id: "md-face-" + face, label: mdFaceNames[face], hint: mdFaceFont(face), face: mdFaceOf(face),
			ticked: face == b.tb.said.look, action: func() { b.u.setReadingFace(face) }})
	}
	return items
}

func (b *mdBar) size(gtx layout.Context) layout.Dimensions {
	u, tb := b.u, b.tb
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.barTip(gtx, "md-smaller", "Smaller text", u.hint(keymap.EditorZoomOut), tipBelow, false, func(gtx layout.Context) layout.Dimensions {
				return u.textButton(gtx, &tb.smaller, "editor:md-smaller", "A−")
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.barTip(gtx, "md-size", "Text size in pixels", "", tipBelow, false, labelled(tb.sizeID, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(22)
				return layout.Center.Layout(gtx, u.label(theme.FontUI, theme.TextSize, theme.Text, tb.sizeLabel).Layout)
			}))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.barTip(gtx, "md-larger", "Larger text", u.hint(keymap.EditorZoomIn), tipBelow, false, func(gtx layout.Context) layout.Dimensions {
				return u.textButton(gtx, &tb.larger, "editor:md-larger", "A+")
			})
		}),
	)
}

func (b *mdBar) auto(gtx layout.Context) layout.Dimensions {
	u, tb := b.u, b.tb
	hint := ""
	if tb.said.auto && tb.said.step != 0 {
		hint = u.hint(keymap.EditorZoomReset)
	}
	return u.barTip(gtx, "md-auto", tb.autoTitle, hint, tipBelow, false, func(gtx layout.Context) layout.Dimensions {
		return u.chip(gtx, &tb.auto, "editor:md-auto", tb.autoLabel, tb.said.auto)
	})
}

func (b *mdBar) widthSegments(gtx layout.Context) layout.Dimensions {
	u, tb := b.u, b.tb
	return u.barTip(gtx, "md-width", "Line width", "", tipBelow, false, func(gtx layout.Context) layout.Dimensions {
		return u.segmentedSmall(gtx, "editor:md-width", tb.widthBtns[:], mdWidthNames, core.MDWidths, b.widthOn)
	})
}

func (b *mdBar) widthMenu(gtx layout.Context) layout.Dimensions {
	u, tb := b.u, b.tb
	tb.widthMenu.area.Activation = pointer.ButtonPrimary
	tb.widthMenu.area.AbsolutePosition = true
	return tb.widthMenu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
		open := tb.widthMenu.area.Active()
		return u.barTip(gtx, "md-width", "Line width", "", tipBelow, open, func(gtx layout.Context) layout.Dimensions {
			return u.dropButton(gtx, &tb.width, "editor:md-width", u.icons.lineWidth, mdWidthNames[b.widthOn], open)
		})
	}, b.widthItems)
}

func (b *mdBar) widthItems() []menuItem {
	items := make([]menuItem, 0, len(core.MDWidths))
	for i, w := range core.MDWidths {
		items = append(items, menuItem{id: "md-width-" + w, label: mdWidthNames[i], ticked: i == b.widthOn, action: func() { b.u.setReadingWidth(w) }})
	}
	return items
}

func (b *mdBar) outlineShown() bool {
	return b.st.doc != nil && b.st.doc.outline.shown
}

func (b *mdBar) outline(gtx layout.Context) layout.Dimensions {
	u, tb := b.u, b.tb
	on := b.e.MDOutline()
	title := "Show the outline: the document's headings beside it"
	switch {
	case on && b.outlineShown():
		title = "Hide the outline"
	case on && b.st.doc != nil && b.st.doc.outline.empty:
		title = "Outline: this document has no ## or ### headings"
	case on:
		title = "Outline: this pane is too narrow for it"
	}
	return u.barTip(gtx, "md-outline", title, "", tipBelow, false, func(gtx layout.Context) layout.Dimensions {
		return u.chipBox(gtx, &tb.outline, "editor:md-outline", on, func(gtx layout.Context, c colour) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return smallIconColour(gtx, u.icons.outline, theme.IconInline, c)
				}),
				hspace(4),
				layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, c, "Outline").Layout),
			)
		})
	})
}

func (b *mdBar) more(gtx layout.Context, fold mdBarFold) layout.Dimensions {
	u, tb := b.u, b.tb
	tb.moreMenu.area.Activation = pointer.ButtonPrimary
	tb.moreMenu.area.AbsolutePosition = true
	return tb.moreMenu.layoutLazy(u, gtx, func(gtx layout.Context) layout.Dimensions {
		open := tb.moreMenu.area.Active()
		return u.barTip(gtx, "md-more", "More: size, line width, outline", "", tipBelow, open, func(gtx layout.Context) layout.Dimensions {
			return u.textButton(gtx, &tb.more, "editor:md-more", "»")
		})
	}, func() []menuItem { return b.moreItems(fold) })
}

func (b *mdBar) moreItems(fold mdBarFold) []menuItem {
	u, tb := b.u, b.tb
	var items []menuItem
	if fold >= mdBarNoFace {
		items = append(append(items, b.faceItems()...), separator())
	}
	if fold >= mdBarNoSize {
		items = append(items,
			menuItem{id: "md-larger", label: "Larger Text (" + tb.sizeLabel + ")", hint: u.hint(keymap.EditorZoomIn), action: func() { u.zoomReading(1) }},
			menuItem{id: "md-smaller", label: "Smaller Text", hint: u.hint(keymap.EditorZoomOut), action: func() { u.zoomReading(-1) }},
		)
	}
	items = append(items, menuItem{id: "md-auto", label: "Size Follows the Display", ticked: tb.said.auto, action: u.toggleReadingAuto}, separator())
	items = append(append(items, b.widthItems()...), separator(),
		menuItem{id: "md-outline", label: "Outline", ticked: b.e.MDOutline(), action: u.toggleReadingOutline})
	return items
}

func (b *mdBar) views(gtx layout.Context) layout.Dimensions {
	u, tb := b.u, b.tb
	var children [5]layout.FlexChild
	n := 0
	if b.view != core.MDRendered {
		children[0] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.actionTip(gtx, "tip:md-wrap", "Soft-Wrap Lines (this tab)", keymap.EditorSoftWrap, tipBelowEnd, func(gtx layout.Context) layout.Dimensions {
				return u.iconButton(gtx, &tb.wrap, "editor:md-wrap", u.icons.wrap, u.editorWraps(b.st), 24)
			})
		})
		children[1] = hspace(theme.Pad)
		n = 2
	}
	for i, name := range core.MDViews {
		children[n] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			w := func(gtx layout.Context) layout.Dimensions {
				return u.iconButton(gtx, &tb.views[i], "editor:md-view:"+name, mdViewIcon(u, name), b.view == name, 24)
			}
			hint := ""
			if name != core.MDSplit {
				hint = u.hint(keymap.EditorToggleRendered)
			}
			return u.tipWith(gtx, "tip:md-view:"+name, mdViewTips[name], hint, tipBelowEnd, w)
		})
		n++
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children[:n]...)
}

var mdViewTips = map[string]string{core.MDSource: "Source", core.MDSplit: "Split: source and rendered", core.MDRendered: "Rendered"}

func mdViewIcon(u *UI, view string) *widget.Icon {
	switch view {
	case core.MDSource:
		return u.icons.mdSource
	case core.MDSplit:
		return u.icons.sideBySide
	}
	return u.icons.mdRendered
}
