package codeview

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
	"github.com/ThreeDotsLabs/bento/internal/analytics/reportpb"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/keymap"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/menus"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
	"github.com/ThreeDotsLabs/bento/internal/ui/uiview"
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
	views [4]widget.Clickable
	wrap  kit.ActionClick

	face             widget.Clickable
	faceMenu         menus.Menu
	smaller, larger  widget.Clickable
	auto, outline    widget.Clickable
	widths           [4]widget.Clickable
	width            widget.Clickable
	widthMenu        menus.Menu
	more             widget.Clickable
	moreMenu         menus.Menu
	widthBtns        [4]*widget.Clickable
	faceTip, moreTip kit.Tooltip
	widthTip         kit.Tooltip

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

func (tb *mdToolbar) say(u *CodeView, e core.EditorSettings) {
	said := mdBarSaid{look: uiview.MdLook(e), ui: theme.CurrentUI(), size: int(u.MdBodySize()), auto: e.MDSizeAuto(), step: e.MarkdownSizeStep}
	if tb.said == said && tb.faceLabel != "" {
		return
	}
	tb.said = said
	tb.faceTag = uiview.MdFaceNames[said.look]
	tb.faceLabel = tb.faceTag + " · " + mdFaceFont(said.look)
	tb.sizeLabel = strconv.Itoa(said.size)
	tb.sizeID = "editor:md-size:" + tb.sizeLabel
	tb.autoLabel, tb.autoTitle = "Auto", "Size follows the display"
	switch {
	case !said.auto:
		tb.autoTitle = "Match display size automatically"
	case said.step > 0:
		tb.autoLabel = "Auto +" + strconv.Itoa(said.step)
	case said.step < 0:
		tb.autoLabel = "Auto −" + strconv.Itoa(-said.step)
	}
}

func (u *CodeView) zoomReading(step int) {
	e := u.State().Settings.Editor
	switch {
	case !e.MDSizeAuto():
		if step == 0 {
			return
		}
		e.MarkdownSizeFixed = float64(min(max(int(e.MarkdownSizeFixed)+step, core.MDSizeMin), core.MDSizeMax))
	case step == 0:
		e.MarkdownSizeStep = 0
	default:
		base := mdAutoSize(uiview.MdLook(e), theme.CurrentUI(), u.Display)
		e.MarkdownSizeStep = min(max(e.MarkdownSizeStep+step, core.MDSizeMin-base, -core.MDSizeStepMax), core.MDSizeMax-base, core.MDSizeStepMax)
	}
	u.setReading(e)
}

func (u *CodeView) zoomsReading(st *EditorState) bool {
	return st.Doc != nil && (st.Rendered || st.docFocused && u.mdView(st) == core.MDSplit)
}

func (u *CodeView) readingSizeWhy() string {
	e := u.State().Settings.Editor
	switch {
	case !e.MDSizeAuto():
		return "The size of rendered Markdown is set by hand: choose " + followsDisplay + " first"
	case e.MarkdownSizeStep == 0:
		return uiview.AtDefaultSize[keymap.EditorZoomReset]
	}
	return ""
}

const followsDisplay = "Size Follows the Display"

func (u *CodeView) setReading(e core.EditorSettings) {
	if !uiview.SameEditorSettings(e, u.State().Settings.Editor) {
		u.Sink().Push(core.SetEditorSettings{Editor: e})
	}
}

func (u *CodeView) toggleReadingAuto() {
	e := u.State().Settings.Editor
	if e.MDSizeAuto() {
		e.MarkdownSizeFixed, e.MarkdownSizeStep = float64(u.MdBodySize()), 0
	} else {
		e.MarkdownSizeFixed, e.MarkdownSizeStep = 0, 0
	}
	u.setReading(e)
}

func (u *CodeView) setReadingFace(face string) {
	e := u.State().Settings.Editor
	e.MarkdownFace = face
	if face == core.MDFaceQuiet {
		e.MarkdownFace = ""
	}
	u.setReading(e)
}

func (u *CodeView) setReadingWidth(width string) {
	e := u.State().Settings.Editor
	e.MarkdownWidth, e.MarkdownFullWidth = width, false
	if width == core.MDWidthMedium {
		e.MarkdownWidth = ""
	}
	u.setReading(e)
}

func (u *CodeView) toggleReadingOutline() {
	e := u.State().Settings.Editor
	e.MarkdownNoOutline = !e.MarkdownNoOutline
	u.setReading(e)
}

type mdBar struct {
	st      *EditorState
	tb      *mdToolbar
	e       core.EditorSettings
	view    string
	wide    string
	widthOn int
}

func (v *EditorPane) layoutMDBar(u *CodeView, gtx layout.Context, st *EditorState) layout.Dimensions {
	if !core.IsMarkdownPath(st.Path) {
		return layout.Dimensions{}
	}
	tb := &st.toolbar
	b := mdBar{st: st, tb: tb, e: u.MdReading(), view: u.mdView(st)}
	b.wide = b.e.MDWidth()
	for i, w := range core.MDWidths {
		tb.widthBtns[i] = &tb.widths[i]
		if w == b.wide {
			b.widthOn = i
		}
	}
	tb.say(u, b.e)
	b.clicks(u, gtx)

	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(mdBarHeight))
	kit.FillRect(gtx, size, theme.Bg)
	kit.FillRectAt(gtx, image.Rect(0, size.Y-1, size.X, size.Y), theme.Border)
	gtx = kit.OnPane(gtx)
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	kit.SemanticArea(gtx, "editor:md-bar")

	row := image.Pt(size.X, size.Y-1)
	left, right := gtx.Dp(12), gtx.Dp(10)
	m := op.Record(gtx.Ops)
	vgtx := gtx
	vgtx.Constraints = layout.Constraints{Max: row}
	views := b.views(u, vgtx)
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
			d := b.controls(u, lgtx, fold)
			m.Stop()
			if d.Size.X <= room {
				tb.fold = fold
				break
			}
		}
	}
	cl := clip.Rect{Max: image.Pt(left+room, row.Y)}.Push(gtx.Ops)
	m = op.Record(gtx.Ops)
	controls := b.controls(u, lgtx, tb.fold)
	drawn = m.Stop()
	off := op.Offset(image.Pt(left, (row.Y-controls.Size.Y)/2)).Push(gtx.Ops)
	drawn.Add(gtx.Ops)
	off.Pop()
	cl.Pop()
	return layout.Dimensions{Size: size}
}

func (b *mdBar) clicks(u *CodeView, gtx layout.Context) {
	tb := b.tb
	for i, name := range core.MDViews {
		if tb.views[i].Clicked(gtx) && name != b.view {
			u.CountUse(func(c *reportpb.Usage) { c.Editor.MarkdownViewSwitched++ })
			u.setMDView(b.st, name)
		}
	}
	if tb.wrap.Clicked(gtx) {
		u.ShareClick(keymap.EditorSoftWrap)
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

func (b *mdBar) controls(u *CodeView, gtx layout.Context, fold mdBarFold) layout.Dimensions {
	const gap = 10
	var children [14]layout.FlexChild
	n := 0
	add := func(w layout.Widget) {
		if n > 0 {
			children[n] = kit.Hspace(gap)
			n++
		}
		children[n] = layout.Rigid(w)
		n++
	}
	if fold < mdBarNoFace {
		add(func(gtx layout.Context) layout.Dimensions { return b.face(u, gtx, fold >= mdBarFaceShort) })
	}
	if fold < mdBarNoSize {
		add(func(gtx layout.Context) layout.Dimensions { return b.size(u, gtx) })
	}
	if fold >= mdBarMore {
		add(func(gtx layout.Context) layout.Dimensions { return b.more(u, gtx, fold) })
	} else {
		add(func(gtx layout.Context) layout.Dimensions { return b.auto(u, gtx) })
		add(mdBarDivider)
		if fold >= mdBarWidthMenu {
			add(func(gtx layout.Context) layout.Dimensions { return b.widthMenu(u, gtx) })
		} else {
			add(func(gtx layout.Context) layout.Dimensions { return b.widthSegments(u, gtx) })
		}
		add(mdBarDivider)
		add(func(gtx layout.Context) layout.Dimensions { return b.outline(u, gtx) })
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children[:n]...)
}

func mdBarDivider(gtx layout.Context) layout.Dimensions {
	size := image.Pt(1, gtx.Dp(16))
	kit.FillRect(gtx, size, theme.Border)
	return layout.Dimensions{Size: size}
}

func (u *CodeView) barTip(gtx layout.Context, id, title, hint string, place kit.TooltipPlace, quiet bool, w layout.Widget) layout.Dimensions {
	if quiet {
		return u.HoverArea(gtx, u.Tip(id), w)
	}
	return u.TipWith(gtx, id, title, hint, place, w)
}

func (u *CodeView) DropButton(gtx layout.Context, c *widget.Clickable, id string, icon *widget.Icon, label string, open bool) layout.Dimensions {
	return u.Ringed(gtx, c, kit.ButtonRadius(gtx), func(gtx layout.Context) layout.Dimensions {
		return c.Layout(gtx, kit.Labelled(id, func(gtx layout.Context) layout.Dimensions {
			fg := theme.TextDim
			held, over := !open && u.Held(c, id), c.Hovered()
			if open || over {
				fg = theme.Text
			}
			return layout.Background{}.Layout(gtx,
				func(gtx layout.Context) layout.Dimensions {
					if open || held || over {
						kit.FillRoundRect(gtx, gtx.Constraints.Min, kit.ToolFill(open, held), kit.ButtonRadius(gtx))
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
										return kit.SmallIconColour(gtx, icon, theme.IconToolbar, fg)
									})
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									gtx.Constraints.Min = image.Point{}
									if label == "" {
										return layout.Dimensions{}
									}
									return layout.Inset{Right: 4}.Layout(gtx, u.Label(theme.FontUI, theme.TextSizeSmall, fg, label).Layout)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									return kit.SmallIconColour(gtx, u.Icons().Dropdown, theme.IconChevron, theme.TextFaint)
								}),
							)
						})
					})
				},
			)
		}))
	})
}

func (b *mdBar) face(u *CodeView, gtx layout.Context, short bool) layout.Dimensions {
	tb := b.tb
	tb.faceMenu.Area.Activation = pointer.ButtonPrimary
	tb.faceMenu.Area.AbsolutePosition = true
	label := tb.faceLabel
	if short {
		label = tb.faceTag
	}
	return tb.faceMenu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		open := tb.faceMenu.Area.Active()
		return u.barTip(gtx, "md-face", "Typeface of rendered Markdown", "", kit.TipBelow, open, func(gtx layout.Context) layout.Dimensions {
			return u.DropButton(gtx, &tb.face, "editor:md-face", nil, label, open)
		})
	}, func() []menus.MenuItem { return b.faceItems(u) })
}

func (b *mdBar) faceItems(u *CodeView) []menus.MenuItem {
	items := make([]menus.MenuItem, 0, len(core.MDFaces))
	for _, face := range core.MDFaces {
		items = append(items, menus.MenuItem{Id: "md-face-" + face, Label: uiview.MdFaceNames[face], Hint: mdFaceFont(face), Face: mdFaceOf(face),
			Radio: true, Ticked: face == b.tb.said.look, Action: func() { u.setReadingFace(face) }})
	}
	return items
}

func (b *mdBar) size(u *CodeView, gtx layout.Context) layout.Dimensions {
	tb := b.tb
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.barTip(gtx, "md-smaller", "Smaller text", u.Hint(keymap.EditorZoomOut), kit.TipBelow, false, func(gtx layout.Context) layout.Dimensions {
				return u.TextButton(gtx, &tb.smaller, "editor:md-smaller", "A−")
			})
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.barTip(gtx, "md-size", "Text size in pixels", "", kit.TipBelow, false, kit.Labelled(tb.sizeID, func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Min.X = gtx.Dp(22)
				return layout.Center.Layout(gtx, u.Label(theme.FontUI, theme.TextSize, theme.Text, tb.sizeLabel).Layout)
			}))
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.barTip(gtx, "md-larger", "Larger text", u.Hint(keymap.EditorZoomIn), kit.TipBelow, false, func(gtx layout.Context) layout.Dimensions {
				return u.TextButton(gtx, &tb.larger, "editor:md-larger", "A+")
			})
		}),
	)
}

func (b *mdBar) auto(u *CodeView, gtx layout.Context) layout.Dimensions {
	tb := b.tb
	hint := ""
	if tb.said.auto && tb.said.step != 0 {
		hint = u.Hint(keymap.EditorZoomReset)
	}
	return u.barTip(gtx, "md-auto", tb.autoTitle, hint, kit.TipBelow, false, func(gtx layout.Context) layout.Dimensions {
		return u.Chip(gtx, &tb.auto, "editor:md-auto", tb.autoLabel, tb.said.auto)
	})
}

func (b *mdBar) widthSegments(u *CodeView, gtx layout.Context) layout.Dimensions {
	tb := b.tb
	return u.barTip(gtx, "md-width", "Line width", "", kit.TipBelow, false, func(gtx layout.Context) layout.Dimensions {
		return u.SegmentedBar(gtx, "editor:md-width", tb.widthBtns[:], uiview.MdWidthNames, core.MDWidths, b.widthOn)
	})
}

func (b *mdBar) widthMenu(u *CodeView, gtx layout.Context) layout.Dimensions {
	tb := b.tb
	tb.widthMenu.Area.Activation = pointer.ButtonPrimary
	tb.widthMenu.Area.AbsolutePosition = true
	return tb.widthMenu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		open := tb.widthMenu.Area.Active()
		return u.barTip(gtx, "md-width", "Line width", "", kit.TipBelow, open, func(gtx layout.Context) layout.Dimensions {
			return u.DropButton(gtx, &tb.width, "editor:md-width", u.Icons().LineWidth, uiview.MdWidthNames[b.widthOn], open)
		})
	}, func() []menus.MenuItem { return b.widthItems(u) })
}

func (b *mdBar) widthItems(u *CodeView) []menus.MenuItem {
	items := make([]menus.MenuItem, 0, len(core.MDWidths))
	for i, w := range core.MDWidths {
		items = append(items, menus.MenuItem{Id: "md-width-" + w, Label: uiview.MdWidthNames[i], Radio: true, Ticked: i == b.widthOn, Action: func() { u.setReadingWidth(w) }})
	}
	return items
}

func (b *mdBar) outlineShown() bool {
	return b.st.Doc != nil && b.st.Doc.outline.shown
}

func (b *mdBar) outline(u *CodeView, gtx layout.Context) layout.Dimensions {
	tb := b.tb
	on := b.e.MDOutline()
	title := "Show the outline: the document's headings beside it"
	switch {
	case on && b.outlineShown():
		title = "Hide the outline"
	case on && b.st.Doc != nil && b.st.Doc.outline.empty:
		title = "Outline: this document has no ## or ### headings"
	case on:
		title = "Outline: this pane is too narrow for it"
	}
	return u.barTip(gtx, "md-outline", title, "", kit.TipBelow, false, func(gtx layout.Context) layout.Dimensions {
		return u.ChipBox(gtx, &tb.outline, "editor:md-outline", on, func(gtx layout.Context, c kit.Colour) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return kit.SmallIconColour(gtx, u.Icons().Outline, theme.IconInline, c)
				}),
				kit.Hspace(4),
				layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, c, "Outline").Layout),
			)
		})
	})
}

func (b *mdBar) more(u *CodeView, gtx layout.Context, fold mdBarFold) layout.Dimensions {
	tb := b.tb
	tb.moreMenu.Area.Activation = pointer.ButtonPrimary
	tb.moreMenu.Area.AbsolutePosition = true
	return tb.moreMenu.LayoutLazy(u.MenusOf(), gtx, func(gtx layout.Context) layout.Dimensions {
		open := tb.moreMenu.Area.Active()
		return u.barTip(gtx, "md-more", "More: size, line width, outline", "", kit.TipBelow, open, func(gtx layout.Context) layout.Dimensions {
			return u.TextButton(gtx, &tb.more, "editor:md-more", "»")
		})
	}, func() []menus.MenuItem { return b.moreItems(u, fold) })
}

func (b *mdBar) moreItems(u *CodeView, fold mdBarFold) []menus.MenuItem {
	tb := b.tb
	var items []menus.MenuItem
	if fold >= mdBarNoFace {
		items = append(append(items, b.faceItems(u)...), menus.Separator())
	}
	if fold >= mdBarNoSize {
		items = append(items,
			menus.MenuItem{Id: "md-larger", Label: "Larger Text (" + tb.sizeLabel + ")", Hint: u.Hint(keymap.EditorZoomIn), Of: keymap.EditorZoomIn, Action: func() { u.zoomReading(1) }},
			menus.MenuItem{Id: "md-smaller", Label: "Smaller Text", Hint: u.Hint(keymap.EditorZoomOut), Of: keymap.EditorZoomOut, Action: func() { u.zoomReading(-1) }},
		)
	}
	items = append(items, menus.MenuItem{Id: "md-auto", Label: followsDisplay, Ticked: tb.said.auto, Action: u.toggleReadingAuto}, menus.Separator())
	items = append(append(items, b.widthItems(u)...), menus.Separator(),
		menus.MenuItem{Id: "md-outline", Label: "Outline", Ticked: b.e.MDOutline(), Action: u.toggleReadingOutline})
	return items
}

func (b *mdBar) views(u *CodeView, gtx layout.Context) layout.Dimensions {
	tb := b.tb
	var children [6]layout.FlexChild
	n := 0
	if b.view == core.MDSource || b.view == core.MDSplit {
		children[0] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.ActionTip(gtx, "tip:md-wrap", "Soft-Wrap Lines (this tab)", keymap.EditorSoftWrap, kit.TipBelowEnd, func(gtx layout.Context) layout.Dimensions {
				return u.IconButton(gtx, u.For(&tb.wrap, keymap.EditorSoftWrap), "editor:md-wrap", u.Icons().Wrap, u.editorWraps(b.st), 24)
			})
		})
		children[1] = kit.Hspace(theme.Pad)
		n = 2
	}
	for i, name := range core.MDViews {
		children[n] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			w := func(gtx layout.Context) layout.Dimensions {
				return u.IconButton(gtx, &tb.views[i], "editor:md-view:"+name, mdViewIcon(u, name), b.view == name, 24)
			}
			hint := ""
			if name == core.MDSource || name == core.MDRendered {
				hint = u.Hint(keymap.EditorToggleRendered)
			}
			return u.TipWith(gtx, "tip:md-view:"+name, mdViewTips[name], hint, kit.TipBelowEnd, w)
		})
		n++
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children[:n]...)
}

var mdViewTips = map[string]string{core.MDSource: "Source", core.MDSplit: "Split: source and rendered", core.MDLive: "Live: edit the rendered text", core.MDRendered: "Rendered"}

func mdViewIcon(u *CodeView, view string) *widget.Icon {
	switch view {
	case core.MDSource:
		return u.Icons().MdSource
	case core.MDSplit:
		return u.Icons().SideBySide
	case core.MDLive:
		return u.Icons().MdLive
	}
	return u.Icons().MdRendered
}
