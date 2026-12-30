package codeview

import (
	"image"
	"image/color"
	"time"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/ThreeDotsLabs/bento/internal/core"
	"github.com/ThreeDotsLabs/bento/internal/diffimage"
	"github.com/ThreeDotsLabs/bento/internal/ui/kit"
	"github.com/ThreeDotsLabs/bento/internal/ui/theme"
)

type ImageSource interface {
	DiffImages(wt core.ID, pr int, branch bool, list core.BranchList, path, version string) (old, neu diffimage.Picture, ok bool)
	FileImage(wt core.ID, path, version string) (pic diffimage.Picture, ok bool)
}

func (u *CodeView) SetImageSource(s ImageSource) { u.Images = s }

type RemoteImageSource interface {
	RemoteImage(url string) (pic diffimage.Picture, ok bool)
	RemoteMedia(url string) (m diffimage.AttachmentPicture, file string, ok bool)
}

func (u *CodeView) SetRemoteImageSource(s RemoteImageSource) { u.RemoteImages = s }

const (
	imageSideBySide = iota
	imageOnion
)

type ImageView struct {
	mode        int
	modeBtns    [2]widget.Clickable
	onion       widget.Float
	panes       [2]widget.Clickable
	actual      bool
	ops         map[image.Image]paint.ImageOp
	anims       map[*diffimage.Animation]*imageAnim
	checker     image.Image
	checkerOp   paint.ImageOp
	checkerMode theme.Mode
}

func (iv *ImageView) op(img image.Image) paint.ImageOp {
	if iv.ops == nil {
		iv.ops = map[image.Image]paint.ImageOp{}
	}
	o, ok := iv.ops[img]
	if !ok {
		if len(iv.ops) > 32 {
			clear(iv.ops)
		}
		o = paint.NewImageOp(img)
		iv.ops[img] = o
	}
	return o
}

type imageAnim struct {
	player *diffimage.Player
	img    image.Image
	next   time.Time
}

func (iv *ImageView) Current(gtx layout.Context, p diffimage.Picture) image.Image {
	if p.Anim == nil {
		return p.Image
	}
	a, ok := iv.anims[p.Anim]
	if !ok {
		if iv.anims == nil || len(iv.anims) > 8 {
			iv.anims = map[*diffimage.Animation]*imageAnim{}
		}
		a = &imageAnim{player: p.Anim.Play(), img: p.Image, next: gtx.Now.Add(p.Anim.Delay(0))}
		iv.anims[p.Anim] = a
	}
	if !gtx.Now.Before(a.next) {
		delete(iv.ops, a.img)
		a.player.Next()
		a.img = a.player.Image()
		a.next = gtx.Now.Add(p.Anim.Delay(a.player.Frame()))
	}
	gtx.Execute(op.InvalidateCmd{At: a.next})
	return a.img
}

func (v *DiffPane) layoutImages(u *CodeView, gtx layout.Context, wt core.Worktree, sel string, version string) layout.Dimensions {
	old, neu, ok := u.Images.DiffImages(wt.ID, v.Pr, v.Branch, v.Listed, sel, version)
	if !ok {
		return u.LoadingHint(gtx, "Reading the images…", u.readLoad(wt.ID, "git is reading", "the images", "load/diff-images"))
	}
	iv := &v.img
	for i := range iv.modeBtns {
		if iv.modeBtns[i].Clicked(gtx) {
			iv.mode = i
		}
	}
	for i := range iv.panes {
		if iv.panes[i].Clicked(gtx) {
			iv.actual = !iv.actual
		}
	}
	if iv.onion.Value == 0 && !iv.onion.Dragging() {
		iv.onion.Value = 0.5
	}
	both := !old.Missing && !neu.Missing
	bar := func(gtx layout.Context) layout.Dimensions {
		gtx = kit.OnPane(gtx)
		return layout.Inset{Left: theme.Pad, Right: theme.Pad, Top: theme.PadSmall, Bottom: theme.PadSmall}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{}
			if both {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.SegmentedBar(gtx, "image-mode", []*widget.Clickable{&iv.modeBtns[0], &iv.modeBtns[1]}, []string{"Side by side", "Onion skin"}, []string{"side", "onion"}, iv.mode)
				}))
			}
			if both && iv.mode == imageOnion {
				children = append(children,
					kit.Hspace(theme.Pad*2),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "Before").Layout),
					kit.Hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						gtx.Constraints.Min.X, gtx.Constraints.Max.X = gtx.Dp(200), gtx.Dp(200)
						s := material.Slider(u.Th.Theme, &iv.onion)
						s.Color = theme.Accent
						return u.Area("image-onion", s.Layout)(gtx)
					}),
					kit.Hspace(theme.Pad),
					layout.Rigid(u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, "After").Layout),
				)
			}
			children = append(children,
				layout.Flexed(1, layout.Spacer{}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					hint := "Click to see it at 100 %"
					if iv.actual {
						hint = "100 % · click to fit"
					}
					return u.Label(theme.FontUI, theme.TextSizeSmall, theme.TextDim, hint).Layout(gtx)
				}),
			)
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
		})
	}
	var body layout.Widget
	switch {
	case both && iv.mode == imageOnion:
		body = func(gtx layout.Context) layout.Dimensions {
			return iv.pane(u, gtx, 0, "Before · After", old.Caption()+"  →  "+neu.Caption(), func(gtx layout.Context, box image.Point) {
				iv.drawPicture(gtx, old, box, 1)
				iv.drawPicture(gtx, neu, box, iv.onion.Value)
			})
		}
	case both:
		body = func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return iv.pane(u, gtx, 0, "Before", old.Caption(), func(gtx layout.Context, box image.Point) { iv.drawPicture(gtx, old, box, 1) })
				}),
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return iv.pane(u, gtx, 1, "After", neu.Caption(), func(gtx layout.Context, box image.Point) { iv.drawPicture(gtx, neu, box, 1) })
				}),
			)
		}
	default:
		only, title := neu, "Added"
		if neu.Missing {
			only, title = old, "Deleted"
		}
		body = func(gtx layout.Context) layout.Dimensions {
			return iv.pane(u, gtx, 0, title, only.Caption(), func(gtx layout.Context, box image.Point) { iv.drawPicture(gtx, only, box, 1) })
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(bar),
		layout.Flexed(1, body),
	)
}

func (iv *ImageView) pane(u *CodeView, gtx layout.Context, i int, title, caption string, draw func(gtx layout.Context, box image.Point)) layout.Dimensions {
	return layout.UniformInset(theme.Pad).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(u.Label(theme.FontUIBold, theme.TextSizeSmall, theme.TextDim, title).Layout),
					kit.Hspace(theme.Pad),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.Area("image-caption:"+caption, u.Label(theme.Digits(theme.FontUI), theme.TextSizeSmall, theme.TextDim, caption).Layout)(gtx)
					}),
				)
			}),
			kit.Vspace(theme.PadSmall),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				box := gtx.Constraints.Max
				return iv.panes[i].Layout(gtx, kit.Labelled(title, func(gtx layout.Context) layout.Dimensions {
					defer clip.Rect{Max: box}.Push(gtx.Ops).Pop()
					iv.drawChecker(gtx, box)
					draw(gtx, box)
					return layout.Dimensions{Size: box}
				}))
			}),
		)
	})
}

func (iv *ImageView) drawChecker(gtx layout.Context, box image.Point) {
	cell := gtx.Dp(8)
	if iv.checker == nil || iv.checker.Bounds().Size() != box || iv.checkerMode != theme.Current() {
		img := image.NewRGBA(image.Rectangle{Max: box})
		light, dark := color.RGBA(theme.SurfaceRaised), color.RGBA(theme.Surface)
		if theme.Current() == theme.Light {
			light, dark = dark, color.RGBA(theme.Bg)
		}
		for y := 0; y < box.Y; y++ {
			for x := 0; x < box.X; x++ {
				c := dark
				if (x/cell+y/cell)%2 == 0 {
					c = light
				}
				img.SetRGBA(x, y, c)
			}
		}
		iv.checker, iv.checkerMode = img, theme.Current()
		iv.checkerOp = paint.NewImageOp(img)
	}
	iv.checkerOp.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

func (iv *ImageView) drawPicture(gtx layout.Context, p diffimage.Picture, box image.Point, opacity float32) {
	if p.Image == nil {
		return
	}
	img := iv.Current(gtx, p)
	size := img.Bounds().Size()
	scale := float32(1)
	switch {
	case !iv.actual:
		scale = min(float32(box.X)/float32(size.X), float32(box.Y)/float32(size.Y), 1)
	case p.Natural.X > 0:
		scale = float32(gtx.Dp(unit.Dp(p.Natural.X))) / float32(size.X)
	}
	w, h := float32(size.X)*scale, float32(size.Y)*scale
	off := f32.Pt((float32(box.X)-w)/2, (float32(box.Y)-h)/2)
	defer op.Affine(f32.Affine2D{}.Scale(f32.Point{}, f32.Pt(scale, scale)).Offset(off)).Push(gtx.Ops).Pop()
	o := iv.op(img)
	o.Filter = paint.FilterLinear
	defer paint.PushOpacity(gtx.Ops, opacity).Pop()
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	o.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}
