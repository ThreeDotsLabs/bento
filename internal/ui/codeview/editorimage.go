package codeview

import (
	"image"
	"path"

	"gioui.org/layout"
	"gioui.org/widget"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/diffimage"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (v *EditorPane) showsImage(u *CodeView, gtx layout.Context, st *EditorState) bool {
	if u.Images == nil || st.rev != "" {
		return false
	}
	if !diffimage.IsSVG(st.Path) {
		return diffimage.Is(st.Path)
	}
	for i := range st.svgBtns {
		if st.svgBtns[i].Clicked(gtx) {
			st.svgSource = i == 1
			if st.svgSource {
				st.wantFocus = 2
			}
		}
	}
	return !st.svgSource
}

func (v *EditorPane) svgSwitch(u *CodeView, gtx layout.Context, st *EditorState) layout.Dimensions {
	if u.Images == nil || st.rev != "" || !diffimage.IsSVG(st.Path) {
		return layout.Dimensions{}
	}
	on := 0
	if st.svgSource {
		on = 1
	}
	return u.SegmentedBar(kit.OnPane(gtx), "svg-view", []*widget.Clickable{&st.svgBtns[0], &st.svgBtns[1]}, []string{"Image", "Source"}, []string{"image", "source"}, on)
}

func (v *EditorPane) layoutSVGBar(u *CodeView, gtx layout.Context, st *EditorState) layout.Dimensions {
	if u.Images == nil || st.rev != "" || !diffimage.IsSVG(st.Path) {
		return layout.Dimensions{}
	}
	return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return v.svgSwitch(u, gtx, st)
	})
}

func (v *EditorPane) layoutImage(u *CodeView, gtx layout.Context, st *EditorState) layout.Dimensions {
	name := path.Base(st.Path)
	version := ""
	if u.EditorSrc() != nil {
		var state core.FileState
		var msg string
		_, version, state, msg = u.EditorSrc().ReadFile(st.Wt, st.Path)
		switch state {
		case core.FileLoading:
			return u.LoadingHint(gtx, "Reading "+name+"…", u.readLoad(st.Wt, "bento is reading", name, "load/image"))
		case core.FileError:
			return u.EmptyHint(gtx, "Cannot read "+st.Path+": "+msg)
		case core.FileMissing:
			return u.EmptyHint(gtx, name+" was deleted on disk.")
		}
	}
	pic, ok := u.Images.FileImage(st.Wt, st.Path, version)
	if !ok {
		return u.LoadingHint(gtx, "Reading "+name+"…", u.readLoad(st.Wt, "bento is reading", name, "load/image"))
	}
	iv := &st.img
	if iv.panes[0].Clicked(gtx) {
		iv.actual = !iv.actual
	}
	hint := "Click to see it at 100 %"
	switch {
	case pic.Image == nil:
		hint = ""
	case iv.actual:
		hint = "100 % · click to fit"
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return v.svgSwitch(u, gtx, st) }),
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, hint).Layout),
				)
			})
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return iv.pane(u, gtx, 0, "Image", pic.Caption(), func(gtx layout.Context, box image.Point) { iv.drawPicture(gtx, pic, box, 1) })
		}),
	)
}
