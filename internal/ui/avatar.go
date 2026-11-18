package ui

import (
	"image"
	"image/color"
	"net/url"
	"strconv"
	"strings"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
)

var (
	avatarSkin    = []color.NRGBA{rgb(0xf1c9a5), rgb(0xe0ac7e), rgb(0xc68a5c), rgb(0x9c6a45), rgb(0xf6d7bd)}
	avatarHair    = []color.NRGBA{rgb(0x2b2320), rgb(0x5a3a22), rgb(0xa55b2a), rgb(0xd8b26a), rgb(0x8a8f98), rgb(0x15171a)}
	avatarBg      = []color.NRGBA{rgb(0x3b5b8c), rgb(0x6a4c93), rgb(0x2f7a6b), rgb(0x9a5a3c), rgb(0x7a6a2f), rgb(0x8c3b5b), rgb(0x3f6f9a)}
	avatarShirt   = []color.NRGBA{rgb(0xd8dde5), rgb(0x2a2e35), rgb(0xc96f4a), rgb(0x4f7fb8), rgb(0x6fa07a)}
	avatarFrame   = rgb(0x4a403a)
	avatarBotHead = rgb(0xdfe3ea)
	avatarBotEye  = rgb(0x2a2e35)
)

func rgb(v uint32) color.NRGBA {
	return color.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}
}

const (
	hairShort = iota
	hairLong
	hairBun
	hairBuzz
)

type portrait struct {
	skin, hair, bg, shirt color.NRGBA
	style                 int
	beard, glasses        bool
	bot                   bool
}

func loginHash(login string) uint32 {
	h := uint32(2166136261)
	for _, r := range login {
		if r > 0xffff {
			r = 0xd800 + ((r - 0x10000) >> 10)
		}
		h ^= uint32(r)
		h *= 16777619
	}
	return h
}

func portraitOf(login string) portrait {
	h := loginHash(login)
	return portrait{
		skin:    avatarSkin[h%uint32(len(avatarSkin))],
		hair:    avatarHair[(h>>3)%uint32(len(avatarHair))],
		bg:      avatarBg[(h>>6)%uint32(len(avatarBg))],
		shirt:   avatarShirt[(h>>9)%uint32(len(avatarShirt))],
		style:   int((h >> 12) % 4),
		beard:   (h>>15)%4 == 0,
		glasses: (h>>17)%3 == 0,
		bot:     strings.HasSuffix(login, "[bot]"),
	}
}

type avatarKey struct {
	login string
	side  int
}

type avatarDrawn struct {
	ops  op.Ops
	call op.CallOp
}

const avatarCap = 256

func (u *UI) avatar(gtx layout.Context, login string, side int) layout.Dimensions {
	if side <= 0 {
		return layout.Dimensions{}
	}
	if img := u.avatarPicture(login, side); img != nil {
		u.drawAvatarPicture(gtx, img, side, strings.HasSuffix(login, "[bot]"))
		return layout.Dimensions{Size: image.Pt(side, side), Baseline: side}
	}
	k := avatarKey{login, side}
	d, ok := u.avatars[k]
	if !ok {
		if u.avatars == nil || len(u.avatars) >= avatarCap {
			u.avatars = map[avatarKey]*avatarDrawn{}
		}
		d = &avatarDrawn{}
		m := op.Record(&d.ops)
		drawPortrait(&d.ops, portraitOf(login), float32(side))
		d.call = m.Stop()
		u.avatars[k] = d
	}
	d.call.Add(gtx.Ops)
	return layout.Dimensions{Size: image.Pt(side, side), Baseline: side}
}

func drawPortrait(ops *op.Ops, p portrait, side float32) {
	k := side / 40
	pt := func(x, y float32) f32.Point { return f32.Pt(x*k, y*k) }
	disc := clip.Ellipse{Max: image.Pt(int(side+0.5), int(side+0.5))}.Push(ops)
	defer disc.Pop()
	paint.FillShape(ops, p.bg, clip.Rect{Max: image.Pt(int(side+0.5), int(side+0.5))}.Op())
	if p.bot {
		drawBot(ops, k)
		return
	}
	fill := func(c color.NRGBA, draw func(*clip.Path)) {
		var path clip.Path
		path.Begin(ops)
		draw(&path)
		paint.FillShape(ops, c, clip.Outline{Path: path.End()}.Op())
	}
	ellipse := func(c color.NRGBA, cx, cy, rx, ry float32) {
		paint.FillShape(ops, c, clip.Ellipse{Min: pt(cx-rx, cy-ry).Round(), Max: pt(cx+rx, cy+ry).Round()}.Op(ops))
	}
	switch p.style {
	case hairLong:
		fill(p.hair, func(c *clip.Path) {
			c.MoveTo(pt(10.5, 18))
			c.CubeTo(pt(9.5, 5), pt(30.5, 5), pt(29.5, 18))
			c.LineTo(pt(30.5, 33))
			c.LineTo(pt(9.5, 33))
			c.Close()
		})
	case hairBun:
		ellipse(p.hair, 20, 7.6, 3.6, 3.6)
	}
	ellipse(p.shirt, 20, 44, 16, 13)
	neck := image.Rectangle{Min: pt(16.6, 23).Round(), Max: pt(23.4, 31).Round()}
	paint.FillShape(ops, p.skin, clip.UniformRRect(neck, int(2*k+0.5)).Op(ops))
	paint.FillShape(ops, color.NRGBA{A: 31}, clip.Rect{Min: pt(16.6, 23).Round(), Max: pt(23.4, 27).Round()}.Op())
	ellipse(p.skin, 20, 18, 7.3, 8.3)
	if p.style == hairBuzz {
		buzz := p.hair
		buzz.A = 191
		fill(buzz, func(c *clip.Path) {
			c.MoveTo(pt(12.8, 16))
			c.CubeTo(pt(12.6, 8.5), pt(27.4, 8.5), pt(27.2, 16))
			c.CubeTo(pt(25.5, 12.6), pt(14.5, 12.6), pt(12.8, 16))
			c.Close()
		})
	} else {
		fill(p.hair, func(c *clip.Path) {
			c.MoveTo(pt(12.4, 17.5))
			c.CubeTo(pt(11.6, 7.5), pt(28.4, 7.5), pt(27.6, 17.5))
			c.CubeTo(pt(26.6, 13), pt(22, 11.6), pt(13.6, 13.4))
			c.CubeTo(pt(13, 14.6), pt(12.6, 16), pt(12.4, 17.5))
			c.Close()
		})
	}
	if p.beard {
		fill(p.hair, func(c *clip.Path) {
			c.MoveTo(pt(13, 19.5))
			c.CubeTo(pt(13.4, 28.4), pt(26.6, 28.4), pt(27, 19.5))
			c.CubeTo(pt(25.2, 23.4), pt(14.8, 23.4), pt(13, 19.5))
			c.Close()
		})
	}
	if p.glasses {
		w := 0.55 * k
		for _, x := range []float32{16.9, 23.1} {
			r := 2.1 * k
			c := pt(x, 18.4)
			paint.FillShape(ops, avatarFrame, clip.Stroke{Path: clip.Ellipse{Min: c.Sub(f32.Pt(r, r)).Round(), Max: c.Add(f32.Pt(r, r)).Round()}.Path(ops), Width: w}.Op())
		}
		var bridge clip.Path
		bridge.Begin(ops)
		bridge.MoveTo(pt(19.0, 18.4))
		bridge.LineTo(pt(21.0, 18.4))
		paint.FillShape(ops, avatarFrame, clip.Stroke{Path: bridge.End(), Width: w}.Op())
	}
}

func drawBot(ops *op.Ops, k float32) {
	pt := func(x, y float32) f32.Point { return f32.Pt(x*k, y*k) }
	rect := func(x0, y0, x1, y1 float32) image.Rectangle {
		return image.Rectangle{Min: pt(x0, y0).Round(), Max: pt(x1, y1).Round()}
	}
	var stem clip.Path
	stem.Begin(ops)
	stem.MoveTo(pt(20, 8.5))
	stem.LineTo(pt(20, 12.5))
	paint.FillShape(ops, avatarBotHead, clip.Stroke{Path: stem.End(), Width: 1.6 * k}.Op())
	paint.FillShape(ops, avatarBotHead, clip.Ellipse(rect(18, 5.5, 22, 9.5)).Op(ops))
	paint.FillShape(ops, avatarBotHead, clip.UniformRRect(rect(9.5, 12.5, 30.5, 30), int(4.5*k+0.5)).Op(ops))
	for _, x := range []float32{15.5, 24.5} {
		paint.FillShape(ops, avatarBotEye, clip.Ellipse(rect(x-2.3, 18.5, x+2.3, 23.1)).Op(ops))
	}
}

func (u *UI) Byline(gtx layout.Context, login string, want unit.Dp, name layout.Widget) layout.Dimensions {
	m := op.Record(gtx.Ops)
	nd := name(gtx)
	call := m.Stop()
	side := min(gtx.Dp(want), nd.Size.Y)
	gap := gtx.Dp(avatarGap)
	t := op.Offset(image.Pt(0, (nd.Size.Y-side)/2)).Push(gtx.Ops)
	u.Area("avatar:"+login, func(gtx layout.Context) layout.Dimensions { return u.avatar(gtx, login, side) })(gtx)
	t.Pop()
	t = op.Offset(image.Pt(side+gap, 0)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	t.Pop()
	return layout.Dimensions{Size: image.Pt(side+gap+nd.Size.X, nd.Size.Y), Baseline: nd.Baseline}
}

const avatarGap unit.Dp = 6

func avatarURL(login string, side int) string {
	step := max((side+39)/40, 1) * 40
	return "https://avatars.githubusercontent.com/" + url.PathEscape(login) + "?s=" + strconv.Itoa(step)
}

func (u *UI) avatarPicture(login string, side int) image.Image {
	if u.RemoteImages == nil || login == "" || strings.ContainsAny(login, " /") {
		return nil
	}
	pic, ok := u.RemoteImages.RemoteImage(avatarURL(login, side))
	if !ok {
		return nil
	}
	return pic.Image
}

func (u *UI) drawAvatarPicture(gtx layout.Context, img image.Image, side int, bot bool) {
	box := image.Rectangle{Max: image.Pt(side, side)}
	if bot {
		defer clip.UniformRRect(box, side/4).Push(gtx.Ops).Pop()
	} else {
		defer clip.Ellipse(box).Push(gtx.Ops).Pop()
	}
	if u.avatarOps == nil || len(u.avatarOps) >= avatarCap {
		u.avatarOps = map[image.Image]paint.ImageOp{}
	}
	o, ok := u.avatarOps[img]
	if !ok {
		o = paint.NewImageOp(img)
		u.avatarOps[img] = o
	}
	gtx.Constraints = layout.Exact(box.Max)
	widget.Image{Src: o, Fit: widget.Fill}.Layout(gtx)
}
