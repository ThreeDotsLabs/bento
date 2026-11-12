package ui

import (
	"image"
	"path"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/diffimage"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

func (v *editorPane) showsImage(u *UI, gtx layout.Context, st *editorState) bool {
	if u.images == nil || st.rev != "" {
		return false
	}
	if !diffimage.IsSVG(st.path) {
		return diffimage.Is(st.path)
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

func (v *editorPane) svgSwitch(u *UI, gtx layout.Context, st *editorState) layout.Dimensions {
	if u.images == nil || st.rev != "" || !diffimage.IsSVG(st.path) {
		return layout.Dimensions{}
	}
	on := 0
	if st.svgSource {
		on = 1
	}
	return u.segmentedSmall(gtx, "svg-view", []*widget.Clickable{&st.svgBtns[0], &st.svgBtns[1]}, []string{"Image", "Source"}, []string{"image", "source"}, on)
}

func (v *editorPane) layoutSVGBar(u *UI, gtx layout.Context, st *editorState) layout.Dimensions {
	if u.images == nil || st.rev != "" || !diffimage.IsSVG(st.path) {
		return layout.Dimensions{}
	}
	return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return v.svgSwitch(u, gtx, st)
	})
}

func (v *editorPane) layoutImage(u *UI, gtx layout.Context, st *editorState) layout.Dimensions {
	name := path.Base(st.path)
	version := ""
	if u.editorSrc != nil {
		var state core.FileState
		var msg string
		_, version, state, msg = u.editorSrc.ReadFile(st.wt, st.path)
		switch state {
		case core.FileLoading:
			return u.loadingHint(gtx, "Reading "+name+"…")
		case core.FileError:
			return u.emptyHint(gtx, "Cannot read "+st.path+": "+msg)
		case core.FileMissing:
			return u.emptyHint(gtx, name+" was deleted on disk.")
		}
	}
	pic, ok := u.images.FileImage(st.wt, st.path, version)
	if !ok {
		return u.loadingHint(gtx, "Reading "+name+"…")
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
					layout.Rigid(u.label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, hint).Layout),
				)
			})
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return iv.pane(u, gtx, 0, "Image", pic.Caption(), func(gtx layout.Context, box image.Point) { iv.drawPicture(gtx, pic, box, 1) })
		}),
	)
}
